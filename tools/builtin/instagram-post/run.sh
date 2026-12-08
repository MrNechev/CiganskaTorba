#!/usr/bin/env bash
# instagram-post - download single Instagram posts or reels with yt-dlp
# (port of the legacy yt-instagram function).
# Contract: see docs/writing-tools.md. Extra yt-dlp arguments arrive in "$@".
#
# Files keep yt-dlp's default Instagram name, "Video by <user> [<shortcode>].mp4",
# the same as the gallery-dl based Instagram tools.
set -euo pipefail
name=instagram-post

urls=()
while IFS= read -r u; do
    u=${u#"${u%%[![:space:]]*}"}
    u=${u%"${u##*[![:space:]]}"}
    [ -n "$u" ] && urls+=("${u%%\?*}")    # drop ?igsh=..., ?utm_source=...
done <<< "${CT_PARAM_URLS:-}"
if [ "${#urls[@]}" -eq 0 ]; then
    echo "$name: no URL given" >&2
    exit 2
fi

args=(
    --no-quiet --progress --newline
    -o '%(title)s [%(id)s].%(ext)s'
    --print 'after_move:::ct::file %(filepath)s'
    --user-agent "${CT_PARAM_USER_AGENT:-Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36}"
)
if [ -n "${CT_SECRET_INSTAGRAM_COOKIES:-}" ]; then
    args+=(--cookies "$CT_SECRET_INSTAGRAM_COOKIES")
fi
if [ -n "${CT_ARCHIVE_YTDLP:-}" ]; then
    args+=(--download-archive "$CT_ARCHIVE_YTDLP")
fi

echo "Downloading ${#urls[@]} URL(s) into ${CT_OUT_DIR:-$PWD}"
log=$(mktemp "${CT_WORK_DIR:-${TMPDIR:-/tmp}}/yt-dlp.XXXXXX")
trap 'rm -f "$log"' EXIT
status=0
yt-dlp "${args[@]}" "$@" -- "${urls[@]}" 2>&1 | tee "$log" || status=${PIPESTATUS[0]}

if [ "$status" -ne 0 ] && grep -qiE 'rate-limit reached|login required|too many requests|HTTP Error 429|checkpoint|challenge' "$log"; then
    echo "::ct::warn Instagram refused the request (rate limit or login). Wait a while, check the cookies, then Re-run."
    exit 75
fi
exit "$status"
