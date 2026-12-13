#!/bin/sh
# Downloads openapi-generator-cli 7.17.0 from Maven Central into the directory named, and checks it
# against the sha-1 Maven Central publishes for it and the sha-256 of the copy this SDK was generated
# with. The test workflow runs it on its runner, then names the jar in OPENAPI_GENERATOR_JAR for
# scripts/generate.sh.
set -eu
dir=${1:?usage: sh scripts/install-generator.sh DIRECTORY}
version=7.17.0
jar=openapi-generator-cli-$version.jar
sha1=7ddf2ce9a8b745c8c8c01046435b05362d0bee2d
sha256=25d6bd8273dd2be99979d544b62ea43f0ce1975f1aa582678b5093d1e7fcfce8

mkdir -p "$dir"
curl -fsSL --retry 8 --max-time 300 -o "$dir/$jar" \
  "https://repo1.maven.org/maven2/org/openapitools/openapi-generator-cli/$version/$jar"
echo "$sha1  $dir/$jar" | sha1sum -c -
echo "$sha256  $dir/$jar" | sha256sum -c -
