package runner

import (
	"bytes"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Mask is the replacement for secret values in logs.
const Mask = "****"

// NewMasker returns a function that replaces every secret value with ****.
// Values shorter than 4 characters are ignored (they would mangle the log).
func NewMasker(secrets []string) func(string) string {
	var vals []string
	seen := map[string]bool{}
	for _, s := range secrets {
		s = strings.TrimSpace(s)
		if len(s) >= 4 && !seen[s] {
			seen[s] = true
			vals = append(vals, s)
		}
	}
	if len(vals) == 0 {
		return func(s string) string { return s }
	}
	// Longest first so that a secret containing another is masked whole.
	sort.Slice(vals, func(i, j int) bool { return len(vals[i]) > len(vals[j]) })
	args := make([]string, 0, len(vals)*2)
	for _, v := range vals {
		args = append(args, v, Mask)
	}
	r := strings.NewReplacer(args...)
	return r.Replace
}

// Marker is a parsed ::ct:: line.
type Marker struct {
	Kind string // file | progress | resume | warn
	Arg  string
	// progress
	Done, Total int64
	Label       string
}

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

// ParseMarker parses a "::ct::<kind> <arg>" line.
func ParseMarker(line string) (Marker, bool) {
	line = strings.TrimSpace(ansiRe.ReplaceAllString(line, ""))
	rest, ok := strings.CutPrefix(line, "::ct::")
	if !ok {
		return Marker{}, false
	}
	kind, arg, _ := strings.Cut(rest, " ")
	arg = strings.TrimSpace(arg)
	m := Marker{Kind: kind, Arg: arg}
	switch kind {
	case "file", "resume", "warn":
		if arg == "" {
			return Marker{}, false
		}
	case "progress":
		frac, label, _ := strings.Cut(arg, " ")
		d, t, ok := strings.Cut(frac, "/")
		if !ok {
			return Marker{}, false
		}
		done, err1 := strconv.ParseInt(strings.TrimSpace(d), 10, 64)
		total, err2 := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
		if err1 != nil || err2 != nil || done < 0 || total < 0 {
			return Marker{}, false
		}
		m.Done, m.Total, m.Label = done, total, strings.TrimSpace(label)
	default:
		return Marker{}, false
	}
	return m, true
}

// capture turns a process's output stream into masked log chunks (written to
// the log file and published) and complete lines (for markers).
type capture struct {
	mu      sync.Mutex
	w       io.Writer
	offset  int64
	mask    func(string) string
	onChunk func(offset int64, text string)
	onLine  func(line string)
	pending []byte
	line    strings.Builder
	last    time.Time
}

const maxPending = 64 << 10

func newCapture(w io.Writer, offset int64, mask func(string) string, onChunk func(int64, string), onLine func(string)) *capture {
	return &capture{w: w, offset: offset, mask: mask, onChunk: onChunk, onLine: onLine}
}

// Write receives raw process output.
func (c *capture) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pending = append(c.pending, p...)
	c.last = time.Now()
	if i := bytes.LastIndexAny(c.pending, "\n\r"); i >= 0 {
		c.emit(c.pending[:i+1])
		c.pending = append(c.pending[:0], c.pending[i+1:]...)
	}
	if len(c.pending) > maxPending {
		c.emit(c.pending)
		c.pending = c.pending[:0]
	}
	return len(p), nil
}

// FlushIdle emits a partial line that has been waiting longer than d (e.g. a
// prompt or a progress bar without a newline).
func (c *capture) FlushIdle(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.pending) > 0 && time.Since(c.last) >= d {
		c.emit(c.pending)
		c.pending = c.pending[:0]
	}
}

// Close flushes everything, including an unterminated last line.
func (c *capture) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.pending) > 0 {
		c.emit(c.pending)
		c.pending = c.pending[:0]
	}
	if c.line.Len() > 0 {
		c.onLine(c.line.String())
		c.line.Reset()
	}
}

// System writes a line produced by CiganskaTorba itself (not the tool).
func (c *capture) System(text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.pending) > 0 {
		c.pending = append(c.pending, '\n')
		c.emit(c.pending)
		c.pending = c.pending[:0]
	}
	c.emitRaw("\x1b[36m[ciganskatorba]\x1b[0m " + c.mask(text) + "\n")
}

func (c *capture) emit(b []byte) {
	s := c.mask(string(b))
	c.emitRaw(s)
	for _, r := range s {
		if r == '\n' || r == '\r' {
			if c.line.Len() > 0 {
				c.onLine(c.line.String())
				c.line.Reset()
			}
			continue
		}
		if c.line.Len() < maxPending {
			c.line.WriteRune(r)
		}
	}
}

func (c *capture) emitRaw(s string) {
	off := c.offset
	n, _ := io.WriteString(c.w, s)
	c.offset += int64(n)
	c.onChunk(off, s)
}
