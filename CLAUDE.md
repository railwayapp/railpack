# What is Railpack

Zero-config application builder that analyzes code and builds an image. It's
built on BuildKit with support for Node, Python, Go, PHP, and more.

# Architecture

- **CLI**: Main entry point that coordinates core analysis and BuildKit execution
- **Core**: Analyzes apps and generates JSON build plans using language providers
- **BuildKit**: Converts build plans to BuildKit LLB (Low-Level Builder) format
  for image construction.
- **Providers**: Language-specific modules that detect project types (e.g. Node
  detects package.json) and generate appropriate build steps.
- **Runtime**: The built images are based on @images/debian/runtime/Dockerfile

# Code style

Follow these instructions carefully when writing code:

- Assume the person reading this code is an expert software engineer, but is not familiar with the internals of every system or the nuances of every target language/runtime.
  Include concise one-line comments explaining key hooks, API usage, blocks of logic, and non-obvious language/runtime quirks (e.g., evaluation order, SDK vs. runtime versioning schemes)
  in both code and test files to help the reader quickly understand what you've written.
- Follow Go conventions and existing patterns in the codebase
- Prefer modern Go standard-library APIs and idioms supported by the Go version
  pinned in `mise.toml` when they make the code clearer or simpler.
- Assume no external Go applications consume this project as a library; exported
  APIs only need compatibility with in-repository consumers unless stated otherwise.
- Prefer early `return`s or `continue`s to `if` nesting
- Prefer longer self-documented variable and function names to shorter more concise names
- Use appropriate error handling with proper error wrapping
- Do not preserve behavior or add complexity solely to avoid snapshot changes;
  update and review snapshots when intended behavior changes
- Always use the App abstraction for file system operations.
- Do not write one-line functions
- When configuring Mise settings, prefer TOML settings in the generated
  `mise.toml` (via `AddMiseSetting`) over environment variables, so users can
  override defaults with their own `mise.toml`.
- **Never manually update lockfiles** (yarn.lock, package-lock.json,
  pnpm-lock.yaml, etc.). Always use the respective package manager to generate
  or update lockfiles. Manual edits can result in invalid checksums and broken
  builds.
- When setting a framework's environment variables, use the exact values that
  framework documents and add a 1-2 line comment saying why those values are
  required. Put reference URLs on their own comment line. Do not reuse another
  framework's spellings (`production` vs `prod`, `false` vs `0`): a lookalike
  value can select a different mode or stay truthy.

## Code comments

Default to no comment. Names, structure, and the command itself should explain what the code does.

The reader is a world-class engineer who may not know this domain or every third-party system. Add a concise one-line comment only when they would otherwise miss *why*:

- a business rule the code can't express
- non-obvious behavior or a gotcha in an external API, library, or tool
- a workaround for a tooling limitation
- a non-obvious edge case being handled

If the comment restates the next line, its names, or the command's flags, delete it.

Bad, restates the command:

```just
# install shared agent skills into the global skills dir
pnpx skills add https://github.com/iloveitaly/ai-skills -g --all
```

Good, explains a tool limitation the code can't show:

```just
# docker can't copy files out of an image, only a container, so create a throwaway one
docker create --name tmp-js-container {{JAVASCRIPT_IMAGE_TAG}}
docker cp tmp-js-container:/app/build/production/client public
```

- Describe behavior as it exists today—don't frame comments around version history or "old vs new."
- Do not remove existing comments.
- Do not capitalize or add periods at the end of single-line comments.

## Comments

Think carefully and follow instructions when writing code comments:

- Add a concise one-line comment above functions whose purpose is not
  immediately obvious. Describe their role or why they exist without starting
  the comment with the function name.
- Do not write comments that are obvious from the code itself; focus on
  explaining why something is done, not what it does
- One-line comments should be lowercase and not end with a period
- When writing a comment describing a function, do not start the comment with the name of the function
- Use descriptive function parameter names that explain what the values represent;
  only use generic names such as `args` or `data` when the function is extremely
  easy to understand.
- When function inputs or outputs use general-purpose data structures such as
  slices or maps, include a concrete example input and output in the function
  comment so readers can understand their contents and the transformation.

Here's an example:

```go
// Extracts deduplicated variable names from a set of input variables
//
// - `--env` or `--secre` generates a list of strings in the `VAR` or `VAR=VALUE` format, which is what is parsed here
// - Variables are not checked against the process environment, this is left to the caller
//
// ["TOKEN=abc=123", "API_KEY", "TOKEN=other"] -> {"TOKEN": {}, "API_KEY": {}}
func extractVariableNamesFromFlagArgs(variableFlagValues []string) map[string]struct{} {
  // ...
}
```

Note the `-` bullets where multiple distinct details are worth documenting.

However, only use multi-line comments for functions that whose complexity or lack of clear purpose deserve it. 
A long multi-line comment like the one above is fine if we are documenting business logic or design decisions that aren't obvious
from the code itself.

Here's an example of a function with a shorter and concise comment given it's simple and obvious purpose:

```go
// reports whether the Expo project is configured to export a static
// web build. Expo produces a single-page app when web output is "static" or
// "single" and react-native-web is present to render the app in the browser.
func (p *NodeProvider) isExpoSPA(ctx *generate.GenerateContext) bool {
	if !p.isExpo(ctx) {
		return false
	}

	// react-native-web is what actually renders the app for the browser; without
	// it there is no web target to export.
	if !p.hasDependency("react-native-web") {
		return false
	}

	// Expo's web output modes are documented at
	// https://docs.expo.dev/versions/latest/config/app/#output.
	output := strings.ToLower(p.getExpoWebOutput(ctx))
	return output == "static" || output == "single"
}
```

Often they'll be future `TODO`s embedded in a func comment. Here's how they should be formatted:

```go 
// extracts deduplicated variable names from a set of input variables
// 
// TODO refactor when we launch the latest version
func extractVariableNamesFromFlagArgs(variableFlagValues []string) map[string]struct{} {
  // ...
}
```

Here's an example which does not deserve any documentation because it's completely self-documenting:

```go
func RemoveDuplicates[T comparable](sliceList []T) []T {
	allKeys := make(map[T]bool)
	list := []T{}
	for _, item := range sliceList {
		if _, value := allKeys[item]; !value {
			allKeys[item] = true
			list = append(list, item)
		}
	}
	return list
}
```

# Workflow

- If mise is not available in your environment, [install it](https://mise.jdx.dev/installing-mise.html)
- Take a careful look at @mise.toml to understand what commands should be run at different points in the project lifecycle
- Before every change to a Mise TOML configuration file or Mise task, consult
  the [Mise documentation index](https://mise.jdx.dev/llms.txt) and read the
  relevant linked documentation to verify the syntax and behavior being changed.
- Do not worry about docker cache, etc. Never run `docker system prune` or other similar commands.
- Do not run `go` directly. Instead, inspect @mise.toml and use `mise run <task>` to run various dev lifecycle commands. For instance, you should not run `go vet`, `go fmt`, `go test`, etc directly.
- After making code changes, run `mise run check`
- Then, run unit tests (`mise run test`) and a couple of relevant integration tests to verify your changes.
  - Don't run tests manually using `go test` unless instructed to do so
  - If tests are failing that are unrelated to your changes, let me know and stop working.
- Use the `cli` mise task to test your changes on a specific example project, i.e. `mise run cli -- --verbose build --show-plan examples/node-vite-react-router-spa/`
- Run before finishing your work `mise run test-update-snapshots` and review the (possibly) updated snapshot files to make sure there are no unexpected changes.
- Do not run any write operations with `git`
- Do not use `bin/railpack` instead use `mise run cli` (which is the development build of `railpack`)
  - Therefore do not run `mise build`, we don't need a `railpack` binary for local testing
- Use a local `tmp/` directory for temporary files instead of the global `/tmp/`
  directory. Don't worry about cleaning up tmp directories.
- You can clone the mise repo (https://github.com/jdx/mise) into `tmp/` to
  inspect it when needed.

# Tests

There are normal unit tests, snapshot tests, and integration tests. The integration tests are most unique to this project:

* They are located in `examples/` directories, and each example has a `test.json` and optionally a `docker-compose.yml` file
* They represent example projects that would be built using the `railpack` CLI
* CI builds and runs each example project in a distinct job to make sure `railpack` properly builds *and* runs the project
* `test.json` and `docker-compose.yml` are used to help determine what assertions should be made and what services should be run for the test
* The `size.json` is auto-generated and should never be manually created or updated.

## Integration Tests

* Run `mise run test-integration-cwd` from within an `examples/` directory to run the integration test for that example.
* `test.json` files are JSONC format and support comments. Use comments to explain temporary workarounds, special test conditions, or non-obvious language/runtime nuances (such as why a configured SDK version produces a different runtime version string in `expectedOutput`).
* In `test.json` we should avoid using `justBuild` for all but the most simple projects. `justBuild` does not test `expectedOutput` or any other assertions.
* If the project has a server component, we should use a `httpCheck` test. Read the @docs/src/content/docs/guides/developing-locally.md guide, specifically the `### HTTP Checks` section for more information.
* `httpCheck` assertions assume that `$PORT` is respected.
* You can use `"envs": { "SECRET": "123"}` to add a required environment variable to a test case.

## Unit tests

* Do not assert that specific log messages exist unless asked.
* Name a test after the behavior it checks. Do not use a generic name such as `TestZig` when the function checks detection, a start command, or another specific outcome.
* Separate test setup, execution, and assertions with blank lines.
* Add a concise comment identifying the key input or state under test, especially
  when it is embedded in a larger fixture. Explain which behavior it exercises.

# Documentation

- Assume the reader knows the documentation is about Railpack. Avoid
  redundantly naming Railpack when the subject is clear from context.
- Always call a JSON array an "array". Do not use "list", "catalog", or other
  terms for that concept.

# File Conventions

- Do not fix indentation or formatting manually. This is corrected automatically using `mise run check`
- NEVER commit language-specific cache or build artifacts (e.g. Python `__pycache__/`, `*.pyc`, `*.pyo` files). If you encounter build artifacts that are not excluded by .gitignore, add appropriate patterns to .gitignore to exclude them

# Mise Functionality

If work requires deep knowledge of mise internals, clone the project into `tmp/mise` and investigate the source code.

https://github.com/jdx/mise

## Pull Requests

When writing a pull request add a "---\nPlease remove this to indicate you've reviewed and deslopped your PR description"
