package tools

import "testing"

const ytLibrary = `
schema: 1
slug: youtube-video
title: YouTube video
entrypoint: run.sh
library:
  platform: youtube
  filename_id: '\[(?P<id>[A-Za-z0-9_-]{11})\]\.[A-Za-z0-9]+$'
  url_id: '(?:youtube\.com/(?:watch\?(?:[^#]*&)?v=|shorts/|live/|embed/)|youtu\.be/)(?P<id>[A-Za-z0-9_-]{11})'
  archive:
    yt-dlp: 'youtube {id}'
`

// Real legacy file name formats (spec appendix): gallery-dl f-string from
// ig-saved/ig-profile and yt-dlp's default Instagram naming.
func TestInstagramFilenames(t *testing.T) {
	m, err := Parse([]byte(igManifest))
	if err != nil {
		t.Fatal(err)
	}
	lib := m.LibraryRules()
	cases := []struct {
		name string
		id   string
		part int
		ok   bool
	}{
		{"Video by natgeo [DQx7abcDEF].mp4", "DQx7abcDEF", 1, true},
		{"Photo by natgeo [DQx7abcDEF].jpg", "DQx7abcDEF", 1, true},
		{"Photo by natgeo [DQx7abcDEF] (2).jpg", "DQx7abcDEF", 2, true},
		{"Video by natgeo [DQx7abcDEF] (10).mp4", "DQx7abcDEF", 10, true},
		{"Photo by some.user_x [C-x_9AbcDe1].webp", "C-x_9AbcDe1", 1, true},
		{"Video by user [Cabc-_12345] (3).m4a", "Cabc-_12345", 3, true},
		{"Video 1 [BQ0dSaohpPW].mp4", "BQ0dSaohpPW", 1, true}, // yt-dlp carousel entry
		{"Video by natgeo [DQx7abcDEF] .mp4", "", 0, false},
		{"Video by natgeo [DQx7abcDEF].mp4.part", "", 0, false},
		{"random.jpg", "", 0, false},
		{".archive.sqlite3", "", 0, false},
		{"Photo by x [abc].jpg", "", 0, false}, // id too short
	}
	for _, c := range cases {
		id, part, ok := lib.IdentifyFilename(c.name)
		if ok != c.ok || id != c.id || part != c.part {
			t.Errorf("%q: got (%q,%d,%v) want (%q,%d,%v)", c.name, id, part, ok, c.id, c.part, c.ok)
		}
	}
	urls := map[string]string{
		"https://www.instagram.com/p/DQx7abcDEF/":                "DQx7abcDEF",
		"https://www.instagram.com/p/DQx7abcDEF/?igsh=MWx0":      "DQx7abcDEF",
		"https://instagram.com/reel/C-x_9AbcDe1/?utm_source=ig":  "C-x_9AbcDe1",
		"https://www.instagram.com/reels/C-x_9AbcDe1/":           "C-x_9AbcDe1",
		"https://www.instagram.com/natgeo/p/DQx7abcDEF/":         "DQx7abcDEF",
		"https://www.instagram.com/tv/DQx7abcDEF":                "DQx7abcDEF",
		"https://www.instagram.com/natgeo/":                      "",
		"https://www.instagram.com/stories/natgeo/3456789012345": "",
	}
	for u, want := range urls {
		id, ok := lib.IdentifyURL(u)
		if id != want || ok != (want != "") {
			t.Errorf("url %q: got %q %v want %q", u, id, ok, want)
		}
	}
	if got := lib.ArchiveEntry(ArchiveGalleryDL, "DQx7abcDEF", 2); got != "instagramDQx7abcDEF_2" {
		t.Errorf("gallery-dl entry %q", got)
	}
	if got := lib.ArchiveEntry(ArchiveYtDLP, "DQx7abcDEF", 2); got != "instagram DQx7abcDEF" {
		t.Errorf("yt-dlp entry %q", got)
	}
	if !lib.ArchiveHasPart(ArchiveGalleryDL) || lib.ArchiveHasPart(ArchiveYtDLP) {
		t.Error("ArchiveHasPart")
	}
	for entry, want := range map[string]struct {
		id   string
		part int
	}{
		"instagramDQx7abcDEF_2":  {"DQx7abcDEF", 2},
		"instagramC-x_9AbcDe1_1": {"C-x_9AbcDe1", 1},
		"instagramA_b_c_d_e_12":  {"A_b_c_d_e", 12}, // id containing underscores
		"instagram3456789012345": {"", 0},           // legacy media_id entry: not mappable
	} {
		id, part, ok := lib.ParseArchiveEntry(ArchiveGalleryDL, entry)
		if id != want.id || part != want.part || ok != (want.id != "") {
			t.Errorf("parse %q: got (%q,%d,%v)", entry, id, part, ok)
		}
	}
	if id, part, ok := lib.ParseArchiveEntry(ArchiveYtDLP, "instagram DQx7abcDEF"); !ok || id != "DQx7abcDEF" || part != 1 {
		t.Errorf("yt-dlp parse: %q %d", id, part)
	}
}

func TestYouTubeFilenames(t *testing.T) {
	m, err := Parse([]byte(ytLibrary))
	if err != nil {
		t.Fatal(err)
	}
	lib := m.LibraryRules()
	files := map[string]string{
		"Rick Astley - Never Gonna Give You Up (Official Video) [dQw4w9WgXcQ].mp4": "dQw4w9WgXcQ",
		"Some [weird] title [a-B_c1D2e3F].mp3":                                     "a-B_c1D2e3F",
		"Song [abc].mp3":                                                           "",
		"Song.mp3":                                                                 "",
		"Title [dQw4w9WgXcQ].webm.part":                                            "",
	}
	for f, want := range files {
		id, part, ok := lib.IdentifyFilename(f)
		if id != want || ok != (want != "") || (ok && part != 1) {
			t.Errorf("%q: %q %d %v", f, id, part, ok)
		}
	}
	urls := map[string]string{
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ":                  "dQw4w9WgXcQ",
		"https://www.youtube.com/watch?list=PL123&v=dQw4w9WgXcQ&t=10s": "dQw4w9WgXcQ",
		"https://youtu.be/dQw4w9WgXcQ?si=abc":                          "dQw4w9WgXcQ",
		"https://www.youtube.com/shorts/dQw4w9WgXcQ":                   "dQw4w9WgXcQ",
		"https://www.youtube.com/playlist?list=PL123":                  "",
	}
	for u, want := range urls {
		if id, _ := lib.IdentifyURL(u); id != want {
			t.Errorf("url %q: %q", u, id)
		}
	}
	if lib.ArchiveEntry(ArchiveYtDLP, "dQw4w9WgXcQ", 1) != "youtube dQw4w9WgXcQ" {
		t.Error("archive entry")
	}
}
