package python

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/railwayapp/railpack/core/app"
)

var pipInclude = regexp.MustCompile(`^(?:-[rc]\s*|--(?:requirement|constraint)(?:=|\s+))(.+)$`)
var pipComment = regexp.MustCompile(`\s+#.*$`)

// Follow local -r and -c files in discovery order. Keep ordinary installs
// independent of source edits, even when requirements are split across files.
func pipInstallFiles(a *app.App) (files []string, needsSource bool) {
	// Keep includes inside the app even through symlinks.
	root, err := os.OpenRoot(a.Source)
	if err != nil {
		return nil, false
	}
	defer func() { _ = root.Close() }()

	queue := []string{"requirements.txt"}
	seen := map[string]bool{"requirements.txt": true}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		if a.IsExcluded(name) {
			continue
		}
		info, err := root.Stat(name)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		data, err := root.ReadFile(name)
		if err != nil {
			continue
		}
		files = append(files, name)
		for line := range strings.Lines(strings.TrimPrefix(string(data), "\uFEFF")) {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "#") {
				continue
			}
			line = pipComment.ReplaceAllString(line, "")
			if strings.Contains(line, "file://") {
				return nil, true
			}
			match := pipInclude.FindStringSubmatch(line)
			if match == nil {
				continue
			}
			ref := strings.Trim(strings.TrimSpace(match[1]), `"'`)
			if strings.HasPrefix(ref, "https://") || strings.HasPrefix(ref, "http://") {
				continue
			}
			// Let pip expand environment variables and handle escapes. BuildKit
			// treats wildcard characters in a copy source as a pattern.
			if filepath.IsAbs(ref) || strings.ContainsAny(ref, "$\\*?[") {
				return nil, true
			}
			next := filepath.Join(filepath.Dir(name), ref)
			if filepath.IsLocal(next) && !seen[next] {
				seen[next] = true
				queue = append(queue, next)
			}
		}
	}
	return files, false
}
