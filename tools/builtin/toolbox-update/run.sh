#!/usr/bin/env bash
# toolbox-update - install the latest yt-dlp and gallery-dl into the toolbox
# overlay ($CT_TOOLBOX_OVERLAY), which tools use instead of the image's copies.
set -euo pipefail

overlay=${CT_TOOLBOX_OVERLAY:-}
case "$overlay" in
    /*/toolbox-overlay) ;;
    *)
        echo "toolbox-update: CT_TOOLBOX_OVERLAY is not set; run this tool from CiganskaTorba" >&2
        exit 2
        ;;
esac
new="$overlay.new"
old="$overlay.old"
# Leftovers of an interrupted update.
rm -rf -- "$new" "$old"
trap 'rm -rf -- "$new"' EXIT

# Install with the image's Python only: the current overlay must not shadow pip.
unset PYTHONPATH

args=(--disable-pip-version-check --no-input --no-cache-dir --upgrade --target "$new")
if [ -n "${CT_PARAM_PRE:-}" ]; then
    args+=(--pre)
fi

versions() {
    PYTHONPATH="${1:-}" python3 -c '
import importlib.metadata as m
for p in ("yt-dlp", "gallery-dl"):
    try:
        print("  %-11s %s" % (p, m.version(p)))
    except m.PackageNotFoundError:
        print("  %-11s -" % p)'
}

echo "::ct::progress 0/2 installing"
echo "Versions in use now:"
if [ -d "$overlay" ]; then versions "$overlay"; else versions; fi

python3 -m pip install "${args[@]}" 'yt-dlp[default]' gallery-dl

echo "::ct::progress 1/2 switching"
if [ -d "$overlay" ]; then
    mv -- "$overlay" "$old"
fi
mv -- "$new" "$overlay"
rm -rf -- "$old"
echo "::ct::progress 2/2 done"
echo "Versions in use from now on:"
versions "$overlay"
