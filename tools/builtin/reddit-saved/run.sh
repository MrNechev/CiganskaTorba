#!/usr/bin/env bash
# reddit-saved - download the posts in your Reddit "Saved" list with gallery-dl.
# Contract: see docs/writing-tools.md. Extra gallery-dl arguments arrive in "$@".
#
# File names, archive format and stop rules live in gallery-dl.json next to
# this script (shared with reddit-post).
set -euo pipefail
here=$(dirname "$(readlink -f "$0")")
name=reddit-saved
ua=${CT_PARAM_USER_AGENT:-Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36}

cookies=${CT_SECRET_REDDIT_COOKIES:-}
if [ -z "$cookies" ] || [ ! -r "$cookies" ]; then
    echo "$name: the reddit_cookies secret is not set" >&2
    exit 2
fi

# The saved list lives at /user/<name>/saved. Take the name from the form, or
# ask Reddit who the cookies belong to.
user=${CT_PARAM_USERNAME:-}
user=${user//[[:space:]]/}
user=${user#@}
user=${user#/}
user=${user#u/}
user=${user#user/}
user=${user%/}
if [ -z "$user" ]; then
    user=$(curl -fsS --max-time 30 -b "$cookies" -A "$ua" https://www.reddit.com/api/me.json 2>/dev/null |
        jq -r '.data.name // empty' 2>/dev/null) || user=
    if [ -z "$user" ]; then
        echo "::ct::warn Could not tell which Reddit account the cookies belong to. Check the reddit_cookies secret (are you logged in?), or fill in Username."
        exit 75
    fi
    echo "Logged in as u/$user"
fi
if ! [[ $user =~ ^[A-Za-z0-9_-]{3,20}$ ]]; then
    echo "$name: '$user' is not a Reddit username" >&2
    exit 2
fi
target="https://www.reddit.com/user/$user/saved/"

args=(
    --config-ignore --config "$here/gallery-dl.json"
    --cookies "$cookies"
    --user-agent "$ua"
    --destination "${CT_OUT_DIR:-$PWD}"
    --Print 'after:::ct::file {_path}'
)
if [ -n "${CT_ARCHIVE_GDL:-}" ]; then
    args+=(--download-archive "$CT_ARCHIVE_GDL")
fi
if [ -n "${CT_PARAM_RANGE:-}" ]; then
    args+=(--range "$CT_PARAM_RANGE")
fi
if [ -n "${CT_PARAM_DRY_RUN:-}" ]; then
    args+=(--simulate)
fi

echo "Downloading $target into ${CT_OUT_DIR:-$PWD}"
status=0
gallery-dl "${args[@]}" "$@" -- "$target" || status=$?

case $status in
    0) ;;
    75)
        echo "::ct::warn Reddit refused the request (blocked, rate limit or not logged in). Check the reddit_cookies secret, wait a while, then Re-run: posts already downloaded are skipped."
        ;;
    *)
        # gallery-dl ORs these bits together: 4 = a file failed to download,
        # 8 = not found (e.g. a deleted imgur image). Anything else is a real error.
        if [ $((status & ~12)) -eq 0 ]; then
            echo "::ct::warn Some files could not be downloaded (deleted, or hosted on a site that is gone); see the log. Everything else finished."
            status=0
        fi
        ;;
esac
exit "$status"
