package node

import (
	"fmt"
	"strings"

	semver "github.com/Masterminds/semver/v3"
	"github.com/charmbracelet/log"
	"github.com/railwayapp/railpack/core/generate"
	"github.com/railwayapp/railpack/core/plan"
)

var pnpmPathLayoutVersion = semver.MustParse("11.0.0")

const (
	PackageManagerNpm       PackageManager = "npm"
	PackageManagerPnpm      PackageManager = "pnpm"
	PackageManagerBun       PackageManager = "bun"
	PackageManagerYarn1     PackageManager = "yarn1"
	PackageManagerYarnBerry PackageManager = "yarnberry"

	// MAINTENANCE keep this aligned with the latest pnpm version continuing to receive security updates
	// https://github.com/pnpm/pnpm/security/policy
	DEFAULT_PNPM_VERSION = "12"

	PNPM_HOME      = "/opt/pnpm"
	PNPM_STORE_DIR = PNPM_HOME + "/store"
)

func (p *PackageJson) hasProductionDependency(dependency string) bool {
	if p.Dependencies == nil {
		return false
	}

	_, ok := p.Dependencies[dependency]
	return ok
}

func (p *PackageJson) hasDevDependency(dependency string) bool {
	if p.DevDependencies == nil {
		return false
	}

	_, ok := p.DevDependencies[dependency]
	return ok
}

func (p PackageManager) Name() string {
	switch p {
	case PackageManagerNpm:
		return "npm"
	case PackageManagerPnpm:
		return "pnpm"
	case PackageManagerBun:
		return "bun"
	case PackageManagerYarn1, PackageManagerYarnBerry:
		return "yarn"
	default:
		log.Warnf("unknown package manager: %s", p)
		return ""
	}
}

func (p PackageManager) RunCmd(cmd string) string {
	return fmt.Sprintf("%s run %s", p.Name(), cmd)
}

func (p PackageManager) RunScriptCommand(cmd string) string {
	if p == PackageManagerBun {
		return "bun " + cmd
	}
	return "node " + cmd
}

// Map the active package manager to the mise tool key whose app-local version
// should override Railpack's inferred/default version.
//
// Can't use Name() because it answers "which command do we run"; for npm that would return
// "npm", but npm is not installed as a separate mise-managed tool in this flow.
// This lets us ask mise for the app's resolved tool version and keep Railpack's
// package-manager selection consistent with the app's mise config.
func (p PackageManager) misePackageName() string {
	switch p {
	case PackageManagerPnpm:
		return "pnpm"
	case PackageManagerBun:
		return "bun"
	case PackageManagerYarn1, PackageManagerYarnBerry:
		return "yarn"
	default:
		return ""
	}
}

func (p PackageManager) ExecCommand(cmd string) string {
	switch p {
	case PackageManagerPnpm:
		return fmt.Sprintf("pnpm exec %s", cmd)
	case PackageManagerBun:
		return fmt.Sprintf("bunx %s", cmd)
	default:
		return fmt.Sprintf("npx %s", cmd)
	}
}

func (p PackageManager) installDependencies(ctx *generate.GenerateContext, workspace *Workspace, install *generate.CommandStepBuilder, usingCorepack bool) {
	packageJsons := workspace.AllPackageJson()

	hasPreInstall := false
	hasPostInstall := false
	hasPrepare := false
	hasLocalOptional := false

	for _, packageJson := range packageJsons {
		hasLocalOptional = hasLocalOptional || containsFileReference(packageJson.OptionalDependencies)
		hasPreInstall = hasPreInstall || (packageJson.Scripts != nil && packageJson.Scripts["preinstall"] != "")
		hasPostInstall = hasPostInstall || (packageJson.Scripts != nil && packageJson.Scripts["postinstall"] != "")
		hasPrepare = hasPrepare || (packageJson.Scripts != nil && packageJson.Scripts["prepare"] != "")
	}

	usesLocalFile := p.usesLocalFile(ctx)

	// If there are any pre/post install scripts, we need the entire app to be copied
	// This is to handle things like patch-package
	if hasPreInstall || hasPostInstall || hasPrepare || usesLocalFile {
		install.AddInput(plan.NewLocalLayer())

		// Use all secrets for the install step if there are any pre/post install scripts
		install.UseSecrets([]string{"*"})
	} else if hasLocalOptional {
		// npm can skip a missing optional archive. Keep the existing cache invalidation rules.
		install.AddInput(plan.NewLocalLayer())
	} else {
		files := p.SupportingInstallFiles(ctx)
		for _, file := range files {
			install.AddCommands([]plan.Command{
				plan.NewCopyCommand(file, file),
			})
		}
	}

	p.installDeps(ctx, install, usingCorepack)
}

// GetCache returns the cache for the package manager
func (p PackageManager) GetInstallCache(ctx *generate.GenerateContext) string {
	switch p {
	case PackageManagerNpm:
		return ctx.Caches.AddCache("npm-install", "/root/.npm")
	case PackageManagerPnpm:
		return ctx.Caches.AddCache("pnpm-install", PNPM_STORE_DIR)
	case PackageManagerBun:
		return ctx.Caches.AddCache("bun-install", "/root/.bun/install/cache")
	case PackageManagerYarn1:
		return ctx.Caches.AddCacheWithType("yarn-install", "/usr/local/share/.cache/yarn", plan.CacheTypeLocked)
	case PackageManagerYarnBerry:
		return ctx.Caches.AddCache("yarn-install", "/app/.yarn/cache")
	default:
		return ""
	}
}

func (p PackageManager) installDeps(ctx *generate.GenerateContext, install *generate.CommandStepBuilder, usingCorepack bool) {
	install.AddCache(p.GetInstallCache(ctx))

	switch p {
	case PackageManagerNpm:
		if !ctx.App.HasFile("package-lock.json") {
			ctx.Logger.LogSuggestion("Add a `package-lock.json` for more deterministic installs", "/architecture/recommendations")
		}

		// ideally, `npm ci` should be used instead of `npm install`, but we default to npm install to avoid build failures
		// https://github.com/railwayapp/railpack/pull/643
		installCmd := "npm install"
		if customInstallCmd, _ := ctx.Env.GetConfigVariable("NODE_NPM_INSTALL"); customInstallCmd != "" {
			installCmd = customInstallCmd
		}
		install.AddCommand(plan.NewExecCommand(installCmd))
	case PackageManagerPnpm:
		install.AddEnvVars(map[string]string{
			"PNPM_HOME":      PNPM_HOME,
			"PNPM_STORE_DIR": PNPM_STORE_DIR,
		})

		// pnpm (standalone) does not bundle node-gyp like npm does, so we must install it globally
		// to support packages with native dependencies (e.g., better-sqlite3, bcrypt, etc.)
		// Only needed when using mise to install pnpm (not corepack, which includes node-gyp)
		if !usingCorepack {
			pnpmBinPath := PNPM_HOME

			// pnpm 11+ installs global bins under PNPM_HOME/bin.
			//
			// Compare against the mise-resolved version rather than the requested one. The Node ecosystem
			// permits x-ranges such as `engines.pnpm: "11.5.x"`, which are not valid semver and cannot be
			// compared directly. Mise resolves them to a concrete version (e.g. "11.5.1"). Mise's idiomatic
			// package.json parsing may also override Railpack's requested engines or lockfile fallback via
			// `devEngines.packageManager` or `packageManager` (including values with a hash suffix), so the
			// resolved version is the authoritative version that will actually be installed.
			if usesPnpmBinSubdir(ctx.Resolver.ResolveVersion("pnpm")) {
				pnpmBinPath = PNPM_HOME + "/bin"
			}

			// The path must be added before `pnpm add -g`, otherwise pnpm errors that the global bin dir is not in PATH
			install.AddPaths([]string{pnpmBinPath})
			install.AddCommand(plan.NewExecCommand("pnpm add -g " + nodeGypPackage(ctx.Resolver.ResolveVersion("node"))))
		}

		if ctx.App.HasFile("pnpm-lock.yaml") {
			install.AddCommand(plan.NewExecCommand("pnpm install --frozen-lockfile --prefer-offline"))
		} else {
			ctx.Logger.LogSuggestion("Add a `pnpm-lock.yaml` for more deterministic installs", "/architecture/recommendations")
			install.AddCommand(plan.NewExecCommand("pnpm install"))
		}
	case PackageManagerBun:
		install.AddCommand(plan.NewExecCommand("bun install --frozen-lockfile"))
	case PackageManagerYarn1:
		install.AddCommand(plan.NewExecCommand("yarn install --frozen-lockfile"))
	case PackageManagerYarnBerry:
		install.AddCommand(plan.NewExecCommand("yarn install --check-cache"))
	}
}

// pnpm < 11 used PNPM_HOME for bins; pnpm 11+ uses a "bin" subdirectory within PNPM_HOME
func usesPnpmBinSubdir(version string) bool {
	version = strings.TrimSpace(version)
	if version == "" {
		return false
	}

	// `latest` is definitely >= 11
	if version == "latest" {
		return true
	}

	pnpmVersion, err := semver.NewVersion(version)
	if err != nil {
		return false
	}

	return pnpmVersion.Compare(pnpmPathLayoutVersion) >= 0
}

// MAINTENANCE keep this compatibility table aligned with engines.node in the latest node-gyp release, adding a new pinned major entry (and updating TestNodeGypPackageMatchesNodeCompatibility) when node-gyp@latest bumps its minimum Node version
// https://github.com/nodejs/node-gyp/blob/main/package.json
// https://registry.npmjs.org/node-gyp
// Keep the latest node-gyp unpinned where supported; older Node releases need a compatible major.
// Ranges follow engines.node in each node-gyp major's package.json, newest first.
func nodeGypPackage(nodeVersion string) string {
	version, err := semver.NewVersion(nodeVersion)
	if err != nil {
		return "node-gyp"
	}

	for _, compatibility := range []struct {
		nodeRange string
		pkg       string
	}{
		{"^22.22.2 || ^24.15.0 || >=26.0.0", "node-gyp"},
		{"^20.17.0 || >=22.9.0", "node-gyp@12"},
		{"^18.17.0 || >=20.5.0", "node-gyp@11"},
		{"^16.14.0 || >=18.0.0", "node-gyp@10"},
		{"^12.13.0 || ^14.13.0 || >=16.0.0", "node-gyp@9"},
	} {
		constraint, err := semver.NewConstraint(compatibility.nodeRange)
		if err != nil {
			panic(err)
		}
		if constraint.Check(version) {
			return compatibility.pkg
		}
	}

	return "node-gyp"
}
func (p PackageManager) PruneDeps(ctx *generate.GenerateContext, prune *generate.CommandStepBuilder) {
	prune.AddCache(p.GetInstallCache(ctx))

	if pruneCmd, _ := ctx.Env.GetConfigVariable("NODE_PRUNE_CMD"); pruneCmd != "" {
		prune.AddCommand(plan.NewExecCommand(pruneCmd))
		return
	}

	switch p {
	case PackageManagerNpm:
		prune.AddCommand(plan.NewExecCommand("npm prune --omit=dev --ignore-scripts"))
	case PackageManagerPnpm:
		p.prunePnpm(ctx, prune)
	case PackageManagerBun:
		// Prune is not supported in Bun. https://github.com/oven-sh/bun/issues/3605
		prune.AddCommand(plan.NewExecShellCommand("rm -rf node_modules && bun install --production --ignore-scripts"))
	case PackageManagerYarn1:
		prune.AddCommand(plan.NewExecCommand("yarn install --production=true"))
	case PackageManagerYarnBerry:
		p.pruneYarnBerry(ctx, prune)
	}
}

func (p PackageManager) prunePnpm(ctx *generate.GenerateContext, prune *generate.CommandStepBuilder) {
	pnpmVersion, err := semver.NewVersion(ctx.Resolver.ResolveVersion("pnpm"))

	// pnpm 8.15.6 added the --ignore-scripts flag to the prune command
	// https://github.com/pnpm/pnpm/releases/tag/v8.15.6
	if err == nil && pnpmVersion.Compare(semver.MustParse("8.15.6")) == -1 {
		prune.AddCommand(plan.NewExecCommand("pnpm prune --prod"))
		return
	}

	prune.AddCommand(plan.NewExecCommand("pnpm prune --prod --ignore-scripts"))
}

func (p PackageManager) pruneYarnBerry(ctx *generate.GenerateContext, prune *generate.CommandStepBuilder) {
	// Check if we can determine the Yarn version from packageManager field
	if packageJson, err := p.getPackageJsonFromContext(ctx); err == nil {
		_, version := packageJson.GetPackageManagerInfo()
		if version != "" && strings.HasPrefix(version, "3.") {
			// If you know of the proper way to prune Yarn 3, please make a PR
			ctx.Logger.LogWarn("Yarn 3 doesn't have a prune command, using install instead")
			prune.AddCommand(plan.NewExecCommand("yarn install --check-cache"))
			return
		}
	}

	// Yarn 2 and 4+ support workspaces focus (also fallback for unknown versions)
	// Note: yarn workspaces focus doesn't support --ignore-scripts flag
	prune.AddCommand(plan.NewExecCommand("yarn workspaces focus --production --all"))
}

func (p PackageManager) getPackageJsonFromContext(ctx *generate.GenerateContext) (*PackageJson, error) {
	packageJson := NewPackageJson()
	manifest := findPackageManifest(ctx.App)
	if manifest == "" {
		return packageJson, nil
	}

	err := ctx.App.ReadJSON(manifest, packageJson)
	if err != nil {
		return nil, err
	}

	return packageJson, nil
}

func (p PackageManager) GetInstallFolder(ctx *generate.GenerateContext) []string {
	switch p {
	case PackageManagerYarnBerry:
		installFolders := []string{"/app/.yarn", p.getYarnBerryGlobalFolder(ctx)}
		// https://yarnpkg.com/configuration/yarnrc#nodeLinker
		linker := p.getYarnBerryNodeLinker(ctx)
		switch linker {
		case "pnpm", "node-modules":
			installFolders = append(installFolders, "/app/node_modules")
		case "pnp":
			// packages are loaded from the .yarn zip cache
		default:
			ctx.Logger.LogWarn("Unknown yarn nodeLinker '%s', not including node_modules", linker)
		}
		return installFolders
	default:
		return []string{"/app/node_modules"}
	}
}

// SupportingInstallFiles returns a list of files that are needed to install dependencies
func (p PackageManager) SupportingInstallFiles(ctx *generate.GenerateContext) []string {
	// Use brace expansion for single filesystem traversal instead of 16 separate globs
	pattern := "**/{package.json,package.json5,package-lock.json,pnpm-workspace.yaml,yarn.lock,pnpm-lock.yaml,bun.lockb,bun.lock,bunfig.toml,turbo.json,turbo.jsonc,.yarn,.pnp.*,.yarnrc.yml,.npmrc,.node-version,.nvmrc,patches,.pnpm-patches,prisma}"

	var allFiles []string

	files, err := ctx.App.FindFiles(pattern)
	if err == nil {
		for _, file := range files {
			if !strings.HasPrefix(file, "node_modules/") {
				allFiles = append(allFiles, file)
			}
		}
	}

	dirs, err := ctx.App.FindDirectories(pattern)
	if err == nil {
		allFiles = append(allFiles, dirs...)
	}

	if customInstallPatterns, _ := ctx.Env.GetConfigVariableList("NODE_INSTALL_PATTERNS"); len(customInstallPatterns) > 0 {
		ctx.Logger.LogInfo("Using custom install patterns: %s", strings.Join(customInstallPatterns, " "))
		for _, pat := range customInstallPatterns {
			customFiles, _ := ctx.App.FindFiles("**/" + pat)
			allFiles = append(allFiles, customFiles...)
		}
	}

	return allFiles
}

// GetPackageManagerPackages installs specific versions of package managers by analyzing the users code
func (p PackageManager) GetPackageManagerPackages(ctx *generate.GenerateContext, packageJson *PackageJson, packages *generate.MiseStepBuilder) {
	pmName, pmVersion := packageJson.GetPackageManagerInfo()

	// Pnpm
	if p == PackageManagerPnpm {
		pnpm := packages.Default("pnpm", DEFAULT_PNPM_VERSION)

		// MAINTENANCE add additional lockfile versions => pnpm version mappings
		lockfile, err := ctx.App.ReadFile("pnpm-lock.yaml")
		if err == nil {
			switch {
			case strings.HasPrefix(lockfile, "lockfileVersion: 5.3"):
				packages.Version(pnpm, "6", "pnpm-lock.yaml")
			case strings.HasPrefix(lockfile, "lockfileVersion: 5.4"):
				packages.Version(pnpm, "7", "pnpm-lock.yaml")
			case strings.HasPrefix(lockfile, "lockfileVersion: '6.0'") || strings.HasPrefix(lockfile, "lockfileVersion: 6.0"):
				packages.Version(pnpm, "8", "pnpm-lock.yaml")
			case strings.HasPrefix(lockfile, "lockfileVersion: '6.1'"):
				packages.Version(pnpm, "8", "pnpm-lock.yaml")
			case strings.HasPrefix(lockfile, "lockfileVersion: '9.0'") || strings.HasPrefix(lockfile, "lockfileVersion: 9.0"):
				// pnpm 9 introduced lockfileVersion 9.0.
				// pnpm 10, 11, and 12 still write 9.0, so this stays on the oldest release that can read it.
				packages.Version(pnpm, "9", "pnpm-lock.yaml")
			default:
				log.Warnf("could not detect pnpm lockfile version")
			}
		}

		// engines.pnpm overrides lockfile inference because lockfileVersion is ambiguous across majors
		if packageJson != nil && packageJson.Engines != nil && packageJson.Engines["pnpm"] != "" {
			packages.Version(pnpm, packageJson.Engines["pnpm"], "package.json > engines > pnpm")
		}

	}

	// Yarn
	if p == PackageManagerYarn1 || p == PackageManagerYarnBerry {
		var defaultMajor string
		if p == PackageManagerYarn1 {
			defaultMajor = "1"
			packages.AddSupportingAptPackage("tar")
			packages.AddSupportingAptPackage("gpg")
		} else {
			defaultMajor = "2"
		}
		yarn := packages.Default("yarn", defaultMajor)

		// Prefer explicit version from package.json engines over defaults
		if packageJson != nil && packageJson.Engines != nil && packageJson.Engines["yarn"] != "" {
			packages.Version(yarn, packageJson.Engines["yarn"], "package.json > engines > yarn")
		}

		// TODO we should use SemVer at this point
		if pmName == "yarn" && pmVersion != "" {
			majorVersion := strings.Split(pmVersion, ".")[0]
			yarn := packages.Default("yarn", majorVersion)
			packages.Version(yarn, pmVersion, "package.json > packageManager")

			// skip installing via Mise and install with corepack instead
			// https://github.com/railwayapp/railpack/issues/201
			packages.SkipMiseInstall(yarn)
		}
	}

	// Bun
	if p == PackageManagerBun {
		bun := packages.Default("bun", "latest")

		// Prefer explicit version from package.json engines over defaults
		if packageJson != nil && packageJson.Engines != nil && packageJson.Engines["bun"] != "" {
			packages.Version(bun, packageJson.Engines["bun"], "package.json > engines > bun")
		}

		if pmName == "bun" && pmVersion != "" {
			packages.Version(bun, pmVersion, "package.json > packageManager")
		}
	}
}

// usesLocalFile returns true if the package.json has a local dependency (e.g. file:./path/to/package)
func (p PackageManager) usesLocalFile(ctx *generate.GenerateContext) bool {
	files, err := ctx.App.FindFiles("**/{package.json,package.json5}")
	if err != nil {
		return false
	}

	for _, file := range files {
		packageJson := &PackageJson{}
		err := ctx.App.ReadJSON(file, packageJson)
		if err != nil {
			continue
		}

		if packageJson.hasLocalDependency() {
			return true
		}
	}

	return false
}

type YarnRc struct {
	GlobalFolder string `yaml:"globalFolder"`
	NodeLinker   string `yaml:"nodeLinker"`
}

func (p PackageManager) getYarnRc(ctx *generate.GenerateContext) YarnRc {
	var yarnRc YarnRc
	if err := ctx.App.ReadYAML(".yarnrc.yml", &yarnRc); err == nil {
		return yarnRc
	}
	return YarnRc{}
}

func (p PackageManager) getYarnBerryGlobalFolder(ctx *generate.GenerateContext) string {
	yarnRc := p.getYarnRc(ctx)
	if yarnRc.GlobalFolder != "" {
		return yarnRc.GlobalFolder
	}

	return "/root/.yarn"
}

func (p PackageManager) getYarnBerryNodeLinker(ctx *generate.GenerateContext) string {
	yarnRc := p.getYarnRc(ctx)
	if yarnRc.NodeLinker != "" {
		return yarnRc.NodeLinker
	}
	return "pnp"
}
