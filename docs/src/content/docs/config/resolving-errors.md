---
title: Resolving Errors
description: Solutions to common build and deployment errors
---

## Python

### Python version mismatch

`requires-python` in `pyproject.toml` describes the interpreters a project
supports. When `RAILPACK_PYTHON_VERSION`, `.python-version`, `runtime.txt`, and
`Pipfile` are all unset, Railpack compares that specifier with the default
interpreter.

Specifiers written with `>=`, `>`, `<`, `!=`, and `<=` with a patch version
select the newest supported Python 3 minor that satisfies them when the
default is outside the range. `>=3.11,<3.13` selects 3.12. A lower bound the
default already satisfies, such as `>=3.9`, keeps the default.

Compatible releases (`~=3.12.0`), prefix matches (`==3.12.*`), and a patchless
upper bound such as `<=3.12` stay on the default interpreter. The build then
suggests setting a version yourself. The same suggestion appears when no
supported minor satisfies the range.

Builds set `UV_PYTHON_DOWNLOADS=never`, so uv will not download a replacement
if the selected interpreter misses `requires-python`:

```text
error: No interpreter found for Python ~=3.12.0 in managed installations or search path

hint: A managed Python download is available for Python ~=3.12.0, but Python downloads are set to 'never'
```

Choose a version that satisfies the constraint and add a `.python-version`
file at your application's root. For `~=3.12.0`, use Python 3.12:

```text title=".python-version"
3.12
```

Commit the file and rebuild. Alternatively, set the build environment variable
`RAILPACK_PYTHON_VERSION=3.12`. This variable takes precedence over version files,
so update or remove it if it selects an incompatible version.

Keep `requires-python` in `pyproject.toml` to describe your project's supported
versions. See [Python version selection](/languages/python#versions) for all
supported version sources.

## Playwright

### Why does the Playwright installation hang or fail?

Outdated versions of Playwright can cause browser installation to hang, fail,
or behave unexpectedly. Update Playwright and regenerate your lock file with
your package manager so the lock file pins the latest version.

Browser installation is opt-in. Follow the setup instructions for
[Node.js](/languages/node#playwright) or
[Python](/languages/python#playwright) to enable it.
