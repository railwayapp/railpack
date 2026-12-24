---
title: Secrets and Environment Variables
description: How Railpack handles secrets and environment variables
---

[Build secrets](https://docs.docker.com/build/building/secrets/) and
environment variables are treated separately. The main differences are:

- Environment variables are saved in the final image and should not contain
  sensitive information. Since they are in the final image, providers can add
  variables that will be available to the app at runtime.
- Secrets are available at build time and are not automatically saved to the
  final image. Build commands can still print secrets or persist them in build
  artifacts, and secret values are not automatically filtered from logs, so you
  are responsible for preventing build commands and artifacts from exposing
  them.

Some examples of when you might use each:

- **Environment variables**: `NODE_ENV`, `PYTHON_ENV`, `TZ`, or other values
  that configure your application's environment or behavior.
- **Build secrets**: `SENTRY_AUTH_TOKEN` for reporting a build to Sentry, or
  an API key used to collect static assets during the build.

Do not use build secrets or build-plan environment variables for sensitive
runtime values such as `DATABASE_URL` or `STRIPE_API_KEY`. Configure those in
your platform's runtime environment instead.

## Environment Variables

Environment variables can be set in a few ways:

1. Within a step. The variable is available only in that step:

```json5 title="railpack.json"
{
  "steps": {
    "install": {
      "variables": {
        "NODE_ENV": "production"
      }
    }
  }
}
```

2. In the deploy configuration. These variables are available only at runtime
   and are not set during the build:

```json5 title="railpack.json"
{
  "deploy": {
    "variables": {
      "NODE_ENV": "production"
    }
  }
}
```

You can also use
[`mise.toml`](https://mise.jdx.dev/environments/)
to configure environment variables in the generated container.

3. With the CLI's `--env` flag. These variables are available during every
   build step and at runtime. Pass `NAME=value` to set a value directly, or
   pass `NAME` to copy its value from the current process environment:

```bash
TZ=America/Los_Angeles railpack build \
  --env TZ \
  --env LANG=en_US.UTF-8
```

Values passed through `--env` override provider defaults and `railpack.json`
step and deploy variables with the same name. They are also available when
reading configuration and detecting providers.

## Runtime Railpack Variables

The final image includes runtime metadata that is not available to build
commands:

| Name                | Description                            |
| :------------------ | :------------------------------------- |
| `RAILPACK_VERSION`  | Version used to produce the image      |
| `RAILPACK_BUILT_AT` | Build time as Unix epoch seconds (UTC) |

Runtime metadata is added after generating the build graph, so it does not
invalidate application layer caches. The `RAILPACK_` namespace in the final
image is reserved for generated runtime metadata, which takes precedence over
deploy variables with the same name.

## Build Secrets

The generated build plan has a top-level `secrets` array containing the names
of every secret that can be used during the build. You can define names in the
root `secrets` array or directly in a step's `secrets` array. Explicit secrets
on retained steps are automatically added to the generated plan's top-level
array and do not need to be repeated at the root.

Under the hood, [BuildKit secret
mounts](https://docs.docker.com/build/building/secrets/) supply each exec
command with the secret values as environment variables.

The frontend mounts every secret in the plan's top-level `secrets` array into
every exec command. A step's `secrets` array does not restrict access. It
selects the values that invalidate that step's layer cache. An empty array
disables secret-based cache invalidation for the step, but secrets in the
top-level array remain available to its exec commands.

```json5 title="railpack.json"
{
  "steps": {
    "build": {
      // Only these secret changes invalidate this step's cache.
      "secrets": ["DATABASE_URL", "API_KEY"]
    }
  }
}
```

Use `"*"` in a step's `secrets` array to invalidate it when any secret from the
root `secrets` array in `railpack.json` changes. Secrets defined on another
step are not included:

```json5 title="railpack.json"
{
  "secrets": ["DATABASE_URL", "API_KEY", "STRIPE_LIVE_KEY"],
  "steps": {
    "build": {
      // any secret change invalidates this step's cache
      "secrets": ["*"]
    }
  }
}
```

An empty array prevents secret changes from invalidating that step's cache. It
does not prevent the command from accessing top-level secrets.

### Providing Secrets when Building with the CLI

Use the `--secret` flag when building or generating a build plan. Pass
`NAME=value` to set a value directly, or pass `NAME` to copy its value from the
current process environment.

In terms of `railpack.json` configuration, you can think of this flag supplying
the secret during the build, adding its name to the top-level `secrets` key, and using
`"secrets": ["*"]` by default for all steps.

The CLI checks that values were supplied for all secrets required by the build
plan. This example copyies `TZ` and `SENTRY_AUTH_TOKEN` from
the current process environment while setting `LANG` and
`POSTHOG_PERSONAL_API_KEY` directly:

```bash
TZ=America/Los_Angeles SENTRY_AUTH_TOKEN=sntrys_1234 railpack build \
  --env TZ \
  --env LANG=en_US.UTF-8 \
  --secret SENTRY_AUTH_TOKEN \
  --secret POSTHOG_PERSONAL_API_KEY=phx_1234
```

#### Custom Frontend

Before using the [BuildKit frontend](/platforms/buildkit-frontend), generate a
`railpack-plan.json`. Secret names can come from `railpack.json` or `--secret`
during this generation step. The frontend consumes only the resulting
`railpack-plan.json`, so you must provide Docker or BuildKit with a value for
every name in that plan's top-level `secrets` array.

```bash
# Generate a build plan
export STRIPE_LIVE_KEY=sk_live_123
railpack plan --secret STRIPE_LIVE_KEY --out test/railpack-plan.json

# Hash the same value that will be supplied to BuildKit
secrets_hash=$(
  echo -n "STRIPE_LIVE_KEY=sk_live_123" |
    sha256sum |
    awk '{print $1}'
)

# Build with the custom frontend
docker build \
  --build-arg BUILDKIT_SYNTAX="ghcr.io/railwayapp/railpack-frontend" \
  -f test/railpack-plan.json \
  --secret id=STRIPE_LIVE_KEY,env=STRIPE_LIVE_KEY \
  --build-arg secrets-hash="$secrets_hash" \
  examples/node-bun
```

For more information about running Railpack in production, see the [Running
Railpack in Production](/platforms/running-railpack-in-production) guide.

### BuildKit Secret Filtering

BuildKit does not make every secret passed on the command line automatically
available to a frontend. The frontend requests values by ID using the names in
the plan's top-level `secrets` array:

- A secret present in the array and supplied to BuildKit is mounted into every
  exec command.
- A supplied secret absent from the array is never requested or mounted.
- A secret present in the array but not supplied causes the build to fail
  because the frontend requests required secret mounts.

BuildKit's frontend API does not provide a way to enumerate every supplied
secret ID. Railpack can request a known ID but cannot discover undeclared
secrets from the BuildKit session.

## Secrets & Layer Invalidation

BuildKit intentionally excludes secret contents from an exec operation's cache
key. Without additional input, changing a mounted secret can reuse a layer
created with its previous value.

Railpack accepts an opaque hash through the `secrets-hash` build argument and
uses it to create cache dependencies. The hash must be deterministic and must
change whenever any supplied value represented by it changes. The CLI computes
this automatically. Frontend users must pass it with
`--build-arg secrets-hash=<hash>` for Docker or
`--opt build-arg:secrets-hash=<hash>` for `buildctl`.

The compiled `secrets` array on each step determines how the hash is used:

- An empty array adds no secret-based cache dependency.
- Concrete names derive a hash from only those mounted values. Changes to other
  secrets do not invalidate the step's resulting layer.
- `"*"` depends directly on the complete supplied `secrets-hash`.

The frontend never reads `railpack.json`; it reads the compiled
`railpack-plan.json`. During plan generation, a `"*"` from `railpack.json`
normally becomes the concrete names from its root `secrets` array. It does not
include names defined only on other steps, so those values do not invalidate
the wildcard step.

If the generated plan has no concrete secret names, `"*"` remains in that
step's `secrets` array. A manually authored `railpack-plan.json` may also
contain `"*"`. In either case, the frontend makes that step depend on the
complete supplied `secrets-hash`.

The value passed as `secrets-hash` can include values that are not present in
the plan's top-level `secrets` array. Those values are still not mounted.
However, a `"*"` that reaches the frontend will invalidate when the complete
hash changes, including changes caused by such extra values.
