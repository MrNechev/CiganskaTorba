// Package tools implements tool manifests (tool.yaml): schema, parsing,
// validation, the registry of built-in and user tools, and the script importer.
package tools

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"text/template"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/MrNechev/CiganskaTorba/internal/config"
)

// SchemaVersion is the only supported manifest schema.
const SchemaVersion = 1

// Manifest is the parsed content of tool.yaml.
type Manifest struct {
	Schema      int          `yaml:"schema" json:"schema"`
	Slug        string       `yaml:"slug" json:"slug"`
	Title       string       `yaml:"title" json:"title"`
	Description string       `yaml:"description,omitempty" json:"description,omitempty"`
	Help        string       `yaml:"help,omitempty" json:"help,omitempty"`
	Category    string       `yaml:"category,omitempty" json:"category,omitempty"`
	Icon        string       `yaml:"icon,omitempty" json:"icon,omitempty"`
	Entrypoint  string       `yaml:"entrypoint" json:"entrypoint"`
	Lane        string       `yaml:"lane,omitempty" json:"lane,omitempty"`
	TTY         bool         `yaml:"tty,omitempty" json:"tty,omitempty"`
	Timeout     string       `yaml:"timeout,omitempty" json:"timeout,omitempty"`
	Secrets     []SecretSpec `yaml:"secrets,omitempty" json:"secrets"`
	Params      []Param      `yaml:"params,omitempty" json:"params"`
	Output      *OutputSpec  `yaml:"output,omitempty" json:"output,omitempty"`
	Library     *LibrarySpec `yaml:"library,omitempty" json:"library,omitempty"`
	Dedup       *DedupSpec   `yaml:"dedup,omitempty" json:"dedup,omitempty"`
	Resume      *ResumeSpec  `yaml:"resume,omitempty" json:"resume,omitempty"`

	timeout   time.Duration
	subdirTpl *template.Template
	library   *compiledLibrary
	resumeRe  *regexp.Regexp
}

// SecretSpec declares a secret the tool uses.
type SecretSpec struct {
	Name     string `yaml:"name" json:"name"`
	Type     string `yaml:"type" json:"type"` // file | value
	Required bool   `yaml:"required,omitempty" json:"required"`
	Help     string `yaml:"help,omitempty" json:"help,omitempty"`
}

// Param types.
const (
	TypeString      = "string"
	TypeText        = "text"
	TypeURL         = "url"
	TypeURLs        = "urls"
	TypeInt         = "int"
	TypeBool        = "bool"
	TypeSelect      = "select"
	TypeMultiselect = "multiselect"
	TypeFolder      = "folder"
	TypeArgs        = "args"
)

var paramTypes = []string{TypeString, TypeText, TypeURL, TypeURLs, TypeInt, TypeBool, TypeSelect, TypeMultiselect, TypeFolder, TypeArgs}

// Param is one input of the run form.
type Param struct {
	Name        string   `yaml:"name" json:"name"`
	Type        string   `yaml:"type,omitempty" json:"type"`
	Label       string   `yaml:"label,omitempty" json:"label,omitempty"`
	Help        string   `yaml:"help,omitempty" json:"help,omitempty"`
	Required    bool     `yaml:"required,omitempty" json:"required,omitempty"`
	Default     any      `yaml:"default,omitempty" json:"default,omitempty"`
	Placeholder string   `yaml:"placeholder,omitempty" json:"placeholder,omitempty"`
	Options     []Option `yaml:"options,omitempty" json:"options,omitempty"`
	Pattern     string   `yaml:"pattern,omitempty" json:"pattern,omitempty"`
	Advanced    bool     `yaml:"advanced,omitempty" json:"advanced,omitempty"`
	Min         *int64   `yaml:"min,omitempty" json:"min,omitempty"`
	Max         *int64   `yaml:"max,omitempty" json:"max,omitempty"`

	patternRe *regexp.Regexp
}

// Option is a select/multiselect choice. In YAML it is either a plain string
// or {value, label}.
type Option struct {
	Value string `yaml:"value" json:"value"`
	Label string `yaml:"label,omitempty" json:"label"`
}

// UnmarshalYAML accepts "x" or {value: x, label: y}.
func (o *Option) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		o.Value, o.Label = n.Value, n.Value
		return nil
	}
	type plain Option
	var p plain
	if err := n.Decode(&p); err != nil {
		return err
	}
	*o = Option(p)
	if o.Label == "" {
		o.Label = o.Value
	}
	return nil
}

// MarshalYAML writes plain strings when label == value.
func (o Option) MarshalYAML() (any, error) {
	if o.Label == "" || o.Label == o.Value {
		return o.Value, nil
	}
	type plain Option
	return plain(o), nil
}

// OutputSpec describes the output folder.
type OutputSpec struct {
	Required bool   `yaml:"required,omitempty" json:"required"`
	Subdir   string `yaml:"subdir,omitempty" json:"subdir,omitempty"`
}

// LibrarySpec describes how files and URLs map to items (see docs/library-and-dedup.md).
type LibrarySpec struct {
	Platform    string            `yaml:"platform" json:"platform"`
	FilenameID  string            `yaml:"filename_id" json:"filename_id"`
	URLID       string            `yaml:"url_id,omitempty" json:"url_id,omitempty"`
	PartDefault int               `yaml:"part_default,omitempty" json:"part_default,omitempty"`
	Archive     map[string]string `yaml:"archive,omitempty" json:"archive,omitempty"`
}

// DedupSpec configures deduplication defaults.
type DedupSpec struct {
	DefaultScope string   `yaml:"default_scope,omitempty" json:"default_scope"`
	Archives     []string `yaml:"archives,omitempty" json:"archives"`
}

// ResumeSpec enables the Resume button.
type ResumeSpec struct {
	Pattern string `yaml:"pattern,omitempty" json:"pattern,omitempty"`
	Param   string `yaml:"param" json:"param"`
}

// Dedup scopes.
const (
	ScopeFolder   = "folder"
	ScopeTool     = "tool"
	ScopePlatform = "platform"
	ScopeOff      = "off"
)

// Archive kinds.
const (
	ArchiveGalleryDL = "gallery-dl"
	ArchiveYtDLP     = "yt-dlp"
)

var (
	slugRe     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	nameRe     = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	laneRe     = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
	platformRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)
)

// ValidationError collects every problem found in a manifest.
type ValidationError struct{ Problems []string }

func (e *ValidationError) Error() string { return strings.Join(e.Problems, "; ") }

// Parse parses and validates a manifest.
func Parse(data []byte) (*Manifest, error) {
	var m Manifest
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("invalid YAML: %w", err)
	}
	if err := m.Validate(); err != nil {
		return &m, err
	}
	return &m, nil
}

// Validate checks the manifest and compiles its regexes and templates.
func (m *Manifest) Validate() error {
	var p []string
	add := func(format string, args ...any) { p = append(p, fmt.Sprintf(format, args...)) }

	if m.Schema != SchemaVersion {
		add("schema: must be %d", SchemaVersion)
	}
	if !slugRe.MatchString(m.Slug) {
		add("slug: %q must be lowercase letters, digits and dashes", m.Slug)
	}
	if strings.TrimSpace(m.Title) == "" {
		add("title: required")
	}
	if m.Entrypoint == "" {
		add("entrypoint: required")
	} else if strings.Contains(m.Entrypoint, "/") || strings.HasPrefix(m.Entrypoint, ".") {
		add("entrypoint: must be a file name inside the tool folder")
	}
	if m.Lane != "" && !laneRe.MatchString(m.Lane) {
		add("lane: %q must be lowercase letters, digits, dashes and underscores", m.Lane)
	}
	m.timeout = 0
	if m.Timeout != "" {
		d, err := config.ParseDuration(m.Timeout)
		if err != nil || d <= 0 {
			add("timeout: invalid duration %q", m.Timeout)
		}
		m.timeout = d
	}

	secretNames := map[string]bool{}
	for i, s := range m.Secrets {
		if !nameRe.MatchString(s.Name) {
			add("secrets[%d].name: %q must match %s", i, s.Name, nameRe)
		}
		if secretNames[s.Name] {
			add("secrets[%d].name: duplicate %q", i, s.Name)
		}
		secretNames[s.Name] = true
		if s.Type != "file" && s.Type != "value" {
			add("secrets[%d].type: must be file or value", i)
		}
	}

	paramNames := map[string]bool{}
	for i := range m.Params {
		pr := &m.Params[i]
		if pr.Type == "" {
			pr.Type = TypeString
		}
		where := fmt.Sprintf("params[%d] (%s)", i, pr.Name)
		if !nameRe.MatchString(pr.Name) {
			add("%s.name: must match %s", where, nameRe)
		}
		if paramNames[pr.Name] {
			add("%s.name: duplicate", where)
		}
		paramNames[pr.Name] = true
		if !slices.Contains(paramTypes, pr.Type) {
			add("%s.type: %q is not one of %s", where, pr.Type, strings.Join(paramTypes, ", "))
			continue
		}
		if (pr.Type == TypeSelect || pr.Type == TypeMultiselect) && len(pr.Options) == 0 {
			add("%s.options: required for %s", where, pr.Type)
		}
		if len(pr.Options) > 0 && pr.Type != TypeSelect && pr.Type != TypeMultiselect {
			add("%s.options: only allowed for select and multiselect", where)
		}
		pr.patternRe = nil
		if pr.Pattern != "" {
			re, err := regexp.Compile(pr.Pattern)
			if err != nil {
				add("%s.pattern: %v", where, err)
			}
			pr.patternRe = re
		}
		if pr.Default != nil {
			if _, err := pr.coerce(pr.Default); err != nil {
				add("%s.default: %v", where, err)
			}
		}
	}

	m.subdirTpl = nil
	if m.Output != nil && m.Output.Subdir != "" {
		t, err := template.New("subdir").Funcs(templateFuncs).Option("missingkey=zero").Parse(m.Output.Subdir)
		if err != nil {
			add("output.subdir: %v", err)
		}
		m.subdirTpl = t
	}

	m.library = nil
	if m.Library != nil {
		lib, problems := compileLibrary(m.Library)
		p = append(p, problems...)
		m.library = lib
	}

	if m.Dedup != nil {
		switch m.Dedup.DefaultScope {
		case "", ScopeFolder, ScopeTool, ScopePlatform, ScopeOff:
		default:
			add("dedup.default_scope: must be folder, tool, platform or off")
		}
		for _, a := range m.Dedup.Archives {
			if a != ArchiveGalleryDL && a != ArchiveYtDLP {
				add("dedup.archives: %q must be gallery-dl or yt-dlp", a)
				continue
			}
			if m.Library == nil || m.Library.Archive[a] == "" {
				add("dedup.archives: %q needs library.archive.%s", a, a)
			}
		}
		if m.Library == nil {
			add("dedup: needs a library section")
		}
	}

	m.resumeRe = nil
	if m.Resume != nil {
		if !nameRe.MatchString(m.Resume.Param) {
			add("resume.param: must match %s", nameRe)
		}
		if m.Resume.Pattern != "" {
			re, err := regexp.Compile(m.Resume.Pattern)
			switch {
			case err != nil:
				add("resume.pattern: %v", err)
			case re.SubexpIndex("token") < 0:
				add("resume.pattern: needs a named group (?P<token>...)")
			default:
				m.resumeRe = re
			}
		}
	}

	if len(p) > 0 {
		return &ValidationError{Problems: p}
	}
	return nil
}

// TimeoutDuration is the parsed timeout (0 = none).
func (m *Manifest) TimeoutDuration() time.Duration { return m.timeout }

// LaneName is the concurrency lane (defaults to the slug).
func (m *Manifest) LaneName() string {
	if m.Lane != "" {
		return m.Lane
	}
	return m.Slug
}

// ResumeRegexp returns the compiled resume pattern, or nil.
func (m *Manifest) ResumeRegexp() *regexp.Regexp { return m.resumeRe }

// Param returns the param with the given name.
func (m *Manifest) Param(name string) *Param {
	for i := range m.Params {
		if m.Params[i].Name == name {
			return &m.Params[i]
		}
	}
	return nil
}

// DefaultScope returns the dedup scope used when the run doesn't set one.
func (m *Manifest) DefaultScope() string {
	if m.Dedup == nil || m.Library == nil {
		return ScopeOff
	}
	if m.Dedup.DefaultScope == "" {
		return ScopeFolder
	}
	return m.Dedup.DefaultScope
}

// RenderSubdir evaluates output.subdir with the param values. The result is a
// clean relative path (possibly empty).
func (m *Manifest) RenderSubdir(values map[string]any) (string, error) {
	if m.subdirTpl == nil {
		return "", nil
	}
	var buf bytes.Buffer
	if err := m.subdirTpl.Execute(&buf, values); err != nil {
		return "", fmt.Errorf("output.subdir: %w", err)
	}
	s := strings.Trim(strings.TrimSpace(buf.String()), "/")
	if s == "" {
		return "", nil
	}
	for _, seg := range strings.Split(s, "/") {
		if seg == "" || seg == "." || seg == ".." || strings.ContainsRune(seg, 0) {
			return "", fmt.Errorf("output.subdir: invalid path %q", s)
		}
	}
	return s, nil
}

// Marshal renders the manifest as YAML.
func (m *Manifest) Marshal() ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(m); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

var templateFuncs = template.FuncMap{
	"lower":      strings.ToLower,
	"upper":      strings.ToUpper,
	"trim":       strings.TrimSpace,
	"trimPrefix": func(prefix, s string) string { return strings.TrimPrefix(s, prefix) },
	"trimSuffix": func(suffix, s string) string { return strings.TrimSuffix(s, suffix) },
	"replace":    func(old, repl, s string) string { return strings.ReplaceAll(s, old, repl) },
	"regexReplaceAll": func(pattern, repl, s string) (string, error) {
		re, err := regexp.Compile(pattern)
		if err != nil {
			return "", err
		}
		return re.ReplaceAllString(s, repl), nil
	},
	// safe turns a value into a single safe path segment.
	"safe": func(s string) string {
		s = strings.Map(func(r rune) rune {
			if r == '/' || r == '\\' || r == 0 || r < 32 {
				return '_'
			}
			return r
		}, strings.TrimSpace(s))
		if s == "." || s == ".." {
			return "_"
		}
		return s
	},
}
