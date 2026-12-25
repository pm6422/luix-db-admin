#!/bin/sh
# Fails when a dependency that ends up in the image is under a GPL-family licence.
set -eu
cd "$(dirname "$0")/.."

node -e '
const { packages } = require("./frontend/package-lock.json");
const bad = [];
for (const [path, p] of Object.entries(packages)) {
  if (!path || p.dev) continue;
  // "MIT OR GPL-3.0" leaves a choice, so only names without another option count.
  const options = String(p.license ?? "").replace(/[()]/g, "").split(/ OR /i);
  if (!p.license || options.every((o) => /GPL/i.test(o))) bad.push(`${path}: ${p.license ?? "no licence given"}`);
}
if (bad.length) { console.error(bad.join("\n")); process.exit(1); }
console.log("npm licences are fine.");
'

go mod download
dirs=$(go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Dir}}{{end}}{{end}}' ./cmd/dbadmin | sort -u)
failed=0
for entry in $dirs; do
  files=$(find "${entry#*|}" -maxdepth 1 -iname 'licen[sc]e*' -o -maxdepth 1 -iname 'copying*')
  if [ -z "$files" ]; then
    echo "${entry%%|*}: no licence file" >&2
    failed=1
  # The title line of the licence itself; other licences, such as MPL 2.0, mention the GPL in their text.
  elif grep -qE '^ *GNU (LESSER |AFFERO )?GENERAL PUBLIC LICENSE *$' $files; then
    echo "${entry%%|*}: GPL family" >&2
    failed=1
  fi
done
[ "$failed" = 0 ] && echo "Go licences are fine."
exit "$failed"
