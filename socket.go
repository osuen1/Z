package main

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type client struct {
	uid, room             int
	sid                   string
	conn                  *websocket.Conn
	out                   chan any
	muted, camera, screen bool
}
type hub struct {
	sync.Mutex
	clients map[*client]bool
	slots   map[int]int
}

// Reserve before the HTTP upgrade so concurrent tabs share the same limit.
func (h *hub) reserve(uid int) bool {
	h.Lock()
	defer h.Unlock()
	if h.slots == nil {
		h.slots = map[int]int{}
	}
	if h.slots[uid] >= 8 {
		return false
	}
	h.slots[uid]++
	return true
}
func (h *hub) release(uid int) {
	h.Lock()
	defer h.Unlock()
	h.slots[uid]--
	if h.slots[uid] == 0 {
		delete(h.slots, uid)
	}
}

func (c *client) send(data any) {
	select {
	case c.out <- data:
	default:
		c.conn.Close()
	}
}
func (h *hub) logout(sid string) {
	h.Lock()
	defer h.Unlock()
	for c := range h.clients {
		if c.sid == sid {
			c.conn.Close()
		}
	}
}
func (h *hub) changed(uid, target int, fresh bool) {
	h.Lock()
	defer h.Unlock()
	for c := range h.clients {
		to := target
		if target < 0 && c.uid != uid {
			if c.uid != -target {
				continue
			}
			to = -uid
		}
		c.send(dict{"type": "change", "target": to, "fresh": fresh && c.uid != uid})
	}
}
func (h *hub) broadcast(v any) {
	h.Lock()
	defer h.Unlock()
	for c := range h.clients {
		c.send(v)
	}
}
func (h *hub) presenceLocked() {
	online := map[int]bool{}
	voice := map[int]dict{}
	for c := range h.clients {
		online[c.uid] = true
		if c.room > 0 {
			voice[c.uid] = dict{"room": c.room, "muted": c.muted, "camera": c.camera, "screen": c.screen}
		}
	}
	for c := range h.clients {
		c.send(dict{"type": "presence", "online": online, "voice": voice})
	}
}

type packet struct {
	Type                  string
	Room, To              int
	Muted, Camera, Screen bool
	Data                  json.RawMessage
}

func (a *app) handlePacket(c *client, p packet) {
	if p.Type == "join" {
		var ok bool
		if a.db.QueryRow("SELECT EXISTS(SELECT 1 FROM channels WHERE id=? AND voice=1)", p.Room).Scan(&ok) != nil || !ok || p.Room <= 0 {
			c.send(dict{"type": "denied", "message": "Комната недоступна"})
			return
		}
	}
	h := &a.hub
	h.Lock()
	defer h.Unlock()
	switch p.Type {
	case "join":
		n := 0
		for other := range h.clients {
			if other == c {
				continue
			}
			if other.uid == c.uid && other.room > 0 {
				c.send(dict{"type": "denied", "message": "Вы уже в звонке на другом устройстве"})
				return
			}
			if other.room == p.Room {
				n++
			}
		}
		if n >= 6 {
			c.send(dict{"type": "denied", "message": "В комнате уже шесть участников"})
			return
		}
		c.room = p.Room
		c.muted = p.Muted
		c.camera = false
		c.screen = false
		c.send(dict{"type": "joined", "room": c.room})
		h.presenceLocked()
	case "leave":
		if c.room == 0 {
			return
		}
		c.room = 0
		h.presenceLocked()
	case "media":
		if c.room == 0 || (c.muted == p.Muted && c.camera == p.Camera && c.screen == p.Screen) {
			return
		}
		c.muted = p.Muted
		c.camera = p.Camera
		c.screen = p.Screen
		h.presenceLocked()
	case "signal":
		if c.room == 0 || p.Room != c.room || p.To == c.uid {
			return
		}
		for other := range h.clients {
			if other.uid == p.To && other.room == c.room {
				other.send(dict{"type": "signal", "room": c.room, "from": c.uid, "data": p.Data})
				return
			}
		}
	}
}
func (a *app) socket(w http.ResponseWriter, r *http.Request, uid int, sid string, exp int64) error {
	if !a.hub.reserve(uid) {
		return tooOften()
	}
	defer a.hub.release(uid)
	up := websocket.Upgrader{HandshakeTimeout: 5 * time.Second}
	ws, err := up.Upgrade(w, r, nil)
	if err != nil {
		return nil
	}
	c := &client{uid: uid, sid: sid, conn: ws, out: make(chan any, 128)}
	h := &a.hub
	h.Lock()
	var active bool
	if a.db.QueryRow("SELECT EXISTS(SELECT 1 FROM sessions WHERE token=? AND expires>?)", sid, stamp(0)).Scan(&active) != nil || !active {
		h.Unlock()
		ws.Close()
		return nil
	}
	h.clients[c] = true
	h.presenceLocked()
	h.Unlock()
	defer func() {
		h.Lock()
		delete(h.clients, c)
		close(c.out)
		h.presenceLocked()
		h.Unlock()
		ws.Close()
	}()
	go c.writeLoop(exp)
	ws.SetReadLimit(65536)
	ws.SetReadDeadline(time.Now().Add(65 * time.Second))
	ws.SetPongHandler(func(string) error { return ws.SetReadDeadline(time.Now().Add(65 * time.Second)) })
	var count, updates int
	var start time.Time
	for {
		var p packet
		if ws.ReadJSON(&p) != nil {
			return nil
		}
		if time.Since(start) > time.Second {
			start = time.Now()
			count, updates = 0, 0
		}
		count++
		if p.Type != "signal" {
			updates++
		}
		if count > 120 || updates > 10 || stamp(0) >= exp {
			return nil
		}
		a.handlePacket(c, p)
	}
}
func (c *client) writeLoop(exp int64) {
	defer c.conn.Close()
	tick := time.NewTicker(25 * time.Second)
	defer tick.Stop()
	expiry := time.NewTimer(time.Until(time.Unix(exp, 0)))
	defer expiry.Stop()
	for {
		select {
		case v, ok := <-c.out:
			if !ok {
				return
			}
			c.conn.SetWriteDeadline(time.Now().Add(8 * time.Second))
			if c.conn.WriteJSON(v) != nil {
				return
			}
		case <-tick.C:
			if c.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)) != nil {
				return
			}
		case <-expiry.C:
			return
		}
	}
}
