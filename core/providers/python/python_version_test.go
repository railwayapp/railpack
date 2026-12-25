package python

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/railwayapp/railpack/core/logger"
	"github.com/railwayapp/railpack/core/resolver"
	testingUtils "github.com/railwayapp/railpack/core/testing"
	"github.com/stretchr/testify/require"
)

func TestRequiresPythonSelectsSupportedMinorOrSuggestsExplicitVersion(t *testing.T) {
	// DEFAULT_PYTHON_VERSION is 3.13, which misses <3.13. The newest supported match is 3.12.
	const pyproject = "[project]\nrequires-python = \">=3.11,<3.13\"\n"
	tests := []struct {
		name                    string
		pyprojectContents       string
		additionalFiles         map[string]string
		configuredPythonVersion string
		expectedVersion         string
		expectedSource          string
		expectSuggestion        bool
	}{
		{
			name:              "upper bound excludes the default",
			pyprojectContents: pyproject,
			expectedVersion:   "3.12",
			expectedSource:    requiresPythonVersionSource,
		},
		{
			name:              "spaced comparison operators",
			pyprojectContents: "[project]\nrequires-python = \">= 3.11, < 3.13\"\n",
			expectedVersion:   "3.12",
			expectedSource:    requiresPythonVersionSource,
		},
		{
			name:              "excluding one patch still selects that minor",
			pyprojectContents: "[project]\nrequires-python = \">=3.11,<3.13,!=3.12.0\"\n",
			expectedVersion:   "3.12",
			expectedSource:    requiresPythonVersionSource,
		},
		{
			// 3.13 satisfies >=3.9, so the build stays on the default and stays quiet
			name:              "default satisfies an open lower bound",
			pyprojectContents: "[project]\nrequires-python = \">=3.9\"\n",
		},
		{
			name:              "oldest supported minor is selected when it is the newest match",
			pyprojectContents: "[project]\nrequires-python = \">=3.10,<3.11\"\n",
			expectedVersion:   "3.10",
			expectedSource:    requiresPythonVersionSource,
		},
		{
			// 3.14 and 3.15 both satisfy; the newest supported minor wins
			name:              "floor above the default selects a newer minor",
			pyprojectContents: "[project]\nrequires-python = \">=3.14\"\n",
			expectedVersion:   "3.15",
			expectedSource:    requiresPythonVersionSource,
		},
		{
			name:              "no supported minor satisfies the range",
			pyprojectContents: "[project]\nrequires-python = \">=3.20\"\n",
			expectSuggestion:  true,
		},
		{
			name:              "patch cap inside a minor falls back to the suggestion",
			pyprojectContents: "[project]\nrequires-python = \">=3.12.0,<3.12.5\"\n",
			expectSuggestion:  true,
		},
		{
			// semver would misread these PEP 440 operators, so the tip stays the fallback
			name:              "compatible release specifier",
			pyprojectContents: "[project]\nrequires-python = \"~=3.12.0,!=3.12.1\"\n",
			expectSuggestion:  true,
		},
		{
			name:              "wildcard equality specifier",
			pyprojectContents: "[project]\nrequires-python = \"==3.12.*\"\n",
			expectSuggestion:  true,
		},
		{
			// semver would treat <=3.12 as every 3.12 patch, which is wider than PEP 440
			name:              "patchless less-than-or-equal falls back to the suggestion",
			pyprojectContents: "[project]\nrequires-python = \">=3.11,<=3.12\"\n",
			expectSuggestion:  true,
		},
		{
			name: "no pyproject",
		},
		{
			name:              "no requires-python",
			pyprojectContents: "[project]\nname = \"example\"\n",
		},
		{
			name:              "blank requires-python",
			pyprojectContents: "[project]\nrequires-python = \"  \"\n",
		},
		{
			name:              "requires-python outside project metadata",
			pyprojectContents: "[tool.example]\nrequires-python = \">=3.11,<3.13\"\n",
		},
		{
			name:              "invalid pyproject",
			pyprojectContents: "[project",
		},
		{
			name:                    "environment selects interpreter",
			pyprojectContents:       pyproject,
			configuredPythonVersion: "3.12",
			expectedVersion:         "3.12",
			expectedSource:          "RAILPACK_PYTHON_VERSION",
		},
		{
			// an explicit pin stays in place even when it misses requires-python
			name:                    "explicit version is kept when it misses requires-python",
			pyprojectContents:       pyproject,
			configuredPythonVersion: "3.13",
			expectedVersion:         "3.13",
			expectedSource:          "RAILPACK_PYTHON_VERSION",
		},
		{
			name:              "idiomatic file selects interpreter",
			pyprojectContents: pyproject,
			additionalFiles:   map[string]string{".python-version": "3.12.13\n"},
			expectedVersion:   "3.12.13",
			expectedSource:    "idiomatic-version-file",
		},
		{
			name:              "runtime file selects interpreter",
			pyprojectContents: pyproject,
			additionalFiles:   map[string]string{"runtime.txt": "python-3.12.13\n"},
			expectedVersion:   "3.12.13",
			expectedSource:    "runtime.txt",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// resolve macos /var -> /private/var so mise's source paths match the test application's path
			appDirectory, err := filepath.EvalSymlinks(t.TempDir())
			require.NoError(t, err)
			if tt.pyprojectContents != "" {
				require.NoError(t, os.WriteFile(filepath.Join(appDirectory, "pyproject.toml"), []byte(tt.pyprojectContents), 0644))
			}
			for relativePath, fileContents := range tt.additionalFiles {
				require.NoError(t, os.WriteFile(filepath.Join(appDirectory, relativePath), []byte(fileContents), 0644))
			}

			ctx := testingUtils.CreateGenerateContext(t, appDirectory)
			if tt.configuredPythonVersion != "" {
				ctx.Env.SetVariable("RAILPACK_PYTHON_VERSION", tt.configuredPythonVersion)
			}
			provider := PythonProvider{}
			provider.InstallMisePackages(ctx, ctx.GetMiseStepBuilder())

			expectedVersion, expectedSource := DEFAULT_PYTHON_VERSION, resolver.DefaultSource
			if tt.expectedVersion != "" {
				expectedVersion, expectedSource = tt.expectedVersion, tt.expectedSource
			}
			pythonPackage := ctx.Resolver.Get("python")
			require.NotNil(t, pythonPackage)
			require.Equal(t, expectedVersion, pythonPackage.Version)
			require.Equal(t, expectedSource, pythonPackage.Source)

			var suggestions []logger.Msg
			for _, message := range ctx.Logger.Logs {
				if message.Level == logger.Suggestion {
					suggestions = append(suggestions, message)
				}
			}
			if !tt.expectSuggestion {
				require.Empty(t, suggestions)
				return
			}
			require.Len(t, suggestions, 1)
			require.Equal(t, "/config/resolving-errors#python-version-mismatch", suggestions[0].DocsPath)
			require.Contains(t, suggestions[0].Msg, "requires-python")
			require.Contains(t, suggestions[0].Msg, ".python-version")
			require.Contains(t, suggestions[0].Msg, "RAILPACK_PYTHON_VERSION")
		})
	}
}
