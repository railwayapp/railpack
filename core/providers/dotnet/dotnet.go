package dotnet

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"maps"
	"path"
	"regexp"
	"strings"

	"github.com/railwayapp/railpack/core/generate"
	"github.com/railwayapp/railpack/core/plan"
	"github.com/railwayapp/railpack/internal/utils"
)

const (
	// MAINTENANCE should match the oldest .NET version continuing to receive security updates
	DEFAULT_DOTNET_VERSION = "8.0"

	DOTNET_ROOT              = "/mise/installs/dotnet"
	DOTNET_DEPENDENCIES_ROOT = "/root/.nuget/packages"
)

type DotnetProvider struct {
}

func (p *DotnetProvider) Name() string {
	return "Dotnet"
}

func (p *DotnetProvider) Detect(ctx *generate.GenerateContext) (bool, error) {
	return ctx.App.HasMatch("*.csproj"), nil
}

func (p *DotnetProvider) Initialize(ctx *generate.GenerateContext) error {
	return nil
}

func (p *DotnetProvider) Plan(ctx *generate.GenerateContext) error {
	miseStep := ctx.GetMiseStepBuilder()
	p.InstallMisePackages(ctx, miseStep)

	install := ctx.NewCommandStep("install")
	install.AddInput(plan.NewStepLayer(miseStep.Name()))
	p.Install(ctx, install)

	build := ctx.NewCommandStep("build")
	build.AddInput(plan.NewStepLayer(miseStep.Name()))
	build.AddInput(plan.NewStepLayer(install.Name(), plan.Filter{
		Include: []string{"obj/", DOTNET_DEPENDENCIES_ROOT},
	}))
	p.Build(ctx, build)

	envVars := p.GetEnvVars(ctx)
	// Required for internationalization
	ctx.Deploy.AddAptPackages([]string{"libicu-dev"})
	ctx.Deploy.AddInputs([]plan.Layer{
		plan.NewStepLayer(miseStep.Name(), plan.Filter{
			// Need to include the dotnet runtime for the binary to run
			Include: []string{envVars["DOTNET_ROOT"]},
		}),
		plan.NewStepLayer(build.Name(), plan.Filter{
			Include: []string{"out"},
		}),
	})
	ctx.Deploy.StartCmd = p.GetStartCommand(ctx)
	maps.Copy(ctx.Deploy.Variables, envVars)

	return nil
}

func (p *DotnetProvider) CleansePlan(buildPlan *plan.BuildPlan) {}

func (p *DotnetProvider) StartCommandHelp() string {
	return "To start your Dotnet application, Railpack will look for:\n\n" +
		"1. A .csproj file in your project root\n\n" +
		"The project will be run with `./out`"
}

func (p *DotnetProvider) GetStartCommand(ctx *generate.GenerateContext) string {
	projFile := p.findCsprojFile(ctx)
	if projFile == "" {
		return ""
	}
	projName := strings.TrimSuffix(path.Base(projFile), ".csproj")

	// dotnet publish names the executable after AssemblyName, which defaults to the project file name
	if assemblyName := p.getAssemblyName(ctx, projFile, projName); assemblyName != "" {
		projName = assemblyName
	}

	return fmt.Sprintf("ASPNETCORE_URLS=http://0.0.0.0:${PORT:-3000} ./out/%s", projName)
}

func (p *DotnetProvider) findCsprojFile(ctx *generate.GenerateContext) string {
	projFiles, err := ctx.App.FindFiles("*.csproj")
	if err != nil || len(projFiles) == 0 {
		return ""
	}
	return projFiles[0]
}

func (p *DotnetProvider) parseCsproj(ctx *generate.GenerateContext, projFile string) (*Project, error) {
	data, err := ctx.App.ReadFile(projFile)
	if err != nil {
		return nil, err
	}

	var project Project
	if err := xml.Unmarshal([]byte(data), &project); err != nil {
		return nil, err
	}

	return &project, nil
}

func (p *DotnetProvider) getAssemblyName(ctx *generate.GenerateContext, projFile string, defaultProjName string) string {
	project, err := p.parseCsproj(ctx, projFile)
	if err != nil {
		return ""
	}

	// MSBuild properties are evaluated in document order; later unconditional definitions override earlier ones
	assemblyName := ""
	for _, pg := range project.PropertyGroups {
		if strings.TrimSpace(pg.Condition) != "" {
			continue
		}

		for _, an := range pg.AssemblyNames {
			if strings.TrimSpace(an.Condition) != "" {
				continue
			}

			name := strings.TrimSpace(an.Value)
			if name == "" {
				continue
			}

			name = strings.ReplaceAll(name, "$(MSBuildProjectName)", defaultProjName)
			// Arbitrary MSBuild expressions cannot be evaluated statically without full MSBuild evaluation
			if strings.Contains(name, "$(") {
				continue
			}

			assemblyName = name
		}
	}

	return assemblyName
}

func (p *DotnetProvider) Install(ctx *generate.GenerateContext, install *generate.CommandStepBuilder) {
	maps.Copy(install.Variables, p.GetEnvVars(ctx))
	install.AddCommands([]plan.Command{
		plan.NewCopyCommand("nuget.config*"),
		plan.NewCopyCommand("*.csproj"),
		plan.NewCopyCommand("global.json*"),
	})

	// publish uses --no-restore, so the assets file must reflect MSBuild imports and the NuGet lock file
	for _, name := range []string{"Directory.Build.props", "Directory.Build.targets", "Directory.Packages.props", "packages.lock.json"} {
		if files, err := ctx.App.FindFiles(name); err == nil && len(files) > 0 {
			install.AddCommand(plan.NewCopyCommand(name))
		}
	}

	install.AddCommands([]plan.Command{
		plan.NewExecCommand(fmt.Sprintf("mkdir -p %s", DOTNET_DEPENDENCIES_ROOT)),
		plan.NewExecCommand(`dotnet restore`),
	})
}

func (p *DotnetProvider) Build(ctx *generate.GenerateContext, build *generate.CommandStepBuilder) {
	maps.Copy(build.Variables, p.GetEnvVars(ctx))
	build.AddInput(plan.NewLocalLayer())
	build.AddCommands([]plan.Command{
		plan.NewExecCommand("dotnet publish --no-restore -c Release -o out"),
	})
}

func (p *DotnetProvider) GetEnvVars(ctx *generate.GenerateContext) map[string]string {
	version := p.getDotnetVersion(ctx)
	return map[string]string{
		"ASPNETCORE_ENVIRONMENT":      "Production",
		"ASPNETCORE_CONTENTROOT":      "/app/out",
		"DOTNET_CLI_TELEMETRY_OPTOUT": "1",
		"DOTNET_ROOT":                 path.Join(DOTNET_ROOT, version),
	}
}

func (p *DotnetProvider) InstallMisePackages(ctx *generate.GenerateContext, miseStep *generate.MiseStepBuilder) {
	dotnet := miseStep.Default("dotnet", DEFAULT_DOTNET_VERSION)

	if projFile := p.findCsprojFile(ctx); projFile != "" {
		if project, err := p.parseCsproj(ctx, projFile); err == nil {
			for _, pg := range project.PropertyGroups {
				if pg.TargetFramework != "" {
					version := extractVersionFromCsproj(pg.TargetFramework)
					if version != "" {
						miseStep.Version(dotnet, version, "csproj")
						break
					}
				}

				if pg.TargetFrameworks != "" {
					frameworks := strings.Split(pg.TargetFrameworks, ";")
					if len(frameworks) > 0 {
						version := extractVersionFromCsproj(frameworks[0])
						if version != "" {
							miseStep.Version(dotnet, version, "csproj")
							break
						}
					}
				}
			}
		}
	}

	if globalJSON, err := ctx.App.ReadFile("global.json"); err == nil {
		var global *CSharpGlobalJSON
		if err := json.Unmarshal([]byte(globalJSON), &global); err == nil && global.SDK.Version != "" {
			version := utils.ExtractSemverVersion(global.SDK.Version)
			semver, err := utils.ParseSemver(version)

			// The global.json file needs to be respected, unlike csproj which can be fuzzy
			if err == nil {
				version := fmt.Sprintf("%d.%d.%d", semver.Major, semver.Minor, semver.Patch)
				miseStep.Version(dotnet, version, "global.json")
			}
		}
	}

	miseStep.UseMiseVersions(ctx, []string{"dotnet"})

	if envVersion, varName := ctx.Env.GetConfigVariable("DOTNET_VERSION"); envVersion != "" {
		miseStep.Version(dotnet, envVersion, varName)
	}
}

func (p *DotnetProvider) getDotnetVersion(ctx *generate.GenerateContext) string {
	miseStepBuilder := ctx.GetMiseStepBuilder()
	pkg := miseStepBuilder.Resolver.Get("dotnet")
	if pkg != nil && pkg.Version != "" {
		return pkg.Version
	}
	return DEFAULT_DOTNET_VERSION
}

type Project struct {
	PropertyGroups []PropertyGroup `xml:"PropertyGroup"`
}

type PropertyGroup struct {
	Condition        string             `xml:"Condition,attr"`
	TargetFramework  string             `xml:"TargetFramework"`
	TargetFrameworks string             `xml:"TargetFrameworks"`
	AssemblyNames    []ConditionalValue `xml:"AssemblyName"`
}

type ConditionalValue struct {
	Condition string `xml:"Condition,attr"`
	Value     string `xml:",chardata"`
}

func extractVersionFromCsproj(framework string) string {
	// Match patterns like net6.0, netcoreapp3.1, net5.0-windows, etc.
	re := regexp.MustCompile(`(?:net|netcoreapp)(\d+\.\d+)`)
	matches := re.FindStringSubmatch(framework)
	if len(matches) > 1 {
		return matches[1]
	}

	return ""
}

type CSharpGlobalJSON struct {
	SDK SDK `json:"sdk"`
}

type SDK struct {
	Version string `json:"version"`
}
