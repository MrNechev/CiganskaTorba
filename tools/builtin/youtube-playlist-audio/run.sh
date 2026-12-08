#!/usr/bin/env bash
# youtube-playlist-audio - download playlists as MP3 (port of the yt-playlist alias).
set -euo pipefail

mapfile -t urls < <(printf '%s\n' "${CT_PARAM_URLS:-}" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//' -e '/^$/d')
if [ "${#urls[@]}" -eq 0 ]; then
    echo "youtube-playlist-audio: no URL given" >&2
    exit 2
fi

args=(
    --no-quiet --progress --newline
    -x --audio-format mp3
    --yes-playlist -i
    --embed-thumbnail --add-metadata
    -o '%(playlist)s/%(title)s [%(id)s].%(ext)s'
    --print 'after_move:::ct::file %(filepath)s'
)
if [ -n "${CT_ARCHIVE_YTDLP:-}" ]; then
    args+=(--download-archive "$CT_ARCHIVE_YTDLP")
fi
if [ -n "${CT_SECRET_YOUTUBE_COOKIES:-}" ]; then
    args+=(--cookies "$CT_SECRET_YOUTUBE_COOKIES")
fi

echo "Downloading ${#urls[@]} playlist(s) into ${CT_OUT_DIR:-$PWD}"
exec yt-dlp "${args[@]}" "$@" -- "${urls[@]}"
