package main

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

type message struct {
	ID        int              `json:"id"`
	Author    int              `json:"author"`
	Body      string           `json:"body"`
	Created   int64            `json:"created"`
	Edited    bool             `json:"edited"`
	Reactions map[string][]int `json:"reactions"`
}

// Channel IDs are positive. Negative targets are the other user in a DM.
func (a *app) room(uid, target int) (string, error) {
	var ok bool
	if target > 0 {
		if err := a.db.QueryRow("SELECT EXISTS(SELECT 1 FROM channels WHERE id=? AND voice=0)", target).Scan(&ok); err != nil {
			return "", err
		}
		if ok {
			return fmt.Sprintf("c%d", target), nil
		}
	} else if target < 0 && -target != uid {
		if err := a.db.QueryRow("SELECT EXISTS(SELECT 1 FROM users WHERE id=?)", -target).Scan(&ok); err != nil {
			return "", err
		}
		if ok {
			return fmt.Sprintf("d%d:%d", min(uid, -target), max(uid, -target)), nil
		}
	}
	return "", bad("Чат не найден")
}

func (a *app) history(w http.ResponseWriter, r *http.Request, room string) error {
	q := r.URL.Query()
	before := number(q.Get("before"))
	query := `WITH page AS (
  SELECT id,author,body,created,edited FROM messages
  WHERE room=? AND (?=0 OR id<?) ORDER BY id DESC LIMIT 60
 ) SELECT p.*,coalesce(r.emoji,''),coalesce(r.user_id,0)
 FROM page p LEFT JOIN reactions r ON r.message=p.id ORDER BY p.id,r.emoji,r.user_id`
	rows, err := a.db.Query(query, room, before, before)
	if err != nil {
		return err
	}
	defer rows.Close()
	list := []message{}
	for rows.Next() {
		var m message
		var emoji string
		var uid int
		if err = rows.Scan(&m.ID, &m.Author, &m.Body, &m.Created, &m.Edited, &emoji, &uid); err != nil {
			return err
		}
		if len(list) == 0 || list[len(list)-1].ID != m.ID {
			m.Reactions = map[string][]int{}
			list = append(list, m)
		}
		if emoji != "" {
			reactions := list[len(list)-1].Reactions
			reactions[emoji] = append(reactions[emoji], uid)
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	send(w, list)
	return nil
}
func (a *app) messages(w http.ResponseWriter, r *http.Request, uid int) error {
	target := number(r.URL.Query().Get("target"))
	room, err := a.room(uid, target)
	if err != nil {
		return err
	}
	if r.Method == "GET" {
		return a.history(w, r, room)
	}
	var f struct {
		ID          int
		Body, Emoji string
	}
	if err = read(r, &f); err != nil {
		return err
	}
	f.Body = strings.TrimSpace(f.Body)
	var changed sql.Result
	if r.URL.Path == "/api/react" {
		switch f.Emoji {
		case "❤️", "👍", "😂", "🔥", "👀", "🎉":
		default:
			return bad("Неизвестная реакция")
		}
		tx, err := a.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		res, err := tx.Exec("DELETE FROM reactions WHERE message=? AND user_id=? AND emoji=? AND message IN (SELECT id FROM messages WHERE room=?)", f.ID, uid, f.Emoji, room)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			if changed, err = tx.Exec("INSERT INTO reactions SELECT id,?,? FROM messages WHERE id=? AND room=?", uid, f.Emoji, f.ID, room); err != nil {
				return err
			}
		}
		if err = tx.Commit(); err != nil {
			return err
		}
	} else if r.Method == "DELETE" {
		changed, err = a.db.Exec("DELETE FROM messages WHERE id=? AND room=? AND author=?", f.ID, room, uid)
	} else {
		if f.Body == "" || utf8.RuneCountInString(f.Body) > 4000 {
			return bad("Сообщение должно содержать от 1 до 4000 символов")
		}
		if r.Method == "PATCH" {
			changed, err = a.db.Exec("UPDATE messages SET body=?,edited=1 WHERE id=? AND room=? AND author=?", f.Body, f.ID, room, uid)
		} else {
			_, err = a.db.Exec("INSERT INTO messages(room,author,body,created) VALUES(?,?,?,?)", room, uid, f.Body, time.Now().UnixMilli())
		}
	}
	if err != nil {
		return err
	}
	if changed != nil {
		n, err := changed.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return problem{404, "Сообщение недоступно"}
		}
	}
	a.hub.changed(uid, target, r.Method == "POST" && r.URL.Path == "/api/messages")
	send(w, dict{"ok": true})
	return nil
}
