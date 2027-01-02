package java

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/railwayapp/railpack/core/generate"
	"github.com/railwayapp/railpack/core/plan"
	testingUtils "github.com/railwayapp/railpack/core/testing"
	"github.com/stretchr/testify/require"
)

func TestMavenDownloadCache(t *testing.T) {
	for _, exe := range []string{"mvn", "./mvnw"} {
		t.Run(exe, func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, "pom.xml"), []byte("<project/>"), 0644))
			if exe == "./mvnw" {
				wrapper := filepath.Join(dir, ".mvn", "wrapper")
				require.NoError(t, os.MkdirAll(wrapper, 0755))
				require.NoError(t, os.WriteFile(filepath.Join(wrapper, "maven-wrapper.properties"), nil, 0644))
				require.NoError(t, os.WriteFile(filepath.Join(dir, "mvnw"), nil, 0755))
			}

			ctx := testingUtils.CreateGenerateContext(t, dir)
			provider := JavaProvider{}
			require.NoError(t, provider.Plan(ctx))

			step := ctx.GetStepByName("build")
			require.NotNil(t, step)
			build, ok := (*step).(*generate.CommandStepBuilder)
			require.True(t, ok)
			require.Contains(t, build.Caches, MAVEN_CACHE_KEY)
			cache := ctx.Caches.GetCache(MAVEN_CACHE_KEY)
			require.NotNil(t, cache)
			require.Equal(t, "/root/.m2/repository/cached", cache.Directory)
			require.Len(t, build.Commands, 1)
			cmd, ok := build.Commands[0].(plan.ExecCommand)
			require.True(t, ok)
			args := strings.Fields(cmd.Cmd)
			require.NotEmpty(t, args)
			require.Equal(t, exe, args[0])
			require.Contains(t, args, "-Daether.enhancedLocalRepository.split=true")
			require.Contains(t, args, "-Daether.enhancedLocalRepository.splitRemoteRepository=true")
			require.NotContains(t, cmd.Cmd, "-Dmaven.repo.local=")
		})
	}
}
