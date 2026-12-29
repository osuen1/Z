package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	_ "github.com/mattn/go-sqlite3"
	"golang.org/x/crypto/bcrypt"
)

//go:embed schema.sql
var schema string

type app struct {
	db                                 *sql.DB
	hub                                hub
	origin                             string
	ownerFile                          string
	trustProxy                         bool
	logins, names, writes, connections counters
	authSlots                          chan struct{}
	dummyHash                          []byte
}
type user struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Owner bool   `json:"owner"`
}
type channel struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Voice bool   `json:"voice"`
}
type dict = map[string]any
type problem struct {
	code int
	msg  string
}

func (p problem) Error() string { return p.msg }
func bad(s string) error        { return problem{400, s} }
func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
func token() string               { return rand.Text() }
func hash(s string) string        { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func stamp(d time.Duration) int64 { return time.Now().Add(d).Unix() }
func openApp(path, origin string) (*app, string, error) {
	db, err := sql.Open("sqlite3", path+"?_journal_mode=WAL&_foreign_keys=on&_busy_timeout=5000")
	if err != nil {
		return nil, "", err
	}
	db.SetMaxOpenConns(1)
	dummy, err := bcrypt.GenerateFromPassword([]byte(token()), bcrypt.DefaultCost)
	if err != nil {
		db.Close()
		return nil, "", err
	}
	a := &app{db: db, dummyHash: dummy, authSlots: make(chan struct{}, 2), origin: strings.TrimSuffix(origin, "/"), hub: hub{clients: make(map[*client]bool)}}
	if _, err = db.Exec(schema); err != nil {
		db.Close()
		return nil, "", err
	}
	var count int
	if err = db.QueryRow("SELECT count(*) FROM users").Scan(&count); err != nil {
		db.Close()
		return nil, "", err
	}
	if count == 0 {
		key, err := a.invite(true)
		return a, key, err
	}
	return a, "", nil
}
func (a *app) invite(bootstrap bool) (string, error) {
	key := token()
	_, err := a.db.Exec("DELETE FROM invites WHERE expires<=? OR bootstrap=1", stamp(0))
	if err == nil {
		_, err = a.db.Exec("INSERT INTO invites VALUES(?,?,?)", hash(key), stamp(24*time.Hour), bootstrap)
	}
	return key, err
}
func main() {
	origin := env("PUBLIC_URL", "http://localhost:8080")
	if !validOrigin(origin) {
		log.Fatal("PUBLIC_URL must be an HTTPS origin or local HTTP address")
	}
	if os.Getenv("TURN_URLS") != "" && len(os.Getenv("TURN_SECRET")) < 32 {
		log.Fatal("TURN_SECRET must have at least 32 characters")
	}
	dir := env("DATA_DIR", "data")
	if err := os.MkdirAll(dir, 0700); err != nil {
		log.Fatal(err)
	}
	a, key, err := openApp(dir+"/orbita.sqlite", origin)
	if err != nil {
		log.Fatal(err)
	}
	defer a.db.Close()
	a.trustProxy = os.Getenv("TRUST_PROXY") == "true"
	if err := a.setupLink(dir, key); err != nil {
		log.Fatal(err)
	}
	if key != "" {
		log.Printf("Ссылка владельца записана в %s (24 ч)", a.ownerFile)
	}
	srv := http.Server{MaxHeaderBytes: 16 << 10, Addr: env("ADDR", "127.0.0.1:8080"), Handler: a.handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	log.Println("Орбита", srv.Addr)
	log.Fatal(srv.ListenAndServe())
}
func send(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(data)
}
func read(r *http.Request, v any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(v); err != nil || decoder.Decode(new(any)) != io.EOF {
		return bad("Проверьте данные запроса")
	}
	return nil
}
func (a *app) handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.Dir("web/dist")))
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { send(w, dict{"ok": true}) })
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
		if err := a.api(w, r); err != nil {
			var p problem
			if !errors.As(err, &p) {
				log.Println(r.URL.Path, err)
				p = problem{500, "Ошибка сервера"}
			}
			http.Error(w, p.msg, p.code)
		}
	})
	return a.policy(mux)
}
func (a *app) current(r *http.Request) (user, string, int64, error) {
	var u user
	var exp int64
	c, err := r.Cookie(a.cookieName())
	if err != nil {
		return u, "", 0, sql.ErrNoRows
	}
	sid := hash(c.Value)
	err = a.db.QueryRow("SELECT u.id,name,owner,expires FROM users u JOIN sessions s ON u.id=s.user_id WHERE token=? AND expires>?", sid, stamp(0)).Scan(&u.ID, &u.Name, &u.Owner, &exp)
	return u, sid, exp, err
}
func (a *app) cookie(w http.ResponseWriter, key string, age int) {
	http.SetCookie(w, &http.Cookie{Name: a.cookieName(), Value: key, Path: "/", MaxAge: age, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: a.secure()})
}
func validName(s string, n int) bool {
	return s != "" && utf8.RuneCountInString(s) <= n && !strings.ContainsFunc(s, unicode.IsControl)
}
func (a *app) auth(w http.ResponseWriter, r *http.Request, register bool) error {
	if !a.logins.allow(a.clientIP(r), 30) {
		return tooOften()
	}
	var f struct{ Name, Password, Invite, Server string }
	if err := read(r, &f); err != nil {
		return err
	}
	f.Name = strings.TrimSpace(f.Name)
	f.Server = strings.TrimSpace(f.Server)
	if !validName(f.Name, 24) || utf8.RuneCountInString(f.Password) < 8 || len(f.Password) > 72 {
		return bad("Имя до 24 символов, пароль от 8 символов до 72 байт")
	}
	login := strings.ToLower(f.Name)
	if !register && !a.names.allow(hash(login), 10) {
		return tooOften()
	}
	select {
	case a.authSlots <- struct{}{}:
		defer func() { <-a.authSlots }()
	default:
		return problem{503, "Сервер занят. Повторите вход через несколько секунд"}
	}
	var uid int
	if register {
		var owner bool
		err := a.db.QueryRow("SELECT bootstrap FROM invites WHERE token=? AND expires>?", hash(f.Invite), stamp(0)).Scan(&owner)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err != nil {
			return bad("Ссылка уже использована или срок её действия истёк")
		}
		if owner && !validName(f.Server, 36) {
			return bad("Укажите название сервера до 36 символов")
		}
		pwd, err := bcrypt.GenerateFromPassword([]byte(f.Password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		tx, err := a.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		res, err := tx.Exec("DELETE FROM invites WHERE token=? AND expires>?", hash(f.Invite), stamp(0))
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return bad("Ссылка больше не действует")
		}
		if owner {
			if _, err = tx.Exec("INSERT INTO settings VALUES(1,?)", f.Server); err != nil {
				return err
			}
		}
		res, err = tx.Exec("INSERT INTO users(name,login,password,owner) VALUES(?,?,?,?) ON CONFLICT(login) DO NOTHING", f.Name, login, pwd, owner)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return bad("Это имя уже занято")
		}
		id, _ := res.LastInsertId()
		uid = int(id)
		if err = tx.Commit(); err != nil {
			return err
		}
		if owner {
			a.clearSetupLink()
		}
		a.hub.broadcast(dict{"type": "refresh"})
	} else {
		var pwd []byte
		err := a.db.QueryRow("SELECT id,password FROM users WHERE login=?", login).Scan(&uid, &pwd)
		if errors.Is(err, sql.ErrNoRows) {
			pwd = a.dummyHash
		} else if err != nil {
			return err
		}
		if bcrypt.CompareHashAndPassword(pwd, []byte(f.Password)) != nil || uid == 0 {
			return problem{401, "Проверьте имя и пароль"}
		}
	}
	key := token()
	const ttl = 30 * 24 * time.Hour
	if _, err := a.db.Exec("DELETE FROM sessions WHERE expires<=?", stamp(0)); err != nil {
		return err
	}
	if _, err := a.db.Exec("INSERT INTO sessions VALUES(?,?,?)", hash(key), uid, stamp(ttl)); err != nil {
		return err
	}
	a.cookie(w, key, int(ttl.Seconds()))
	send(w, dict{"id": uid})
	return nil
}
func iceServers(uid int) []dict {
	out := []dict{}
	if stun := os.Getenv("STUN_URL"); stun != "" {
		out = append(out, dict{"urls": stun})
	}
	secret, urls := os.Getenv("TURN_SECRET"), os.Getenv("TURN_URLS")
	if secret != "" && urls != "" {
		username := fmt.Sprintf("%d:%d", stamp(2*time.Hour), uid)
		// coturn TURN REST ephemeral credentials.
		mac := hmac.New(sha1.New, []byte(secret))
		mac.Write([]byte(username))
		out = append(out, dict{"urls": strings.Split(urls, ","), "username": username, "credential": base64.StdEncoding.EncodeToString(mac.Sum(nil))})
	}
	return out
}
func (a *app) api(w http.ResponseWriter, r *http.Request) error {
	route := r.Method + " " + r.URL.Path
	if route == "POST /api/login" || route == "POST /api/register" {
		return a.auth(w, r, route == "POST /api/register")
	}
	u, sid, exp, err := a.current(r)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if route == "GET /api/state" {
		var name string
		err = a.db.QueryRow("SELECT name FROM settings WHERE id=1").Scan(&name)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if u.ID == 0 {
			send(w, dict{"setup": name == ""})
			return nil
		}
		return a.state(w, u, name)
	}
	if u.ID == 0 {
		return problem{401, "Войдите снова"}
	}
	if r.Method != "GET" && route != "POST /api/logout" && !a.writes.allow(strconv.Itoa(u.ID), 120) {
		return tooOften()
	}
	switch route {
	case "POST /api/logout":
		if _, err = a.db.Exec("DELETE FROM sessions WHERE token=?", sid); err != nil {
			return err
		}
		a.hub.logout(sid)
		a.cookie(w, "", -1)
	case "POST /api/invite":
		if !u.Owner {
			return problem{403, "Приглашения создаёт владелец"}
		}
		key, err := a.invite(false)
		if err != nil {
			return err
		}
		send(w, dict{"invite": key})
		return nil
	case "POST /api/channels":
		if !u.Owner {
			return problem{403, "Каналы создаёт владелец"}
		}
		var c channel
		if err := read(r, &c); err != nil {
			return err
		}
		c.Name = strings.TrimSpace(c.Name)
		if !validName(c.Name, 32) {
			return bad("Введите название до 32 символов")
		}
		res, err := a.db.Exec("INSERT INTO channels(name,voice) VALUES(?,?) ON CONFLICT(name) DO NOTHING", c.Name, c.Voice)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return bad("Такой канал уже есть")
		}
		id, _ := res.LastInsertId()
		c.ID = int(id)
		send(w, c)
		a.hub.broadcast(dict{"type": "refresh"})
		return nil
	case "GET /api/ws":
		if !a.connections.allow(strconv.Itoa(u.ID), 30) {
			return tooOften()
		}
		return a.socket(w, r, u.ID, sid, exp)
	case "GET /api/ice":
		send(w, iceServers(u.ID))
		return nil
	case "GET /api/messages", "POST /api/messages", "PATCH /api/messages", "DELETE /api/messages", "POST /api/react":
		return a.messages(w, r, u.ID)
	default:
		return problem{404, "Нет такого запроса"}
	}
	send(w, dict{"ok": true})
	return nil
}
func (a *app) state(w http.ResponseWriter, u user, name string) error {
	users := []user{}
	channels := []channel{}
	rows, err := a.db.Query("SELECT id,name,owner FROM users ORDER BY id")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var v user
		if err := rows.Scan(&v.ID, &v.Name, &v.Owner); err != nil {
			return err
		}
		users = append(users, v)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = a.db.Query("SELECT id,name,voice FROM channels ORDER BY id")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var c channel
		if err := rows.Scan(&c.ID, &c.Name, &c.Voice); err != nil {
			return err
		}
		channels = append(channels, c)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	send(w, dict{"server": name, "me": u, "users": users, "channels": channels})
	return nil
}
func number(s string) int { n, _ := strconv.Atoi(s); return n }
