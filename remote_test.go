package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Simulates the Redis REST contract; no real credentials or network service needed.
func TestRemoteLifecycle(t *testing.T) {
	var mu sync.Mutex
	hashes := map[string]map[string]string{}
	keys := map[string]string{}
	counts := map[string]int{}
	service := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer test-token" {
			w.WriteHeader(401)
			return
		}
		var args []string
		if err := json.NewDecoder(r.Body).Decode(&args); err != nil {
			w.WriteHeader(400)
			return
		}
		var result any
		switch args[0] {
		case "PING":
			result = "PONG"
		case "HSETNX":
			h := hashes[args[1]]
			if h == nil {
				h = map[string]string{}
				hashes[args[1]] = h
			}
			if _, ok := h[args[2]]; ok {
				result = 0
			} else {
				h[args[2]] = args[3]
				result = 1
			}
		case "HVALS":
			values := []string{}
			for _, v := range hashes[args[1]] {
				values = append(values, v)
			}
			result = values
		case "HGET":
			if v, ok := hashes[args[1]][args[2]]; ok {
				result = v
			}
		case "HDEL":
			if _, ok := hashes[args[1]][args[2]]; ok {
				delete(hashes[args[1]], args[2])
				result = 1
			} else {
				result = 0
			}
		case "GET":
			if v, ok := keys[args[1]]; ok {
				result = v
			}
		case "SET":
			keys[args[1]] = args[2]
			result = "OK"
		case "DEL":
			delete(keys, args[1])
			result = 1
		case "EVAL":
			if strings.Contains(args[1], "INCR") {
				counts[args[3]]++
				result = counts[args[3]]
			} else {
				h := hashes[args[3]]
				if h[args[4]] == args[5] {
					h[args[4]] = args[6]
					result = 1
				} else {
					result = 0
				}
			}
		default:
			t.Errorf("Unexpected Redis command %s", args[0])
			w.WriteHeader(400)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"result": result})
	}))
	defer service.Close()
	remote, err := newRemote(service.URL, "test-token", "test")
	if err != nil {
		t.Fatal(err)
	}
	remote.client = service.Client()
	create := func() *App {
		a, e := newAppMode(filepath.Join(t.TempDir(), "not-used.json"), testPassword, "", true, remote, false)
		if e != nil {
			t.Fatal(e)
		}
		return a
	}
	a, b := create(), create()
	w := httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest("GET", "https://example.com/readyz", nil))
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	order := `{"type":"order","name":"Test Guest","phone":"07123456789","consent":true,"items":[{"id":"butter","qty":2,"price":0}],"requestToken":"12345678-1234-1234-1234-123456789abc"}`
	first, _ := request(t, a, "submit", order, "", 201)
	dup, _ := request(t, b, "submit", order, "", 201)
	if first["reference"] != dup["reference"] {
		t.Fatal("duplicate")
	}
	request(t, a, "list", "", "", 401)
	_, c := request(t, a, "login", `{"password":"`+testPassword+`"}`, "", 200)
	cookie := strings.Split(c, ";")[0]
	v, _ := request(t, b, "list", "", cookie, 200)
	recs := v["records"].([]any)
	if len(recs) != 1 {
		t.Fatal(recs)
	}
	record := recs[0].(map[string]any)
	if record["subtotal"] != 12.9 {
		t.Fatal(record)
	}
	id := record["id"].(string)
	request(t, b, "update", `{"id":"`+id+`","status":"Confirmed","ownerNote":"Called"}`, cookie, 200)
	v, _ = request(t, create(), "list", "", cookie, 200)
	if v["records"].([]any)[0].(map[string]any)["status"] != "Confirmed" {
		t.Fatal(v)
	}
	request(t, a, "delete", `{"id":"`+id+`"}`, cookie, 200)
	request(t, b, "logout", `{}`, cookie, 200)
	request(t, a, "session", "", cookie, 401)
	service.Close()
	request(t, a, "submit", order, "", 503)
}
func TestCloudWithoutCredentialsAndStaticMenu(t *testing.T) {
	a, e := newAppMode("", "", "", true, nil, true)
	if e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{"/", "/menu.js", "/admin", "/admin.js", "/styles.css"} {
		w := httptest.NewRecorder()
		a.ServeHTTP(w, httptest.NewRequest("GET", "https://example.com"+path, nil))
		if w.Code != 200 {
			t.Fatal(path, w.Code)
		}
		if path == "/" && strings.Contains(w.Body.String(), "hero-foot") {
			t.Fatal("marked strip remains")
		}
	}
	request(t, a, "session", "", "", 503)
	b, e := content.ReadFile("public/menu.js")
	if e != nil || string(b) != string(a.menuJS) {
		t.Fatal("static menu must match canonical menu.json")
	}
}
