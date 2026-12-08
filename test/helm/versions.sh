#!/usr/bin/env bash
# Verifies that the chart, plugin and image tags agree, mirroring the release
# workflow's version gate.
set -euo pipefail

cd "$(dirname "$0")/../.."

chart_version="$(sed -n 's/^version:[[:space:]]*//p' deploy/helm/Chart.yaml | head -n1 | tr -d '"')"
app_version="$(sed -n 's/^appVersion:[[:space:]]*//p' deploy/helm/Chart.yaml | head -n1 | tr -d '"')"
# shellcheck disable=SC1091
. deploy/plugin/versions.env

version="${1:-$chart_version}"

test "$version" = "$chart_version" || {
  echo "version $version != Chart.yaml version $chart_version" >&2
  exit 1
}
test "$version" = "$app_version" || {
  echo "version $version != Chart.yaml appVersion $app_version" >&2
  exit 1
}
test "$version" = "$ANS_VERSION" || {
  echo "version $version != versions.env ANS_VERSION $ANS_VERSION" >&2
  exit 1
}

grep -Eq "^[[:space:]]+tag: \"${version}\"$" deploy/helm/values.yaml || {
  echo "values.yaml image tags are not $version" >&2
  exit 1
}

echo "version gate OK: $version (chart=$chart_version app=$app_version plugin=$ANS_VERSION)"
