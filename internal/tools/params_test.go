package tools

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

func mustManifest(t *testing.T) *Manifest {
	t.Helper()
	m, err := Parse([]byte(igManifest))
	if err != nil {
		t.Fatal(err)
	}
	m.Params = append(m.Params,
		Param{Name: "urls", Type: TypeURLs},
		Param{Name: "notes", Type: TypeText},
		Param{Name: "dir", Type: TypeFolder},
		Param{Name: "page", Type: TypeURL},
	)
	return m
}

func TestValidateParams(t *testing.T) {
	m := mustManifest(t)
	vals, err := m.ValidateParams(map[string]any{
		"user":       "@natgeo",
		"dry_run":    true,
		"limit":      float64(10),
		"extra_args": `--range 1-5 -o "filename=a b"`,
		"urls":       "https://a.example/x\n\n https://b.example/y \nhttps://a.example/x",
		"dir":        map[string]any{"root": "array", "rel": "x"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(vals["include"], []string{"posts", "reels"}) {
		t.Errorf("default multiselect: %v", vals["include"])
	}
	if vals["quality"] != "best" || vals["limit"] != int64(10) || vals["dry_run"] != true {
		t.Errorf("values: %v", vals)
	}
	if !reflect.DeepEqual(vals["urls"], []string{"https://a.example/x", "https://b.example/y"}) {
		t.Errorf("urls: %v", vals["urls"])
	}
	if vals["dir"] != (FolderValue{Root: "array", Rel: "x"}) {
		t.Errorf("folder: %v", vals["dir"])
	}
}

func TestValidateParamsErrors(t *testing.T) {
	m := mustManifest(t)
	_, err := m.ValidateParams(map[string]any{
		"include":    []any{"posts", "tv"},
		"limit":      "abc",
		"extra_args": `--x "unterminated`,
		"urls":       "ftp://x",
		"page":       "not a url",
		"quality":    "4k",
		"nope":       1,
	})
	fe, ok := err.(FieldErrors)
	if !ok {
		t.Fatalf("want FieldErrors, got %v", err)
	}
	for _, k := range []string{"user", "include", "limit", "extra_args", "urls", "page", "quality", "nope"} {
		if fe[k] == "" {
			t.Errorf("no error for %s (%v)", k, fe)
		}
	}
	_, err = m.ValidateParams(map[string]any{"user": "bad user!", "limit": 5000})
	fe = err.(FieldErrors)
	if fe["user"] == "" || fe["limit"] == "" {
		t.Errorf("pattern/max not enforced: %v", fe)
	}
}

func TestEnv(t *testing.T) {
	m := mustManifest(t)
	vals, err := m.ValidateParams(map[string]any{
		"user": "natgeo", "include": []any{"reels", "posts"}, "dry_run": false, "limit": 3,
		"extra_args": `--sleep 2 -o 'directory=[]' $HOME`, "urls": []any{"https://a.example/1", "https://a.example/2"},
		"dir": map[string]any{"root": "array", "rel": "x"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.Env(vals); err == nil {
		t.Fatal("unresolved folder accepted")
	}
	f := vals["dir"].(FolderValue)
	f.Path = "/data/array/x"
	vals["dir"] = f
	env, argv, err := m.Env(vals)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"CT_PARAM_USER=natgeo",
		"CT_PARAM_INCLUDE=reels,posts",
		"CT_PARAM_DRY_RUN=",
		"CT_PARAM_LIMIT=3",
		"CT_PARAM_QUALITY=best",
		"CT_PARAM_EXTRA_ARGS=--sleep 2 -o 'directory=[]' $HOME",
		"CT_PARAM_URLS=https://a.example/1\nhttps://a.example/2",
		"CT_PARAM_NOTES=",
		"CT_PARAM_DIR=/data/array/x",
		"CT_PARAM_PAGE=",
	}
	if !slices.Equal(env, want) {
		t.Errorf("env:\n%q\nwant\n%q", env, want)
	}
	if !slices.Equal(argv, []string{"--sleep", "2", "-o", "directory=[]", "$HOME"}) {
		t.Errorf("argv: %q", argv)
	}
	js, _ := m.ParamsJSON(vals)
	var back map[string]any
	_ = json.Unmarshal(js, &back)
	if back["dir"] != "/data/array/x" || back["limit"] != float64(3) {
		t.Errorf("params json: %s", js)
	}
	// stored values decode back to the same typed values
	stored, _ := json.Marshal(vals)
	again, err := m.DecodeValues(stored)
	if err != nil || again["limit"] != int64(3) || !reflect.DeepEqual(again["include"], []string{"reels", "posts"}) {
		t.Errorf("decode: %v %v", again, err)
	}
	if env, _, _ := m.Env(Values{"dry_run": true}); !slices.Contains(env, "CT_PARAM_DRY_RUN=1") {
		t.Error("bool true should be 1")
	}
}

func TestSplitArgs(t *testing.T) {
	cases := map[string][]string{
		``:                                    nil,
		`  a   b  `:                           {"a", "b"},
		`--range 1-5`:                         {"--range", "1-5"},
		`-o "filename=a b"`:                   {"-o", "filename=a b"},
		`'single $HOME' "dq \"x\" \$y \n"`:    {"single $HOME", `dq "x" $y \n`},
		`a\ b c`:                              {"a b", "c"},
		`$(rm -rf /) ; echo hi && x | y`:      {"$(rm", "-rf", "/)", ";", "echo", "hi", "&&", "x", "|", "y"},
		"`whoami` ~ *.jpg #comment":           {"`whoami`", "~", "*.jpg", "#comment"},
		`''`:                                  {""},
		`a"b"'c'`:                             {"abc"},
		"line1 \\\nline2":                     {"line1", "line2"},
		`-o 'actions={"error:^x": "exit 1"}'`: {"-o", `actions={"error:^x": "exit 1"}`},
	}
	for in, want := range cases {
		got, err := SplitArgs(in)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("SplitArgs(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{`"open`, `'open`, `trailing\`} {
		if _, err := SplitArgs(bad); err == nil {
			t.Errorf("SplitArgs(%q) should fail", bad)
		}
	}
}
