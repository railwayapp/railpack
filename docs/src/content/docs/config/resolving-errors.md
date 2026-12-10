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

## Node.js

### Why do pnpm native module builds fail on Node.js 20?

When a dependency such as `better-sqlite3` needs to compile from source, its
installation script invokes `node-gyp`. On Node.js 20, this can fail before
compilation starts with an error from `undici`, such as:

```text
TypeError: webidl.util.markAsUncloneable is not a function
```

or:

```text
TypeError: Cannot read properties of undefined (reading 'bind')
```

The pnpm install step selects `node-gyp` based on the resolved Node.js version,
but edge cases can still produce an incompatible combination. Older Node.js
versions use a compatible `node-gyp` major, such as `node-gyp@12` for Node.js
20.20.2. Compatible newer Node.js versions keep the unversioned install.

If the installed `node-gyp` requires a newer Node.js version than your
application uses, its own dependencies can fail before compilation starts.
For example, `node-gyp` 13 requires Node.js
`^22.22.2 || ^24.15.0 || >=26.0.0` and does not support Node.js 20. Your
application's lock file does not pin this separate global installation.

If your build still shows this mismatch, update your builder or switch to a
supported Node.js LTS release, such as the latest Node.js 24. Set
`RAILPACK_NODE_VERSION=24`, or update your project's
[Node.js version configuration](/languages/node#nodejs). A prebuilt native binary
may bypass compilation, so a successful install on another machine does not
rule out this mismatch.

pnpm's `engineStrict` setting can reject an incompatible package during
installation, but it does not select an older compatible release. Enabling it
alone will not fix the build. See the
[pnpm documentation](https://pnpm.io/settings/cli#enginestrict) and
[issue #727](https://github.com/railwayapp/railpack/issues/727) for details.

## Playwright

### Why does the Playwright installation hang or fail?

Outdated versions of Playwright can cause browser installation to hang, fail,
or behave unexpectedly. Update Playwright and regenerate your lock file with
your package manager so the lock file pins the latest version.

Browser installation is opt-in. Follow the setup instructions for
[Node.js](/languages/node#playwright) or
[Python](/languages/python#playwright) to enable it.
