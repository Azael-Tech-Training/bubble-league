package web

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"

	"github.com/historietoon-corp/bubble-league/internal/game"
)

const (
	cookiePlayerID    = "bl_pid"
	cookiePlayerName  = "bl_name"
	cookiePlayerChar  = "bl_char"
	cookiePlayerColor = "bl_color"
)

type PlayerSession struct {
	ID           string
	Name         string
	Character    game.CharacterID
	ColorVariant game.ColorVariant
}

func getOrCreateSession(w http.ResponseWriter, r *http.Request) PlayerSession {
	id := readCookie(r, cookiePlayerID)
	if id == "" {
		buf := make([]byte, 8)
		_, _ = rand.Read(buf)
		id = "p_" + hex.EncodeToString(buf)
		writeCookie(w, cookiePlayerID, id)
	}

	name := strings.TrimSpace(readCookie(r, cookiePlayerName))
	if name == "" {
		name = "Player " + strings.ToUpper(id[len(id)-3:])
	}

	char := game.CharacterID(readCookie(r, cookiePlayerChar))
	if !game.IsValidCharacter(char) {
		char = game.CharFizz
	}

	color := game.ColorVariant(readCookie(r, cookiePlayerColor))
	if !game.IsValidColorVariant(color) {
		color = game.ColorOriginal
	}

	return PlayerSession{
		ID:           id,
		Name:         name,
		Character:    char,
		ColorVariant: color,
	}
}

func saveSessionProfile(w http.ResponseWriter, name string, char game.CharacterID, color game.ColorVariant) {
	if trimmed := strings.TrimSpace(name); trimmed != "" {
		if len(trimmed) > 16 {
			trimmed = trimmed[:16]
		}
		writeCookie(w, cookiePlayerName, trimmed)
	}
	if game.IsValidCharacter(char) {
		writeCookie(w, cookiePlayerChar, string(char))
	}
	if game.IsValidColorVariant(color) {
		writeCookie(w, cookiePlayerColor, string(color))
	}
}

func readCookie(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	val, err := url.QueryUnescape(c.Value)
	if err != nil {
		return c.Value
	}
	return val
}

func writeCookie(w http.ResponseWriter, name, value string) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    url.QueryEscape(value),
		Path:     "/",
		MaxAge:   60 * 60 * 24 * 30,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}
