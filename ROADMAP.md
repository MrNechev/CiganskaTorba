# Roadmap

Ideas for after 1.0. Nothing here is promised or scheduled. Effort is a rough
guess: **S** is under a day, **M** is a few days, **L** is a milestone.

## Small changes that make a big difference

1. **One "paste a link" box (S).** A single input on the dashboard. Paste any
   URL and the app picks the tool: `instagram.com/p/…` goes to *Instagram
   post*, a YouTube playlist goes to *playlist → MP3*, anything else goes to
   *gallery-dl*. It opens the run form with the link filled in, so you don't
   have to know which tool to open first.
2. **"Doctor" check at startup and in Settings (S).** Check that each mount is
   writable, that `PUID`/`PGID` own `/config`, that `TZ` is set, that the
   secret key exists and that the toolbox works. Show the results as one
   checklist instead of a log line.
3. **Test the quickstart in CI (S).** On every PR, start the image with the
   real `deploy/.env.example` and compose file and log in. This would have
   caught the 1.0.0 `.env.example` bug before the release.
4. **Log and history cleanup (S).** Job logs are currently kept forever. Add
   a setting like "keep logs for 90 days or the last 200 jobs per tool".
5. **Disk space in the folder picker and run form (S).** Show free space, and
   refuse to start a run when it is below a threshold, so a long run doesn't
   stop halfway on a full disk.
6. **Send cookie expiry warnings to the webhook (S).** They only show on the
   dashboard today, so a scheduled run can fail at night before anyone sees
   the warning.
7. **Show progress in the browser tab (S).** Put "(42%) instagram-saved" in the
   tab title, and show a browser notification when a job finishes while the
   tab is open.
8. **"Copy as API call" on the run form (S).** A ready-made `curl` command with
   a token placeholder, so any run is easy to trigger from Home Assistant, iOS
   Shortcuts or a cron job on another machine.
9. **Command palette (S).** Ctrl+K to jump to any tool, job or library folder.
10. **One-click weekly downloader updates (S).** A ready-made schedule that
    updates yt-dlp and gallery-dl every week. Most "it stopped working"
    problems come from an outdated yt-dlp.

## Bigger features

1. **Subscriptions (M).** A "Follow" button on a profile, channel or playlist
   that combines a schedule, a library folder and a tool into one object. A
   Subscriptions page shows new items since the last check, when it last ran
   and any failures.
2. **Automatic resume after a rate limit (M).** The resume token is already
   captured when Instagram stops a run. Resume automatically after a cool-down
   that doubles each time (for example 2 h, 4 h, 8 h), instead of waiting for
   someone to click **Resume**.
3. **Phone app with "Share to CiganskaTorba" (M).** Make the UI a PWA with a
   share target, so a reel or video shared from the phone's share sheet is
   queued for download. This needs HTTPS, for example through Tailscale Serve
   (see [installation](docs/installation.md#reverse-proxies-and-tailscale-serve)).
4. **Browser extension (L).** A "Download this page" button, plus sending
   cookies to the app automatically whenever they change. This replaces the
   manual `push-cookies` step and avoids expired cookies.
   A first piece exists: the
   [Reddit post downloader](contrib/reddit-post-downloader/README.md) saves a
   post's media to the computer's Downloads folder.
5. **Library gallery (M).** Thumbnails, filters by source and account, opening
   a file, and a link to the job that downloaded it.
6. **Metadata that other apps can read (M).** Write the caption, author, post
   date and original URL into EXIF/XMP or sidecar files, so Immich shows the
   caption and the correct date, and Jellyfin shows proper titles.
7. **Built-in presets for other apps (S–M).**
   - Notifications: ntfy, Gotify, Discord and Telegram, with a priority per
     event, on top of the generic webhook.
   - Library rescans: Immich and Jellyfin after a successful run.
8. **Post-processing steps (L).** Let a tool chain steps: download, convert
   HEIC to JPG, tag, then move. Each step is a tool in the existing format, and
   the output of one step is the input of the next.
9. **Content-hash dedup (M).** Recognise the same file even when it was
   downloaded from different sources. Perceptual hashes, to catch reposts and
   re-encodes, could come later.
10. **Stats and monitoring (S–M).** Charts of items downloaded per week and of
    storage growth per folder, plus an optional Prometheus `/metrics` endpoint.
11. **Install tools from a URL (M).** Install a tool from a git repository or a
    gist, with an update check, so tools can be shared between users.

## Project quality

- **Browser tests in the repo.** Write Playwright end-to-end tests for login,
  running a tool, the manifest editor and schedules, and run them in CI.
- **Backup and restore.** A `ciganskatorba backup` command using SQLite
  `VACUUM INTO`, plus an export of tools, schedules and settings. Secrets stay
  encrypted or are left out.
- **"New version available" notice.** An opt-in check of GitHub releases for
  the app itself.

## Suggested order

1. Paste-a-link box
2. Quickstart test in CI
3. Subscriptions
4. Automatic resume after a rate limit
5. Share from phone

The first two are small and fix everyday friction and release safety. The last
three change what the app can do.
