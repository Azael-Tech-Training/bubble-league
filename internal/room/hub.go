package room

import (
	"crypto/rand"
	"strings"
	"sync"
	"time"

	"github.com/historietoon-corp/bubble-league/internal/game"
)

const PublicRoomCode = "PUBLIC"

type Hub struct {
	mu      sync.RWMutex
	rooms   map[string]*Room
	timings Timings
	stopCh  chan struct{}
}

func NewHub(timings Timings) *Hub {
	h := &Hub{
		rooms:   make(map[string]*Room),
		timings: timings,
		stopCh:  make(chan struct{}),
	}
	// Always-Online Public Arena exists permanently from startup.
	h.rooms[PublicRoomCode] = NewRoom(PublicRoomCode, true, timings)
	go h.cleanupLoop()
	return h
}

func (h *Hub) Close() {
	close(h.stopCh)
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, r := range h.rooms {
		r.Close()
	}
}

func (h *Hub) PublicRoom() *Room {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.rooms[PublicRoomCode]
}

func (h *Hub) CreatePrivateRoom(fillBots int, mode game.BoardMode) *Room {
	h.mu.Lock()
	defer h.mu.Unlock()

	code := h.generateUniqueCodeLocked()
	r := NewRoomWithMode(code, false, mode, h.timings)
	if fillBots > 0 {
		r.engine.SetBotCount(fillBots)
	}
	h.rooms[code] = r
	return r
}

func (h *Hub) Get(code string) *Room {
	norm := NormalizeCode(code)
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.rooms[norm]
}

func (h *Hub) PublicStats() (humans int, activePlayers int, phase string) {
	pub := h.PublicRoom()
	if pub == nil {
		return 0, 0, "lobby"
	}
	snap := pub.Snapshot()
	for _, p := range snap.Players {
		if !p.IsBot && p.Connected {
			humans++
		}
	}
	humans += len(snap.Spectators)
	return humans, len(snap.Players), string(snap.Phase)
}

func NormalizeCode(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, "-", "")
	s = strings.ReplaceAll(s, " ", "")
	return s
}

func (h *Hub) generateUniqueCodeLocked() string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	buf := make([]byte, 6)
	for {
		_, _ = rand.Read(buf)
		var b strings.Builder
		for _, v := range buf {
			b.WriteByte(alphabet[int(v)%len(alphabet)])
		}
		code := b.String()
		if _, exists := h.rooms[code]; !exists && code != PublicRoomCode {
			return code
		}
	}
}

func (h *Hub) cleanupLoop() {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-h.stopCh:
			return
		case <-ticker.C:
			h.mu.Lock()
			for code, r := range h.rooms {
				if r.IsIdleExpired(15 * time.Minute) {
					r.Close()
					delete(h.rooms, code)
				}
			}
			h.mu.Unlock()
		}
	}
}
