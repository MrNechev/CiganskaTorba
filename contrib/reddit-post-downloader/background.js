// Reddit post downloader: click the toolbar button on a Reddit post and every
// image, GIF and video of the post is saved to Downloads/Reddit/ as
// "<post title> [<id>].<ext>", "<post title> [<id>] (2).<ext>", ... — the same
// names CiganskaTorba's library recognises.
//
// The post details are read from the page you are viewing, in your own logged-in
// browser (the same request the Reddit page makes). Nothing is sent anywhere else.

const FOLDER = "Reddit";

// Runs inside the Reddit tab. Returns {title, id, items, notes} or {error}; each
// item is a list of sources [{url, ext}], best first, the rest are fallbacks.
async function collectPostMedia() {
  const m = location.pathname.match(/\/(?:comments|gallery)\/([a-z0-9]+)/i);
  if (!m || !/(^|\.)reddit\.com$/.test(location.hostname)) {
    return { error: "Open a Reddit post first (an address with /comments/ in it)." };
  }
  const id = m[1].toLowerCase();

  let post;
  try {
    const r = await fetch(`/comments/${id}/.json?raw_json=1&limit=1`, {
      credentials: "include",
      headers: { Accept: "application/json" },
    });
    if (!r.ok) throw new Error(`HTTP ${r.status}`);
    post = (await r.json())[0].data.children[0].data;
  } catch (e) {
    return { error: `Reddit did not return the post details (${e.message}).` };
  }

  // A crosspost shows the media of the original post.
  const media = (post.crosspost_parent_list && post.crosspost_parent_list[0]) || post;
  const extOf = (url, fallback) => {
    const mm = url.split("?")[0].match(/\.([a-z0-9]{2,5})$/i);
    return (mm ? mm[1] : fallback).toLowerCase().replace("jpeg", "jpg");
  };
  const items = [];
  const notes = [];

  // Galleries, and images embedded in text posts.
  const meta = media.media_metadata || {};
  const order = media.gallery_data
    ? media.gallery_data.items.map((it) => it.media_id)
    : Object.keys(meta);
  for (const mid of order) {
    const x = meta[mid];
    if (!x || x.status !== "valid" || !x.s) continue;
    if (x.e === "Image") {
      const ext = ((x.m || "image/jpg").split("/")[1] || "jpg").replace("jpeg", "jpg");
      // Full size original first; the preview copy as a fallback.
      const item = [{ url: `https://i.redd.it/${mid}.${ext}`, ext }];
      if (x.s.u) item.push({ url: x.s.u, ext: extOf(x.s.u, ext) });
      items.push(item);
    } else if (x.e === "AnimatedImage") {
      const item = [];
      if (x.s.gif) item.push({ url: x.s.gif, ext: "gif" });
      if (x.s.mp4) item.push({ url: x.s.mp4, ext: "mp4" });
      if (item.length) items.push(item);
    }
  }

  if (!items.length) {
    const url = media.url_overridden_by_dest || media.url || "";
    const video = media.secure_media?.reddit_video || media.media?.reddit_video;
    if (video?.fallback_url) {
      items.push([{ url: video.fallback_url, ext: "mp4" }]);
      if (!video.is_gif) notes.push("Reddit keeps a video's sound in a separate file, so the video is saved without sound.");
    } else if (/^https:\/\/i\.redd\.it\//.test(url)) {
      items.push([{ url, ext: extOf(url, "jpg") }]);
    } else if (/^https:\/\/i\.imgur\.com\/[^/]+\.(jpe?g|png|gif|gifv|mp4)$/i.test(url)) {
      const u = url.replace(/\.gifv$/i, ".mp4");
      items.push([{ url: u, ext: extOf(u, "jpg") }]);
    } else if (url && !media.is_self) {
      let host = url;
      try { host = new URL(url).hostname; } catch {}
      return { error: `This post links to ${host}; there is no Reddit-hosted media to download.` };
    }
  }

  if (!items.length) return { error: "This post has no images, GIFs or videos." };
  return { title: post.title || "", id, items, notes };
}

function baseName(title, id, n, total) {
  let t = title.replace(/[\u0000-\u001f\u007f/\\:*?"<>|~]+/g, "_").replace(/\s+/g, " ").trim();
  t = t.slice(0, 150).replace(/^[.\s]+|[.\s]+$/g, "") || "reddit";
  const part = total > 1 && n > 1 ? ` (${n})` : "";
  return `${FOLDER}/${t} [${id}]${part}`;
}

// Download id -> remaining fallback sources, for files whose first URL fails.
const fallbacks = new Map();

chrome.downloads.onChanged.addListener(async (delta) => {
  if (delta.state?.current !== "interrupted") return;
  const f = fallbacks.get(delta.id);
  fallbacks.delete(delta.id);
  if (!f || !f.sources.length) return;
  const [src, ...rest] = f.sources;
  const newId = await chrome.downloads.download({ url: src.url, filename: `${f.base}.${src.ext}`, conflictAction: "uniquify" });
  if (rest.length) fallbacks.set(newId, { sources: rest, base: f.base });
});

async function tell(tabId, msg) {
  await chrome.scripting.executeScript({ target: { tabId }, func: (m) => alert(m), args: [msg] }).catch(() => {});
}

chrome.action.onClicked.addListener(async (tab) => {
  const badge = (text, color) => {
    chrome.action.setBadgeText({ tabId: tab.id, text });
    if (color) chrome.action.setBadgeBackgroundColor({ tabId: tab.id, color });
  };
  badge("…", "#71717a");

  let res;
  try {
    [{ result: res }] = await chrome.scripting.executeScript({ target: { tabId: tab.id }, func: collectPostMedia });
  } catch (e) {
    res = { error: `Can't run on this page (${e.message}).` };
  }
  if (!res || res.error) {
    badge("!", "#dc2626");
    await tell(tab.id, `Reddit post downloader: ${res ? res.error : "no result"}`);
    return;
  }

  const total = res.items.length;
  for (let i = 0; i < total; i++) {
    const base = baseName(res.title, res.id, i + 1, total);
    const [src, ...rest] = res.items[i];
    try {
      const dl = await chrome.downloads.download({ url: src.url, filename: `${base}.${src.ext}`, conflictAction: "uniquify" });
      if (rest.length) fallbacks.set(dl, { sources: rest, base });
    } catch (e) {
      console.warn("download failed", src.url, e);
    }
    badge(String(i + 1), "#ea580c");
    await new Promise((r) => setTimeout(r, 300));
  }
  badge(String(total), "#16a34a");
  if (res.notes.length) await tell(tab.id, `Reddit post downloader: ${res.notes.join(" ")}`);
});
