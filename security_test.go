package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func TestServerPolicy(t *testing.T) {
	const base = "https://chat.example.org"
	for raw, ok := range map[string]bool{base: true, "http://localhost:8080": true, "http://127.0.0.1": true, "http://chat.example.org": false, base + "/path": false, "": false} {
		if validOrigin(raw) != ok {
			t.Errorf("origin validation: %q", raw)
		}
	}
	a := app{origin: base}
	handler := a.policy(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	for _, tc := range []struct {
		method, path, source, kind string
		want                       int
	}{
		{"GET", base + "/api/ws", base, "", 204},
		{"GET", base + "/api/ws", "", "", 403},
		{"GET", base + "/api/ws", "https://other.example.org", "", 403},
		{"POST", base + "/api/login", base, "application/json", 204},
		{"POST", base + "/api/login", base, "text/plain", 415},
		{"GET", "https://other.example.org/api/state", "", "", 403},
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(tc.method, tc.path, nil)
		r.Header.Set("Content-Type", tc.kind)
		if tc.source != "" {
			r.Header.Set("Origin", tc.source)
		}
		handler.ServeHTTP(w, r)
		if w.Code != tc.want || w.Header().Get("Strict-Transport-Security") == "" {
			t.Errorf("%+v got %d", tc, w.Code)
		}
	}
}

func TestOwnerLinkAndCookie(t *testing.T) {
	dir := t.TempDir()
	const origin = "https://chat.example.org"
	a, key, err := openApp(filepath.Join(dir, "db"), origin)
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	if err = a.setupLink(dir, key); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(a.ownerFile)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("owner file must be private")
	}
	b, err := os.ReadFile(a.ownerFile)
	if err != nil || strings.TrimSpace(string(b)) != origin+"/#invite="+key {
		t.Fatal("missing registration link")
	}
	payload := dict{"name": "Admin", "password": "IntegrationTest", "server": "Club", "invite": key}
	data, _ := json.Marshal(payload)
	req := httptest.NewRequest("POST", origin+"/api/register", bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", origin)
	w := httptest.NewRecorder()
	a.handler().ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	if _, err = os.Stat(a.ownerFile); !os.IsNotExist(err) {
		t.Fatal("owner file should be removed")
	}
	c := w.Result().Cookies()[0]
	if c.Name != "__Host-orbita" || !c.Secure || !c.HttpOnly || c.Path != "/" || c.Domain != "" || c.SameSite != http.SameSiteLaxMode {
		t.Fatal("cookie attributes")
	}
	var pwd []byte
	var sid string
	if err = a.db.QueryRow("SELECT password,token FROM users JOIN sessions ON users.id=sessions.user_id").Scan(&pwd, &sid); err != nil {
		t.Fatal(err)
	}
	if bcrypt.CompareHashAndPassword(pwd, []byte(payload["password"].(string))) != nil || sid != hash(c.Value) {
		t.Fatal("stored credential format")
	}
	if _, err = a.db.Exec("UPDATE sessions SET expires=?", stamp(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", origin+"/api/ice", nil)
	r.AddCookie(c)
	w = httptest.NewRecorder()
	a.handler().ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatal("session expiration")
	}
}

func TestRequestBudgets(t *testing.T) {
	a := app{}
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "127.0.0.1:49100"
	r.Header.Set("X-Real-IP", "192.0.2.1")
	if a.clientIP(r) != "127.0.0.1" {
		t.Fatal("direct IP required")
	}
	a.trustProxy = true
	if a.clientIP(r) != "192.0.2.1" {
		t.Fatal("expected Caddy peer IP")
	}
	for i := 0; i < 2; i++ {
		if !a.writes.allow("1", 2) {
			t.Fatal("unexpected limit")
		}
	}
	if a.writes.allow("1", 2) || !a.writes.allow("2", 2) {
		t.Fatal("independent limits")
	}
	a.writes.until = time.Now().Add(-time.Second)
	if !a.writes.allow("1", 2) {
		t.Fatal("limit not reset")
	}
	for i := 0; i < 8; i++ {
		if !a.hub.reserve(1) {
			t.Fatal("too few slots")
		}
	}
	if a.hub.reserve(1) || !a.hub.reserve(2) {
		t.Fatal("slot allocation")
	}
	a.hub.release(1)
	if !a.hub.reserve(1) {
		t.Fatal("release failed")
	}
}
