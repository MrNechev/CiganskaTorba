package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// bearer sends a request with only an API token: no cookie, no Origin header,
// like contrib/push-cookies does.
func (e *testEnv) bearer(method, path, token string, body any) (*http.Response, map[string]any) {
	e.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(context.Background(), method, e.srv.URL+"/api/v1"+path, strings.NewReader(string(b)))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp, out
}

const secretTool = `schema: 1
slug: needs-cookies
title: Needs cookies
entrypoint: run.sh
secrets:
  - { name: site_cookies, type: file, required: true, help: cookies.txt for example.org }
  - { name: api_key, type: value }
`

const secretScript = `#!/usr/bin/env bash
set -eu
echo "file=$CT_SECRET_SITE_COOKIES mode=$(stat -c %a "$CT_SECRET_SITE_COOKIES")"
grep sessionid "$CT_SECRET_SITE_COOKIES"
echo "key=${CT_SECRET_API_KEY:-unset}"
`

func TestSecretsAndTokens(t *testing.T) {
	e := newJobEnv(t)
	e.login()
	dir := filepath.Join(e.cfg.ConfigDir, "tools", "needs-cookies")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "tool.yaml"), []byte(secretTool), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "run.sh"), []byte(secretScript), 0o755)
	if resp, _ := e.do("POST", "/tools/reload", nil); resp.StatusCode != 200 {
		t.Fatal("reload failed")
	}

	// Declared but missing secrets are listed.
	_, body := e.do("GET", "/secrets", nil)
	list := body["secrets"].([]any)
	if len(list) != 2 || list[1].(map[string]any)["name"] != "site_cookies" || list[1].(map[string]any)["status"] != "missing" {
		t.Fatalf("declared secrets: %v", list)
	}
	// A job can't be created while a required secret is missing.
	resp, body := e.do("POST", "/jobs", map[string]any{"tool": "needs-cookies", "params": map[string]any{}})
	if resp.StatusCode != 400 || body["fields"].(map[string]any)["_secret_site_cookies"] == nil {
		t.Fatalf("missing secret: %d %v", resp.StatusCode, body)
	}

	// Tokens: created with a session, shown once.
	resp, body = e.do("POST", "/tokens", map[string]string{"name": "laptop"})
	if resp.StatusCode != 201 {
		t.Fatalf("create token: %d %v", resp.StatusCode, body)
	}
	token := body["token"].(string)
	tokenID := body["info"].(map[string]any)["id"].(float64)
	_, body = e.do("GET", "/tokens", nil)
	if toks := body["tokens"].([]any); len(toks) != 1 || strings.Contains(fmt.Sprint(toks), token) {
		t.Fatalf("token list: %v", toks)
	}

	// push-cookies style upload: bearer token, no cookie, no Origin.
	cookies := "# Netscape HTTP Cookie File\n.example.org\tTRUE\t/\tTRUE\t1900000000\tsessionid\tSUPERSECRETSESSION\n"
	resp, body = e.bearer("PUT", "/secrets/site_cookies", token, map[string]string{"value": cookies})
	if resp.StatusCode != 200 || body["secret"].(map[string]any)["updated_via"] != "token:laptop" {
		t.Fatalf("bearer put: %d %v", resp.StatusCode, body)
	}
	// POST is accepted as well.
	if resp, _ := e.bearer("POST", "/secrets/api_key", token, map[string]string{"value": "key-0123456789"}); resp.StatusCode != 200 {
		t.Fatalf("bearer post: %d", resp.StatusCode)
	}
	// Tokens only reach the endpoints meant for them.
	for _, c := range []struct{ method, path string }{{"GET", "/secrets"}, {"DELETE", "/secrets/api_key"}, {"GET", "/jobs"}, {"POST", "/tokens"}} {
		if resp, _ := e.bearer(c.method, c.path, token, map[string]string{}); resp.StatusCode != 401 {
			t.Errorf("%s %s with token: %d, want 401", c.method, c.path, resp.StatusCode)
		}
	}
	if resp, _ := e.bearer("PUT", "/secrets/site_cookies", "ct_wrong", map[string]string{"value": "x"}); resp.StatusCode != 401 {
		t.Errorf("bad token: %d", resp.StatusCode)
	}
	// Type must match what tools declare.
	if resp, _ := e.do("PUT", "/secrets/api_key", map[string]string{"type": "file", "value": "x"}); resp.StatusCode != 400 {
		t.Errorf("type mismatch accepted: %d", resp.StatusCode)
	}

	// The API never returns values.
	_, listBody := e.do("GET", "/secrets", nil)
	all, _ := json.Marshal(listBody)
	if strings.Contains(string(all), "SUPERSECRET") || strings.Contains(string(all), "key-0123456789") {
		t.Fatal("secret value leaked by the API")
	}

	// A job gets the file (0600) and the value; both are masked in the log.
	resp, job := e.do("POST", "/jobs", map[string]any{"tool": "needs-cookies", "params": map[string]any{}})
	if resp.StatusCode != 201 {
		t.Fatalf("create: %d %v", resp.StatusCode, job)
	}
	j := e.waitJob(job["id"].(float64))
	if j["status"] != "succeeded" {
		t.Fatalf("job: %v", j)
	}
	logText := readAll(t, filepath.Join(e.cfg.ConfigDir, "logs"))
	if strings.Contains(logText, "SUPERSECRETSESSION") || strings.Contains(logText, "key-0123456789") {
		t.Fatalf("secret leaked into the log:\n%s", logText)
	}
	if !strings.Contains(logText, "mode=600") || !strings.Contains(logText, "sessionid\t****") || !strings.Contains(logText, "key=****") {
		t.Fatalf("unexpected log:\n%s", logText)
	}
	_, body = e.do("GET", "/secrets", nil)
	for _, s := range body["secrets"].([]any) {
		m := s.(map[string]any)
		if m["name"] == "site_cookies" && m["last_used_job_id"] != job["id"] {
			t.Errorf("secret meta after use: %v", m)
		}
	}

	// Revoked tokens stop working.
	if resp, _ := e.do("DELETE", fmt.Sprintf("/tokens/%d", int(tokenID)), nil); resp.StatusCode != 204 {
		t.Fatalf("delete token: %d", resp.StatusCode)
	}
	if resp, _ := e.bearer("PUT", "/secrets/site_cookies", token, map[string]string{"value": cookies}); resp.StatusCode != 401 {
		t.Errorf("revoked token still works: %d", resp.StatusCode)
	}
	if resp, _ := e.do("DELETE", "/secrets/api_key", nil); resp.StatusCode != 204 {
		t.Errorf("delete secret: %d", resp.StatusCode)
	}
}

// readAll concatenates every file under dir.
func readAll(t *testing.T, dir string) string {
	t.Helper()
	var sb strings.Builder
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			sb.Write(b)
		}
		return nil
	})
	return sb.String()
}
