package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

const testPassword = "test-password-not-for-production"

func request(t *testing.T, a *App, action, body, cookie string, status int) (map[string]any, string) {
	t.Helper()
	method := "GET"
	if body != "" {
		method = "POST"
	}
	r := httptest.NewRequest(method, "http://localhost/api/cafe?action="+action, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Cafe-Request", "1")
	}
	if cookie != "" {
		r.Header.Set("Cookie", cookie)
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	if w.Code != status {
		t.Fatalf("%s status %d want %d: %s", action, w.Code, status, w.Body.String())
	}
	var v map[string]any
	if e := json.Unmarshal(w.Body.Bytes(), &v); e != nil {
		t.Fatal(e)
	}
	return v, w.Header().Get("Set-Cookie")
}
func TestEnquiryLifecycle(t *testing.T) {
	file := filepath.Join(t.TempDir(), "requests.json")
	a, e := newApp(file, testPassword, "", false)
	if e != nil {
		t.Fatal(e)
	}
	order := `{"type":"order","name":"Test Guest","phone":"07123456789","email":"test@example.com","consent":true,"items":[{"id":"butter","qty":2,"price":0},{"id":"dahi-puri","qty":1}],"requestToken":"12345678-1234-1234-1234-123456789abc"}`
	request(t, a, "list", "", "", 401)
	request(t, a, "submit", strings.Replace(order, `"consent":true`, `"consent":false`, 1), "", 400)
	request(t, a, "submit", strings.Replace(order, `"id":"butter"`, `"id":"unknown"`, 1), "", 400)
	first, _ := request(t, a, "submit", order, "", 201)
	dup, _ := request(t, a, "submit", order, "", 201)
	if first["reference"] != dup["reference"] {
		t.Fatal("duplicate reference")
	}
	request(t, a, "login", `{"password":"wrong"}`, "", 401)
	_, c := request(t, a, "login", `{"password":"`+testPassword+`"}`, "", 200)
	if !strings.Contains(c, "HttpOnly") || !strings.Contains(c, "SameSite=Strict") {
		t.Fatal(c)
	}
	cookie := strings.Split(c, ";")[0]
	v, _ := request(t, a, "list", "", cookie, 200)
	recs := v["records"].([]any)
	if len(recs) != 1 {
		t.Fatal(recs)
	}
	rec := recs[0].(map[string]any)
	if rec["subtotal"] != 12.9 || rec["unpriced"] != float64(1) {
		t.Fatal(rec)
	}
	id := rec["id"].(string)
	patch := `{"id":"` + id + `","status":"Confirmed","ownerNote":"Called"}`
	request(t, a, "update", patch, "", 401)
	request(t, a, "update", patch, cookie, 200)
	b, e := newApp(file, testPassword, "", false)
	if e != nil {
		t.Fatal(e)
	}
	request(t, b, "list", "", cookie, 401)
	_, c = request(t, b, "login", `{"password":"`+testPassword+`"}`, "", 200)
	cookie = strings.Split(c, ";")[0]
	v, _ = request(t, b, "list", "", cookie, 200)
	rec = v["records"].([]any)[0].(map[string]any)
	if rec["status"] != "Confirmed" || rec["ownerNote"] != "Called" {
		t.Fatal(rec)
	}
	request(t, b, "delete", `{"id":"`+id+`"}`, cookie, 200)
	v, _ = request(t, b, "list", "", cookie, 200)
	if len(v["records"].([]any)) != 0 {
		t.Fatal(v)
	}
	request(t, b, "logout", `{}`, cookie, 200)
	request(t, b, "session", "", cookie, 401)
}
func TestBookingAndSecurity(t *testing.T) {
	a, e := newApp(filepath.Join(t.TempDir(), "r.json"), testPassword, "https://indiancafe.uk", true)
	if e != nil {
		t.Fatal(e)
	}
	booking := `{"type":"booking","name":"Guest","phone":"07123456789","consent":true,"date":"2099-01-01","time":"13:00","guests":"4","requestToken":"12345678-1234-1234-1234-123456789abc"}`
	request(t, a, "submit", strings.Replace(booking, "2099-01-01", "2000-01-01", 1), "", 400)
	request(t, a, "submit", strings.Replace(booking, `"guests":"4"`, `"guests":"0"`, 1), "", 400)
	request(t, a, "submit", booking, "", 201)
	request(t, a, "submit", strings.Replace(booking, `"booking"`, `"callback"`, 1), "", 201)
	request(t, a, "submit", strings.Replace(booking, `"booking"`, `"party"`, 1), "", 201)
	r := httptest.NewRequest("POST", "https://indiancafe.uk/api/cafe?action=submit", strings.NewReader(booking))
	r.Header.Set("Origin", "https://other.example")
	r.Header.Set("X-Cafe-Request", "1")
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
	_, c := request(t, a, "login", `{"password":"`+testPassword+`"}`, "", 200)
	if !strings.Contains(c, "Secure") {
		t.Fatal(c)
	}
	for _, path := range []string{"/.data/requests.json", "/main.go", "/menu.json", "/Dockerfile", "/assets/../main.go"} {
		w = httptest.NewRecorder()
		a.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://indiancafe.uk"+path, nil))
		if w.Code != 404 {
			t.Fatal(path, w.Code)
		}
	}
	for _, path := range []string{"/", "/admin", "/menu.js", "/healthz", "/assets/photos/butter-chicken.webp", "/assets/menus/food-menu.pdf"} {
		w = httptest.NewRecorder()
		a.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://indiancafe.uk"+path, nil))
		if w.Code != 200 {
			t.Fatal(path, w.Code)
		}
	}
	w = httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest("GET", "https://indiancafe.uk/", nil))
	s := w.Body.String()
	left := strings.Index(s, `class="visit-map"`)
	frame := strings.Index(s, "<iframe")
	right := strings.Index(s, `class="visit-details"`)
	address := strings.Index(s, `class="visit-address"`)
	hours := strings.Index(s, `class="visit-hours-panel"`)
	footer := strings.Index(s, `<footer class="site-footer">`)
	if left < 0 || frame < left || right < frame || address < right || hours < address || footer < hours || strings.Count(s, "<iframe") != 1 {
		t.Fatal("Expected left map and right contact details/opening hours")
	}
	if strings.Contains(s[footer:], "Owner login") || strings.Contains(s[footer:], `href="admin.html"`) || strings.Contains(s[footer:], `href="/admin"`) {
		t.Fatal("Owner login must not be linked from the public footer")
	}
	if !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-src https://www.google.com") {
		t.Fatal("Map CSP")
	}
}
