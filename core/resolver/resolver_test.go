package resolver

import (
	"testing"

	"github.com/railwayapp/railpack/core/mise"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPackagesWithDefaults(t *testing.T) {
	pkg := NewRequestedPackage("node", "18")
	assert.Equal(t, "18", pkg.Version)
	assert.Equal(t, DefaultSource, pkg.Source)

	pkg.SetVersion("22", "package.json engines")
	assert.Equal(t, "22", pkg.Version)
	assert.Equal(t, "package.json engines", pkg.Source)
}

func TestPackageResolver(t *testing.T) {
	resolver, err := NewResolver(mise.TestInstallDir)
	require.NoError(t, err)

	// Set up Node.js
	node := resolver.Default("node", "18")
	resolver.Version(node, "23", "package.json engines")

	// Set up Bun
	resolver.Default("bun", "latest")

	// Set up Go
	golang := resolver.Default("go", "1.21")
	resolver.Version(golang, "1.22", "GO_VERSION environment variable")
	resolver.Version(golang, "1.23", ".go-version")

	// Set up Python
	python := resolver.Default("python", "3.11")
	resolver.Version(python, "3.12", "PYTHON_VERSION environment variable")
	resolver.Version(python, "3.13", ".python-version")

	// Set up PHP
	php := resolver.Default("php", "7.3")
	resolver.SetVersionAvailable(php, func(version string) bool {
		return version == "7.3.27"
	})

	// Resolve all packages
	resolvedPackages, err := resolver.ResolvePackages()
	require.NoError(t, err)
	assert.Equal(t, 5, len(resolvedPackages))

	// Check Node.js resolution
	nodeResolved := resolvedPackages["node"]
	require.NotNil(t, nodeResolved)
	require.NotNil(t, nodeResolved.ResolvedVersion)
	assert.Contains(t, *nodeResolved.ResolvedVersion, "23")

	// Check Bun resolution
	bunResolved := resolvedPackages["bun"]
	assert.NotNil(t, bunResolved)

	// Check Go resolution
	goResolved := resolvedPackages["go"]
	require.NotNil(t, goResolved)
	require.NotNil(t, goResolved.ResolvedVersion)
	assert.Contains(t, *goResolved.ResolvedVersion, "1.23")

	// Check Python resolution
	pythonResolved := resolvedPackages["python"]
	require.NotNil(t, pythonResolved)
	require.NotNil(t, pythonResolved.ResolvedVersion)
	assert.Contains(t, *pythonResolved.ResolvedVersion, "3.13")

	// Check PHP resolution
	phpResolved := resolvedPackages["php"]
	require.NotNil(t, phpResolved)
	require.NotNil(t, phpResolved.ResolvedVersion)
	assert.Contains(t, *phpResolved.ResolvedVersion, "7.3.27")
}

func TestPackageResolverWithPreviousVersions(t *testing.T) {
	resolver, err := NewResolver(mise.TestInstallDir)
	require.NoError(t, err)

	resolver.SetPreviousVersion("node", "16")

	// Default should use previous version
	node := resolver.Default("node", "18")
	pkg := resolver.Get("node")
	assert.Equal(t, "16", pkg.Version)
	assert.Equal(t, "previous installed version", pkg.Source)

	// Custom version should override previous version
	resolver.Version(node, "20", "manual override")
	pkg = resolver.Get("node")
	assert.Equal(t, "20", pkg.Version)
	assert.Equal(t, "manual override", pkg.Source)

	// If no previous version, default should use the requested version
	resolver.Default("go", "1.23")
	pkg = resolver.Get("go")
	assert.Equal(t, "1.23", pkg.Version)
	assert.Equal(t, DefaultSource, pkg.Source)
}

func TestResolveVersionReturnsConcreteVersion(t *testing.T) {
	resolver, err := NewResolver(mise.TestInstallDir)
	require.NoError(t, err)
	resolver.Default("node", "20.x")

	version := resolver.ResolveVersion("node")

	require.Regexp(t, `^20\.\d+\.\d+$`, version)
	require.Equal(t, version, resolver.ResolveVersion("node", "18"))
	require.Equal(t, "20.x", resolver.Get("node").Version)
}

func TestResolveVersionFallsBackToRequestWhenUnavailable(t *testing.T) {
	resolver, err := NewResolver(mise.TestInstallDir)
	require.NoError(t, err)
	node := resolver.Default("node", "20.20.2")
	resolver.SetVersionAvailable(node, func(string) bool {
		return false
	})

	require.Equal(t, "20.20.2", resolver.ResolveVersion("node"))
	_, err = resolver.ResolvePackages()
	require.Error(t, err, "the final package resolution must still report the failure")
}

func TestResolveVersionReturnsEmptyForUnknownPackage(t *testing.T) {
	resolver, err := NewResolver(mise.TestInstallDir)
	require.NoError(t, err)

	require.Empty(t, resolver.ResolveVersion("node"))
}

func TestResolveVersionPreservesExplicitFallback(t *testing.T) {
	resolver, err := NewResolver(mise.TestInstallDir)
	require.NoError(t, err)
	elixir := resolver.Default("elixir", "1.17")
	resolver.SetVersionAvailable(elixir, func(string) bool {
		return false
	})

	// Elixir historically uses its provider default when resolution fails, rather than the request.
	require.Equal(t, "1.18", resolver.ResolveVersion("elixir", "1.18"))
	require.Equal(t, "1.17", resolver.ResolveVersion("elixir"))
	_, err = resolver.ResolvePackages()
	require.Error(t, err)
}

func TestResolvingPackagesNotAvailable(t *testing.T) {
	resolver, err := NewResolver(mise.TestInstallDir)
	require.NoError(t, err)

	node := resolver.Default("node", "18.20")
	resolver.SetVersionAvailable(node, func(version string) bool {
		return version == "100"
	})

	_, err = resolver.ResolvePackages()
	require.Error(t, err)
}

func TestResolverHasCustomConfig(t *testing.T) {
	resolver, err := NewResolver(mise.TestInstallDir)
	require.NoError(t, err)

	assert.False(t, resolver.HasCustomConfig("pnpm"))

	node := resolver.Default("node", "18")
	assert.False(t, resolver.HasCustomConfig("node"))

	resolver.Version(node, "22", "package.json engines")
	assert.False(t, resolver.HasCustomConfig("node"))

	pnpm := resolver.Default("pnpm", "10")
	resolver.Version(pnpm, "11", CustomConfigSource)
	assert.True(t, resolver.HasCustomConfig("pnpm"))
}

func TestResolverVersionPreservesCustomConfig(t *testing.T) {
	resolver, err := NewResolver(mise.TestInstallDir)
	require.NoError(t, err)

	pnpm := resolver.Default("pnpm", "10")
	resolver.Version(pnpm, "11", CustomConfigSource)
	require.Equal(t, "11", resolver.Get("pnpm").Version)
	require.Equal(t, CustomConfigSource, resolver.Get("pnpm").Source)

	// A version detected from the app directory (packageManager, mise.toml,
	// .tool-versions) must not overwrite the custom config in between the
	// provider's version-dependent decisions and applyConfig().
	resolver.Version(pnpm, "10", "mise")
	require.Equal(t, "11", resolver.Get("pnpm").Version)
	require.Equal(t, CustomConfigSource, resolver.Get("pnpm").Source)

	// Another explicit custom-config write is still allowed.
	resolver.Version(pnpm, "12", CustomConfigSource)
	require.Equal(t, "12", resolver.Get("pnpm").Version)
}

func TestResolveVersionReturnsResolvedOrFallback(t *testing.T) {
	t.Run("returns concrete resolved version", func(t *testing.T) {
		r, err := NewResolver(mise.TestInstallDir)
		require.NoError(t, err)

		r.Default("node", "18")

		resolved := r.ResolveVersion("node")
		assert.Equal(t, "18.20.8", resolved)
	})

	t.Run("falls back to requested version on resolution failure", func(t *testing.T) {
		r, err := NewResolver(mise.TestInstallDir)
		require.NoError(t, err)

		node := r.Default("node", "18.20")
		r.SetVersionAvailable(node, func(version string) bool {
			return false
		})

		assert.Equal(t, "18.20", r.ResolveVersion("node"))
	})

	t.Run("uses explicit fallback on resolution failure", func(t *testing.T) {
		r, err := NewResolver(mise.TestInstallDir)
		require.NoError(t, err)

		node := r.Default("node", "18.20")
		r.SetVersionAvailable(node, func(version string) bool {
			return false
		})

		assert.Equal(t, "22", r.ResolveVersion("node", "22"))
	})

	t.Run("returns empty string for unknown package without fallback", func(t *testing.T) {
		r, err := NewResolver(mise.TestInstallDir)
		require.NoError(t, err)

		assert.Equal(t, "", r.ResolveVersion("nonexistent"))
		assert.Equal(t, "default", r.ResolveVersion("nonexistent", "default"))
	})
}
