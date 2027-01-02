package java

import (
	"strings"

	"github.com/railwayapp/railpack/core/generate"
)

const MAVEN_CACHE_KEY = "maven"

func (p *JavaProvider) getMavenExe(ctx *generate.GenerateContext) string {
	if ctx.App.HasFile("mvnw") && ctx.App.HasFile(".mvn/wrapper/maven-wrapper.properties") {
		return "./mvnw"
	}

	return "mvn"
}

// keep mvn install outputs local and separate downloads from any existing flat repository entries
const mavenCacheArgs = "-Daether.enhancedLocalRepository.split=true " +
	"-Daether.enhancedLocalRepository.splitRemoteRepository=true"

func (p *JavaProvider) mavenCache(ctx *generate.GenerateContext) string {
	return ctx.Caches.AddCache(MAVEN_CACHE_KEY, "/root/.m2/repository/cached")
}

func getMavenPortConfig(ctx *generate.GenerateContext) string {
	pomFile, err := ctx.App.ReadFile("pom.xml")

	if err != nil {
		return ""
	}

	if strings.Contains(pomFile, "<groupId>org.wildfly.swarm") {
		// If using the Swarm web server, set the port accordingly for any passed-in $PORT variable
		return "-Dswarm.http.port=$PORT"
	} else if strings.Contains(pomFile, "<groupId>org.springframework.boot") &&
		strings.Contains(pomFile, "<artifactId>spring-boot") {
		// If using Spring Boot, set the port accordingly for any passed-in $PORT variable
		return "-Dserver.port=$PORT"
	}
	return ""
}
