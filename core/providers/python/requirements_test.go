package python

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/railwayapp/railpack/core/plan"
	testingUtils "github.com/railwayapp/railpack/core/testing"
	"github.com/stretchr/testify/require"
)

func TestPipInstallInputs(t *testing.T) {
	for _, tt := range []struct {
		name         string
		requirements string
		want         []string
		local        bool
	}{
		{
			name:         "includes relative to each parent",
			requirements: "\uFEFF-r req/prod.in\r\n-c constraints.txt\n",
			want:         []string{"requirements.txt", "req/prod.in", "constraints.txt", "req/sub/base.in", "pins/common.txt"},
		},
		{
			name:         "compact and quoted paths",
			requirements: "-rreq/sub/base.in\n-cpins/common.txt\n--requirement \"dev deps.txt\" # comment",
			want:         []string{"requirements.txt", "req/sub/base.in", "pins/common.txt", "dev deps.txt"},
		},
		{
			name:         "cycles and aliases",
			requirements: "-r cycle.txt\n--requirement=./cycle.txt",
			want:         []string{"requirements.txt", "cycle.txt"},
		},
		{
			name:         "comments URLs and unavailable files",
			requirements: "# -r cycle.txt\n-c https://example.org/c.txt\n-rmissing.in\n-r ignored.txt\n-r ../outside.txt\nfoo==1 # -c constraints.txt",
			want:         []string{"requirements.txt"},
		},
		{name: "constraint only", requirements: "--constraint pins/common.txt", want: []string{"requirements.txt", "pins/common.txt"}},
		{name: "no includes", requirements: "flask==3.0", want: []string{"requirements.txt"}},
		{name: "nested local dependency", requirements: "-r local.txt", local: true},
		{name: "variable resolved by pip", requirements: "-r ${PROFILE}.in", local: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, contents := range map[string]string{
				"requirements.txt": tt.requirements,
				"req/prod.in":      "--requirement=sub/base.in # prod\n--constraint=../pins/common.txt",
				"constraints.txt":  "-c pins/common.txt",
				"req/sub/base.in":  "flask",
				"pins/common.txt":  "flask<4",
				"dev deps.txt":     "pytest",
				"cycle.txt":        "-r requirements.txt",
				"ignored.txt":      "-r cycle.txt",
				"local.txt":        "foo @ file:///app/foo.whl",
				"main.py":          "print(42)",
			} {
				path := filepath.Join(dir, name)
				require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
				require.NoError(t, os.WriteFile(path, []byte(contents), 0o644))
			}
			ctx := testingUtils.CreateGenerateContext(t, dir)
			require.NoError(t, ctx.App.SetExcludePatterns([]string{"ignored.txt"}))
			step := ctx.NewCommandStep("install")
			(&PythonProvider{}).InstallPip(ctx, step)

			var copied []string
			for _, cmd := range step.Commands {
				if copyCmd, ok := cmd.(plan.CopyCommand); ok {
					require.Equal(t, copyCmd.Src, copyCmd.Dest)
					copied = append(copied, copyCmd.Src)
				}
			}
			require.Equal(t, tt.want, copied)
			if tt.local {
				require.Contains(t, step.Inputs, plan.NewLocalLayer())
			} else {
				require.NotContains(t, step.Inputs, plan.NewLocalLayer())
			}
		})
	}
}
