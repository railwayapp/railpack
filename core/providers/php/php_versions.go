package php

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/Masterminds/semver/v3"
	"github.com/railwayapp/railpack/core/generate"
)

type phpRequirements struct {
	root   *semver.Constraints
	locked []*semver.Constraints
}

// Composer's numeric constraints can be compared using semver. Normalize the
// common Composer-specific forms; if a constraint is not understood, leave the
// original PHP selection to Composer rather than guessing.
var composerConstraintPart = regexp.MustCompile(`^([~^<>=!]*)([0-9]+(?:\.[0-9]+){0,2}|[0-9]+(?:\.[0-9]+)?\.[xX*]|[xX*])$`)

func composerPHPConstraint(value string) (*semver.Constraints, error) {
	value = strings.ReplaceAll(strings.ReplaceAll(value, "||", "|"), "|", " || ")
	value = strings.ReplaceAll(value, ",", " ")
	parts := strings.Fields(value)
	for i := 0; i < len(parts); i++ {
		part := parts[i]
		if strings.Trim(part, "^~<>=!") == "" && i+1 < len(parts) {
			parts[i] = ""
			i++
			part += parts[i]
		}
		match := composerConstraintPart.FindStringSubmatch(part)
		if match == nil {
			if part == "||" {
				continue
			}
			return nil, fmt.Errorf("unsupported Composer PHP constraint %q", part)
		}
		op, version := match[1], match[2]
		if strings.ContainsAny(version, "xX*") {
			parts[i] = part
			continue
		}
		if op == "~" && strings.Count(version, ".") < 2 {
			// For PHP's positive major versions, Composer ~8.3 is >=8.3 <9.
			op = "^"
		}
		if op != "^" && op != "~" {
			// Composer 8.3 and <=8.4 mean 8.3.0 and <=8.4.0, unlike partial semver ranges.
			for strings.Count(version, ".") < 2 {
				version += ".0"
			}
		}
		parts[i] = op + version
	}
	return semver.NewConstraint(strings.Join(parts, " "))
}

func readPHPRequirements(ctx *generate.GenerateContext, root string) *phpRequirements {
	constraint, err := composerPHPConstraint(root)
	if err != nil {
		return nil
	}
	type lockedPackage struct {
		Require map[string]string `json:"require"`
	}
	var lock struct {
		Packages    []lockedPackage `json:"packages"`
		PackagesDev []lockedPackage `json:"packages-dev"`
	}
	if err := ctx.App.ReadJSON("composer.lock", &lock); err != nil {
		return nil
	}
	result := &phpRequirements{root: constraint}
	// Railpack installs dev dependencies too.
	for _, pkg := range append(lock.Packages, lock.PackagesDev...) {
		if value, ok := pkg.Require["php"]; ok {
			constraint, err := composerPHPConstraint(value)
			if err != nil {
				return nil
			}
			result.locked = append(result.locked, constraint)
		}
	}
	if len(result.locked) == 0 {
		return nil
	}
	return result
}

func (r *phpRequirements) lockAllows(version string) bool {
	v, err := semver.StrictNewVersion(version)
	if err != nil || v.Prerelease() != "" {
		return false
	}
	for _, c := range r.locked {
		if !c.Check(v) {
			return false
		}
	}
	return true
}

func (r *phpRequirements) compatibleVersions(versions []string) []string {
	var candidates []*semver.Version
	for _, version := range versions {
		v, err := semver.StrictNewVersion(version)
		if err == nil && r.root.Check(v) && r.lockAllows(version) {
			candidates = append(candidates, v)
		}
	}
	// Choose the lowest compatible major/minor series and its newest available patch.
	sort.Slice(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.Major() != b.Major() {
			return a.Major() < b.Major()
		}
		if a.Minor() != b.Minor() {
			return a.Minor() < b.Minor()
		}
		return a.GreaterThan(b)
	})
	var result []string
	for _, v := range candidates {
		result = append(result, v.Original())
	}
	return result
}
