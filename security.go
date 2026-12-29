package main

import (
	"errors"
	"fmt"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Write the one-time link only where the server operator can read it.
func (a *app) setupLink(dir, key string) error {
	a.ownerFile = filepath.Join(dir, "owner-link")
	if err := os.Remove(a.ownerFile); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if key == "" {
		return nil
	}
	f, err := os.OpenFile(a.ownerFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := fmt.Fprintf(f, "%s/#invite=%s\n", a.origin, key)
	return errors.Join(writeErr, f.Close())
}
func (a *app) clearSetupLink() {
	if a.ownerFile == "" {
		return
	}
	if err := os.Remove(a.ownerFile); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Print("Не удалось удалить использованную ссылку владельца: ", err)
	}
}

func validOrigin(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.TrimSuffix(raw, "/") != u.Scheme+"://"+u.Host {
		return false
	}
	return u.Scheme == "https" || (u.Scheme == "http" && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback()))
}

func (a *app) secure() bool { return strings.HasPrefix(a.origin, "https://") }
func (a *app) cookieName() string {
	if a.secure() {
		return "__Host-orbita"
	}
	return "orbita"
}

// The web client sends JSON on every mutation and uses a same-origin WebSocket.
func (a *app) policy(next http.Handler) http.Handler {
	protected := http.NewCrossOriginProtection().Handler(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(self), microphone=(self), display-capture=(self), geolocation=()")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; connect-src 'self'; font-src 'self' data:; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'; form-action 'self'")
		if a.secure() {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		if r.URL.Path == "/health" {
			protected.ServeHTTP(w, r)
			return
		}
		origin := a.origin
		if origin == "" {
			origin = "http://" + r.Host
		}
		expectedHost := strings.SplitN(origin, "://", 2)[1]
		source := r.Header.Get("Origin")
		if !strings.EqualFold(r.Host, expectedHost) || (source != "" && source != origin) || (r.URL.Path == "/api/ws" && source != origin) {
			http.Error(w, "Недопустимый источник", http.StatusForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Method != "GET" {
			kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || kind != "application/json" {
				http.Error(w, "Ожидается JSON", http.StatusUnsupportedMediaType)
				return
			}
		}
		protected.ServeHTTP(w, r)
	})
}

// A bounded set of counters per class avoids retaining IPs and login names indefinitely.
type counters struct {
	mu    sync.Mutex
	until time.Time
	hits  map[string]int
}

func (l *counters) allow(key string, limit int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if !now.Before(l.until) {
		l.until = now.Add(time.Minute)
		l.hits = make(map[string]int)
	}
	n := l.hits[key]
	if n >= limit || (n == 0 && len(l.hits) >= 4096) {
		return false
	}
	l.hits[key] = n + 1
	return true
}
func (a *app) clientIP(r *http.Request) string {
	// Enable only when the immediate proxy replaces X-Real-IP on every request.
	if a.trustProxy {
		if ip := net.ParseIP(r.Header.Get("X-Real-IP")); ip != nil {
			return ip.String()
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
func tooOften() problem {
	return problem{http.StatusTooManyRequests, "Слишком много запросов. Попробуйте через минуту"}
}
