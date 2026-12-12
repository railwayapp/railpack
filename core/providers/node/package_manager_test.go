package node

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/railwayapp/railpack/core/plan"
	"github.com/railwayapp/railpack/core/resolver"
	testingUtils "github.com/railwayapp/railpack/core/testing"
	"github.com/stretchr/testify/require"
)

func TestNodeGypPackageMatchesNodeCompatibility(t *testing.T) {
	tests := []struct {
		nodeVersion string
		want        string
	}{
		{"12.22.12", "node-gyp@9"},
		{"14.21.3", "node-gyp@9"},
		{"16.13.0", "node-gyp@9"},
		{"16.14.0", "node-gyp@10"},
		{"18.16.0", "node-gyp@10"},
		{"18.17.0", "node-gyp@11"},
		{"20.4.0", "node-gyp@10"},
		{"20.5.0", "node-gyp@11"},
		{"20.16.0", "node-gyp@11"},
		{"20.17.0", "node-gyp@12"},
		{"20.20.2", "node-gyp@12"},
		{"22.8.0", "node-gyp@11"},
		{"22.9.0", "node-gyp@12"},
		{"22.22.1", "node-gyp@12"},
		{"22.22.2", "node-gyp"},
		{"23.11.1", "node-gyp@12"},
		{"24.14.1", "node-gyp@12"},
		{"24.15.0", "node-gyp"},
		{"25.9.0", "node-gyp@12"},
		{"26.0.0", "node-gyp"},
		{"28.0.0", "node-gyp"},
		{"", "node-gyp"},
		{"lts", "node-gyp"},
	}

	for _, tt := range tests {
		t.Run(tt.nodeVersion, func(t *testing.T) {
			require.Equal(t, tt.want, nodeGypPackage(tt.nodeVersion))
		})
	}
}

func TestPnpmNodeGypSelectionUsesResolvedNodeVersion(t *testing.T) {
	for _, nodeVersion := range []string{"20", "20.x"} {
		t.Run(nodeVersion, func(t *testing.T) {
			tmpDir := t.TempDir()
			manifest := fmt.Sprintf(`{
				"packageManager": "pnpm@9.0.0",
				"engines": {"node": %q},
				"scripts": {"start": "node index.js"}
			}`, nodeVersion)
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "package.json"), []byte(manifest), 0o644))
			ctx := testingUtils.CreateGenerateContext(t, tmpDir)
			provider := NodeProvider{}

			require.NoError(t, provider.Initialize(ctx))
			require.NoError(t, provider.Plan(ctx))
			require.True(t, nodeStepHasExecCommand(ctx, "install", "pnpm add -g node-gyp@12"))
			require.False(t, nodeStepHasExecCommand(ctx, "install", "pnpm add -g node-gyp"))
		})
	}
}

func TestInstallDeps_NpmInstallOverride(t *testing.T) {
	tmpDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "package.json"), []byte("{}"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "package-lock.json"), []byte("{}"), 0o644))

	ctx := testingUtils.CreateGenerateContext(t, tmpDir)
	ctx.Env.Variables["RAILPACK_NODE_NPM_INSTALL"] = "npm ci"
	install := ctx.NewCommandStep("install")

	PackageManagerNpm.installDeps(ctx, install, false)

	require.Contains(t, install.Commands, plan.NewExecCommand("npm ci"))
}

func TestGetPackageManagerPackages_PnpmLockfileVersion(t *testing.T) {
	tests := []struct {
		name        string
		lockfile    string
		wantVersion string
		wantSource  string
	}{
		{
			name:        "lockfile 5.3",
			lockfile:    "lockfileVersion: 5.3\n",
			wantVersion: "6",
			wantSource:  "pnpm-lock.yaml",
		},
		{
			name:        "lockfile 5.4",
			lockfile:    "lockfileVersion: 5.4\n",
			wantVersion: "7",
			wantSource:  "pnpm-lock.yaml",
		},
		{
			name:        "lockfile 6.0 quoted",
			lockfile:    "lockfileVersion: '6.0'\n",
			wantVersion: "8",
			wantSource:  "pnpm-lock.yaml",
		},
		{
			name:        "lockfile 6.0 unquoted",
			lockfile:    "lockfileVersion: 6.0\n",
			wantVersion: "8",
			wantSource:  "pnpm-lock.yaml",
		},
		{
			name:        "lockfile 6.1",
			lockfile:    "lockfileVersion: '6.1'\n",
			wantVersion: "8",
			wantSource:  "pnpm-lock.yaml",
		},
		{
			name:        "lockfile 9.0 quoted",
			lockfile:    "lockfileVersion: '9.0'\n",
			wantVersion: "9",
			wantSource:  "pnpm-lock.yaml",
		},
		{
			name:        "lockfile 9.0 unquoted",
			lockfile:    "lockfileVersion: 9.0\n",
			wantVersion: "9",
			wantSource:  "pnpm-lock.yaml",
		},
		{
			name:        "unknown lockfile keeps default",
			lockfile:    "lockfileVersion: '99.0'\n",
			wantVersion: DEFAULT_PNPM_VERSION,
			wantSource:  resolver.DefaultSource,
		},
		{
			name:        "no lockfile keeps default",
			lockfile:    "",
			wantVersion: DEFAULT_PNPM_VERSION,
			wantSource:  resolver.DefaultSource,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "package.json"), []byte("{}"), 0o644))
			if tt.lockfile != "" {
				require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "pnpm-lock.yaml"), []byte(tt.lockfile), 0o644))
			}

			ctx := testingUtils.CreateGenerateContext(t, tmpDir)
			miseStep := ctx.NewMiseStepBuilder("test")

			PackageManagerPnpm.GetPackageManagerPackages(ctx, NewPackageJson(), miseStep)

			pnpm := ctx.Resolver.Get("pnpm")
			require.NotNil(t, pnpm)
			require.Equal(t, tt.wantVersion, pnpm.Version)
			require.Equal(t, tt.wantSource, pnpm.Source)
		})
	}
}

func TestGetPackageManagerPackages_PnpmVersionPrecedence(t *testing.T) {
	tmpDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "package.json"), []byte("{}"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "pnpm-lock.yaml"), []byte("lockfileVersion: '6.0'\n"), 0o644))

	t.Run("engines override lockfile", func(t *testing.T) {
		ctx := testingUtils.CreateGenerateContext(t, tmpDir)
		miseStep := ctx.NewMiseStepBuilder("test")
		packageJson := NewPackageJson()
		packageJson.Engines["pnpm"] = "10"

		PackageManagerPnpm.GetPackageManagerPackages(ctx, packageJson, miseStep)

		pnpm := ctx.Resolver.Get("pnpm")
		require.NotNil(t, pnpm)
		require.Equal(t, "10", pnpm.Version)
		require.Equal(t, "package.json > engines > pnpm", pnpm.Source)
	})

	t.Run("custom config overrides engines", func(t *testing.T) {
		ctx := testingUtils.CreateGenerateContext(t, tmpDir)
		miseStep := ctx.NewMiseStepBuilder("test")
		pnpmRef := miseStep.Default("pnpm", "11")
		miseStep.Version(pnpmRef, "11", resolver.CustomConfigSource)

		packageJson := NewPackageJson()
		packageJson.Engines["pnpm"] = "10"

		PackageManagerPnpm.GetPackageManagerPackages(ctx, packageJson, miseStep)

		pnpm := ctx.Resolver.Get("pnpm")
		require.NotNil(t, pnpm)
		require.Equal(t, "11", pnpm.Version)
		require.Equal(t, resolver.CustomConfigSource, pnpm.Source)
		require.True(t, ctx.Resolver.HasCustomConfig("pnpm"))
	})

	t.Run("packageManager is not parsed before mise resolution", func(t *testing.T) {
		ctx := testingUtils.CreateGenerateContext(t, tmpDir)
		miseStep := ctx.NewMiseStepBuilder("test")
		pm := "pnpm@10.4.1"
		packageJson := &PackageJson{PackageManager: &pm}

		PackageManagerPnpm.GetPackageManagerPackages(ctx, packageJson, miseStep)

		pnpm := ctx.Resolver.Get("pnpm")
		require.NotNil(t, pnpm)
		require.Equal(t, "8", pnpm.Version)
		require.Equal(t, "pnpm-lock.yaml", pnpm.Source)
		require.False(t, pnpm.SkipMiseInstall)
	})

	t.Run("mise idiomatic version overrides lockfile", func(t *testing.T) {
		ctx := testingUtils.CreateGenerateContext(t, "../../../examples/node-corepack")
		provider := NodeProvider{}

		require.NoError(t, provider.Initialize(ctx))
		require.NoError(t, provider.Plan(ctx))

		pnpm := ctx.Resolver.Get("pnpm")
		require.NotNil(t, pnpm)
		require.Equal(t, "10.4.1", pnpm.Version)
		require.Equal(t, "idiomatic-version-file", pnpm.Source)
		require.False(t, pnpm.SkipMiseInstall)
	})
}

func TestGetPackageManagerPackages_YarnCustomConfigStillSkipsMiseInstall(t *testing.T) {
	tmpDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "package.json"), []byte("{}"), 0o644))

	ctx := testingUtils.CreateGenerateContext(t, tmpDir)
	miseStep := ctx.NewMiseStepBuilder("test")

	// Custom yarn config conflicts with the packageManager version that corepack will activate.
	yarnRef := miseStep.Default("yarn", "1.22.22")
	miseStep.Version(yarnRef, "1.22.22", resolver.CustomConfigSource)

	pm := "yarn@4.5.0"
	packageJson := &PackageJson{PackageManager: &pm}

	PackageManagerYarnBerry.GetPackageManagerPackages(ctx, packageJson, miseStep)

	yarn := ctx.Resolver.Get("yarn")
	require.NotNil(t, yarn)
	require.Equal(t, "1.22.22", yarn.Version)
	require.Equal(t, resolver.CustomConfigSource, yarn.Source)

	// The resolver blocks the packageManager version write above, but skipping the mise
	// install must still happen so corepack remains the only yarn installer.
	require.True(t, yarn.SkipMiseInstall)
}

func TestYarnBerryNodeModulesFollowsNodeLinker(t *testing.T) {
	tests := []struct {
		name   string
		yarnrc string
		want   []string
	}{
		{
			name: "pnp default",
			want: []string{"/app/.yarn", "/root/.yarn"},
		},
		{
			name:   "pnp",
			yarnrc: "nodeLinker: pnp\n",
			want:   []string{"/app/.yarn", "/root/.yarn"},
		},
		{
			name:   "pnpm",
			yarnrc: "nodeLinker: pnpm\n",
			want:   []string{"/app/.yarn", "/root/.yarn", "/app/node_modules"},
		},
		{
			name:   "node-modules",
			yarnrc: "nodeLinker: node-modules\n",
			want:   []string{"/app/.yarn", "/root/.yarn", "/app/node_modules"},
		},
		{
			name:   "unknown",
			yarnrc: "nodeLinker: custom\n",
			want:   []string{"/app/.yarn", "/root/.yarn"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			if tt.yarnrc != "" {
				require.NoError(t, os.WriteFile(filepath.Join(tmpDir, ".yarnrc.yml"), []byte(tt.yarnrc), 0o644))
			}

			ctx := testingUtils.CreateGenerateContext(t, tmpDir)

			require.Equal(t, tt.want, PackageManagerYarnBerry.GetInstallFolder(ctx))
		})
	}
}
