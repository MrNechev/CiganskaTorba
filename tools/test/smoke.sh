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
# Fake downloader: record argv, one argument per line; optionally print
# $FAKE_STDOUT and exit with $FAKE_EXIT.
printf '%s\n' "$@" > "$FAKE_ARGS"
if [ -n "${FAKE_STDOUT:-}" ]; then printf '%s\n' "$FAKE_STDOUT"; fi
exit "${FAKE_EXIT:-0}"
FAKE
    chmod +x "$tmp/bin/$bin"
done

# Fake curl for reddit-saved's "who am I" lookup: prints $FAKE_CURL, fails if unset.
cat > "$tmp/bin/curl" <<'FAKE'
#!/usr/bin/env bash
[ -n "${FAKE_CURL:-}" ] || exit 22
printf '%s\n' "$FAKE_CURL"
FAKE
chmod +x "$tmp/bin/curl"

fails=0
pass() { echo "ok   $1"; }
fail() { echo "FAIL $1"; fails=$((fails + 1)); }

# run <tool> <env...> -- <extra args...>: runs the tool, leaves argv in
# $tmp/args, output in $tmp/stdout and the exit status in $status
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
        "$root/tools/builtin/$tool/run.sh" "$@") > "$tmp/stdout" 2>&1 && status=0 || status=$?
    return "$status"
}

has() { grep -qxF -- "$1" "$tmp/args"; }
# has_seq a b: "a" immediately followed by "b"
has_seq() { awk -v a="$1" -v b="$2" 'prev == a && $0 == b { found = 1 } { prev = $0 } END { exit !found }' "$tmp/args"; }

# --- reddit-saved / reddit-post ---------------------------------------------------------
rdc=CT_SECRET_REDDIT_COOKIES=/dev/null
run reddit-saved "$rdc" CT_PARAM_USERNAME=' u/Some_User-1/ ' CT_ARCHIVE_GDL=/tmp/a.sqlite3 -- --verbose
if [ "$status" -eq 0 ] && has_seq --config-ignore --config && has "$root/tools/builtin/reddit-saved/gallery-dl.json" &&
   has_seq --cookies /dev/null && has_seq --destination "$tmp/out/reddit-saved" &&
   has_seq --download-archive /tmp/a.sqlite3 && has_seq --Print 'after:::ct::file {_path}' &&
   has_seq -- https://www.reddit.com/user/Some_User-1/saved/ && has --verbose && ! has --simulate; then
    pass "reddit-saved: config, cookies, archive, saved URL from the username"
else
    fail "reddit-saved: args (status $status)"; cat "$tmp/args" "$tmp/stdout"
fi

run reddit-saved "$rdc" FAKE_CURL='{"kind": "t2", "data": {"name": "cookie_owner"}}' CT_PARAM_DRY_RUN=1 CT_PARAM_RANGE=1-5
if [ "$status" -eq 0 ] && has_seq -- https://www.reddit.com/user/cookie_owner/saved/ && has --simulate &&
   has_seq --range 1-5 && grep -q 'Logged in as u/cookie_owner' "$tmp/stdout"; then
    pass "reddit-saved: username from the cookies, dry run, range"
else
    fail "reddit-saved: username lookup (status $status)"; cat "$tmp/args" "$tmp/stdout"
fi

run reddit-saved "$rdc" FAKE_CURL='{}' || true
if [ "$status" -eq 75 ] && grep -q 'Could not tell which Reddit account' "$tmp/stdout" && [ ! -s "$tmp/args" ]; then
    pass "reddit-saved: logged-out cookies -> exit 75 before downloading"
else
    fail "reddit-saved: logged-out cookies (status $status)"; cat "$tmp/stdout"
fi

if ! run reddit-saved CT_PARAM_USERNAME=someone && [ "$status" -eq 2 ]; then
    pass "reddit-saved: refuses to run without cookies"
else
    fail "reddit-saved: ran without cookies (status $status)"
fi

if ! run reddit-saved "$rdc" CT_PARAM_USERNAME='a/../b' && [ "$status" -eq 2 ] && [ ! -s "$tmp/args" ]; then
    pass "reddit-saved: rejects a bad username"
else
    fail "reddit-saved: bad username (status $status)"; cat "$tmp/args"
fi

for exit_code in 4 8 12; do
    run reddit-saved "$rdc" CT_PARAM_USERNAME=someone FAKE_EXIT=$exit_code || true
    if [ "$status" -eq 0 ] && grep -q 'Some files could not be downloaded' "$tmp/stdout"; then
        pass "reddit-saved: gallery-dl exit $exit_code (missing files) -> warning, exit 0"
    else
        fail "reddit-saved: exit $exit_code (status $status)"; cat "$tmp/stdout"
    fi
done

for exit_code in 1 16 75; do
    run reddit-saved "$rdc" CT_PARAM_USERNAME=someone FAKE_EXIT=$exit_code || true
    if [ "$status" -eq "$exit_code" ]; then
        pass "reddit-saved: gallery-dl exit $exit_code is passed on"
    else
        fail "reddit-saved: exit $exit_code (status $status)"; cat "$tmp/stdout"
    fi
done

run reddit-post "$rdc" CT_ARCHIVE_GDL=/tmp/a.sqlite3 \
    CT_PARAM_URLS=$'https://www.reddit.com/r/pics/comments/1h2k3jx/sunset/?utm_source=share\n\n https://www.reddit.com/r/pics/s/AbCdEfGhIj '
if [ "$status" -eq 0 ] && has "$root/tools/builtin/reddit-post/gallery-dl.json" && has_seq --cookies /dev/null &&
   has_seq --download-archive /tmp/a.sqlite3 &&
   has_seq -- 'https://www.reddit.com/r/pics/comments/1h2k3jx/sunset/?utm_source=share' &&
   has https://www.reddit.com/r/pics/s/AbCdEfGhIj; then
    pass "reddit-post: config, cookies, archive, URLs trimmed"
else
    fail "reddit-post: args (status $status)"; cat "$tmp/args"
fi

if ! run reddit-post CT_PARAM_URLS=https://redd.it/1h2k3jx && [ "$status" -eq 2 ]; then
    pass "reddit-post: refuses to run without cookies"
else
    fail "reddit-post: ran without cookies (status $status)"
fi

run reddit-post "$rdc" CT_PARAM_URLS=https://redd.it/1h2k3jx FAKE_EXIT=8 || true
if [ "$status" -eq 8 ]; then
    pass "reddit-post: a missing post fails the job"
else
    fail "reddit-post: exit 8 (status $status)"
fi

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

# --- instagram-saved / instagram-profile ------------------------------------------
igc=CT_SECRET_INSTAGRAM_COOKIES=/dev/null
run instagram-saved "$igc" CT_PARAM_FILE_DELAY=3-8 CT_PARAM_REQUEST_DELAY=8-15 CT_ARCHIVE_GDL=/tmp/a.sqlite3 -- --verbose
if has_seq --config-ignore --config && has "$root/tools/builtin/instagram-saved/gallery-dl.json" &&
   has_seq --cookies /dev/null && has_seq --destination "$tmp/out/instagram-saved" && has_seq --sleep 3-8 &&
   has_seq --sleep-request 8-15 && has_seq --download-archive /tmp/a.sqlite3 && has --verbose &&
   has_seq --Print 'after:::ct::file {_path}' && has_seq -- https://www.instagram.com/me/saved/ &&
   ! has --simulate && ! has --range && ! grep -q '^cursor=' "$tmp/args"; then
    pass "instagram-saved: config, cookies, delays, archive, saved URL"
else
    fail "instagram-saved: args"; cat "$tmp/args"
fi

run instagram-saved "$igc" CT_PARAM_DRY_RUN=1 CT_PARAM_RANGE=1-5 CT_PARAM_RESUME_CURSOR=QVFEabc123
if has --simulate && has_seq --range 1-5 && has_seq -o cursor=QVFEabc123 && ! has --download-archive && ! has --sleep &&
   has --sleep-request; then
    pass "instagram-saved: dry run (no file delay), range, resume cursor"
else
    fail "instagram-saved: dry run/resume"; cat "$tmp/args"
fi

if ! run instagram-saved && [ "$status" -eq 2 ]; then
    pass "instagram-saved: refuses to run without cookies"
else
    fail "instagram-saved: ran without cookies (status $status)"
fi

run instagram-saved "$igc" FAKE_EXIT=75 FAKE_STDOUT="Use '-o cursor=QVFExyz' to continue downloading from the current position" || true
if [ "$status" -eq 75 ] && grep -q '::ct::warn' "$tmp/stdout" && grep -q "cursor=QVFExyz" "$tmp/stdout"; then
    pass "instagram-saved: rate limit -> exit 75 with cursor in the log"
else
    fail "instagram-saved: exit 75 (status $status)"; cat "$tmp/stdout"
fi

run instagram-saved "$igc" FAKE_EXIT=4 || true
if [ "$status" -eq 0 ] && grep -q 'could not be downloaded' "$tmp/stdout"; then
    pass "instagram-saved: failed single files -> warning, exit 0"
else
    fail "instagram-saved: exit 4 handling (status $status)"; cat "$tmp/stdout"
fi

run instagram-saved "$igc" FAKE_EXIT=1 || true
if [ "$status" -eq 1 ]; then
    pass "instagram-saved: other errors fail"
else
    fail "instagram-saved: exit 1 (status $status)"
fi

for input in natgeo @natgeo ' https://www.instagram.com/natgeo/?igsh=MWx0 ' instagram.com/natgeo; do
    run instagram-profile "$igc" CT_PARAM_USER="$input" CT_PARAM_INCLUDE=posts,reels,stories
    if [ "$status" -eq 0 ] && has_seq -- https://www.instagram.com/natgeo/ && has_seq -o include=posts,reels,stories &&
       has "$root/tools/builtin/instagram-profile/gallery-dl.json"; then
        pass "instagram-profile: '$input'"
    else
        fail "instagram-profile: '$input' (status $status)"; cat "$tmp/args" "$tmp/stdout"
    fi
done
for bad in 'https://www.instagram.com/p/DQx7abcDEF/' 'not a user!' ''; do
    if ! run instagram-profile "$igc" CT_PARAM_USER="$bad" && [ "$status" -eq 2 ]; then
        pass "instagram-profile: rejects '$bad'"
    else
        fail "instagram-profile: accepted '$bad' (status $status)"; cat "$tmp/args"
    fi
done
run instagram-profile "$igc" CT_PARAM_USER=natgeo
if has_seq -o include=posts,reels; then
    pass "instagram-profile: posts and reels by default"
else
    fail "instagram-profile: default include"; cat "$tmp/args"
fi

# --- instagram-post --------------------------------------------------------------------------
run instagram-post "$igc" CT_ARCHIVE_YTDLP=/tmp/a.txt \
    CT_PARAM_URLS=$'https://www.instagram.com/reel/C-x_9AbcDe1/?utm_source=ig_web\n\n https://www.instagram.com/p/DQx7abcDEF/?igsh=MWx0 '
if has_seq -o '%(title)s [%(id)s].%(ext)s' && has_seq --cookies /dev/null && has_seq --download-archive /tmp/a.txt &&
   has_seq -- https://www.instagram.com/reel/C-x_9AbcDe1/ && has https://www.instagram.com/p/DQx7abcDEF/ &&
   has_seq --print 'after_move:::ct::file %(filepath)s' && ! grep -q 'igsh\|utm_source' "$tmp/args"; then
    pass "instagram-post: yt-dlp default name, query strings stripped"
else
    fail "instagram-post: args"; cat "$tmp/args"
fi

run instagram-post "$igc" CT_PARAM_URLS=https://www.instagram.com/p/DQx7abcDEF/ FAKE_EXIT=1 \
    FAKE_STDOUT='ERROR: [Instagram] DQx7abcDEF: Requested content is not available, rate-limit reached or login required' || true
if [ "$status" -eq 75 ]; then
    pass "instagram-post: rate limit / login -> exit 75"
else
    fail "instagram-post: exit 75 (status $status)"; cat "$tmp/stdout"
fi

run instagram-post "$igc" CT_PARAM_URLS=https://www.instagram.com/p/DQx7abcDEF/ FAKE_EXIT=1 FAKE_STDOUT='ERROR: Unsupported URL' || true
if [ "$status" -eq 1 ]; then
    pass "instagram-post: other errors fail"
else
    fail "instagram-post: exit 1 (status $status)"
fi

# --- toolbox-update --------------------------------------------------------------------------
# A fake python3: "-m pip install ... --target DIR" records argv and fills DIR;
# anything else (the version listing) prints a line.
mkdir -p "$tmp/pybin"
cat > "$tmp/pybin/python3" <<'FAKE'
#!/usr/bin/env bash
if [ "${1:-}" = "-m" ]; then
    printf '%s\n' "$@" > "$FAKE_ARGS"
    if [ "${FAKE_EXIT:-0}" != 0 ]; then echo "ERROR: no network" >&2; exit "$FAKE_EXIT"; fi
    prev="" target=""
    for a in "$@"; do [ "$prev" = "--target" ] && target=$a; prev=$a; done
    mkdir -p "$target/yt_dlp-2099.1.1.dist-info"
    echo new > "$target/marker"
    exit 0
fi
echo "  yt-dlp      (fake)"
FAKE
chmod +x "$tmp/pybin/python3"
ov="$tmp/cfg/toolbox-overlay"
mkdir -p "$ov" && echo old > "$ov/marker"
tbpath="PATH=$tmp/pybin:$tmp/bin:/usr/bin:/bin"

run toolbox-update "$tbpath" CT_TOOLBOX_OVERLAY="$ov" || true
if [ "$status" -eq 0 ] && [ "$(cat "$ov/marker")" = new ] && [ ! -e "$ov.new" ] && [ ! -e "$ov.old" ] &&
   has_seq --target "$ov.new" && has 'yt-dlp[default]' && has gallery-dl && has --upgrade && ! has --pre; then
    pass "toolbox-update: installs into a new folder and swaps it in"
else
    fail "toolbox-update: swap (status $status)"; cat "$tmp/args" "$tmp/stdout"
fi

echo old > "$ov/marker"
run toolbox-update "$tbpath" CT_TOOLBOX_OVERLAY="$ov" CT_PARAM_PRE=1 FAKE_EXIT=1 || true
if [ "$status" -ne 0 ] && [ "$(cat "$ov/marker")" = old ] && [ ! -e "$ov.new" ] && has --pre; then
    pass "toolbox-update: a failed install keeps the current overlay; --pre"
else
    fail "toolbox-update: failure handling (status $status)"; cat "$tmp/stdout"
fi

run toolbox-update "$tbpath" CT_TOOLBOX_OVERLAY=/etc || true
if [ "$status" -eq 2 ]; then
    pass "toolbox-update: refuses an unexpected overlay path"
else
    fail "toolbox-update: path check (status $status)"
fi

if [ "$fails" -gt 0 ]; then
    echo "$fails smoke test(s) failed"
    exit 1
fi
echo "all smoke tests passed"
