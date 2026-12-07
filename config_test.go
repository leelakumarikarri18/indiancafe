package main

import (
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeploymentConfiguration(t *testing.T) {
	t.Setenv("TRUSTED_PROXY_CIDRS", "")
	cases := []struct {
		name        string
		env         map[string]string
		unavailable bool
		want        string
	}{
		{"screenshot-missing-redis", map[string]string{"VERCEL": "1", "ADMIN_PASSWORD": testPassword}, true, "UPSTASH_REDIS_REST_URL"},
		{"missing-password", map[string]string{"VERCEL": "1", "UPSTASH_REDIS_REST_URL": "https://example.com", "UPSTASH_REDIS_REST_TOKEN": "fake"}, true, "ADMIN_PASSWORD"},
		{"cloud-ready", map[string]string{"VERCEL": "1", "ADMIN_PASSWORD": testPassword, "UPSTASH_REDIS_REST_URL": "https://example.com", "UPSTASH_REDIS_REST_TOKEN": "fake"}, false, ""},
		{"legacy-kv", map[string]string{"VERCEL": "1", "ADMIN_PASSWORD": testPassword, "KV_REST_API_URL": "https://example.com", "KV_REST_API_TOKEN": "fake"}, false, ""},
		{"invalid-origin", map[string]string{"VERCEL": "1", "ADMIN_PASSWORD": testPassword, "UPSTASH_REDIS_REST_URL": "https://example.com", "UPSTASH_REDIS_REST_TOKEN": "fake", "PUBLIC_ORIGIN": "http://localhost:3000"}, true, "PUBLIC_ORIGIN"},
		{"no-mixed-pairs", map[string]string{"VERCEL": "1", "ADMIN_PASSWORD": testPassword, "UPSTASH_REDIS_REST_URL": "https://example.com", "KV_REST_API_TOKEN": "fake"}, true, "UPSTASH_REDIS_REST_TOKEN"},
		{"no-cloud-file-fallback", map[string]string{"VERCEL": "1", "CAFE_STORAGE": "file", "ADMIN_PASSWORD": testPassword}, true, "UPSTASH_REDIS_REST_URL"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, err := configuredApp(func(k string) string { return tc.env[k] })
			if err != nil {
				t.Fatal(err)
			}
			if a.unavailable != tc.unavailable || !a.secure {
				t.Fatal("wrong mode")
			}
			if tc.unavailable {
				v, _ := request(t, a, "session", "", "", 503)
				if !strings.Contains(v["error"].(string), tc.want) || strings.Contains(v["error"].(string), testPassword) {
					t.Fatal(v)
				}
				request(t, a, "login", `{"password":"`+testPassword+`"}`, "", 503)
				w := httptest.NewRecorder()
				a.ServeHTTP(w, httptest.NewRequest("GET", "https://example.com/readyz", nil))
				if w.Code != 503 {
					t.Fatal(w.Code)
				}
			} else if a.remote == nil {
				t.Fatal("missing remote")
			}
		})
	}
}

func TestDockerFileConfig(t *testing.T) {
	env := map[string]string{"ADMIN_PASSWORD": testPassword, "CAFE_STORAGE": "file", "COOKIE_SECURE": "false", "CAFE_DATA_FILE": filepath.Join(t.TempDir(), "requests.json")}
	a, err := configuredApp(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if a.remote != nil || a.unavailable {
		t.Fatal("not file mode")
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost/readyz", nil))
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	_, c := request(t, a, "login", `{"password":"`+testPassword+`"}`, "", 200)
	request(t, a, "list", "", strings.Split(c, ";")[0], 200)
}
