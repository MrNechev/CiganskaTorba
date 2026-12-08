#!/usr/bin/env bash
# instagram-saved - download everything in your Instagram "Saved" list with
# gallery-dl (port of the legacy ig-saved script).
# Contract: see docs/writing-tools.md. Extra gallery-dl arguments arrive in "$@".
#
# File names, delays, retries and the stop-on-error rules live in
# gallery-dl.json next to this script.
set -euo pipefail
here=$(dirname "$(readlink -f "$0")")
name=instagram-saved
target="https://www.instagram.com/me/saved/"

cookies=${CT_SECRET_INSTAGRAM_COOKIES:-}
if [ -z "$cookies" ] || [ ! -r "$cookies" ]; then
    echo "$name: the instagram_cookies secret is not set" >&2
    exit 2
fi

args=(
    --config-ignore --config "$here/gallery-dl.json"
    --cookies "$cookies"
    --user-agent "${CT_PARAM_USER_AGENT:-Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36}"
    --destination "${CT_OUT_DIR:-$PWD}"
    --sleep-request "${CT_PARAM_REQUEST_DELAY:-8-15}"
    --Print 'after:::ct::file {_path}'
)
if [ -n "${CT_ARCHIVE_GDL:-}" ]; then
    args+=(--download-archive "$CT_ARCHIVE_GDL")
fi
if [ -n "${CT_PARAM_RESUME_CURSOR:-}" ]; then
    args+=(-o "cursor=$CT_PARAM_RESUME_CURSOR")
fi
if [ -n "${CT_PARAM_RANGE:-}" ]; then
    args+=(--range "$CT_PARAM_RANGE")
fi
if [ -n "${CT_PARAM_DRY_RUN:-}" ]; then
    args+=(--simulate)       # no files, so no per-file delay; API requests stay throttled
else
    args+=(--sleep "${CT_PARAM_FILE_DELAY:-3-8}")
fi

echo "Downloading $target into ${CT_OUT_DIR:-$PWD}"
status=0
gallery-dl "${args[@]}" "$@" -- "$target" || status=$?

case $status in
    0) ;;
    75)
        echo "::ct::warn Instagram stopped the download (rate limit or login challenge). Wait a while, check the cookies, then Resume."
        ;;
    4)
        # Only "Failed to download" errors (e.g. '410 Gone') get here: the
        # stop-on-error action ends the run on anything else.
        echo "::ct::warn Some files could not be downloaded (gone from Instagram?); see the log. Everything else finished."
        status=0
        ;;
esac
exit "$status"
