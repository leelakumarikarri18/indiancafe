package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileDeploymentConfiguration(t *testing.T) {
	t.Setenv("TRUSTED_PROXY_CIDRS", "")
	file := filepath.Join(t.TempDir(), "requests.json")
	env := map[string]string{"ADMIN_PASSWORD": testPassword, "COOKIE_SECURE": "false", "CAFE_DATA_FILE": file}
	a, err := configuredApp(func(k string) string { return env[k] })
	if err != nil || a.unavailable {
		t.Fatalf("file setup failed: %v", err)
	}
	b, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(b), `"records": {}`) {
		t.Fatalf("initial file: %s %v", b, err)
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost/readyz", nil))
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	_, c := request(t, a, "login", `{"password":"`+testPassword+`"}`, "", 200)
	request(t, a, "list", "", strings.Split(c, ";")[0], 200)
}
func TestUnavailableDeployment(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  map[string]string
		want string
	}{
		{"stateless", map[string]string{"VERCEL": "1", "ADMIN_PASSWORD": testPassword}, "persistent volume"},
		{"missing-password", map[string]string{}, "ADMIN_PASSWORD"},
		{"invalid-origin", map[string]string{"ADMIN_PASSWORD": testPassword, "PUBLIC_ORIGIN": "http://localhost:3000"}, "PUBLIC_ORIGIN"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, err := configuredApp(func(k string) string { return tc.env[k] })
			if err != nil || !a.unavailable {
				t.Fatalf("expected unavailable: %v", err)
			}
			v, _ := request(t, a, "session", "", "", 503)
			if !strings.Contains(v["error"].(string), "Owner service is unavailable") || strings.Contains(v["error"].(string), tc.want) || strings.Contains(v["error"].(string), testPassword) {
				t.Fatal(v)
			}
			for _, path := range []string{"/", "/admin", "/menu.js", "/readyz"} {
				w := httptest.NewRecorder()
				a.ServeHTTP(w, httptest.NewRequest("GET", "https://example.com"+path, nil))
				want := 200
				if path == "/readyz" {
					want = 503
				}
				if w.Code != want {
					t.Fatal(path, w.Code)
				}
			}
		})
	}
}
func TestCorruptFilePreserved(t *testing.T) {
	file := filepath.Join(t.TempDir(), "requests.json")
	raw := []byte(`broken`)
	if err := os.WriteFile(file, raw, 0600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"ADMIN_PASSWORD": testPassword, "COOKIE_SECURE": "false", "CAFE_DATA_FILE": file}
	a, err := configuredApp(func(k string) string { return env[k] })
	if err != nil || !a.unavailable {
		t.Fatal("expected unavailable", err)
	}
	b, err := os.ReadFile(file)
	if err != nil || string(b) != string(raw) {
		t.Fatal("corrupt file overwritten", err)
	}
}

func TestVercelOriginThroughProxy(t *testing.T) {
	file := filepath.Join(t.TempDir(), "requests.json")
	env := map[string]string{"ADMIN_PASSWORD": testPassword, "COOKIE_SECURE": "true", "PUBLIC_ORIGIN": "https://indiancafeuk.vercel.app, https://origin.indiancafe.uk, https://indiancafe.uk", "CAFE_DATA_FILE": file}
	a, err := configuredApp(func(k string) string { return env[k] })
	if err != nil || a.unavailable {
		t.Fatalf("setup: %v", err)
	}
	for _, origin := range []string{"https://indiancafeuk.vercel.app", "https://indiancafe.uk", "https://origin.indiancafe.uk", "https://other.vercel.app", "http://indiancafeuk.vercel.app"} {
		r := httptest.NewRequest("POST", "https://origin.indiancafe.uk/api/cafe?action=login", strings.NewReader(`{"password":"`+testPassword+`"}`))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Cafe-Request", "1")
		r.Header.Set("X-Forwarded-Host", "indiancafeuk.vercel.app")
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if origin == "https://other.vercel.app" || strings.HasPrefix(origin, "http:") {
			if w.Code != 403 {
				t.Fatal(origin, w.Code)
			}
			continue
		}
		if w.Code != 200 || !strings.Contains(w.Header().Get("Set-Cookie"), "Secure") || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(origin, w.Code, w.Header())
		}
		request(t, a, "list", "", strings.Split(w.Header().Get("Set-Cookie"), ";")[0], 200)
	}
	for _, path := range []string{"/admin.html", "/menu.js", "/readyz"} {
		w := httptest.NewRecorder()
		a.ServeHTTP(w, httptest.NewRequest("GET", "https://origin.indiancafe.uk"+path, nil))
		if w.Code != 200 {
			t.Fatal(path, w.Code)
		}
	}
}

func TestLocalComposeOrigins(t *testing.T) {
	file := filepath.Join(t.TempDir(), "requests.json")
	env := map[string]string{"ADMIN_PASSWORD": testPassword, "COOKIE_SECURE": "false", "PUBLIC_ORIGIN": "http://localhost:3000,http://127.0.0.1:3000", "CAFE_DATA_FILE": file}
	a, err := configuredApp(func(k string) string { return env[k] })
	if err != nil || a.unavailable {
		t.Fatalf("local compose setup: %v", err)
	}
	for _, origin := range []string{"http://localhost:3000", "http://127.0.0.1:3000", "https://untrusted.example"} {
		r := httptest.NewRequest("POST", "http://localhost:3000/api/cafe?action=login", strings.NewReader(`{"password":"`+testPassword+`"}`))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Cafe-Request", "1")
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if origin == "https://untrusted.example" {
			if w.Code != 403 {
				t.Fatal(origin, w.Code)
			}
			continue
		}
		if w.Code != 200 || strings.Contains(w.Header().Get("Set-Cookie"), "Secure") {
			t.Fatal(origin, w.Code, w.Header())
		}
		request(t, a, "session", "", strings.Split(w.Header().Get("Set-Cookie"), ";")[0], 200)
	}
}
