package buildkit

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/moby/buildkit/client/llb/sourceresolver"
	"github.com/moby/buildkit/frontend/gateway/client"
	"github.com/opencontainers/go-digest"
	specs "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/railwayapp/railpack/core/plan"
	"github.com/stretchr/testify/require"
)

func TestParseBuildArgs(t *testing.T) {
	opts := map[string]string{
		"build-arg:FOO": "bar",
		"platform":      "linux/amd64",
		"build-arg:BAZ": "qux",
		"filename":      "Dockerfile",
	}

	got := parseBuildArgs(opts)

	want := map[string]string{
		"FOO": "bar",
		"BAZ": "qux",
	}

	if len(got) != len(want) {
		t.Errorf("got %d build args, want %d", len(got), len(want))
	}

	for k, v := range want {
		if got[k] != v {
			t.Errorf("build arg %q = %q, want %q", k, got[k], v)
		}
	}
}

func TestParseCacheImports(t *testing.T) {
	t.Parallel()

	t.Run("empty opts", func(t *testing.T) {
		imports, err := parseCacheImports(nil)
		require.NoError(t, err)
		require.Empty(t, imports)
	})

	t.Run("cache-imports JSON", func(t *testing.T) {
		imports, err := parseCacheImports(map[string]string{
			keyCacheImports: `[{"Type":"registry","Attrs":{"ref":"host.docker.internal:7890/node-bun:cache"}}]`,
		})
		require.NoError(t, err)
		require.Len(t, imports, 1)
		require.Equal(t, "registry", imports[0].Type)
		require.Equal(t, "host.docker.internal:7890/node-bun:cache", imports[0].Attrs["ref"])
	})

	t.Run("multiple cache-imports", func(t *testing.T) {
		imports, err := parseCacheImports(map[string]string{
			keyCacheImports: `[{"Type":"registry","Attrs":{"ref":"a:cache"}},{"Type":"gha","Attrs":{"scope":"my-scope"}}]`,
		})
		require.NoError(t, err)
		require.Len(t, imports, 2)
		require.Equal(t, "registry", imports[0].Type)
		require.Equal(t, "a:cache", imports[0].Attrs["ref"])
		require.Equal(t, "gha", imports[1].Type)
		require.Equal(t, "my-scope", imports[1].Attrs["scope"])
	})

	t.Run("invalid cache-imports JSON", func(t *testing.T) {
		_, err := parseCacheImports(map[string]string{
			keyCacheImports: `not-json`,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), keyCacheImports)
	})
}

type fakePlanRef struct {
	client.Reference
	planBytes []byte
}

func (f *fakePlanRef) ReadFile(_ context.Context, _ client.ReadRequest) ([]byte, error) {
	return f.planBytes, nil
}

type fakeFrontendClient struct {
	client.Client
	opts        map[string]string
	planBytes   []byte
	resolveFunc func(ctx context.Context, ref string, opt sourceresolver.Opt) (string, digest.Digest, []byte, error)
	solveCalls  int
	lastDef     []byte
}

func (f *fakeFrontendClient) BuildOpts() client.BuildOpts {
	return client.BuildOpts{
		Opts:      f.opts,
		SessionID: "test-session",
	}
}

func (f *fakeFrontendClient) ResolveImageConfig(ctx context.Context, ref string, opt sourceresolver.Opt) (string, digest.Digest, []byte, error) {
	if f.resolveFunc == nil {
		return "", "", nil, errors.New("unexpected ResolveImageConfig call")
	}
	return f.resolveFunc(ctx, ref, opt)
}

func (f *fakeFrontendClient) Solve(_ context.Context, req client.SolveRequest) (*client.Result, error) {
	f.solveCalls++
	if f.solveCalls == 1 {
		res := client.NewResult()
		res.SetRef(&fakePlanRef{planBytes: f.planBytes})
		return res, nil
	}
	if req.Definition != nil {
		var buf strings.Builder
		for _, op := range req.Definition.Def {
			buf.Write(op)
		}
		f.lastDef = []byte(buf.String())
	}
	return client.NewResult(), nil
}

func testImageConfigBytes(t *testing.T, layers int) []byte {
	t.Helper()
	diffIDs := make([]digest.Digest, layers)
	for i := range layers {
		diffIDs[i] = digest.FromBytes([]byte{byte(i + 1)})
	}
	dt, err := json.Marshal(specs.Image{
		Platform: specs.Platform{OS: "linux", Architecture: "amd64"},
		RootFS:   specs.RootFS{Type: "layers", DiffIDs: diffIDs},
	})
	require.NoError(t, err)
	return dt
}

func TestPinImageDigest(t *testing.T) {
	t.Parallel()

	const dgst = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	tests := []struct {
		ref  string
		want string
	}{
		{"debian:bookworm-slim", "debian@" + dgst},
		{"docker.io/library/debian:bookworm-slim", "docker.io/library/debian@" + dgst},
		{"ghcr.io/railwayapp/railpack-runtime:mise-2026.4.0", "ghcr.io/railwayapp/railpack-runtime@" + dgst},
		{"ubuntu", "ubuntu@" + dgst},
		{"localhost:5000/org/app:v1", "localhost:5000/org/app@" + dgst},
		{"localhost:5000/org/app", "localhost:5000/org/app@" + dgst},
		{"docker.io/library/debian:bookworm-slim@sha256:0000", "docker.io/library/debian@" + dgst},
	}
	for _, tc := range tests {
		require.Equal(t, tc.want, pinImageDigest(tc.ref, dgst), "ref=%q", tc.ref)
	}
}

func TestResolveDeployBaseImage(t *testing.T) {
	t.Parallel()

	const baseDigest = digest.Digest("sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	amd64 := specs.Platform{OS: "linux", Architecture: "amd64"}
	arm64v8 := specs.Platform{OS: "linux", Architecture: "arm64", Variant: "v8"}

	t.Run("pins tag-bearing image and returns metadata", func(t *testing.T) {
		p := plan.NewBuildPlan()
		p.Deploy.Base = plan.NewImageLayer("ghcr.io/railwayapp/railpack-runtime:mise-2026.4.0")

		var gotPlatform *specs.Platform
		c := &fakeFrontendClient{
			resolveFunc: func(_ context.Context, ref string, opt sourceresolver.Opt) (string, digest.Digest, []byte, error) {
				require.Equal(t, "ghcr.io/railwayapp/railpack-runtime:mise-2026.4.0", ref)
				require.NotNil(t, opt.ImageOpt)
				gotPlatform = opt.ImageOpt.Platform
				return ref, baseDigest, testImageConfigBytes(t, 4), nil
			},
		}

		meta := resolveDeployBaseImage(t.Context(), c, p, arm64v8, "")
		require.Equal(t, &arm64v8, gotPlatform)
		require.Equal(t, "ghcr.io/railwayapp/railpack-runtime@"+baseDigest.String(), p.Deploy.Base.Image)
		require.Equal(t, &baseImageMeta{
			Ref:        "ghcr.io/railwayapp/railpack-runtime:mise-2026.4.0",
			Digest:     baseDigest.String(),
			Platform:   "linux/arm64",
			LayerCount: 4,
		}, meta)
	})

	t.Run("skips already digest-pinned ref", func(t *testing.T) {
		p := plan.NewBuildPlan()
		pinned := "debian:bookworm-slim@" + baseDigest.String()
		p.Deploy.Base = plan.NewImageLayer(pinned)

		meta := resolveDeployBaseImage(t.Context(), &fakeFrontendClient{}, p, amd64, "")
		require.Nil(t, meta)
		require.Equal(t, pinned, p.Deploy.Base.Image)
	})

	t.Run("skips step base and scratch", func(t *testing.T) {
		stepPlan := plan.NewBuildPlan()
		stepPlan.Deploy.Base = plan.NewStepLayer("packages:apt:runtime")
		require.Nil(t, resolveDeployBaseImage(t.Context(), &fakeFrontendClient{}, stepPlan, amd64, ""))

		scratchPlan := plan.NewBuildPlan()
		scratchPlan.Deploy.Base = plan.NewImageLayer("scratch")
		require.Nil(t, resolveDeployBaseImage(t.Context(), &fakeFrontendClient{}, scratchPlan, amd64, ""))
	})

	t.Run("resolution failure leaves plan untouched", func(t *testing.T) {
		p := plan.NewBuildPlan()
		p.Deploy.Base = plan.NewImageLayer("debian:bookworm-slim")
		c := &fakeFrontendClient{
			resolveFunc: func(_ context.Context, _ string, _ sourceresolver.Opt) (string, digest.Digest, []byte, error) {
				return "", "", nil, errors.New("registry unavailable")
			},
		}

		meta := resolveDeployBaseImage(t.Context(), c, p, amd64, "")
		require.Nil(t, meta)
		require.Equal(t, "debian:bookworm-slim", p.Deploy.Base.Image)
	})

	t.Run("zero diff_ids leaves plan untouched and omits metadata", func(t *testing.T) {
		p := plan.NewBuildPlan()
		p.Deploy.Base = plan.NewImageLayer("debian:bookworm-slim")
		c := &fakeFrontendClient{
			resolveFunc: func(_ context.Context, ref string, _ sourceresolver.Opt) (string, digest.Digest, []byte, error) {
				return ref, baseDigest, testImageConfigBytes(t, 0), nil
			},
		}

		meta := resolveDeployBaseImage(t.Context(), c, p, amd64, "")
		require.Nil(t, meta)
		require.Equal(t, "debian:bookworm-slim", p.Deploy.Base.Image)
	})
}

func TestBuildReportsBaseImageMetadata(t *testing.T) {
	t.Parallel()

	const baseDigest = digest.Digest("sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")

	t.Run("emits metadata and pins deploy base in LLB", func(t *testing.T) {
		p := plan.NewBuildPlan()
		p.Deploy.Base = plan.NewImageLayer("ghcr.io/railwayapp/railpack-runtime:mise-2026.4.0")
		planBytes, err := json.Marshal(p)
		require.NoError(t, err)

		c := &fakeFrontendClient{
			opts:      map[string]string{"platform": "linux/amd64"},
			planBytes: planBytes,
			resolveFunc: func(_ context.Context, ref string, _ sourceresolver.Opt) (string, digest.Digest, []byte, error) {
				return ref, baseDigest, testImageConfigBytes(t, 3), nil
			},
		}

		res, err := Build(t.Context(), c)
		require.NoError(t, err)
		require.Contains(t, string(c.lastDef), "ghcr.io/railwayapp/railpack-runtime@"+baseDigest.String())

		raw, ok := res.Metadata[baseImageMetaKey]
		require.True(t, ok, "expected %s metadata key", baseImageMetaKey)
		var got baseImageMeta
		require.NoError(t, json.Unmarshal(raw, &got))
		require.Equal(t, baseImageMeta{
			Ref:        "ghcr.io/railwayapp/railpack-runtime:mise-2026.4.0",
			Digest:     baseDigest.String(),
			Platform:   "linux/amd64",
			LayerCount: 3,
		}, got)
	})

	t.Run("omits metadata when resolution fails", func(t *testing.T) {
		p := plan.NewBuildPlan()
		p.Deploy.Base = plan.NewImageLayer("debian:bookworm-slim")
		planBytes, err := json.Marshal(p)
		require.NoError(t, err)

		c := &fakeFrontendClient{
			opts:      map[string]string{"platform": "linux/amd64"},
			planBytes: planBytes,
			resolveFunc: func(_ context.Context, _ string, _ sourceresolver.Opt) (string, digest.Digest, []byte, error) {
				return "", "", nil, errors.New("boom")
			},
		}

		res, err := Build(t.Context(), c)
		require.NoError(t, err)
		require.NotContains(t, res.Metadata, baseImageMetaKey)
	})
}
