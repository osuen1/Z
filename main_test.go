package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestPrivateServer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chat.db")
	a, key, err := openApp(path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	server := httptest.NewServer(a.handler())
	defer server.Close()
	request := func(cookie *http.Cookie, method, endpoint string, body dict, code int) *httptest.ResponseRecorder {
		t.Helper()
		data, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "/api/"+endpoint, bytes.NewReader(data))
		r.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		a.handler().ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%v %v %d: %s", method, endpoint, w.Code, w.Body.String())
		}
		return w
	}
	register := func(name, invite string, status int) *http.Cookie {
		t.Helper()
		w := request(nil, "POST", "register", dict{"invite": invite, "name": name, "password": "password", "server": "Тест"}, status)
		if status != 200 {
			return nil
		}
		return w.Result().Cookies()[0]
	}
	register("Взлом", "", 400)
	owner := register("Саша", key, 200)
	register("Повтор", key, 400)
	invite := func() string {
		w := request(owner, "POST", "invite", nil, 200)
		var res struct{ Invite string }
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		return res.Invite
	}
	first := invite()
	register("саша", first, 400)
	second := register("Даша", first, 200)
	register("Копия", first, 400)
	third := register("Алексей", invite(), 200)
	request(second, "POST", "invite", nil, 403)
	request(third, "POST", "channels", dict{"name": "new"}, 403)
	request(owner, "POST", "channels", dict{"name": "new"}, 200)
	request(nil, "GET", "messages?target=1", nil, 401)
	request(owner, "POST", "messages?target=4", dict{"body": "invalid"}, 400)
	request(owner, "POST", "messages?target=-2", dict{"body": "секрет"}, 200)
	request(third, "DELETE", "messages?target=-1", dict{"id": 1}, 404)
	request(third, "POST", "react?target=-1", dict{"id": 1, "emoji": "🔥"}, 404)
	request(second, "PATCH", "messages?target=-1", dict{"id": 1, "body": "oops"}, 404)
	request(second, "POST", "react?target=-1", dict{"id": 1, "emoji": "🔥"}, 200)
	for _, target := range []string{"-1", "-2", "1"} {
		if body := request(third, "GET", "messages?target="+target, nil, 200).Body.String(); strings.Contains(body, "секрет") {
			t.Fatal("DM leaked")
		}
	}
	if body := request(second, "GET", "messages?target=-1", nil, 200).Body.String(); !strings.Contains(body, "секрет") || !strings.Contains(body, "🔥") {
		t.Fatal(body)
	}
	socket := func(c *http.Cookie) *websocket.Conn {
		ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/api/ws", http.Header{"Cookie": {c.String()}, "Origin": {server.URL}})
		if err != nil {
			t.Fatal(err)
		}
		ws.SetReadDeadline(time.Now().Add(4 * time.Second))
		t.Cleanup(func() { ws.Close() })
		return ws
	}
	await := func(ws *websocket.Conn, kind string) dict {
		t.Helper()
		for {
			var data dict
			if err := ws.ReadJSON(&data); err != nil {
				t.Fatal(err)
			}
			if data["type"] == kind {
				return data
			}
		}
	}
	x, y, z := socket(owner), socket(second), socket(third)
	for _, ws := range []*websocket.Conn{x, y, z} {
		if err := ws.WriteJSON(dict{"type": "join", "room": 4}); err != nil {
			t.Fatal(err)
		}
		await(ws, "joined")
	}
	if err := x.WriteJSON(dict{"type": "signal", "room": 4, "to": 2, "data": "test"}); err != nil {
		t.Fatal(err)
	}
	if got := await(y, "signal"); got["from"] != float64(1) || got["data"] != "test" {
		t.Fatal(got)
	}
	request(owner, "POST", "messages?target=-2", dict{"body": "personal"}, 200)
	request(owner, "POST", "messages?target=1", dict{"body": "public"}, 200)
	if got := await(y, "change"); got["target"] != float64(-1) {
		t.Fatal(got)
	}
	if got := await(z, "change"); got["target"] != float64(1) {
		t.Fatal(got)
	}
	request(second, "POST", "logout", nil, 200)
	request(second, "GET", "messages?target=1", nil, 401)
	request(nil, "POST", "login", dict{"name": "даша", "password": "password"}, 200)
}

func TestHistorySurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	a, key, err := openApp(path, "")
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	reg := httptest.NewRequest("POST", "/api/register", strings.NewReader(`{"name":"Admin","password":"password","server":"Club","invite":"`+key+`"}`))
	reg.Header.Set("Content-Type", "application/json")
	a.handler().ServeHTTP(w, reg)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	c := w.Result().Cookies()[0]
	req := func(method, body string) string {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "/api/messages?target=1", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(c)
		a.handler().ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
		return w.Body.String()
	}
	req("POST", `{"body":"initial"}`)
	req("PATCH", `{"body":"updated","id":1}`)
	if err := a.db.Close(); err != nil {
		t.Fatal(err)
	}
	a, key, err = openApp(path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	if key != "" {
		t.Fatal("second owner invite issued")
	}
	if !strings.Contains(req("GET", ""), "updated") {
		t.Fatal("edit missing after restart")
	}
	req("DELETE", `{"id":1}`)
	if strings.TrimSpace(req("GET", "")) != "[]" {
		t.Fatal("delete failed")
	}
}
