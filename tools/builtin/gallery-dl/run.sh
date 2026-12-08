#!/usr/bin/env bash
# gallery-dl - generic gallery-dl wrapper (port of the gallery-dl alias).
set -euo pipefail

mapfile -t urls < <(printf '%s\n' "${CT_PARAM_URLS:-}" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//' -e '/^$/d')
if [ "${#urls[@]}" -eq 0 ]; then
    echo "gallery-dl: no URL given" >&2
    exit 2
fi

args=(--destination "${CT_OUT_DIR:-$PWD}" --Print 'after:::ct::file {_path}')
if [ -n "${CT_PARAM_FLAT:-}" ]; then
    args+=(-o 'directory=[]')
fi
if [ -n "${CT_PARAM_DRY_RUN:-}" ]; then
    args+=(--simulate)
fi
if [ -n "${CT_SECRET_GALLERY_DL_COOKIES:-}" ]; then
    args+=(--cookies "$CT_SECRET_GALLERY_DL_COOKIES" -o cookies-update=false)
fi

echo "Downloading ${#urls[@]} URL(s) into ${CT_OUT_DIR:-$PWD}"
exec gallery-dl "${args[@]}" "$@" -- "${urls[@]}"
