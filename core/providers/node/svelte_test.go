package node

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/railwayapp/railpack/core/generate"
	testingUtils "github.com/railwayapp/railpack/core/testing"
	"github.com/stretchr/testify/require"
)

func TestSvelteKitAdapterAuto(t *testing.T) {
	ctx := testingUtils.CreateGenerateContext(t, "../../../examples/node-svelte-kit")
	provider := NodeProvider{}
	require.NoError(t, provider.Initialize(ctx))
	require.NoError(t, provider.Plan(ctx))

	require.Equal(t, DefaultSvelteKitStartCommand, ctx.Deploy.StartCmd)

	step := ctx.GetStepByName("build")
	require.NotNil(t, step)
	build, ok := (*step).(*generate.CommandStepBuilder)
	require.True(t, ok)
	require.Equal(t, "true", build.Variables["GCP_BUILDPACKS"])
}

func TestSvelteKitStartCommandByAdapter(t *testing.T) {
	tests := []struct {
		name     string
		adapter  string
		scripts  string
		startCmd string
	}{
		{
			name:     "adapter-node starts the built server",
			adapter:  "@sveltejs/adapter-node",
			scripts:  `{"build": "vite build"}`,
			startCmd: DefaultSvelteKitStartCommand,
		},
		{
			name:     "start script wins over the adapter-node default",
			adapter:  "@sveltejs/adapter-node",
			scripts:  `{"build": "vite build", "start": "node server.js"}`,
			startCmd: "npm run start",
		},
		{
			name:     "other adapters get no default",
			adapter:  "@sveltejs/adapter-vercel",
			scripts:  `{"build": "vite build"}`,
			startCmd: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// SvelteKit app where only the adapter and scripts vary
			packageJSON := fmt.Sprintf(`{
				"scripts": %s,
				"devDependencies": {"svelte": "^5.0.0", "@sveltejs/kit": "^2.0.0", %q: "^5.0.0"}
			}`, tt.scripts, tt.adapter)
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, "package.json"), []byte(packageJSON), 0o644))
			ctx := testingUtils.CreateGenerateContext(t, dir)
			provider := NodeProvider{}

			require.NoError(t, provider.Initialize(ctx))
			require.NoError(t, provider.Plan(ctx))

			require.Equal(t, tt.startCmd, ctx.Deploy.StartCmd)
		})
	}
}

func TestSvelteKitAdapterNodeInNxWorkspace(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"package.json": `{
			"workspaces": ["apps/*"],
			"devDependencies": {"nx": "^21.0.0", "svelte": "^5.0.0", "@sveltejs/kit": "^2.0.0", "@sveltejs/adapter-node": "^5.0.0"}
		}`,
		"nx.json":               `{}`,
		"apps/web/package.json": `{"name": "web", "dependencies": {"next": "^15.0.0"}}`,
	}
	for name, content := range files {
		path := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	}
	ctx := testingUtils.CreateGenerateContext(t, dir)
	provider := NodeProvider{}

	require.NoError(t, provider.Initialize(ctx))
	require.NoError(t, provider.Plan(ctx))

	require.Equal(t, "cd apps/web && "+DefaultNextStartCommand, ctx.Deploy.StartCmd)
}
