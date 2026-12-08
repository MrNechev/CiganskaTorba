package runner

import (
	"strings"
	"testing"
	"time"
)

func TestMasker(t *testing.T) {
	m := NewMasker([]string{"abc", "sessionid-123456", "sessionid-123456789", "", "  tok-xyz  "})
	got := m("cookie sessionid-123456789; short abc; tok-xyz and sessionid-123456!")
	want := "cookie ****; short abc; **** and ****!"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if NewMasker(nil)("x") != "x" {
		t.Fatal("identity")
	}
}

func TestParseMarker(t *testing.T) {
	cases := map[string]Marker{
		"::ct::file out/a b.jpg":            {Kind: "file", Arg: "out/a b.jpg"},
		"  ::ct::progress 3/10 posts done ": {Kind: "progress", Arg: "3/10 posts done", Done: 3, Total: 10, Label: "posts done"},
		"::ct::progress 0/0":                {Kind: "progress", Arg: "0/0"},
		"::ct::resume QVF:123":              {Kind: "resume", Arg: "QVF:123"},
		"\x1b[33m::ct::warn careful\x1b[0m": {Kind: "warn", Arg: "careful"},
	}
	for in, want := range cases {
		got, ok := ParseMarker(in)
		if !ok || got != want {
			t.Errorf("%q: got %+v %v", in, got, ok)
		}
	}
	for _, bad := range []string{"::ct::file", "::ct::progress x/y", "::ct::unknown a", "echo ::ct::file x", "::ct::progress -1/3"} {
		if _, ok := ParseMarker(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestCaptureLinesAndChunks(t *testing.T) {
	var sb strings.Builder
	var chunks []string
	var lines []string
	var offsets []int64
	c := newCapture(&sb, 100, NewMasker([]string{"s3cr3t-value"}),
		func(off int64, s string) { chunks = append(chunks, s); offsets = append(offsets, off) },
		func(l string) { lines = append(lines, l) })
	_, _ = c.Write([]byte("hello wor"))
	_, _ = c.Write([]byte("ld\nprogress 10%\rprogress 20%\rtoken=s3cr3t-"))
	_, _ = c.Write([]byte("value\npartial"))
	c.FlushIdle(time.Hour) // not idle long enough
	c.Close()
	log := sb.String()
	if log != "hello world\nprogress 10%\rprogress 20%\rtoken=****\npartial" {
		t.Fatalf("log %q", log)
	}
	want := []string{"hello world", "progress 10%", "progress 20%", "token=****", "partial"}
	if strings.Join(lines, "|") != strings.Join(want, "|") {
		t.Fatalf("lines %q", lines)
	}
	if offsets[0] != 100 || offsets[1] != 100+int64(len(chunks[0])) {
		t.Fatalf("offsets %v", offsets)
	}
	c.System("done")
	if !strings.HasSuffix(sb.String(), "[ciganskatorba]\x1b[0m done\n") {
		t.Fatalf("system line: %q", sb.String())
	}
}
