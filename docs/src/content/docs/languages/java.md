---
title: Java
description: Building Java applications with Railpack
---

Railpack builds and deploys Java (including Spring Boot) applications built with Gradle or Maven.

## Detection

Your project will be detected as a Java application if any of these conditions are
met:

- A `gradlew` (Gradle wrapper) file exists in the root directory (to create this, if you don't have one, run `gradle wrapper`)
- A `pom.{xml,atom,clj,groovy,rb,scala,yaml,yml}` file exists in the root directory

## Versions

The Java version is determined in the following order:

- Set via the `RAILPACK_JDK_VERSION` environment variable
- If the project uses Gradle <= 5, Java 8 is used
- Defaults to `21`

### Config Variables

| Variable                  | Description                 | Example |
| ------------------------- | --------------------------- | ------- |
| `RAILPACK_JDK_VERSION`    | Override the JDK version    | `17`    |
| `RAILPACK_GRADLE_VERSION` | Override the Gradle version | `8.5`   |

## BuildKit Caching

Gradle caches `~/.gradle` under the key `gradle`.

The default Maven build enables Maven Resolver's split local repository. BuildKit
caches downloaded dependencies and plugins in `/root/.m2/repository/cached` under
the key `maven`. Downloads are grouped by remote repository ID. Artifacts
produced by `mvn install` stay in the current build.

Older Maven wrappers without split repository support and projects that change
the local repository path may skip this cache.
