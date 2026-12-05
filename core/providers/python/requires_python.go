package python

import (
	"fmt"
	"regexp"
	"strings"

	semver "github.com/Masterminds/semver/v3"
	"github.com/railwayapp/railpack/core/generate"
	"github.com/railwayapp/railpack/core/resolver"
)

const (
	requiresPythonVersionSource = "pyproject.toml > requires-python"
	requiresPythonSuggestion    = "`requires-python` in `pyproject.toml` could not be matched to a supported Python version. Set `.python-version` or `RAILPACK_PYTHON_VERSION` to a compatible version"
	requiresPythonDocsPath      = "/config/resolving-errors#python-version-mismatch"
)

// Newest first. 3.15 is the current CPython release; 3.10 is the oldest minor
// the Python docs still install. A minor is eligible only when a late patch of
// that minor satisfies the constraint, because a request such as "3.12" makes
// mise install the newest patch of that minor.
//
// https://endoflife.date/python
var requiresPythonMinors = []int{15, 14, 13, 12, 11, 10}

// comparison operators that Masterminds semver shares with PEP 440.
// ~= and ==3.12.* are omitted: semver rejects them or reads them as a different operator.
var requiresPythonClauseRegex = regexp.MustCompile(`^(>=|<=|>|<|!=)\s*[0-9]+(\.[0-9]+){0,2}$`)

// When no explicit interpreter is configured, pick the newest supported 3.x minor
// that satisfies requires-python. Specifiers semver cannot parse (~=, ==3.12.*)
// and a patchless `<=` bound keep the default and show the configuration tip.
//
// Passing the raw range to mise is wrong: resolveToFuzzyVersion turns ">=3.11,<3.13" into "3".
// https://github.com/jdx/mise/discussions/4258
func (p *PythonProvider) resolveRequiresPython(ctx *generate.GenerateContext, miseStep *generate.MiseStepBuilder, python resolver.PackageRef) {
	pkg := ctx.Resolver.Get("python")
	if pkg == nil || pkg.Source != resolver.DefaultSource {
		return
	}

	var manifest pyprojectManifest
	if err := ctx.App.ReadTOML("pyproject.toml", &manifest); err != nil {
		return
	}
	requiresPython := strings.TrimSpace(manifest.Project.RequiresPython)
	if requiresPython == "" {
		return
	}

	constraint, ok := parseRequiresPython(requiresPython)
	if !ok {
		ctx.Logger.LogSuggestion(requiresPythonSuggestion, requiresPythonDocsPath)
		return
	}

	// "3.13" installs the newest 3.13 patch, so test a patch past any real release.
	if versionSatisfiesRequiresPython(constraint, probeVersionForRequest(pkg.Version)) {
		return
	}

	minor, ok := newestRequiresPythonMinor(constraint)
	if !ok {
		ctx.Logger.LogSuggestion(requiresPythonSuggestion, requiresPythonDocsPath)
		return
	}

	miseStep.Version(python, minor, requiresPythonVersionSource)
	ctx.Logger.LogInfo("Selecting Python %s to satisfy requires-python", minor)
}

func parseRequiresPython(requiresPython string) (*semver.Constraints, bool) {
	clauses := strings.Split(requiresPython, ",")
	normalized := make([]string, 0, len(clauses))
	for _, clause := range clauses {
		clause = strings.TrimSpace(clause)
		if !requiresPythonClauseRegex.MatchString(clause) {
			return nil, false
		}
		// semver widens a patchless `<=3.12` to the whole minor series.
		// PEP 440 means `<=3.12.0`, so that form stays on the explicit-version tip.
		if strings.HasPrefix(clause, "<=") && strings.Count(clause, ".") < 2 {
			return nil, false
		}
		normalized = append(normalized, clause)
	}
	if len(normalized) == 0 {
		return nil, false
	}

	constraint, err := semver.NewConstraint(strings.Join(normalized, ","))
	if err != nil {
		return nil, false
	}
	return constraint, true
}

func newestRequiresPythonMinor(constraint *semver.Constraints) (string, bool) {
	for _, minor := range requiresPythonMinors {
		requested := fmt.Sprintf("3.%d", minor)
		if versionSatisfiesRequiresPython(constraint, requested+".999") {
			return requested, true
		}
	}
	return "", false
}

func versionSatisfiesRequiresPython(constraint *semver.Constraints, version string) bool {
	parsed, err := semver.NewVersion(version)
	if err != nil {
		return false
	}
	return constraint.Check(parsed)
}

// A one- or two-component request installs the newest release in that series.
func probeVersionForRequest(requestedVersion string) string {
	requestedVersion = strings.TrimSpace(strings.TrimPrefix(requestedVersion, "v"))
	if strings.Count(requestedVersion, ".") < 2 {
		return requestedVersion + ".999"
	}
	return requestedVersion
}
