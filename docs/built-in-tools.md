# Built-in tools

These tools ship in the image under `/app/tools`. Each is an ordinary tool
folder (`tool.yaml` + `run.sh`), so they also serve as examples for
[writing your own](writing-tools.md).

| Tool | Downloader | Output |
|---|---|---|
| **Instagram saved** (`instagram-saved`) | gallery-dl | everything in your "Saved" list, flat in the chosen folder |
| **Instagram profile** (`instagram-profile`) | gallery-dl | posts and reels (optionally stories, highlights) of one profile, in `<folder>/<username>/` |
| **Instagram post** (`instagram-post`) | yt-dlp | single posts or reels (videos) by URL |
| **Reddit saved** (`reddit-saved`) | gallery-dl | everything in your Reddit "Saved" list, flat in the chosen folder |
| **Reddit post** (`reddit-post`) | gallery-dl | single posts by URL, including the app's share links |
| **YouTube video** (`youtube-video`) | yt-dlp | videos (best, ≤1080p) or MP3 audio |
| **YouTube playlist → MP3** (`youtube-playlist-audio`) | yt-dlp | `<folder>/<playlist>/<title> [<id>].mp3`, with cover art and tags |
| **gallery-dl** (`gallery-dl`) | gallery-dl | anything gallery-dl supports (Imgur, DeviantArt, ...) |
| **Update downloaders** (`toolbox-update`) | pip | newer yt-dlp and gallery-dl in `/config/toolbox-overlay` (see [configuration](configuration.md#toolbox-overlay)) |

## Instagram

All three tools need the `instagram_cookies` secret: your browser cookies for
instagram.com. See [Secrets and cookies](secrets-and-cookies.md). They share the
`instagram` lane, so only one of them talks to Instagram at a time.

### File names

```
Video by <user> [<shortcode>].mp4
Photo by <user> [<shortcode>].jpg
Photo by <user> [<shortcode>] (2).jpg     ← 2nd, 3rd, ... item of a carousel
```

The shortcode is the post ID: `https://www.instagram.com/p/<shortcode>/`. These
are the names the legacy `ig-saved` / `ig-profile` scripts and yt-dlp use, so
existing collections are recognised by the [library](library-and-dedup.md).

The gallery-dl options live in `gallery-dl.json` next to each script: file
name, archive format, retries and stop rules. The filename f-string renders
correctly when gallery-dl leaves out the carousel index (`num`), which it does
for single posts on some API paths. This is covered by
`tools/test/test_gallery_dl_config.py`, which runs against the pinned gallery-dl
version.

### Being gentle with Instagram

- Delays: 3–8 s before each file and 8–15 s between API requests. You can
  change both under "Advanced".
- A Chrome-like User-Agent, because Instagram may serve lower-quality videos to
  other browsers. Ideally use the User-Agent of the browser the cookies came
  from.
- **Stop at the first problem.** These map to exit code 75, so the job is
  marked **stopped (resumable)**:
  - a rate limit (`429 Too Many Requests`, "Please wait a few minutes")
  - a login or challenge redirect, a checkpoint, `401`
  - missing or rejected credentials

  Any other error stops the job as **failed**. A single file that no longer
  exists on Instagram (for example `410 Gone`) is skipped with a warning, and
  the rest of the run continues.

### Resume

`instagram-saved` and `instagram-profile` page through Instagram's API. When
they stop early, gallery-dl prints the position it reached:

```
Use '-o cursor=QVFE…' to continue downloading from the current position
```

The job page then shows **Resume**. It starts a new job that continues from that
page. Files that are already in the folder are skipped by name, so nothing is
downloaded twice.

gallery-dl only prints this line if the job's status is non-zero when the run
ends. With a plain `exit` action (as in the legacy scripts) the status is still
0 at that point, so no cursor is printed. The stop rules therefore set the
status first (`["status |= 1", "exit 75"]`). This was checked against a real
account: a run stopped on page 2, and Resume continued with the next 50 posts,
none of them repeated.

### Instagram post

`instagram-post` uses yt-dlp, which only downloads videos. Query strings such as
`?igsh=…` are removed from the URLs. Use **Instagram profile** or **gallery-dl**
for photo posts and carousels.

## Reddit

Both tools need the `reddit_cookies` secret: your browser cookies for
reddit.com, from a browser where you are logged in. Get them the same way as
the Instagram cookies, with `--domain reddit.com`; see
[Secrets and cookies](secrets-and-cookies.md). Reddit blocks anonymous requests
from most servers ("You've been blocked by network security"), so even public
posts need the cookies. The tools share the `reddit` lane.

Each post becomes its images, gallery items, video (with sound, merged by
ffmpeg) or the media it links to on imgur, redgifs and other sites gallery-dl
supports. Text posts, saved comments and links to articles have nothing to
download and are skipped. YouTube links are skipped too; use the YouTube
tools for those.

### File names

```
<post title> [<id>].jpg
<post title> [<id>] (2).jpg     ← 2nd, 3rd, ... item of a gallery
```

The id is the post ID from `https://www.reddit.com/comments/<id>/`, and titles
are cut to 150 characters. Media from a linked site is named after the Reddit
post, so it is recognised by the [library](library-and-dedup.md) like the rest.
A direct `i.redd.it` image link keeps its own file name.

### Reddit saved

- The saved list is read from `https://www.reddit.com/user/<you>/saved/`.
  Leave **Username** empty and the tool asks Reddit which account the cookies
  belong to.
- Reddit only lists your **1000 most recently saved** posts. Older saves can't
  be reached through the list.
- Run it again, or schedule it, to fetch new saves. Posts that are already in
  the folder are skipped (see [dedup](library-and-dedup.md)), so a re-run only
  pages through the list.
- If Reddit blocks the request, rate-limits it or the cookies are logged out,
  the job stops as **stopped** (exit 75). Check the cookies and run it again.
  A file that can't be downloaded (for example a deleted imgur image) is
  logged with a warning and the rest of the run continues.

### Reddit post

Paste one or more links, one per line: post links, `redd.it` short links,
gallery links and the **Share** links from the Reddit app
(`reddit.com/r/<sub>/s/…`). Unlike **Reddit saved**, a post that can't be
downloaded fails the job, so you notice.

## YouTube

`youtube_cookies` is optional. You only need it for age-restricted, members-only
or private videos.

- **YouTube video**: presets for best quality, up to 1080p, or audio only
  (MP3). It can embed metadata and the thumbnail, and download whole playlists
  if you tick the box. Files are named `<title> [<id>].<ext>`.
- **YouTube playlist → MP3**: like the legacy `yt-playlist` alias, with one
  change: the video ID is now part of the name
  (`<playlist>/<title> [<id>].mp3`), so files can be recognised. Folders made
  with the old template (no ID) are recognised through their `archive.txt`
  when you adopt them (see [Library and dedup](library-and-dedup.md)).

## gallery-dl

URLs in, files out, with gallery-dl's usual `<site>/<user>/` folders. Tick
**Flat** to put everything directly in the output folder. The optional
`gallery_dl_cookies` secret is passed with `--cookies`.

## Update downloaders

Installs the latest yt-dlp and gallery-dl with pip into the toolbox overlay
and swaps it in once the install has succeeded. It's usually started from
**Settings → Toolbox**, but it is an ordinary tool, so it can also be
scheduled. Its only option, **Include pre-releases**, gets yt-dlp's nightly
builds. Details: [configuration](configuration.md#toolbox-overlay).

## Changing a built-in tool

Built-in tools are read-only. **Fork** one on its page to get an editable copy
with the same script and helper files (see
[writing tools](writing-tools.md#editing-and-forking-tools)). The copy keeps the
lane and library rules, so it shares rate limits and already-downloaded items
with the original.

