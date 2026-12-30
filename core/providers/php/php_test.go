package php

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/railwayapp/railpack/core/generate"
	"github.com/railwayapp/railpack/core/mise"
	"github.com/railwayapp/railpack/core/resolver"
	testingUtils "github.com/railwayapp/railpack/core/testing"
	"github.com/stretchr/testify/require"
)

func TestPhpProvider(t *testing.T) {
	tests := []struct {
		name      string
		path      string
		isPhp     bool
		framework string
	}{
		{
			name:      "vanilla php with index.php",
			path:      "../../../examples/php-vanilla",
			isPhp:     true,
			framework: "",
		},
		{
			name:      "laravel project with composer.json",
			path:      "../../../examples/php-laravel-12-react",
			isPhp:     true,
			framework: "laravel",
		},
		{
			name:      "symfony project",
			path:      "../../../examples/php-symfony",
			isPhp:     true,
			framework: "symfony",
		},
		{
			name:      "non-php project",
			path:      "../../../examples/node-npm",
			isPhp:     false,
			framework: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := testingUtils.CreateGenerateContext(t, tt.path)
			provider := PhpProvider{}

			isPhp, err := provider.Detect(ctx)
			require.NoError(t, err)
			require.Equal(t, tt.isPhp, isPhp)

			require.Equal(t, tt.framework, provider.getFramework(ctx))
		})
	}
}

// PHP installs build and deploy apt packages on one image, so "..." is removed and the lists are merged.
func TestPhpCombinesBuildAndDeployAptPackages(t *testing.T) {
	ctx := testingUtils.CreateGenerateContext(t, "../../../examples/php-vanilla")
	ctx.Config.BuildAptPackages = []string{"...", "curl", "git"}
	ctx.Config.Deploy.AptPackages = []string{"...", "curl", "jq"}

	provider := PhpProvider{}
	require.NoError(t, provider.Initialize(ctx))
	require.NoError(t, provider.Plan(ctx))

	var packages []string
	for _, step := range ctx.Steps {
		imageStep, ok := step.(*generate.ImageStepBuilder)
		if !ok {
			continue
		}
		packages = imageStep.AptPackages
	}

	require.Equal(t, []string{"git", "zip", "unzip", "ca-certificates", "curl", "jq"}, packages)
}

// Exercise the real PHP provider/resolver against a fixed catalog and image
// set, independently of remote registries and their version retention policies.
func TestPhpResolvesCompatibleLockedVersion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake mise uses a POSIX shell")
	}
	catalog := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(catalog, "mise-"+mise.Version), []byte(`#!/bin/sh
case "$2" in
php@8.3) printf '%s\n' 8.3.0 8.3.10 ;;
php) printf '%s\n' 8.3.0 8.3.10 8.4.0 8.4.2 8.4.3 8.5.0 9.0.0 ;;
*) exit 1 ;;
esac
`), 0755))
	tests := []struct {
		name, lock, expected string
		unavailable          []string
		override             bool
	}{
		{"production and dev constraints", `{"packages":[{"require":{"php":">=8.4.1"}}],"packages-dev":[{"require":{"php":"^8.4"}}]}`, "8.4.3", nil, false},
		{"dev dependency alone", `{"packages":[],"packages-dev":[{"require":{"php":">=8.4.2"}}]}`, "8.4.3", nil, false},
		{"existing minor is compatible", `{"packages":[{"require":{"php":"^8.2"}}]}`, "8.3.10", nil, false},
		{"unavailable latest image", `{"packages":[{"require":{"php":">=8.4.1"}}]}`, "8.4.2", []string{"8.4.3"}, false},
		{"no compatible image", `{"packages":[{"require":{"php":">=8.4.1 <8.5"}}]}`, "8.3.10", []string{"8.4.2", "8.4.3"}, false},
		{"incompatible root and lock", `{"packages":[{"require":{"php":">=9.0"}}]}`, "8.3.10", nil, false},
		{"no lockfile", "", "8.3.10", nil, false},
		{"malformed lockfile", "{", "8.3.10", nil, false},
		{"explicit override", `{"packages":[{"require":{"php":">=8.4.1"}}]}`, "8.3.10", nil, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, "composer.json"), []byte(`{"require":{"php":"^8.3"}}`), 0644))
			if tc.lock != "" {
				require.NoError(t, os.WriteFile(filepath.Join(dir, "composer.lock"), []byte(tc.lock), 0644))
			}
			ctx := testingUtils.CreateGenerateContext(t, dir)
			var err error
			ctx.Resolver, err = resolver.NewResolver(catalog)
			require.NoError(t, err)
			provider := PhpProvider{}
			step, err := provider.phpImagePackage(ctx)
			require.NoError(t, err)
			ref := resolver.PackageRef{Name: "php"}
			if tc.override {
				ctx.Resolver.Version(ref, "8.3", "custom config")
			}
			ctx.Resolver.SetVersionAvailable(ref, func(version string) bool { return !slices.Contains(tc.unavailable, version) })
			packages, err := ctx.ResolvePackages()
			require.NoError(t, err)
			require.Equal(t, tc.expected, *packages["php"].ResolvedVersion)
			require.Equal(t, "dunglas/frankenphp:php"+tc.expected+"-trixie", step.ResolveStepImage(&generate.BuildStepOptions{ResolvedPackages: packages}))
		})
	}
}
