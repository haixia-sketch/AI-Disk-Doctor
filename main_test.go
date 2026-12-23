package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Exercise the real handler without a browser, network listener or folder picker.
func testApp(t *testing.T) *app {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	return newApp(ctx, stop, "127.0.0.1:12345")
}

func request(a *app, path string, body []byte) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "http://"+a.host+path, bytes.NewReader(body))
	r.Header.Set("Origin", "http://"+a.host)
	r.Header.Set("X-Session", a.token)
	r.Header.Set("Content-Type", "application/json")
	return r
}

func api(t *testing.T, a *app, path string, body []byte, code int, out any) {
	t.Helper()
	w := httptest.NewRecorder()
	a.ServeHTTP(w, request(a, path, body))
	if w.Code != code || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("%s: expected %d JSON, got %d %s", path, code, w.Code, w.Body)
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
}

func TestSessionGuards(t *testing.T) {
	a := testApp(t)
	other := testApp(t)
	for _, tc := range []struct {
		name   string
		change func(*http.Request)
	}{
		{"other host", func(r *http.Request) { r.Host = "example.org" }},
		{"GET", func(r *http.Request) { r.Method = http.MethodGet }},
		{"no origin", func(r *http.Request) { r.Header.Del("Origin") }},
		{"foreign origin", func(r *http.Request) { r.Header.Set("Origin", "https://example.org") }},
		{"missing token", func(r *http.Request) { r.Header.Del("X-Session") }},
		{"other session", func(r *http.Request) { r.Header.Set("X-Session", other.token) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := request(a, "/api/state", nil)
			tc.change(r)
			w := httptest.NewRecorder()
			a.ServeHTTP(w, r)
			if w.Code != http.StatusForbidden || strings.Contains(w.Body.String(), a.token) {
				t.Errorf("unexpected response: %d %s", w.Code, w.Body)
			}
		})
	}
}

func TestDashboardAssets(t *testing.T) {
	a := testApp(t)
	assets, err := web.ReadDir("web")
	if err != nil {
		t.Fatal(err)
	}
	for _, asset := range assets {
		path := "/" + asset.Name()
		if path == "/index.html" {
			path = "/" // http.FileServer redirects the explicit index file
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, httptest.NewRequest("GET", "http://"+a.host+path, nil))
		if w.Code != 200 || w.Body.Len() == 0 || strings.Contains(w.Body.String(), a.token) {
			t.Errorf("invalid response for %s, status %d", path, w.Code)
		}
		if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Frame-Options") != "DENY" {
			t.Errorf("missing privacy headers for %s", path)
		}
	}
	for target, code := range map[string]int{"http://example.org/": 403, "http://" + a.host + "/main.go": 404} {
		w := httptest.NewRecorder()
		a.ServeHTTP(w, httptest.NewRequest("GET", target, nil))
		if w.Code != code {
			t.Errorf("%s: got %d, want %d", target, w.Code, code)
		}
	}
}

func scanBody(t *testing.T, roots ...string) []byte {
	t.Helper()
	data, err := json.Marshal(map[string][]string{"roots": roots})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestScanValidation(t *testing.T) {
	a := testApp(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "not-a-folder")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{
		[]byte("{"), []byte("{}"), []byte(`{"roots":[]}`),
		scanBody(t, "."), scanBody(t, file), scanBody(t, filepath.Join(dir, "missing")),
		scanBody(t, dir, "relative"), scanBody(t, slices.Repeat([]string{dir}, 65)...),
	} {
		var failure struct{ Error string }
		api(t, a, "/api/scan", data, 400, &failure)
		if failure.Error == "" {
			t.Errorf("missing error for %s", data)
		}
	}
	var s status
	api(t, a, "/api/state", nil, 200, &s)
	if s.State != "idle" {
		t.Fatalf("invalid request started work: %+v", s)
	}
	api(t, a, "/api/report", nil, 404, nil)
}

func TestScanAndReport(t *testing.T) {
	a := testApp(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const weights = "tiny duplicate"
	const workflow = `{"nodes":[{"type":"LoraLoader","widgets_values":["a.safetensors"]}]}`
	for name, content := range map[string]string{
		"a.safetensors": weights, "b.safetensors": weights, "workflow.json": workflow,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var accepted bool
	api(t, a, "/api/scan", scanBody(t, dir), 200, &accepted)
	if !accepted {
		t.Fatal("scan rejected")
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		var s status
		api(t, a, "/api/state", nil, 200, &s)
		if s.State == "done" {
			break
		}
		if s.State != "running" || time.Now().After(deadline) {
			t.Fatalf("scan did not finish normally: %+v", s)
		}
		time.Sleep(5 * time.Millisecond)
	}
	var got result
	api(t, a, "/api/report", nil, 200, &got)
	if !slices.Equal(got.Roots, []string{dir}) || got.Finished.IsZero() ||
		len(got.Report.Models) != 2 || got.Report.Sources != 1 || got.Report.Skipped != 0 {
		t.Fatalf("unexpected report: %+v", got)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(weights)))
	want := map[string]int{filepath.Join(dir, "a.safetensors"): 1, filepath.Join(dir, "b.safetensors"): 0}
	for _, m := range got.Report.Models {
		refs, ok := want[m.Path]
		if !ok || m.Digest != digest || m.Size != int64(len(weights)) || m.Refs != refs {
			t.Errorf("unexpected model: %+v", m)
		}
		delete(want, m.Path)
	}
}
