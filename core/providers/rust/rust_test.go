package rust

import (
	"os"
	"path/filepath"
	"testing"

	testingUtils "github.com/railwayapp/railpack/core/testing"
	"github.com/stretchr/testify/require"
)

func TestRust(t *testing.T) {
	tests := []struct {
		name        string
		path        string
		detected    bool
		rustVersion string
	}{
		{
			name:        "rust system deps",
			path:        "../../../examples/rust-system-deps",
			detected:    true,
			rustVersion: "1.85.1",
		},
		{
			name:     "node",
			path:     "../../../examples/node-npm",
			detected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := testingUtils.CreateGenerateContext(t, tt.path)
			provider := RustProvider{}
			detected, err := provider.Detect(ctx)
			require.NoError(t, err)
			require.Equal(t, tt.detected, detected)

			if detected {
				err = provider.Initialize(ctx)
				require.NoError(t, err)

				err = provider.Plan(ctx)
				require.NoError(t, err)

				if tt.rustVersion != "" {
					rustVersion := ctx.Resolver.Get("rust")
					require.Equal(t, tt.rustVersion, rustVersion.Version)
				}
			}
		})
	}
}

func TestRustManifestFieldTypes(t *testing.T) {
	tests := []struct {
		name         string
		files        map[string]string
		startCommand string
		rustVersion  string
	}{
		{
			name: "workspace member inherits package fields",
			files: map[string]string{
				"Cargo.toml": `[workspace]
members = ["server"]

[workspace.package]
version = "0.1.0"
edition = "2021"
authors = ["Ada"]
`,
				"server/Cargo.toml": `[package]
name = "server"
version.workspace = true
edition.workspace = true
authors.workspace = true
`,
				"server/src/main.rs": "fn main() {}",
			},
			startCommand: "./bin/server",
			rustVersion:  DEFAULT_RUST_VERSION,
		},
		{
			name: "root package inherits package fields",
			files: map[string]string{
				"Cargo.toml": `[package]
name = "app"
version = { workspace = true }
edition = { workspace = true }
rust-version = { workspace = true }

[workspace.package]
version = "0.1.0"
edition = "2021"
rust-version = "1.80"
`,
				"src/main.rs": "fn main() {}",
			},
			startCommand: "./bin/app",
			rustVersion:  DEFAULT_RUST_VERSION,
		},
		{
			name: "publish lists registries",
			files: map[string]string{
				"Cargo.toml": `[package]
name = "app"
version = "0.1.0"
edition = "2021"
publish = ["internal"]
readme = false
`,
				"src/main.rs": "fn main() {}",
			},
			startCommand: "./bin/app",
			rustVersion:  "1.84.0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, contents := range tt.files {
				path := filepath.Join(dir, name)
				require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
				require.NoError(t, os.WriteFile(path, []byte(contents), 0644))
			}

			ctx := testingUtils.CreateGenerateContext(t, dir)
			provider := RustProvider{}
			require.NoError(t, provider.Plan(ctx))
			require.Equal(t, tt.startCommand, ctx.Deploy.StartCmd)
			require.Equal(t, tt.rustVersion, ctx.Resolver.Get("rust").Version)
		})
	}
}
