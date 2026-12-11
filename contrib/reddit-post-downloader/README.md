# Reddit post downloader

A tiny browser extension: open a Reddit post, click its toolbar button, and
every image, GIF and video of the post is saved to `Downloads/Reddit/`. No more
saving a 20-picture gallery one file at a time.

It runs in **your own browser**, on the post you are looking at. CiganskaTorba
has no server-side Reddit tool because Reddit blocks programs on servers (see
[built-in tools](../../docs/built-in-tools.md#reddit)).

Works in Chromium-based browsers: Vivaldi, Chrome, Chromium, Brave, Edge, Opera.

## Install

1. Get this folder onto the computer with the browser, for example:

   ```sh
   curl -fsSL https://github.com/MrNechev/CiganskaTorba/archive/refs/heads/main.tar.gz |
       tar -xz --strip-components=2 -C ~/Downloads CiganskaTorba-main/contrib/reddit-post-downloader
   ```

   This creates `~/Downloads/reddit-post-downloader`. A Flatpak browser may only
   be allowed to read some folders, such as Downloads, so keep it there.
2. Open `chrome://extensions` (`vivaldi://extensions` in Vivaldi) and switch on
   **Developer mode**.
3. Click **Load unpacked** and choose the `reddit-post-downloader` folder.
4. Pin **Reddit post downloader** next to the address bar (puzzle-piece icon).

To update, replace the folder's files and click the reload arrow on the
extension's card.

## Use

Open a post (an address with `/comments/` in it, on www or old.reddit.com) and
click the button. The badge counts the files and turns green when every
download has started, or red with a message if there is nothing to download.

Files are named like the other CiganskaTorba tools:

```
<post title> [<id>].jpg
<post title> [<id>] (2).jpg     ← 2nd, 3rd, ... item of a gallery
```

- Gallery items keep the gallery's order. Images are saved at full size,
  GIFs as the original `.gif` (or `.mp4` when Reddit has no GIF).
- Crossposts save the media of the original post.
- Direct `i.imgur.com` links are saved too (`.gifv` as `.mp4`).
- **Videos are saved without sound**: Reddit keeps the sound in a separate file,
  and joining the two needs ffmpeg.
- Posts that link to other sites (redgifs, YouTube, articles) and text posts
  show a message instead.
- If your browser asks where to save each file, turn off "Ask where to save each
  file" in its download settings.

## How it works

Clicking the button reads the post's details from Reddit in the open tab
(`/comments/<id>/.json`, the same data the Reddit page uses) with your normal
login, then hands each media URL to the browser's download manager. Nothing is
sent anywhere else, and it only runs when you click it (`activeTab`).

Tests: `node --test tools/test/` (they run in CI).
