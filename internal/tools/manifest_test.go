package tools

import (
	"errors"
	"strings"
	"testing"
)

const igManifest = `
schema: 1
slug: instagram-profile
title: Instagram profile
description: Download all posts and reels of a profile.
category: Instagram
entrypoint: run.sh
lane: instagram
timeout: 12h
secrets:
  - name: instagram_cookies
    type: file
    required: true
params:
  - { name: user, type: string, label: Username or profile URL, required: true, pattern: '^[@A-Za-z0-9._:/?=&-]+$' }
  - { name: include, type: multiselect, options: [posts, reels, stories, highlights], default: [posts, reels] }
  - { name: dry_run, type: bool, label: Dry run }
  - { name: limit, type: int, min: 1, max: 1000 }
  - { name: quality, type: select, options: [{ value: best, label: Best }, "1080"], default: best }
  - { name: extra_args, type: args, advanced: true }
output:
  required: true
  subdir: '{{ .user | regexReplaceAll "^(?:https?://)?(?:www\\.)?instagram\\.com/|^@|[/?#].*$" "" }}'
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
resume:
  pattern: "-o cursor=(?P<token>\\S+)"
  param: resume_cursor
`

func TestParseValid(t *testing.T) {
	m, err := Parse([]byte(igManifest))
	if err != nil {
		t.Fatal(err)
	}
	if m.LaneName() != "instagram" || m.TimeoutDuration().Hours() != 12 || m.DefaultScope() != ScopeFolder {
		t.Fatalf("unexpected: lane=%s timeout=%v scope=%s", m.LaneName(), m.TimeoutDuration(), m.DefaultScope())
	}
	if m.Param("quality").Options[1].Label != "1080" || m.Param("quality").Options[0].Label != "Best" {
		t.Fatalf("options: %+v", m.Param("quality").Options)
	}
	re := m.ResumeRegexp()
	if mm := re.FindStringSubmatch("resume with -o cursor=QVFBabc123:xyz"); mm == nil || mm[re.SubexpIndex("token")] != "QVFBabc123:xyz" {
		t.Fatalf("resume regexp: %v", mm)
	}
	for in, want := range map[string]string{
		"natgeo":  "natgeo",
		"@natgeo": "natgeo",
		"https://www.instagram.com/natgeo/?igsh=abc": "natgeo",
		"instagram.com/some.user_1":                  "some.user_1",
		"https://instagram.com/natgeo/reels/":        "natgeo",
	} {
		got, err := m.RenderSubdir(map[string]any{"user": in})
		if err != nil || got != want {
			t.Errorf("subdir(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

func TestParseInvalid(t *testing.T) {
	cases := map[string]string{
		"schema":       "schema: 2\nslug: a\ntitle: A\nentrypoint: run.sh",
		"slug":         "schema: 1\nslug: Bad_Slug\ntitle: A\nentrypoint: run.sh",
		"title":        "schema: 1\nslug: a\nentrypoint: run.sh",
		"entrypoint":   "schema: 1\nslug: a\ntitle: A\nentrypoint: ../x.sh",
		"unknown key":  "schema: 1\nslug: a\ntitle: A\nentrypoint: run.sh\nbogus: 1",
		"param type":   "schema: 1\nslug: a\ntitle: A\nentrypoint: run.sh\nparams: [{name: x, type: float}]",
		"param name":   "schema: 1\nslug: a\ntitle: A\nentrypoint: run.sh\nparams: [{name: X-1}]",
		"dup param":    "schema: 1\nslug: a\ntitle: A\nentrypoint: run.sh\nparams: [{name: x}, {name: x}]",
		"select opts":  "schema: 1\nslug: a\ntitle: A\nentrypoint: run.sh\nparams: [{name: x, type: select}]",
		"bad default":  "schema: 1\nslug: a\ntitle: A\nentrypoint: run.sh\nparams: [{name: x, type: select, options: [a], default: b}]",
		"pattern":      "schema: 1\nslug: a\ntitle: A\nentrypoint: run.sh\nparams: [{name: x, pattern: '('}]",
		"timeout":      "schema: 1\nslug: a\ntitle: A\nentrypoint: run.sh\ntimeout: soon",
		"secret type":  "schema: 1\nslug: a\ntitle: A\nentrypoint: run.sh\nsecrets: [{name: c, type: blob}]",
		"filename_id":  "schema: 1\nslug: a\ntitle: A\nentrypoint: run.sh\nlibrary: {platform: x, filename_id: 'abc'}",
		"archive id":   "schema: 1\nslug: a\ntitle: A\nentrypoint: run.sh\nlibrary: {platform: x, filename_id: '(?P<id>.)', archive: {yt-dlp: 'x'}}",
		"dedup lib":    "schema: 1\nslug: a\ntitle: A\nentrypoint: run.sh\ndedup: {archives: [yt-dlp]}",
		"dedup scope":  "schema: 1\nslug: a\ntitle: A\nentrypoint: run.sh\nlibrary: {platform: x, filename_id: '(?P<id>.)'}\ndedup: {default_scope: world}",
		"resume token": "schema: 1\nslug: a\ntitle: A\nentrypoint: run.sh\nresume: {pattern: 'x(.*)', param: r}",
		"subdir tpl":   "schema: 1\nslug: a\ntitle: A\nentrypoint: run.sh\noutput: {subdir: '{{ .x '}",
	}
	for name, y := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(y)); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
	// all problems are reported at once
	_, err := Parse([]byte("schema: 3\nslug: X\nentrypoint: a/b"))
	var ve *ValidationError
	if !errors.As(err, &ve) || len(ve.Problems) < 4 {
		t.Fatalf("want 4+ problems, got %v", err)
	}
}

func TestRenderSubdirRejectsTraversal(t *testing.T) {
	m, err := Parse([]byte("schema: 1\nslug: a\ntitle: A\nentrypoint: run.sh\nparams: [{name: x}]\noutput: {subdir: '{{ .x }}'}"))
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"..", "a/../b", "a//b/./c"} {
		if _, err := m.RenderSubdir(map[string]any{"x": bad}); err == nil {
			t.Errorf("subdir %q accepted", bad)
		}
	}
	if s, _ := m.RenderSubdir(map[string]any{"x": "/a/b/"}); s != "a/b" {
		t.Errorf("got %q", s)
	}
	m2, _ := Parse([]byte("schema: 1\nslug: a\ntitle: A\nentrypoint: run.sh\nparams: [{name: x}]\noutput: {subdir: '{{ safe .x }}'}"))
	if s, _ := m2.RenderSubdir(map[string]any{"x": "a/../b"}); s != "a_.._b" {
		t.Errorf("safe: %q", s)
	}
}

func TestMarshalRoundTrip(t *testing.T) {
	m, err := Parse([]byte(igManifest))
	if err != nil {
		t.Fatal(err)
	}
	data, err := m.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	m2, err := Parse(data)
	if err != nil {
		t.Fatalf("re-parse: %v\n%s", err, data)
	}
	if m2.Slug != m.Slug || len(m2.Params) != len(m.Params) || !strings.Contains(string(data), "regexReplaceAll") {
		t.Fatal("round trip lost data")
	}
}
