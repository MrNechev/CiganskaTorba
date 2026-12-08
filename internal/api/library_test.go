package api

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeGalleryTool is a user tool that behaves like gallery-dl with an
// archive: for each id it "downloads" a file unless the archive in
// $CT_ARCHIVE_GDL already has the entry, and records what it downloaded.
const fakeGalleryManifest = `schema: 1
slug: fake-ig
title: Fake IG
entrypoint: run.sh
params:
  - name: ids
    type: string
    required: true
  - name: urls
    type: urls
output:
  required: true
library:
  platform: instagram
  filename_id: '\[(?P<id>[A-Za-z0-9_-]{5,})\](?: \((?P<part>\d+)\))?\.[A-Za-z0-9]+$'
  url_id: 'instagram\.com/(?:[^/?#]+/)?(?:p|reel|reels|tv)/(?P<id>[A-Za-z0-9_-]+)'
  part_default: 1
  archive:
    gallery-dl: 'instagram{id}_{part}'
    yt-dlp: 'instagram {id}'
dedup:
  default_scope: folder
  archives: [gallery-dl]
`

const fakeGalleryScript = `#!/usr/bin/env python3
import os, sqlite3, sys
db = sqlite3.connect(os.environ["CT_ARCHIVE_GDL"]) if os.environ.get("CT_ARCHIVE_GDL") else None
for i in os.environ["CT_PARAM_IDS"].split(","):
    entry = "instagram%s_1" % i
    if db and db.execute("SELECT 1 FROM archive WHERE entry = ?", (entry,)).fetchone():
        print("# skip", i)
        continue
    open("Photo by someone [%s].jpg" % i, "w").write(i)
    if db:
        db.execute("INSERT INTO archive (entry) VALUES (?)", (entry,))
    print("::ct::file Photo by someone [%s].jpg" % i)
if db:
    db.commit()
`

func (e *testEnv) installTool(slug, manifest, script string) {
	e.t.Helper()
	dir := filepath.Join(e.cfg.ConfigDir, "tools", slug)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tool.yaml"), []byte(manifest), 0o644); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "run.sh"), []byte(script), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if resp, body := e.do("POST", "/tools/reload", nil); resp.StatusCode != 200 {
		e.t.Fatalf("reload: %d %v", resp.StatusCode, body)
	}
	if resp, body := e.do("GET", "/tools/"+slug, nil); resp.StatusCode != 200 || body["tool"].(map[string]any)["valid"] != true {
		e.t.Fatalf("tool %s: %d %v", slug, resp.StatusCode, body)
	}
}

// list decodes a JSON array response.
func (e *testEnv) list(path string) []map[string]any {
	e.t.Helper()
	resp, body := e.do("GET", path, nil)
	if resp.StatusCode != 200 {
		e.t.Fatalf("GET %s: %d %v", path, resp.StatusCode, body)
	}
	var out []map[string]any
	if err := json.Unmarshal([]byte(body["_raw"].(string)), &out); err != nil {
		e.t.Fatalf("GET %s: %v (%v)", path, err, body)
	}
	return out
}

func (e *testEnv) runFake(ids, rel, scope string, opts map[string]any) (map[string]any, string) {
	e.t.Helper()
	req := map[string]any{"tool": "fake-ig", "params": map[string]any{"ids": ids}, "out": map[string]string{"root": "media", "rel": rel}}
	if scope != "" {
		req["dedup_scope"] = scope
	}
	if opts != nil {
		req["options"] = opts
	}
	resp, job := e.do("POST", "/jobs", req)
	if resp.StatusCode != 201 {
		e.t.Fatalf("create: %d %v", resp.StatusCode, job)
	}
	j := e.waitJob(job["id"].(float64))
	_, log := e.do("GET", fmt.Sprintf("/jobs/%d/log", int(j["id"].(float64))), nil)
	return j, log["_raw"].(string)
}

func (e *testEnv) mediaFiles(rel string) []string {
	e.t.Helper()
	entries, _ := os.ReadDir(filepath.Join(e.data, "media", filepath.FromSlash(rel)))
	var out []string
	for _, en := range entries {
		out = append(out, en.Name())
	}
	return out
}

// TestLibraryCopiedCollectionIsSkipped is the M4 acceptance scenario: files
// copied into a tool's output folder (no import step) are skipped by the
// next run; adopted folders count in the platform scope.
func TestLibraryCopiedCollectionIsSkipped(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not installed")
	}
	e := newJobEnv(t)
	e.login()
	e.installTool("fake-ig", fakeGalleryManifest, fakeGalleryScript)

	// First run creates the output folder and links it.
	j, log := e.runFake("AAAAA1,BBBBB2", "ig/saved", "", nil)
	if j["status"] != "succeeded" || !strings.Contains(log, "dedup (folder): skipping 0 known") {
		t.Fatalf("first run: %v\n%s", j["status"], log)
	}

	// The user copies an old collection into the output folder.
	old := filepath.Join(e.data, "media", "ig", "saved", "2019")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"Photo by x [CCCCC3] (1).jpg", "Photo by x [CCCCC3] (2).jpg", "Video by y [DDDDD4].mp4"} {
		if err := os.WriteFile(filepath.Join(old, n), []byte(n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Next run: everything known is skipped, only the new item downloads.
	_, log = e.runFake("AAAAA1,BBBBB2,CCCCC3,DDDDD4,EEEEE5", "ig/saved", "", nil)
	for _, id := range []string{"AAAAA1", "BBBBB2", "CCCCC3", "DDDDD4"} {
		if !strings.Contains(log, "# skip "+id) {
			t.Errorf("%s not skipped:\n%s", id, log)
		}
	}
	if strings.Contains(log, "# skip EEEEE5") || !strings.Contains(log, "skipping 4 known instagram item(s)") {
		t.Errorf("second run log:\n%s", log)
	}
	if !strings.Contains(log, "indexed 1 new file(s)") {
		t.Errorf("new file not indexed right away:\n%s", log)
	}
	if files := e.mediaFiles("ig/saved"); len(files) != 4 { // 3 downloads + 2019/
		t.Errorf("files %v", files)
	}

	// Preflight sees a known item by URL.
	resp, pf := e.do("POST", "/tools/fake-ig/preflight", map[string]any{
		"params": map[string]any{"ids": "x", "urls": "https://www.instagram.com/p/CCCCC3/?img_index=1\nhttps://instagram.com/reel/ZZZZZ9/"},
		"out":    map[string]string{"root": "media", "rel": "ig/saved"},
	})
	items, _ := pf["items"].([]any)
	if resp.StatusCode != 200 || pf["scope"] != "folder" || pf["will_skip"] != true || len(items) != 2 {
		t.Fatalf("preflight: %d %v", resp.StatusCode, pf)
	}
	first := items[0].(map[string]any)
	if first["id"] != "CCCCC3" || len(first["matches"].([]any)) != 2 || len(items[1].(map[string]any)["matches"].([]any)) != 0 {
		t.Errorf("preflight items: %v", items)
	}

	// "Download anyway": a forced id is not skipped.
	_, log = e.runFake("CCCCC3", "ig/saved", "", map[string]any{"force": []string{"CCCCC3"}})
	if strings.Contains(log, "# skip CCCCC3") || !strings.Contains(log, "forced: CCCCC3") {
		t.Errorf("force:\n%s", log)
	}

	// Another folder of the same platform: folder scope downloads again,
	// platform scope skips.
	_, log = e.runFake("AAAAA1", "ig/elsewhere", "folder", nil)
	if strings.Contains(log, "# skip AAAAA1") {
		t.Errorf("folder scope skipped an item from another folder:\n%s", log)
	}
	_, log = e.runFake("BBBBB2", "ig/elsewhere2", "platform", nil)
	if !strings.Contains(log, "# skip BBBBB2") {
		t.Errorf("platform scope did not skip:\n%s", log)
	}

	// An old collection elsewhere, with a legacy yt-dlp archive, is adopted.
	legacy := filepath.Join(e.data, "media", "old-backup")
	if err := os.MkdirAll(legacy, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(legacy, "Photo by z [FFFFF6].jpg"), []byte("f"), 0o644)
	_ = os.WriteFile(filepath.Join(legacy, "archive.txt"), []byte("instagram GGGGG7\n"), 0o644)
	resp, pv := e.do("POST", "/library/adopt/preview", map[string]any{"root": "media", "rel": "old-backup"})
	if resp.StatusCode != 200 || pv["tool"] != "fake-ig" || pv["recognised"] != float64(1) || len(pv["archives"].([]any)) != 1 {
		t.Fatalf("preview: %d %v", resp.StatusCode, pv)
	}
	resp, ad := e.do("POST", "/library/adopt", map[string]any{"root": "media", "rel": "old-backup", "tool": "fake-ig"})
	if resp.StatusCode != 200 || ad["archive_entries_imported"] != float64(1) {
		t.Fatalf("adopt: %d %v", resp.StatusCode, ad)
	}
	_, log = e.runFake("FFFFF6,GGGGG7,HHHHH8", "ig/new", "platform", nil)
	if !strings.Contains(log, "# skip FFFFF6") || !strings.Contains(log, "# skip GGGGG7") || strings.Contains(log, "# skip HHHHH8") {
		t.Errorf("adopted items not skipped in platform scope:\n%s", log)
	}

	// Folders, search, forget, stats, unrecognised.
	folders := e.list("/library/folders")
	var paths []string
	for _, f := range folders {
		paths = append(paths, f["rel"].(string))
	}
	slices.Sort(paths)
	if !slices.Equal(paths, []string{"ig/elsewhere", "ig/elsewhere2", "ig/new", "ig/saved", "old-backup"}) {
		t.Errorf("folders %v", paths)
	}
	found := e.list("/library/items?q=ccccc3")
	if len(found) != 1 || found[0]["id"] != "CCCCC3" {
		t.Errorf("search: %v", found)
	}
	if resp, body := e.do("GET", "/library/items", nil); resp.StatusCode != 400 {
		t.Errorf("search without q: %d %v", resp.StatusCode, body)
	}
	if resp, body := e.do("DELETE", "/library/items/instagram/CCCCC3", nil); resp.StatusCode != 200 || body["forgotten"].(float64) < 2 {
		t.Errorf("forget: %d %v", resp.StatusCode, body)
	}
	if resp, _ := e.do("DELETE", "/library/items/instagram/CCCCC3", nil); resp.StatusCode != 404 {
		t.Errorf("forget twice: %d", resp.StatusCode)
	}
	_, log = e.runFake("CCCCC3", "ig/saved", "", nil)
	if strings.Contains(log, "# skip CCCCC3") {
		t.Errorf("forgotten item still skipped:\n%s", log)
	}
	resp, st := e.do("GET", "/library/stats", nil)
	if resp.StatusCode != 200 || st["folders"] != float64(5) || st["by_platform"].(map[string]any)["instagram"] == nil {
		t.Errorf("stats: %d %v", resp.StatusCode, st)
	}

	_ = os.WriteFile(filepath.Join(legacy, "notes.txt"), []byte("n"), 0o644)
	id := 0
	for _, f := range folders {
		if f["rel"] == "old-backup" {
			id = int(f["id"].(float64))
		}
	}
	resp, rs := e.do("POST", fmt.Sprintf("/library/folders/%d/rescan", id), nil)
	if resp.StatusCode != 200 || rs["scan"].(map[string]any)["unrecognised"] != float64(1) {
		t.Errorf("rescan: %d %v", resp.StatusCode, rs)
	}
	un := e.list(fmt.Sprintf("/library/folders/%d/unrecognised", id))
	if len(un) != 1 || un[0]["path"] != "old-backup/notes.txt" {
		t.Errorf("unrecognised: %v", un)
	}
	if resp, _ := e.do("DELETE", fmt.Sprintf("/library/folders/%d", id), nil); resp.StatusCode != 204 {
		t.Errorf("unlink: %d", resp.StatusCode)
	}
	if resp, _ := e.do("GET", fmt.Sprintf("/library/folders/%d", id), nil); resp.StatusCode != 404 {
		t.Errorf("unlinked folder: %d", resp.StatusCode)
	}
	if resp, _ := e.do("POST", "/library/adopt/preview", map[string]any{"root": "media", "rel": "../x"}); resp.StatusCode != 400 {
		t.Errorf("escape: %d", resp.StatusCode)
	}
}
