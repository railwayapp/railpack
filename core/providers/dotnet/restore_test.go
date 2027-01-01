package dotnet

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/railwayapp/railpack/core/plan"
	testingUtils "github.com/railwayapp/railpack/core/testing"
	"github.com/stretchr/testify/require"
)

func TestRestoreInputs(t *testing.T) {
	dir := t.TempDir()
	inputs := []string{"Directory.Build.props", "Directory.Build.targets", "Directory.Packages.props", "packages.lock.json"}
	for _, file := range append(inputs, "App.csproj", "Program.cs", "unrelated.props") {
		require.NoError(t, os.WriteFile(filepath.Join(dir, file), nil, 0o644))
	}

	ctx := testingUtils.CreateGenerateContext(t, dir)
	provider := DotnetProvider{}
	install := ctx.NewCommandStep("install")
	provider.Install(ctx, install)

	restore := slices.Index(install.Commands, plan.NewExecCommand("dotnet restore"))
	require.GreaterOrEqual(t, restore, 0)
	var copied []string
	for _, command := range install.Commands[:restore] {
		if copyCmd, ok := command.(plan.CopyCommand); ok {
			files, err := ctx.App.FindFiles(copyCmd.Src)
			require.NoError(t, err)
			copied = append(copied, files...)
		}
	}
	require.ElementsMatch(t, append(inputs, "App.csproj"), copied)

	require.NoError(t, ctx.App.SetExcludePatterns(inputs))
	excluded := ctx.NewCommandStep("excluded")
	provider.Install(ctx, excluded)
	for _, file := range inputs {
		require.NotContains(t, excluded.Commands, plan.NewCopyCommand(file))
	}
}
