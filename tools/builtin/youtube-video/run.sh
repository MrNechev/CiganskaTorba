#!/usr/bin/env bash
# youtube-video - download videos or audio with yt-dlp.
# Contract: see docs/writing-tools.md. Extra arguments arrive in "$@".
set -euo pipefail

mapfile -t urls < <(printf '%s\n' "${CT_PARAM_URLS:-}" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//' -e '/^$/d')
if [ "${#urls[@]}" -eq 0 ]; then
    echo "youtube-video: no URL given" >&2
    exit 2
fi

args=(
    --no-quiet --progress --newline
    -o '%(title)s [%(id)s].%(ext)s'
    --print 'after_move:::ct::file %(filepath)s'
)

case "${CT_PARAM_PRESET:-best}" in
    best) args+=(-f 'bv*+ba/b') ;;
    1080) args+=(-f 'bv*[height<=1080]+ba/b[height<=1080]') ;;
    mp3)  args+=(-x --audio-format mp3 --audio-quality 0) ;;
    *)    echo "youtube-video: unknown preset ${CT_PARAM_PRESET}" >&2; exit 2 ;;
esac

if [ -n "${CT_PARAM_PLAYLIST:-}" ]; then
    args+=(--yes-playlist)
else
    args+=(--no-playlist)
fi
if [ -n "${CT_PARAM_EMBED_METADATA:-}" ]; then
    args+=(--embed-metadata --embed-thumbnail)
fi
if [ -n "${CT_ARCHIVE_YTDLP:-}" ]; then
    args+=(--download-archive "$CT_ARCHIVE_YTDLP")
fi
if [ -n "${CT_SECRET_YOUTUBE_COOKIES:-}" ]; then
    args+=(--cookies "$CT_SECRET_YOUTUBE_COOKIES")
fi

echo "Downloading ${#urls[@]} URL(s) into ${CT_OUT_DIR:-$PWD}"
exec yt-dlp "${args[@]}" "$@" -- "${urls[@]}"
