package ruby

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	testingUtils "github.com/railwayapp/railpack/core/testing"
)

func TestLocalGemInstallInputs(t *testing.T) {
	dir := t.TempDir()
	// only literal path options should become copy sources before bundle install
	gemfile := `source "https://rubygems.org"
# gem "removed", path: "missing"
gem 'blog', path: 'engines/blog'
gem "store", path: "engines/store", require: false
gem("docs", path: "docs engine") # path: "ignored"
gem 'legacy', :path => 'libs/legacy'
gem "extra",
  path: "libs/extra#1",
  require: false
gem "remote", git: "https://example.org/path:repo"
gem "computed", path: "libs/" + name
gem "dynamic", path: "libs/#{name}"
gem "other", path: File.join("libs", "other")
gem "empty", path: ""
# path: 'commented'
gem "quoted", path: "author's gem"
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "Gemfile"), []byte(gemfile), 0644))
	ctx := testingUtils.CreateGenerateContext(t, dir)

	paths := parseLocalPathsFromGemfile(ctx)

	require.Equal(t, []string{
		"engines/blog",
		"engines/store",
		"docs engine",
		"libs/legacy",
		"libs/extra#1",
		"author's gem",
	}, paths)
}
