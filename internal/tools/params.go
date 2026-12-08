package tools

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// FolderValue is the value of a folder param: a {root, rel} pair, resolved to
// an absolute path by the job layer.
type FolderValue struct {
	Root string `json:"root"`
	Rel  string `json:"rel"`
	Path string `json:"path,omitempty"` // filled in after resolution
}

// coerce converts a raw JSON/YAML value to the param's typed value:
// string (string/text/url/args/select), []string (urls/multiselect),
// int64 (int), bool (bool), FolderValue (folder).
func (p *Param) coerce(v any) (any, error) {
	switch p.Type {
	case TypeString, TypeText, TypeURL, TypeArgs, TypeSelect:
		s, ok := v.(string)
		if !ok {
			if v == nil {
				return "", nil
			}
			switch n := v.(type) {
			case int, int64, float64:
				s = fmt.Sprint(n)
			default:
				return nil, fmt.Errorf("must be a string")
			}
		}
		if p.Type == TypeSelect && s != "" && !p.hasOption(s) {
			return nil, fmt.Errorf("%q is not one of the options", s)
		}
		if p.Type == TypeArgs {
			if _, err := SplitArgs(s); err != nil {
				return nil, err
			}
		}
		return s, nil
	case TypeURLs, TypeMultiselect:
		var list []string
		switch x := v.(type) {
		case nil:
		case string:
			if p.Type == TypeMultiselect {
				list = strings.Split(x, ",")
			} else {
				list = strings.FieldsFunc(x, func(r rune) bool { return r == '\n' || r == '\r' })
			}
		case []string:
			list = x
		case []any:
			for _, e := range x {
				s, ok := e.(string)
				if !ok {
					return nil, fmt.Errorf("must be a list of strings")
				}
				list = append(list, s)
			}
		default:
			return nil, fmt.Errorf("must be a list of strings")
		}
		out := make([]string, 0, len(list))
		for _, s := range list {
			s = strings.TrimSpace(s)
			if s == "" || slices.Contains(out, s) {
				continue
			}
			if p.Type == TypeMultiselect && !p.hasOption(s) {
				return nil, fmt.Errorf("%q is not one of the options", s)
			}
			out = append(out, s)
		}
		return out, nil
	case TypeInt:
		switch x := v.(type) {
		case nil:
			return nil, nil
		case int:
			return int64(x), nil
		case int64:
			return x, nil
		case float64:
			if x != math.Trunc(x) || math.Abs(x) > 1<<53 {
				return nil, fmt.Errorf("must be a whole number")
			}
			return int64(x), nil
		case string:
			if strings.TrimSpace(x) == "" {
				return nil, nil
			}
			n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
			if err != nil {
				return nil, fmt.Errorf("must be a whole number")
			}
			return n, nil
		default:
			return nil, fmt.Errorf("must be a whole number")
		}
	case TypeBool:
		switch x := v.(type) {
		case nil:
			return false, nil
		case bool:
			return x, nil
		case string:
			switch strings.ToLower(strings.TrimSpace(x)) {
			case "1", "true", "yes", "on":
				return true, nil
			case "", "0", "false", "no", "off":
				return false, nil
			}
		case float64:
			return x != 0, nil
		case int:
			return x != 0, nil
		}
		return nil, fmt.Errorf("must be true or false")
	case TypeFolder:
		switch x := v.(type) {
		case nil:
			return nil, nil
		case FolderValue:
			return x, nil
		case map[string]any:
			root, _ := x["root"].(string)
			rel, _ := x["rel"].(string)
			if root == "" {
				return nil, nil
			}
			return FolderValue{Root: root, Rel: rel}, nil
		default:
			return nil, fmt.Errorf("must be a folder {root, rel}")
		}
	}
	return nil, fmt.Errorf("unknown type %q", p.Type)
}

func (p *Param) hasOption(v string) bool {
	for _, o := range p.Options {
		if o.Value == v {
			return true
		}
	}
	return false
}

func isEmpty(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []string:
		return len(x) == 0
	}
	return false
}

// Values are validated, typed param values keyed by param name.
type Values map[string]any

// FieldErrors maps param names to messages.
type FieldErrors map[string]string

func (f FieldErrors) Error() string {
	parts := make([]string, 0, len(f))
	for k, v := range f {
		parts = append(parts, k+": "+v)
	}
	slices.Sort(parts)
	return "invalid parameters: " + strings.Join(parts, "; ")
}

// ValidateParams checks raw input against the manifest, applies defaults and
// returns typed values. Unknown keys are rejected.
func (m *Manifest) ValidateParams(raw map[string]any) (Values, error) {
	errs := FieldErrors{}
	out := Values{}
	for k := range raw {
		if m.Param(k) == nil {
			errs[k] = "unknown parameter"
		}
	}
	for i := range m.Params {
		p := &m.Params[i]
		v, present := raw[p.Name]
		if !present || isEmpty(v) {
			if p.Default != nil {
				v = p.Default
			}
		}
		tv, err := p.coerce(v)
		if err != nil {
			errs[p.Name] = err.Error()
			continue
		}
		if p.Required && p.Type != TypeBool && isEmpty(tv) {
			errs[p.Name] = "required"
			continue
		}
		if err := p.check(tv); err != nil {
			errs[p.Name] = err.Error()
			continue
		}
		if tv != nil {
			out[p.Name] = tv
		}
	}
	if len(errs) > 0 {
		return out, errs
	}
	return out, nil
}

func (p *Param) check(v any) error {
	switch x := v.(type) {
	case string:
		if x == "" {
			return nil
		}
		if p.Type == TypeURL {
			if err := checkURL(x); err != nil {
				return err
			}
		}
		if p.patternRe != nil && !p.patternRe.MatchString(x) {
			return fmt.Errorf("does not match the expected format")
		}
	case []string:
		for _, s := range x {
			if p.Type == TypeURLs {
				if err := checkURL(s); err != nil {
					return fmt.Errorf("%s: %w", s, err)
				}
			}
			if p.patternRe != nil && !p.patternRe.MatchString(s) {
				return fmt.Errorf("%q does not match the expected format", s)
			}
		}
	case int64:
		if p.Min != nil && x < *p.Min {
			return fmt.Errorf("must be at least %d", *p.Min)
		}
		if p.Max != nil && x > *p.Max {
			return fmt.Errorf("must be at most %d", *p.Max)
		}
	}
	return nil
}

func checkURL(s string) error {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("must be an http(s) URL")
	}
	return nil
}

// EnvName is the environment variable for a param.
func EnvName(prefix, name string) string { return prefix + strings.ToUpper(name) }

// Env renders params as CT_PARAM_* variables and returns the extra argv from
// args params. Folder values must already be resolved (Path set).
func (m *Manifest) Env(values Values) (env []string, argv []string, err error) {
	for i := range m.Params {
		p := &m.Params[i]
		v, ok := values[p.Name]
		var s string
		if ok {
			switch x := v.(type) {
			case string:
				s = x
			case []string:
				sep := ","
				if p.Type == TypeURLs {
					sep = "\n"
				}
				s = strings.Join(x, sep)
			case int64:
				s = strconv.FormatInt(x, 10)
			case bool:
				if x {
					s = "1"
				}
			case FolderValue:
				if x.Path == "" {
					return nil, nil, fmt.Errorf("folder param %s was not resolved", p.Name)
				}
				s = x.Path
			}
		}
		if strings.ContainsRune(s, 0) {
			return nil, nil, fmt.Errorf("param %s contains a NUL byte", p.Name)
		}
		env = append(env, EnvName("CT_PARAM_", p.Name)+"="+s)
		if p.Type == TypeArgs && s != "" {
			words, err := SplitArgs(s)
			if err != nil {
				return nil, nil, fmt.Errorf("param %s: %w", p.Name, err)
			}
			argv = append(argv, words...)
		}
	}
	return env, argv, nil
}

// ParamsJSON renders the typed values for $CT_PARAMS_JSON (folders as paths).
func (m *Manifest) ParamsJSON(values Values) ([]byte, error) {
	out := map[string]any{}
	for k, v := range values {
		if f, ok := v.(FolderValue); ok {
			out[k] = f.Path
			continue
		}
		out[k] = v
	}
	return json.MarshalIndent(out, "", "  ")
}

// DecodeValues re-types values stored as JSON (e.g. in the jobs table).
func (m *Manifest) DecodeValues(data []byte) (Values, error) {
	var raw map[string]any
	if len(data) > 0 {
		if err := json.Unmarshal(data, &raw); err != nil {
			return nil, err
		}
	}
	// Drop params that no longer exist in the manifest (tool was edited).
	for k := range raw {
		if m.Param(k) == nil {
			delete(raw, k)
		}
	}
	vals, err := m.ValidateParams(raw)
	if err != nil {
		return vals, err
	}
	return vals, nil
}
