#!/usr/bin/env bash
# reddit-post - download single Reddit posts (images, galleries, videos and
# linked imgur/redgifs media) by URL with gallery-dl.
# Contract: see docs/writing-tools.md. Extra gallery-dl arguments arrive in "$@".
#
# File names, archive format and stop rules live in gallery-dl.json next to
# this script (shared with reddit-saved).
set -euo pipefail
here=$(dirname "$(readlink -f "$0")")
name=reddit-post

mapfile -t urls < <(printf '%s\n' "${CT_PARAM_URLS:-}" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//' -e '/^$/d')
if [ "${#urls[@]}" -eq 0 ]; then
    echo "$name: no URL given" >&2
    exit 2
fi

cookies=${CT_SECRET_REDDIT_COOKIES:-}
if [ -z "$cookies" ] || [ ! -r "$cookies" ]; then
    echo "$name: the reddit_cookies secret is not set" >&2
    exit 2
fi

args=(
    --config-ignore --config "$here/gallery-dl.json"
    --cookies "$cookies"
    --user-agent "${CT_PARAM_USER_AGENT:-Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36}"
    --destination "${CT_OUT_DIR:-$PWD}"
    --Print 'after:::ct::file {_path}'
)
if [ -n "${CT_ARCHIVE_GDL:-}" ]; then
    args+=(--download-archive "$CT_ARCHIVE_GDL")
fi
if [ -n "${CT_PARAM_DRY_RUN:-}" ]; then
    args+=(--simulate)
fi

echo "Downloading ${#urls[@]} URL(s) into ${CT_OUT_DIR:-$PWD}"
status=0
gallery-dl "${args[@]}" "$@" -- "${urls[@]}" || status=$?

case $status in
    0) ;;
    75)
        echo "::ct::warn Reddit refused the request (blocked, rate limit or not logged in). Check the reddit_cookies secret, wait a while, then Re-run."
        ;;
esac
exit "$status"
