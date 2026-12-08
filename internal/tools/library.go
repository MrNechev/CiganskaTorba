package tools

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type compiledLibrary struct {
	spec       *LibrarySpec
	filenameRe *regexp.Regexp
	urlRe      *regexp.Regexp
	archiveRe  map[string]*regexp.Regexp // parses entries back into id/part
}

func compileLibrary(l *LibrarySpec) (*compiledLibrary, []string) {
	var p []string
	add := func(format string, args ...any) { p = append(p, fmt.Sprintf(format, args...)) }
	c := &compiledLibrary{spec: l, archiveRe: map[string]*regexp.Regexp{}}
	if !platformRe.MatchString(l.Platform) {
		add("library.platform: %q must be lowercase letters, digits, dashes and underscores", l.Platform)
	}
	if l.PartDefault == 0 {
		l.PartDefault = 1
	}
	if l.FilenameID == "" {
		add("library.filename_id: required")
	} else if re, err := regexp.Compile(l.FilenameID); err != nil {
		add("library.filename_id: %v", err)
	} else if re.SubexpIndex("id") < 0 {
		add("library.filename_id: needs a named group (?P<id>...)")
	} else {
		c.filenameRe = re
	}
	if l.URLID != "" {
		if re, err := regexp.Compile(l.URLID); err != nil {
			add("library.url_id: %v", err)
		} else if re.SubexpIndex("id") < 0 {
			add("library.url_id: needs a named group (?P<id>...)")
		} else {
			c.urlRe = re
		}
	}
	for kind, format := range l.Archive {
		if kind != ArchiveGalleryDL && kind != ArchiveYtDLP {
			add("library.archive: unknown archive kind %q (gallery-dl or yt-dlp)", kind)
			continue
		}
		if !strings.Contains(format, "{id}") {
			add("library.archive.%s: must contain {id}", kind)
			continue
		}
		if strings.Count(format, "{id}") > 1 || strings.Count(format, "{part}") > 1 {
			add("library.archive.%s: {id} and {part} may appear once each", kind)
			continue
		}
		c.archiveRe[kind] = archiveFormatRegexp(format)
	}
	return c, p
}

// archiveFormatRegexp turns "instagram{id}_{part}" into ^instagram(?P<id>.+?)_(?P<part>\d+)$.
func archiveFormatRegexp(format string) *regexp.Regexp {
	var b strings.Builder
	b.WriteString("^")
	rest := format
	for rest != "" {
		i := strings.IndexByte(rest, '{')
		if i < 0 {
			b.WriteString(regexp.QuoteMeta(rest))
			break
		}
		b.WriteString(regexp.QuoteMeta(rest[:i]))
		rest = rest[i:]
		switch {
		case strings.HasPrefix(rest, "{id}"):
			b.WriteString(`(?P<id>.+?)`)
			rest = rest[4:]
		case strings.HasPrefix(rest, "{part}"):
			b.WriteString(`(?P<part>\d+)`)
			rest = rest[6:]
		default:
			b.WriteString(regexp.QuoteMeta("{"))
			rest = rest[1:]
		}
	}
	b.WriteString("$")
	return regexp.MustCompile(b.String())
}

// Library gives access to item identification. It is nil for tools without
// a library section.
func (m *Manifest) LibraryRules() *Library {
	if m.library == nil {
		return nil
	}
	return &Library{c: m.library}
}

// Library identifies items from file names, URLs and archive entries.
type Library struct{ c *compiledLibrary }

// Platform returns the item platform (e.g. instagram).
func (l *Library) Platform() string { return l.c.spec.Platform }

// PartDefault returns the part used when filename_id has no part.
func (l *Library) PartDefault() int { return l.c.spec.PartDefault }

// Spec returns the raw library section.
func (l *Library) Spec() *LibrarySpec { return l.c.spec }

// IdentifyFilename extracts (id, part) from a base file name.
func (l *Library) IdentifyFilename(name string) (id string, part int, ok bool) {
	if l.c.filenameRe == nil {
		return "", 0, false
	}
	m := l.c.filenameRe.FindStringSubmatch(name)
	if m == nil {
		return "", 0, false
	}
	id = m[l.c.filenameRe.SubexpIndex("id")]
	if id == "" {
		return "", 0, false
	}
	part = l.c.spec.PartDefault
	if i := l.c.filenameRe.SubexpIndex("part"); i >= 0 && m[i] != "" {
		if n, err := strconv.Atoi(m[i]); err == nil {
			part = n
		}
	}
	return id, part, true
}

// HasURLID reports whether the tool can extract IDs from URLs.
func (l *Library) HasURLID() bool { return l.c.urlRe != nil }

// IdentifyURL extracts an item id from a URL.
func (l *Library) IdentifyURL(u string) (id string, ok bool) {
	if l.c.urlRe == nil {
		return "", false
	}
	m := l.c.urlRe.FindStringSubmatch(u)
	if m == nil {
		return "", false
	}
	id = m[l.c.urlRe.SubexpIndex("id")]
	return id, id != ""
}

// ArchiveFormat returns the archive format for kind ("" if none).
func (l *Library) ArchiveFormat(kind string) string { return l.c.spec.Archive[kind] }

// ArchiveEntry renders an archive entry for an item.
func (l *Library) ArchiveEntry(kind, id string, part int) string {
	f := l.c.spec.Archive[kind]
	if f == "" {
		return ""
	}
	return strings.NewReplacer("{id}", id, "{part}", strconv.Itoa(part)).Replace(f)
}

// ArchiveHasPart reports whether the archive format of kind includes {part}
// (if not, one entry per unique id is written).
func (l *Library) ArchiveHasPart(kind string) bool {
	return strings.Contains(l.c.spec.Archive[kind], "{part}")
}

// ParseArchiveEntry maps an archive entry back to (id, part).
func (l *Library) ParseArchiveEntry(kind, entry string) (id string, part int, ok bool) {
	re := l.c.archiveRe[kind]
	if re == nil {
		return "", 0, false
	}
	m := re.FindStringSubmatch(entry)
	if m == nil {
		return "", 0, false
	}
	id = m[re.SubexpIndex("id")]
	part = l.c.spec.PartDefault
	if i := re.SubexpIndex("part"); i >= 0 && m[i] != "" {
		if n, err := strconv.Atoi(m[i]); err == nil {
			part = n
		}
	}
	return id, part, id != ""
}
