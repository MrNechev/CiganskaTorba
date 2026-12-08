#!/usr/bin/env bash
# Smoke tests for the built-in tools: each run.sh is executed with the
# CiganskaTorba environment and a fake downloader on PATH that records its
# arguments. Usage: tools/test/smoke.sh
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/bin"

for bin in yt-dlp gallery-dl; do
    cat > "$tmp/bin/$bin" <<'FAKE'
#!/usr/bin/env bash
# Fake downloader: record argv, one argument per line.
printf '%s\n' "$@" > "$FAKE_ARGS"
FAKE
    chmod +x "$tmp/bin/$bin"
done

fails=0
pass() { echo "ok   $1"; }
fail() { echo "FAIL $1"; fails=$((fails + 1)); }

# run <tool> <env...> -- <extra args...>: runs the tool, leaves argv in $tmp/args
run() {
    local tool=$1; shift
    local envs=()
    while [ $# -gt 0 ] && [ "$1" != "--" ]; do envs+=("$1"); shift; done
    [ "${1:-}" = "--" ] && shift
    local out="$tmp/out/$tool"
    mkdir -p "$out"
    : > "$tmp/args"
    (cd "$out" && env -i PATH="$tmp/bin:/usr/bin:/bin" HOME="$tmp" FAKE_ARGS="$tmp/args" \
        CT_OUT_DIR="$out" CT_WORK_DIR="$tmp" CT_JOB_ID=1 CT_TOOL="$tool" "${envs[@]}" \
        "$root/tools/builtin/$tool/run.sh" "$@") > "$tmp/stdout" 2>&1
}

has() { grep -qxF -- "$1" "$tmp/args"; }
# has_seq a b: "a" immediately followed by "b"
has_seq() { awk -v a="$1" -v b="$2" 'prev == a && $0 == b { found = 1 } { prev = $0 } END { exit !found }' "$tmp/args"; }

# --- youtube-video ------------------------------------------------------------
run youtube-video CT_PARAM_URLS=$'https://youtu.be/dQw4w9WgXcQ\n\n  https://www.youtube.com/watch?v=aaaaaaaaaaa  ' \
    CT_PARAM_PRESET=1080 CT_PARAM_EMBED_METADATA=1 CT_ARCHIVE_YTDLP=/tmp/a.txt CT_SECRET_YOUTUBE_COOKIES=/tmp/c.txt \
    -- --limit-rate 5M
if has_seq -o '%(title)s [%(id)s].%(ext)s' && has_seq -f 'bv*[height<=1080]+ba/b[height<=1080]' &&
   has_seq --download-archive /tmp/a.txt && has_seq --cookies /tmp/c.txt && has --no-playlist &&
   has --embed-metadata && has_seq --limit-rate 5M && has_seq -- https://youtu.be/dQw4w9WgXcQ &&
   has https://www.youtube.com/watch?v=aaaaaaaaaaa && [ "$(tail -n1 "$tmp/args")" = "https://www.youtube.com/watch?v=aaaaaaaaaaa" ]; then
    pass "youtube-video: 1080 preset, archive, cookies, extra args, URL trimming"
else
    fail "youtube-video: args"; cat "$tmp/args"
fi

run youtube-video CT_PARAM_URLS=https://youtu.be/dQw4w9WgXcQ CT_PARAM_PRESET=mp3 CT_PARAM_PLAYLIST=1
if has -x && has_seq --audio-format mp3 && has --yes-playlist && ! has --download-archive && ! has --cookies; then
    pass "youtube-video: mp3 preset, playlist, no archive/cookies when unset"
else
    fail "youtube-video: mp3"; cat "$tmp/args"
fi

if ! run youtube-video CT_PARAM_URLS=; then
    pass "youtube-video: fails without URLs"
else
    fail "youtube-video: accepted empty URLs"
fi

# --- youtube-playlist-audio --------------------------------------------------------
run youtube-playlist-audio CT_PARAM_URLS='https://www.youtube.com/playlist?list=PL1' CT_ARCHIVE_YTDLP=/tmp/a.txt
if has_seq -o '%(playlist)s/%(title)s [%(id)s].%(ext)s' && has_seq --audio-format mp3 && has --yes-playlist &&
   has -i && has --embed-thumbnail && has --add-metadata && has_seq --download-archive /tmp/a.txt; then
    pass "youtube-playlist-audio: legacy yt-playlist options + new template with [id]"
else
    fail "youtube-playlist-audio: args"; cat "$tmp/args"
fi

# --- gallery-dl ----------------------------------------------------------------------
run gallery-dl CT_PARAM_URLS=$'https://www.reddit.com/r/pics/\nhttps://imgur.com/a/x' CT_PARAM_FLAT=1 \
    CT_PARAM_DRY_RUN=1 CT_SECRET_GALLERY_DL_COOKIES=/tmp/c.txt -- --range 1-5
if has_seq --destination "$tmp/out/gallery-dl" && has_seq -o 'directory=[]' && has --simulate &&
   has_seq --cookies /tmp/c.txt && has cookies-update=false && has_seq --range 1-5 &&
   has_seq --Print 'after:::ct::file {_path}' && has https://imgur.com/a/x; then
    pass "gallery-dl: flat, dry run, cookies, extra args"
else
    fail "gallery-dl: args"; cat "$tmp/args"
fi

run gallery-dl CT_PARAM_URLS=https://www.reddit.com/r/pics/
if ! has 'directory=[]' && ! has --simulate && ! has --cookies; then
    pass "gallery-dl: defaults"
else
    fail "gallery-dl: defaults"; cat "$tmp/args"
fi

if [ "$fails" -gt 0 ]; then
    echo "$fails smoke test(s) failed"
    exit 1
fi
echo "all smoke tests passed"
