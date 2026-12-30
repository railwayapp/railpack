package golang

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/railwayapp/railpack/core/plan"
	testingUtils "github.com/railwayapp/railpack/core/testing"
	"github.com/stretchr/testify/require"
)

func TestGoVendorDownload(t *testing.T) {
	const module = "module example.org/app\n\ngo 1.23\n"
	const workspace = "go 1.23\nuse ./api\n"
	const manifest = "# example.org/lib v1.0.0\n## explicit; go 1.20\nexample.org/lib\n"
	// go work vendor distinguishes workspace dependencies with a header
	const workManifest = "## workspace\n" + manifest

	tests := []struct {
		name         string
		mod          string
		work         string
		vendor       string
		exclude      []string
		flags        string
		skipDownload bool
	}{
		{name: "module", mod: module, vendor: manifest, skipDownload: true},
		{name: "workspace", work: workspace, vendor: workManifest, skipDownload: true},
		{name: "workspace with root module", mod: module, work: "go 1.23\nuse .\n", vendor: workManifest, skipDownload: true},
		{name: "explicit vendor", mod: module, vendor: manifest, flags: "-trimpath -mod=vendor", skipDownload: true},
		{name: "automatic vendor boundary", mod: "module example.org/app\ngo\t1.14 // minimum\n", vendor: manifest, skipDownload: true},
		{name: "no manifest", mod: module},
		{name: "no go directive", mod: "module example.org/app\n", vendor: manifest},
		{name: "last mode wins", mod: module, vendor: manifest, flags: "-mod=vendor --mod=readonly"},
		{name: "excluded directory", mod: module, vendor: manifest, exclude: []string{"vendor"}},
		{name: "excluded manifest", mod: module, vendor: manifest, exclude: []string{"vendor/modules.txt"}},
		{name: "module vendor in workspace", mod: module, work: workspace, vendor: manifest},
		{name: "workspace vendor outside workspace", mod: module, vendor: workManifest},
		{name: "before automatic vendoring", mod: "module example.org/app\ngo 1.13\n", vendor: manifest},
		{name: "explicit mod", mod: module, vendor: manifest, flags: "-trimpath -mod=mod"},
		{name: "explicit readonly", mod: module, vendor: manifest, flags: "-mod=readonly"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			files := map[string]string{"go.mod": tt.mod, "go.work": tt.work, "vendor/modules.txt": tt.vendor}
			if tt.work == workspace {
				files["api/go.mod"] = module
			}
			for name, data := range files {
				if data == "" {
					continue
				}
				path := filepath.Join(dir, name)
				require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
				require.NoError(t, os.WriteFile(path, []byte(data), 0o644))
			}
			ctx := testingUtils.CreateGenerateContext(t, dir)
			require.NoError(t, ctx.App.SetExcludePatterns(tt.exclude))
			ctx.Env.SetVariable("GOFLAGS", tt.flags)
			install := ctx.NewCommandStep("install")

			provider := GoProvider{}
			provider.InstallGoDeps(ctx, install)

			download := plan.NewExecCommand("go mod download")
			if tt.skipDownload {
				require.NotContains(t, install.Commands, download)
			} else {
				require.Contains(t, install.Commands, download)
			}
			require.Equal(t, "0", install.Variables["CGO_ENABLED"])
		})
	}
}
