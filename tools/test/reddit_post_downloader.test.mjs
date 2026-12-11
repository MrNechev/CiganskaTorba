// Tests for contrib/reddit-post-downloader: which files the extension picks
// from a Reddit post, and the file names it saves them under.
// Run: node --test tools/test/
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { test } from "node:test";
import vm from "node:vm";

const src = fs.readFileSync(
  path.join(import.meta.dirname, "..", "..", "contrib", "reddit-post-downloader", "background.js"),
  "utf8",
);
const listener = { addListener() {} };
const ctx = { chrome: { downloads: { onChanged: listener }, action: { onClicked: listener } }, console, URL, setTimeout };
vm.createContext(ctx);
vm.runInContext(`${src}\nthis.collectPostMedia = collectPostMedia; this.baseName = baseName;`, ctx);

// collect runs collectPostMedia as if the tab showed `page` and Reddit
// answered with `post`.
async function collect(page, post) {
  ctx.location = new URL(page);
  ctx.fetched = null;
  ctx.fetch = async (u) => {
    ctx.fetched = u;
    return { ok: true, json: async () => [{ data: { children: [{ data: post }] } }] };
  };
  return JSON.parse(JSON.stringify(await ctx.collectPostMedia()));
}
const POST = "https://www.reddit.com/r/pics/comments/1h2k3jx/sunset/";

test("gallery: gallery order, full-size originals with preview fallbacks, GIF before MP4", async () => {
  const res = await collect(POST, {
    title: "Sunset",
    url: "https://www.reddit.com/gallery/1h2k3jx",
    gallery_data: { items: [{ media_id: "bbb" }, { media_id: "aaa" }, { media_id: "ccc" }, { media_id: "ddd" }] },
    media_metadata: {
      aaa: { status: "valid", e: "Image", m: "image/png", s: { u: "https://preview.redd.it/aaa.png?width=1000&s=x" } },
      bbb: { status: "valid", e: "Image", m: "image/jpeg", s: { u: "https://preview.redd.it/bbb.jpg?width=1000&s=y" } },
      ccc: { status: "valid", e: "AnimatedImage", m: "image/gif", s: { gif: "https://i.redd.it/ccc.gif", mp4: "https://preview.redd.it/ccc.gif?format=mp4&s=z" } },
      ddd: { status: "failed" },
    },
  });
  assert.equal(ctx.fetched, "/comments/1h2k3jx/.json?raw_json=1&limit=1");
  assert.deepEqual(res.items, [
    [{ url: "https://i.redd.it/bbb.jpg", ext: "jpg" }, { url: "https://preview.redd.it/bbb.jpg?width=1000&s=y", ext: "jpg" }],
    [{ url: "https://i.redd.it/aaa.png", ext: "png" }, { url: "https://preview.redd.it/aaa.png?width=1000&s=x", ext: "png" }],
    [{ url: "https://i.redd.it/ccc.gif", ext: "gif" }, { url: "https://preview.redd.it/ccc.gif?format=mp4&s=z", ext: "mp4" }],
  ]);
  assert.equal(res.id, "1h2k3jx");
});

test("an animated image without a GIF is saved as MP4", async () => {
  const res = await collect(POST, {
    title: "t",
    gallery_data: { items: [{ media_id: "m" }] },
    media_metadata: { m: { status: "valid", e: "AnimatedImage", s: { mp4: "https://preview.redd.it/m.gif?format=mp4&s=1" } } },
  });
  assert.deepEqual(res.items, [[{ url: "https://preview.redd.it/m.gif?format=mp4&s=1", ext: "mp4" }]]);
});

test("single posts: i.redd.it image, video (without sound note), crosspost, imgur gifv", async () => {
  assert.deepEqual((await collect(POST, { title: "g", url: "https://i.redd.it/qwe.gif" })).items, [[{ url: "https://i.redd.it/qwe.gif", ext: "gif" }]]);

  const video = await collect(POST, {
    title: "v",
    is_video: true,
    url: "https://v.redd.it/zzz",
    secure_media: { reddit_video: { fallback_url: "https://v.redd.it/zzz/DASH_720.mp4?source=fallback", is_gif: false } },
  });
  assert.deepEqual(video.items, [[{ url: "https://v.redd.it/zzz/DASH_720.mp4?source=fallback", ext: "mp4" }]]);
  assert.match(video.notes[0], /without sound/);

  const xpost = await collect(POST, { title: "xp", crosspost_parent_list: [{ url: "https://i.redd.it/orig.jpeg" }] });
  assert.deepEqual(xpost.items, [[{ url: "https://i.redd.it/orig.jpeg", ext: "jpg" }]]);
  assert.equal(xpost.title, "xp");

  const imgur = await collect(POST, { title: "i", url: "https://i.imgur.com/AbC.gifv" });
  assert.deepEqual(imgur.items, [[{ url: "https://i.imgur.com/AbC.mp4", ext: "mp4" }]]);
});

test("clear errors for links, text posts and non-post pages", async () => {
  assert.match((await collect(POST, { title: "e", url: "https://www.redgifs.com/watch/foo" })).error, /links to www\.redgifs\.com/);
  assert.match((await collect(POST, { title: "t", is_self: true, url: POST })).error, /no images/);
  assert.match((await collect("https://www.reddit.com/r/pics/", {})).error, /Open a Reddit post/);
  assert.match((await collect("https://example.com/comments/abc12/", {})).error, /Open a Reddit post/);
  assert.equal(ctx.fetched, null);
});

test("old.reddit.com and gallery links work too", async () => {
  await collect("https://old.reddit.com/r/pics/comments/ABC12/x/", { title: "o", url: "https://i.redd.it/a.jpg" });
  assert.equal(ctx.fetched, "/comments/abc12/.json?raw_json=1&limit=1");
  await collect("https://www.reddit.com/gallery/1h2k3jx", { title: "o", url: "https://i.redd.it/a.jpg" });
  assert.equal(ctx.fetched, "/comments/1h2k3jx/.json?raw_json=1&limit=1");
});

test("file names match the library format", () => {
  assert.equal(ctx.baseName("Sunset over the lake", "1h2k3jx", 1, 3), "Reddit/Sunset over the lake [1h2k3jx]");
  assert.equal(ctx.baseName("Sunset over the lake", "1h2k3jx", 3, 3), "Reddit/Sunset over the lake [1h2k3jx] (3)");
  assert.equal(ctx.baseName('Trip / day 1: "best" shots?', "1h2k3jx", 1, 1), "Reddit/Trip _ day 1_ _best_ shots_ [1h2k3jx]");
  assert.equal(ctx.baseName("...", "abc12", 1, 1), "Reddit/reddit [abc12]");
  assert.equal(ctx.baseName("a".repeat(300), "abc12", 1, 1), `Reddit/${"a".repeat(150)} [abc12]`);
});
