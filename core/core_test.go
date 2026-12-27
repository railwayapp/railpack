package core

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gkampitakis/go-snaps/snaps"
	"github.com/railwayapp/railpack/core/app"
	c "github.com/railwayapp/railpack/core/config"
	"github.com/railwayapp/railpack/core/generate"
	"github.com/railwayapp/railpack/core/logger"
	"github.com/railwayapp/railpack/core/mise"
	"github.com/railwayapp/railpack/core/plan"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	v := m.Run()
	snaps.Clean(m, snaps.CleanOpts{Sort: true})
	os.Exit(v)
}

// generate snapshot plan JSON for each build example and assert against it
func TestGenerateBuildPlanForExamples(t *testing.T) {
	wd, err := os.Getwd()
	require.NoError(t, err)

	// Get all the examples
	examplesDir := filepath.Join(filepath.Dir(wd), "examples")
	entries, err := os.ReadDir(examplesDir)
	require.NoError(t, err)

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		// For each example, generate a build plan that we can snapshot test
		t.Run(entry.Name(), func(t *testing.T) {
			examplePath := filepath.Join(examplesDir, entry.Name())

			userApp, err := app.NewApp(examplePath)
			require.NoError(t, err)

			env := app.NewEnvironment(nil)
			buildResult, err := GenerateBuildPlan(userApp, env, &GenerateBuildPlanOptions{})
			require.NoError(t, err)

			if !buildResult.Success {
				t.Fatalf("failed to generate build plan for %s: %s", entry.Name(), buildResult.Logs)
			}

			plan := buildResult.Plan

			// Remove the generated-mise-toml asset since the versions may change between runs
			for _, step := range plan.Steps {
				for name := range step.Assets {
					if name == "generated-mise-toml" {
						step.Assets[name] = "[generated-mise-toml]"
					}
				}
			}

			snaps.MatchStandaloneJSON(t, plan)
		})
	}
}

func TestFailedBuildResult(t *testing.T) {
	temporary := fmt.Errorf("failed to ensure mise is installed: %w",
		&mise.TemporaryError{URL: "https://github.com/jdx/mise", Err: errors.New("i/o timeout")})

	result, err := failedBuildResult(logger.NewLogger(), temporary)
	require.ErrorIs(t, err, temporary, "transient failures must reach the caller so they can be retried")
	require.False(t, result.Success)
	require.NotEmpty(t, result.Logs)

	result, err = failedBuildResult(logger.NewLogger(), errors.New("no start command was found"))
	require.NoError(t, err, "deterministic failures are reported in the build result only")
	require.False(t, result.Success)
	require.NotEmpty(t, result.Logs)
}

func TestDisablePlanCaches(t *testing.T) {
	newPlan := func() *plan.BuildPlan {
		return &plan.BuildPlan{
			Caches: map[string]*plan.Cache{
				"gradle":      {Directory: "/root/.gradle"},
				"maven":       {Directory: "/root/.m2/repository"},
				"npm-install": {Directory: "/root/.npm"},
			},
			Steps: []plan.Step{
				{Caches: []string{"gradle", "maven"}},
				{Caches: []string{"npm-install"}},
			},
		}
	}

	tests := []struct {
		name           string
		disabledCaches []string
		expectedCaches []string
		expectedSteps  [][]string
	}{
		{
			name:           "named caches",
			disabledCaches: []string{"gradle", "npm-install"},
			expectedCaches: []string{"maven"},
			expectedSteps:  [][]string{{"maven"}, nil},
		},
		{
			name:           "all caches with redundant named cache",
			disabledCaches: []string{"*", "gradle"},
			expectedCaches: nil,
			expectedSteps:  [][]string{nil, nil},
		},
		{
			name:           "unknown cache",
			disabledCaches: []string{"unknown"},
			expectedCaches: []string{"gradle", "maven", "npm-install"},
			expectedSteps:  [][]string{{"gradle", "maven"}, {"npm-install"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buildPlan := newPlan()
			disablePlanCaches(buildPlan, tt.disabledCaches)

			require.Equal(t, tt.expectedCaches, slices.Sorted(maps.Keys(buildPlan.Caches)))
			for i, expected := range tt.expectedSteps {
				require.Equal(t, expected, buildPlan.Steps[i].Caches)
			}
		})
	}
}

func TestGenerateBuildPlan_DisableCachesRequiresEnvironmentArgument(t *testing.T) {
	userApp, err := app.NewApp("../examples/java-gradle")
	require.NoError(t, err)

	t.Setenv("RAILPACK_DISABLE_CACHES", "gradle")
	buildResult, err := GenerateBuildPlan(userApp, app.NewEnvironment(nil), &GenerateBuildPlanOptions{})
	require.NoError(t, err)
	require.True(t, buildResult.Success)
	require.Contains(t, buildResult.Plan.Caches, "gradle")

	envVars := map[string]string{"RAILPACK_DISABLE_CACHES": "gradle"}
	buildResult, err = GenerateBuildPlan(userApp, app.NewEnvironment(&envVars), &GenerateBuildPlanOptions{})
	require.NoError(t, err)
	require.True(t, buildResult.Success)
	require.NotContains(t, buildResult.Plan.Caches, "gradle")
	for _, step := range buildResult.Plan.Steps {
		require.NotContains(t, step.Caches, "gradle")
	}
}

func TestGenerateConfigFromFile_NotFound(t *testing.T) {
	// Use an existing example app directory so relative paths resolve
	appPath := "../examples/config-file"
	userApp, err := app.NewApp(appPath)
	require.NoError(t, err)

	env := app.NewEnvironment(nil)
	l := logger.NewLogger()

	options := &GenerateBuildPlanOptions{ConfigFilePath: "does-not-exist.railpack.json"}
	cfg, genErr := GenerateConfigFromFile(userApp, env, options, l)

	require.Error(t, genErr, "expected an error when explicit config file does not exist")
	require.Nil(t, cfg, "config should be nil on error")
}

func TestGenerateConfigFromFile_Malformed(t *testing.T) {
	appPath := "../examples/config-file"
	userApp, err := app.NewApp(appPath)
	require.NoError(t, err)

	env := app.NewEnvironment(nil)
	l := logger.NewLogger()

	options := &GenerateBuildPlanOptions{ConfigFilePath: "railpack.malformed.json"}
	cfg, genErr := GenerateConfigFromFile(userApp, env, options, l)

	require.Error(t, genErr, "expected an error for malformed JSON config file")
	require.Nil(t, cfg, "config should be nil on error")
}

func TestGetConfig_MergesEnvironmentAndFileSecrets(t *testing.T) {
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, defaultConfigFileName)
	err := os.WriteFile(configPath, []byte(`{"secrets":["VITE_APP_TITLE","FILE_ONLY_SECRET"]}`), 0644)
	require.NoError(t, err)

	userApp, err := app.NewApp(tempDir)
	require.NoError(t, err)

	envVars := map[string]string{
		"DATABASE_URL":      "postgres://localhost/mydb",
		"SENTRY_AUTH_TOKEN": "sntrx_abc",
		"VITE_APP_TITLE":    "MyApp",
		"MY_SECRET":         "s3cret",
	}

	env := app.NewEnvironment(&envVars)
	config, err := GetConfig(userApp, env, &GenerateBuildPlanOptions{}, logger.NewLogger())
	require.NoError(t, err)

	require.ElementsMatch(t, []string{
		"DATABASE_URL",
		"SENTRY_AUTH_TOKEN",
		"VITE_APP_TITLE",
		"MY_SECRET",
		"FILE_ONLY_SECRET",
	}, config.Secrets)
}

func TestGenerateBuildPlan_DockerignoreMetadata(t *testing.T) {
	appPath := "../examples/dockerignore"
	userApp, err := app.NewApp(appPath)
	require.NoError(t, err)

	env := app.NewEnvironment(nil)
	buildResult, err := GenerateBuildPlan(userApp, env, &GenerateBuildPlanOptions{})
	require.NoError(t, err)

	require.True(t, buildResult.Success)
	require.NotNil(t, buildResult.Metadata)
	require.Equal(t, "true", buildResult.Metadata["dockerIgnore"])
	require.NotEmpty(t, buildResult.Plan.Exclude)
}

func TestGenerateBuildPlan_DockerignoreExcludesDiscoveredFiles(t *testing.T) {
	appPath := "../examples/dockerignore-planner"
	userApp, err := app.NewApp(appPath)
	require.NoError(t, err)

	env := app.NewEnvironment(nil)
	buildResult, err := GenerateBuildPlan(userApp, env, &GenerateBuildPlanOptions{})
	require.NoError(t, err)
	require.True(t, buildResult.Success)

	srcs := copySources(buildResult.Plan)
	require.Contains(t, srcs, "package.json")
	require.Contains(t, srcs, "mise.toml")
	require.NotContains(t, srcs, "mise.local.toml")
	require.NotContains(t, srcs, "docs/marketing/package.json")
	require.Contains(t, buildResult.Plan.Exclude, "mise.local.toml")

	nodePkg := buildResult.ResolvedPackages["node"]
	require.NotNil(t, nodePkg)
	require.NotNil(t, nodePkg.RequestedVersion)
	require.Truef(t, strings.HasPrefix(*nodePkg.RequestedVersion, "22"),
		"dockerignored mise.local.toml changed the node version to %s (%s)",
		*nodePkg.RequestedVersion, nodePkg.Source)
	require.Equal(t, "mise.toml", nodePkg.Source)
}

// Src of each copy command. The plan stores copies as command values, not as a field on the step.
func copySources(p *plan.BuildPlan) []string {
	var srcs []string
	for _, step := range p.Steps {
		for _, cmd := range step.Commands {
			copyCmd, ok := cmd.(plan.CopyCommand)
			if !ok {
				continue
			}
			srcs = append(srcs, copyCmd.Src)
		}
	}
	return srcs
}

func TestProviderDefaultExcludes(t *testing.T) {
	tests := []struct {
		name     string
		appPath  string
		excludes []string
	}{
		{name: "node", appPath: "../examples/node-npm", excludes: []string{"node_modules"}},
		{name: "bun", appPath: "../examples/node-bun", excludes: []string{"node_modules"}},
		{name: "deno", appPath: "../examples/deno-2", excludes: []string{"node_modules"}},
		{name: "python", appPath: "../examples/python-pip", excludes: []string{".venv", "venv"}},
		{name: "other provider", appPath: "../examples/go-mod", excludes: []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			userApp, err := app.NewApp(tt.appPath)
			require.NoError(t, err)

			buildResult, err := GenerateBuildPlan(userApp, app.NewEnvironment(nil), &GenerateBuildPlanOptions{})
			require.NoError(t, err)
			require.True(t, buildResult.Success)
			require.Equal(t, tt.excludes, buildResult.Plan.Exclude)
		})
	}
}

func newProviderTestContext(t *testing.T, files map[string]string, config *c.Config) *generate.GenerateContext {
	t.Helper()

	dir := t.TempDir()
	for name, content := range files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
	}

	userApp, err := app.NewApp(dir)
	require.NoError(t, err)

	ctx, err := generate.NewGenerateContext(userApp, app.NewEnvironment(nil), config, logger.NewLogger())
	require.NoError(t, err)

	return ctx
}

func logMessages(ctx *generate.GenerateContext) []string {
	var msgs []string
	for _, msg := range ctx.Logger.Logs {
		msgs = append(msgs, msg.Msg)
	}
	return msgs
}

func TestGetProviders_ReportsOtherMatchedProviders(t *testing.T) {
	pythonAndNode := map[string]string{
		"requirements.txt": "flask\n",
		"main.py":          "print('hello')\n",
		"package.json":     `{"scripts": {"start": "node index.js"}}`,
	}

	t.Run("first match is used and later matches are reported", func(t *testing.T) {
		config := c.EmptyConfig()
		ctx := newProviderTestContext(t, pythonAndNode, config)

		provider, detected, others := getProviders(ctx, config)

		require.NotNil(t, provider)
		require.Equal(t, "python", provider.Name())
		require.Equal(t, "python", detected)
		require.Equal(t, []string{"node"}, others)
		require.Contains(t, logMessages(ctx), "Also matched Node")
		// Providers checked after the decision must not add their own logs
		// (the shell provider warns when start.sh is missing).
		for _, msg := range logMessages(ctx) {
			require.NotContains(t, msg, "start.sh")
		}
	})

	t.Run("single match reports nothing extra", func(t *testing.T) {
		config := c.EmptyConfig()
		ctx := newProviderTestContext(t, map[string]string{
			"package.json": `{"scripts": {"start": "node index.js"}}`,
		}, config)

		provider, detected, others := getProviders(ctx, config)

		require.NotNil(t, provider)
		require.Equal(t, "node", detected)
		require.Empty(t, others)
		for _, msg := range logMessages(ctx) {
			require.NotContains(t, msg, "Also matched")
		}
	})

	t.Run("provider from config does not change what was detected", func(t *testing.T) {
		config := c.EmptyConfig()
		node := "node"
		config.Provider = &node
		ctx := newProviderTestContext(t, pythonAndNode, config)

		provider, detected, others := getProviders(ctx, config)

		require.NotNil(t, provider)
		require.Equal(t, "node", provider.Name())
		require.Equal(t, "python", detected)
		require.Equal(t, []string{"node"}, others)
	})
}

func TestGenerateBuildPlan_StaticSiteMetadata(t *testing.T) {
	tests := []struct {
		path          string
		outputDir     string
		framework     string
		assetsDir     string
		indexFallback string
	}{
		{"../examples/node-vite-react", "/app/dist", "vite", "assets", "true"},
		{"../examples/node-astro", "/app/dist", "astro", "_astro", "true"},
		{"../examples/staticfile-index", "/app", "", "", ""},
		{"../examples/staticfile-index-fallback", "", "", "", "true"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			userApp, err := app.NewApp(tt.path)
			require.NoError(t, err)
			buildResult, err := GenerateBuildPlan(userApp, app.NewEnvironment(nil), &GenerateBuildPlanOptions{})
			require.NoError(t, err)
			require.True(t, buildResult.Success)
			if tt.outputDir != "" {
				require.Equal(t, tt.outputDir, buildResult.Metadata["staticOutputDir"])
			} else {
				require.NotEmpty(t, buildResult.Metadata["staticOutputDir"])
			}
			require.Equal(t, tt.framework, buildResult.Metadata["staticFramework"])
			require.Equal(t, tt.assetsDir, buildResult.Metadata["staticAssetsDir"])
			require.Equal(t, tt.indexFallback, buildResult.Metadata["staticIndexFallback"])
		})
	}
}

func TestGenerateBuildPlan_StaticSiteMetadataKeepsAnAbsoluteRoot(t *testing.T) {
	userApp, err := app.NewApp("../examples/staticfile-index")
	require.NoError(t, err)
	// Caddy serves an absolute root as given, not under /app.
	env := app.NewEnvironment(&map[string]string{"RAILPACK_STATIC_FILE_ROOT": "/srv/site"})
	buildResult, err := GenerateBuildPlan(userApp, env, &GenerateBuildPlanOptions{})
	require.NoError(t, err)
	require.True(t, buildResult.Success)
	require.Equal(t, "/srv/site", buildResult.Metadata["staticOutputDir"])
}
