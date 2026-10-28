#!/usr/bin/env bash
set -euo pipefail

docsDir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"

if ! command -v pandoc >/dev/null 2>&1; then
    echo "Pandoc is required to generate the manuals." >&2
    exit 1
fi

tempDir="$(mktemp -d "$docsDir/.manuals.XXXXXX")"
trap 'rm -rf -- "$tempDir"' EXIT

# Generate every format successfully before replacing any existing output.
pandoc "$docsDir/user.md" --from markdown --to plain --wrap=auto \
    | sed 's/[[:blank:]]*$//' > "$tempDir/user.txt"
pandoc "$docsDir/user.md" --from markdown --to asciidoc --wrap=auto \
    --output "$tempDir/fenrir.adoc"
pandoc "$docsDir/user.md" --from markdown --to man --standalone \
    --lua-filter "$docsDir/man_tables.lua" \
    --metadata title=fenrir --metadata section=1 \
    --metadata header="Fenrir User Manual" \
    --output "$tempDir/fenrir.1"

for manualFile in user.txt fenrir.adoc fenrir.1; do
    mv -- "$tempDir/$manualFile" "$docsDir/$manualFile"
done

