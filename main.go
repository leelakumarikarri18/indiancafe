package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata"
)

//go:embed public menu.json
var content embed.FS

type MenuItem struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Price *float64 `json:"price"`
}
type Item struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Qty   int      `json:"qty"`
	Price *float64 `json:"price"`
}
type Record struct {
	ID        string  `json:"id"`
	Reference string  `json:"reference"`
	Type      string  `json:"type"`
	Name      string  `json:"name"`
	Phone     string  `json:"phone"`
	Email     string  `json:"email"`
	Notes     string  `json:"notes"`
	Date      string  `json:"date"`
	Time      string  `json:"time"`
	Guests    *int    `json:"guests"`
	Items     []Item  `json:"items"`
	Subtotal  float64 `json:"subtotal"`
	Unpriced  int     `json:"unpriced"`
	Consent   bool    `json:"consent"`
	Status    string  `json:"status"`
	OwnerNote string  `json:"ownerNote"`
	CreatedAt string  `json:"createdAt"`
	UpdatedAt *string `json:"updatedAt"`
}
type diskData struct {
	Records map[string]Record `json:"records"`
}
type limit struct {
	Count int
	Until time.Time
}
type App struct {
	mu                     sync.Mutex
	records                map[string]Record
	sessions               map[string]time.Time
	limits                 map[string]limit
	file, password, origin string
	secure                 bool
	menu                   map[string]MenuItem
	menuJS                 []byte
	london                 *time.Location
	static                 http.Handler
	proxies                []*net.IPNet
	remote                 *remoteStore
	unavailable            bool
	setupMessage           string
}

var uuidRE = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
var idRE = regexp.MustCompile(`^[a-f0-9]{24}$`)
var phoneRE = regexp.MustCompile(`^[+0-9][0-9 ().-]{5,29}$`)
var nonDigits = regexp.MustCompile(`[^0-9]`)
var assetRE = regexp.MustCompile(`^/assets/(photos/[a-z0-9-]+\.webp|menus/[a-z-]+\.pdf|india-logo\.png|cafe-interior\.webp)$`)
var statuses = map[string]bool{"New": true, "Contacted": true, "Confirmed": true, "Completed": true, "Cancelled": true}

func newApp(file, password, origin string, secure bool) (*App, error) {
	return newAppMode(file, password, origin, secure, nil, false)
}
func newAppMode(file, password, origin string, secure bool, remote *remoteStore, unavailable bool) (*App, error) {
	if !unavailable && (len(password) < 16 || len(password) > 500) {
		return nil, errors.New("ADMIN_PASSWORD must contain 16–500 characters")
	}
	london, e := time.LoadLocation("Europe/London")
	if e != nil {
		return nil, e
	}
	raw, e := content.ReadFile("menu.json")
	if e != nil {
		return nil, e
	}
	var list []MenuItem
	if e = json.Unmarshal(raw, &list); e != nil {
		return nil, e
	}
	menu := map[string]MenuItem{}
	for _, m := range list {
		menu[m.ID] = m
	}
	sub, e := fs.Sub(content, "public")
	if e != nil {
		return nil, e
	}
	a := &App{file: file, password: password, origin: strings.TrimRight(origin, "/"), secure: secure, records: map[string]Record{}, sessions: map[string]time.Time{}, limits: map[string]limit{}, menu: menu, menuJS: append(append([]byte("window.CAFE_MENU = "), raw...), ';'), london: london, static: http.FileServer(http.FS(sub))}
	a.remote = remote
	a.unavailable = unavailable
	if origin != "" {
		u, e := url.Parse(origin)
		if e != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
			return nil, errors.New("PUBLIC_ORIGIN must be a plain http(s) origin")
		}
		if secure && u.Scheme != "https" {
			return nil, errors.New("Secure cookies require an HTTPS PUBLIC_ORIGIN")
		}
	}
	if unavailable {
		return a, nil
	}
	for _, s := range strings.Split(os.Getenv("TRUSTED_PROXY_CIDRS"), ",") {
		if strings.TrimSpace(s) == "" {
			continue
		}
		_, n, e := net.ParseCIDR(strings.TrimSpace(s))
		if e != nil {
			return nil, e
		}
		a.proxies = append(a.proxies, n)
	}
	if remote != nil || unavailable {
		return a, nil
	}
	b, e := os.ReadFile(file)
	if e == nil {
		var d diskData
		if e = json.Unmarshal(b, &d); e != nil || d.Records == nil {
			return nil, errors.New("Invalid data file; refusing to overwrite")
		}
		a.records = d.Records
	} else if !os.IsNotExist(e) {
		return nil, e
	}
	if e = os.MkdirAll(filepath.Dir(file), 0700); e != nil {
		return nil, e
	}
	// Check storage is writable at startup without modifying existing records.
	f, e := os.CreateTemp(filepath.Dir(file), ".check-")
	if e != nil {
		return nil, e
	}
	f.Close()
	os.Remove(f.Name())
	return a, nil
}
func (a *App) saveLocked(next map[string]Record) error {
	b, e := json.Marshal(diskData{next})
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(a.file), ".requests-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, e = f.Write(b); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = os.Rename(f.Name(), a.file); e != nil {
		return e
	}
	a.records = next
	if d, e := os.Open(filepath.Dir(a.file)); e == nil {
		if e = d.Sync(); e != nil {
			log.Print("Storage directory sync failed")
		}
		d.Close()
	}
	return nil
}
func clone(m map[string]Record) map[string]Record {
	n := make(map[string]Record, len(m))
	for k, v := range m {
		n[k] = v
	}
	return n
}
func digest(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func same(a, b string) bool {
	x, y := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(x[:], y[:]) == 1
}
func (a *App) peer(r *http.Request) string {
	ip, _, e := net.SplitHostPort(r.RemoteAddr)
	if e != nil {
		ip = r.RemoteAddr
	}
	trusted := func(s string) bool {
		for _, n := range a.proxies {
			if n.Contains(net.ParseIP(s)) {
				return true
			}
		}
		return false
	}
	if trusted(ip) {
		parts := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		for i := len(parts) - 1; i >= 0; i-- {
			v := strings.TrimSpace(parts[i])
			if net.ParseIP(v) == nil {
				break
			}
			ip = v
			if !trusted(v) {
				break
			}
		}
	}
	return ip
}
func (a *App) rate(key string, max int) (bool, error) {
	if a.remote != nil {
		return a.remote.rate(key, max)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for k, v := range a.limits {
		if !now.Before(v.Until) {
			delete(a.limits, k)
		}
	}
	v, ok := a.limits[key]
	if !ok {
		if len(a.limits) >= 10000 {
			return false, nil
		}
		v = limit{Until: now.Add(15 * time.Minute)}
	}
	if v.Count >= max {
		return false, nil
	}
	v.Count++
	a.limits[key] = v
	return true, nil
}
func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, msg string) {
	reply(w, status, map[string]string{"error": msg})
}
func readBody(w http.ResponseWriter, r *http.Request) (map[string]any, error) {
	r.Body = http.MaxBytesReader(w, r.Body, 16000)
	d := json.NewDecoder(r.Body)
	var b map[string]any
	if e := d.Decode(&b); e != nil || b == nil {
		return nil, errors.New("Invalid request.")
	}
	if d.Decode(new(any)) != io.EOF {
		return nil, errors.New("Invalid request.")
	}
	return b, nil
}
func str(b map[string]any, key string, max int, required bool) (string, error) {
	v := b[key]
	if v == nil {
		v = ""
	}
	s, ok := v.(string)
	if !ok || len([]rune(s)) > max {
		return "", errors.New("Please check the length of your input.")
	}
	s = strings.TrimSpace(s)
	if required && s == "" {
		return "", errors.New("Please complete all required fields.")
	}
	return s, nil
}
func number(v any) (int, bool) {
	switch x := v.(type) {
	case string:
		n, e := strconv.Atoi(x)
		return n, e == nil
	case float64:
		if x >= 0 && x <= 100000 && math.Trunc(x) == x {
			return int(x), true
		}
	}
	return 0, false
}
func (a *App) validate(b map[string]any) (Record, string, error) {
	var r Record
	var e error
	bad := func(msg string) (Record, string, error) { return r, "", errors.New(msg) }
	for _, f := range []struct {
		p   *string
		k   string
		n   int
		req bool
	}{{&r.Type, "type", 20, true}, {&r.Name, "name", 100, true}, {&r.Phone, "phone", 30, true}, {&r.Email, "email", 160, false}, {&r.Notes, "notes", 1000, false}} {
		*f.p, e = str(b, f.k, f.n, f.req)
		if e != nil {
			return r, "", e
		}
	}
	if r.Type != "booking" && r.Type != "party" && r.Type != "callback" && r.Type != "order" {
		return bad("Invalid enquiry type.")
	}
	if v := b["website"]; v != nil && v != "" {
		return bad("Invalid request.")
	}
	if b["consent"] != true {
		return bad("Please agree to be contacted.")
	}
	r.Consent = true
	digits := len(nonDigits.ReplaceAllString(r.Phone, ""))
	if !phoneRE.MatchString(r.Phone) || digits < 7 || digits > 15 {
		return bad("Please enter a valid phone number.")
	}
	if r.Email != "" {
		m, e := mail.ParseAddress(r.Email)
		if e != nil || m.Address != r.Email || !strings.Contains(strings.Split(r.Email, "@")[len(strings.Split(r.Email, "@"))-1], ".") {
			return bad("Please enter a valid email.")
		}
	}
	if r.Type == "booking" || r.Type == "party" {
		r.Date, e = str(b, "date", 10, r.Type == "booking")
		if e != nil {
			return r, "", e
		}
		r.Time, e = str(b, "time", 5, r.Type == "booking")
		if e != nil {
			return r, "", e
		}
		if r.Date != "" {
			d, e := time.Parse("2006-01-02", r.Date)
			if e != nil || d.Format("2006-01-02") != r.Date || r.Date < time.Now().In(a.london).Format("2006-01-02") {
				return bad("Please choose a valid date that is not in the past.")
			}
		}
		if r.Time != "" {
			t, e := time.Parse("15:04", r.Time)
			if e != nil || t.Format("15:04") != r.Time {
				return bad("Please choose a valid time.")
			}
		}
		if g := b["guests"]; g != nil && g != "" {
			n, ok := number(g)
			if !ok || n < 1 || n > 200 {
				return bad("Please enter a valid guest count.")
			}
			r.Guests = &n
		}
		if r.Type == "booking" && r.Guests == nil {
			return bad("Please enter a valid guest count.")
		}
	}
	r.Items = []Item{}
	if r.Type == "order" {
		items, ok := b["items"].([]any)
		if !ok || len(items) == 0 || len(items) > len(a.menu) {
			return bad("Please add menu items.")
		}
		seen := map[string]bool{}
		pence := 0
		for _, v := range items {
			m, ok := v.(map[string]any)
			if !ok {
				return bad("Invalid menu item.")
			}
			id, ok := m["id"].(string)
			if !ok {
				return bad("Invalid menu item.")
			}
			entry, ok := a.menu[id]
			qty, qok := number(m["qty"])
			if !ok || !qok || qty < 1 || qty > 99 || seen[id] {
				return bad("Invalid menu item or quantity.")
			}
			seen[id] = true
			r.Items = append(r.Items, Item{id, entry.Name, qty, entry.Price})
			if entry.Price == nil {
				r.Unpriced += qty
			} else {
				pence += int(math.Round(*entry.Price*100)) * qty
			}
		}
		r.Subtotal = float64(pence) / 100
	}
	token, e := str(b, "requestToken", 36, true)
	if e != nil || !uuidRE.MatchString(token) {
		return bad("Invalid request reference.")
	}
	return r, strings.ToLower(token), nil
}
func (a *App) validPost(r *http.Request) bool {
	if r.Header.Get("X-Cafe-Request") != "1" || !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	if o := r.Header.Get("Origin"); o != "" {
		if a.origin != "" {
			return o == a.origin
		}
		u, e := url.Parse(o)
		return e == nil && u.Host == r.Host && (u.Scheme == "http" || u.Scheme == "https")
	}
	return true
}
func (a *App) session(r *http.Request) string {
	c, e := r.Cookie("cafe_session")
	if e != nil || len(c.Value) != 64 {
		return ""
	}
	return digest(c.Value)
}
func (a *App) authenticated(r *http.Request) (bool, error) {
	if a.remote != nil {
		return a.remote.session(a.session(r))
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return time.Now().Before(a.sessions[a.session(r)]), nil
}
func (a *App) cookie(w http.ResponseWriter, token string, age int) {
	http.SetCookie(w, &http.Cookie{Name: "cafe_session", Value: token, Path: "/api/cafe", HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteStrictMode, MaxAge: age})
}
func (a *App) api(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if a.unavailable {
		if r.URL.Query().Get("action") != "submit" {
			msg := a.setupMessage
			if msg == "" {
				msg = "Owner service is not configured. Check deployment environment variables."
			}
			fail(w, 503, msg)
			return
		}
		fail(w, 503, "Online enquiries are not configured. Please call the café.")
		return
	}
	action := r.URL.Query().Get("action")
	if r.Method == "POST" && !a.validPost(r) {
		fail(w, 403, "Request not allowed.")
		return
	}
	if action == "submit" || action == "login" || action == "logout" || action == "update" || action == "delete" {
		if r.Method != "POST" {
			fail(w, 405, "Method not allowed.")
			return
		}
	} else if action == "list" || action == "session" {
		if r.Method != "GET" {
			fail(w, 405, "Method not allowed.")
			return
		}
	} else {
		fail(w, 404, "Not found.")
		return
	}
	if action == "submit" {
		if !a.checkRate(w, r, "submit", 20, 500, "Too many requests. Try again later.") {
			return
		}
		b, e := readBody(w, r)
		if e != nil {
			fail(w, 400, e.Error())
			return
		}
		rec, token, e := a.validate(b)
		if e != nil {
			fail(w, 400, e.Error())
			return
		}
		canonical, _ := json.Marshal(rec)
		rec.ID = digest(token + string(canonical))[:24]
		rec.Reference = "IC-" + strings.ToUpper(rec.ID[:10])
		rec.Status = "New"
		rec.CreatedAt = time.Now().UTC().Format(time.RFC3339Nano)
		if a.remote != nil {
			e = a.remote.insert(rec)
		} else {
			a.mu.Lock()
			if _, ok := a.records[rec.ID]; !ok {
				next := clone(a.records)
				next[rec.ID] = rec
				e = a.saveLocked(next)
			}
			a.mu.Unlock()
		}
		if e != nil {
			log.Print("Storage write failed")
			fail(w, 503, "Service temporarily unavailable. Please contact the café.")
			return
		}
		reply(w, 201, map[string]string{"reference": rec.Reference})
		return
	}
	if action == "login" {
		if !a.checkRate(w, r, "login", 8, 100, "Too many login attempts. Try again in 15 minutes.") {
			return
		}
		b, e := readBody(w, r)
		if e != nil {
			fail(w, 400, e.Error())
			return
		}
		p, ok := b["password"].(string)
		if !ok || len(p) > 500 || !same(p, a.password) {
			fail(w, 401, "Incorrect password.")
			return
		}
		var nonce [32]byte
		if _, e = rand.Read(nonce[:]); e != nil {
			fail(w, 503, "Service temporarily unavailable.")
			return
		}
		token := hex.EncodeToString(nonce[:])
		if a.remote != nil {
			if e = a.remote.logout(a.session(r)); e == nil {
				e = a.remote.login(digest(token))
			}
			if e != nil {
				fail(w, 503, "Service temporarily unavailable.")
				return
			}
		} else {
			a.mu.Lock()
			for k, t := range a.sessions {
				if !time.Now().Before(t) {
					delete(a.sessions, k)
				}
			}
			delete(a.sessions, a.session(r))
			a.sessions[digest(token)] = time.Now().Add(8 * time.Hour)
			a.mu.Unlock()
		}
		a.cookie(w, token, 28800)
		reply(w, 200, map[string]bool{"ok": true})
		return
	}
	if action == "logout" {
		if a.remote != nil {
			if e := a.remote.logout(a.session(r)); e != nil {
				fail(w, 503, "Service temporarily unavailable.")
				return
			}
		} else {
			a.mu.Lock()
			delete(a.sessions, a.session(r))
			a.mu.Unlock()
		}
		a.cookie(w, "", -1)
		reply(w, 200, map[string]bool{"ok": true})
		return
	}
	auth, e := a.authenticated(r)
	if e != nil {
		fail(w, 503, "Service temporarily unavailable.")
		return
	}
	if !auth {
		fail(w, 401, "Please sign in.")
		return
	}
	if action == "session" {
		reply(w, 200, map[string]bool{"ok": true})
		return
	}
	if action == "list" {
		offset := 0
		if s := r.URL.Query().Get("offset"); s != "" {
			n, e := strconv.Atoi(s)
			if e != nil || n < 0 {
				fail(w, 400, "Invalid offset.")
				return
			}
			offset = n
		}
		var list []Record
		if a.remote != nil {
			var e error
			list, e = a.remote.list()
			if e != nil {
				fail(w, 503, "Service temporarily unavailable.")
				return
			}
		} else {
			a.mu.Lock()
			list = make([]Record, 0, len(a.records))
			for _, r := range a.records {
				list = append(list, r)
			}
			a.mu.Unlock()
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].CreatedAt == list[j].CreatedAt {
				return list[i].ID > list[j].ID
			}
			return list[i].CreatedAt > list[j].CreatedAt
		})
		if offset > len(list) {
			offset = len(list)
		}
		list = list[offset:]
		more := len(list) > 50
		if more {
			list = list[:50]
		}
		reply(w, 200, map[string]any{"records": list, "hasMore": more})
		return
	}
	b, e := readBody(w, r)
	if e != nil {
		fail(w, 400, e.Error())
		return
	}
	id, e := str(b, "id", 24, true)
	if e != nil || !idRE.MatchString(id) {
		fail(w, 400, "Invalid reference.")
		return
	}
	if a.remote != nil {
		a.remoteChange(w, action, id, b)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	rec, ok := a.records[id]
	if !ok {
		fail(w, 404, "Request not found.")
		return
	}
	next := clone(a.records)
	if action == "delete" {
		delete(next, id)
	} else {
		status, e := str(b, "status", 20, true)
		if e != nil || !statuses[status] {
			fail(w, 400, "Invalid status.")
			return
		}
		note, e := str(b, "ownerNote", 1500, false)
		if e != nil {
			fail(w, 400, e.Error())
			return
		}
		rec.Status = status
		rec.OwnerNote = note
		t := time.Now().UTC().Format(time.RFC3339Nano)
		rec.UpdatedAt = &t
		next[id] = rec
	}
	if e = a.saveLocked(next); e != nil {
		log.Print("Storage write failed")
		fail(w, 503, "Service temporarily unavailable.")
		return
	}
	if action == "delete" {
		reply(w, 200, map[string]bool{"ok": true})
	} else {
		reply(w, 200, map[string]Record{"record": rec})
	}
}
func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
	w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'sha256-VwZYYoqtSkriza9VrdI1U+dbPvAQFs+F4SX/hWDvtmg='; style-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'; frame-src https://www.google.com https://maps.google.com")
	if a.secure {
		w.Header().Set("Strict-Transport-Security", "max-age=31536000")
	}
	if r.URL.Path == "/api/cafe" {
		a.api(w, r)
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "Method not allowed", 405)
		return
	}
	switch r.URL.Path {
	case "/healthz":
		w.Header().Set("Cache-Control", "no-store")
		w.Write([]byte("ok\n"))
		return
	case "/readyz":
		w.Header().Set("Cache-Control", "no-store")
		if a.unavailable {
			fail(w, 503, "Deployment configuration incomplete.")
			return
		}
		if a.remote != nil {
			var pong string
			if e := a.remote.cmd(&pong, "PING"); e != nil || pong != "PONG" {
				fail(w, 503, "Persistent storage unavailable.")
				return
			}
		}
		reply(w, 200, map[string]bool{"ready": true})
		return
	case "/menu.js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, "menu.js", time.Time{}, bytes.NewReader(a.menuJS))
		return
	case "/admin/":
		http.Redirect(w, r, "/admin", http.StatusPermanentRedirect)
		return
	case "/admin", "/admin.html":
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		w.Header().Set("Cache-Control", "no-store")
		r.URL.Path = "/admin.html"
	case "/privacy":
		r.URL.Path = "/privacy.html"
	case "/", "/index.html", "/privacy.html", "/styles.css", "/admin.css", "/app.js", "/admin.js", "/robots.txt", "/sitemap.xml":
	default:
		if !assetRE.MatchString(r.URL.Path) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", "no-cache")
	}
	a.static.ServeHTTP(w, r)
}

// Deployment configuration is resolved centrally so cloud mode never falls back
// to ephemeral storage. Only variable names, never secret values, are reported.
func configuredApp(get func(string) string) (*App, error) {
	file := get("CAFE_DATA_FILE")
	if file == "" {
		file = ".data/requests.json"
	}
	password := get("ADMIN_PASSWORD")
	origin := strings.TrimSpace(get("PUBLIC_ORIGIN"))
	cloud := get("VERCEL") == "1" || get("CAFE_STORAGE") == "redis"
	secure := get("COOKIE_SECURE") != "false" || cloud
	if !cloud {
		return newApp(file, password, origin, secure)
	}
	var problems []string
	if len(password) < 16 || len(password) > 500 {
		problems = append(problems, "ADMIN_PASSWORD must contain 16–500 characters")
	}
	endpoint, token := strings.TrimSpace(get("UPSTASH_REDIS_REST_URL")), strings.TrimSpace(get("UPSTASH_REDIS_REST_TOKEN"))
	// Some Vercel marketplace integrations use the legacy KV variable names.
	// Do not mix a URL from one credential pair with a token from another.
	if endpoint == "" && token == "" {
		endpoint, token = strings.TrimSpace(get("KV_REST_API_URL")), strings.TrimSpace(get("KV_REST_API_TOKEN"))
	}
	var remote *remoteStore
	if endpoint == "" || token == "" {
		problems = append(problems, "add UPSTASH_REDIS_REST_URL and UPSTASH_REDIS_REST_TOKEN (or the complete KV_REST_API_URL / KV_REST_API_TOKEN pair)")
	} else {
		var err error
		remote, err = newRemote(endpoint, token, get("CAFE_REDIS_PREFIX"))
		if err != nil {
			problems = append(problems, "check Redis HTTPS REST URL and token")
		}
	}
	if origin != "" {
		u, err := url.Parse(origin)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
			problems = append(problems, "PUBLIC_ORIGIN must be an HTTPS origin or left unset")
			origin = ""
		}
	}
	if len(problems) == 0 {
		a, err := newAppMode(file, password, origin, true, remote, false)
		if err == nil {
			return a, nil
		}
		problems = append(problems, "check TRUSTED_PROXY_CIDRS and deployment configuration")
	}
	// Serve the website even when configuration is incomplete. Never accept a
	// booking or owner login until durable storage and authentication are set up.
	message := "Deployment setup required: " + strings.Join(problems, "; ") + ". Set these for Production in Vercel, then redeploy."
	log.Print(message)
	a, err := newAppMode(file, "", "", true, nil, true)
	if err != nil {
		return nil, err
	}
	a.setupMessage = message
	return a, nil
}
func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}
	a, e := configuredApp(os.Getenv)
	if e != nil {
		log.Fatal(e)
	}
	s := &http.Server{Addr: ":" + port, Handler: a, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	log.Print(fmt.Sprintf("Indian Cafe listening on port %s", port))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan struct{})
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		if err := s.Shutdown(shutdown); err != nil {
			log.Print("Graceful shutdown:", err)
		}
		close(done)
	}()
	if err := s.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	<-done
}

func (a *App) checkRate(w http.ResponseWriter, r *http.Request, key string, per, global int, msg string) bool {
	for _, v := range []struct {
		k string
		n int
	}{{key + ":" + a.peer(r), per}, {key + ":global", global}} {
		ok, e := a.rate(v.k, v.n)
		if e != nil {
			log.Print("Rate-limit storage unavailable")
			msg := "Service temporarily unavailable."
			if key == "login" && a.remote != nil {
				msg = "Owner storage unavailable. Check Redis REST URL and full-access token in Vercel, then redeploy if changed."
			}
			fail(w, 503, msg)
			return false
		}
		if !ok {
			fail(w, 429, msg)
			return false
		}
	}
	return true
}
func (a *App) remoteChange(w http.ResponseWriter, action, id string, b map[string]any) {
	if action == "delete" {
		ok, e := a.remote.delete(id)
		if e != nil {
			fail(w, 503, "Service temporarily unavailable.")
			return
		}
		if !ok {
			fail(w, 404, "Request not found.")
			return
		}
		reply(w, 200, map[string]bool{"ok": true})
		return
	}
	status, e := str(b, "status", 20, true)
	if e != nil || !statuses[status] {
		fail(w, 400, "Invalid status.")
		return
	}
	note, e := str(b, "ownerNote", 1500, false)
	if e != nil {
		fail(w, 400, e.Error())
		return
	}
	rec, raw, ok, e := a.remote.get(id)
	if e != nil {
		fail(w, 503, "Service temporarily unavailable.")
		return
	}
	if !ok {
		fail(w, 404, "Request not found.")
		return
	}
	rec.Status = status
	rec.OwnerNote = note
	t := time.Now().UTC().Format(time.RFC3339Nano)
	rec.UpdatedAt = &t
	ok, e = a.remote.update(rec, raw)
	if e != nil {
		fail(w, 503, "Service temporarily unavailable.")
		return
	}
	if !ok {
		fail(w, 409, "Record changed. Refresh and try again.")
		return
	}
	reply(w, 200, map[string]Record{"record": rec})
}
