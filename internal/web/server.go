package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/starfederation/datastar-go/datastar"

	"github.com/historietoon-corp/bubble-league/internal/game"
	"github.com/historietoon-corp/bubble-league/internal/room"
	"github.com/historietoon-corp/bubble-league/web/templates"
)

type Options struct {
	StaticDir string
	BaseURL   string
	Version   string
}

type Server struct {
	hub     *room.Hub
	mux     *http.ServeMux
	baseURL string
	version string
}

func NewServer(hub *room.Hub, staticDir string) *Server {
	return NewServerWithOptions(hub, Options{StaticDir: staticDir})
}

func NewServerWithOptions(hub *room.Hub, opts Options) *Server {
	if opts.StaticDir == "" {
		opts.StaticDir = "./web/static"
	}
	if opts.Version == "" {
		opts.Version = "dev"
	}
	s := &Server{
		hub:     hub,
		mux:     http.NewServeMux(),
		baseURL: strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/"),
		version: opts.Version,
	}
	s.routes(opts.StaticDir)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes(staticDir string) {
	fileServer := http.StripPrefix("/static/", http.FileServer(http.Dir(staticDir)))
	s.mux.Handle("GET /static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := r.URL.Query().Get("v")
		if v != "" && v != "dev" {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else if v == "dev" {
			w.Header().Set("Cache-Control", "no-cache")
		} else if strings.HasSuffix(r.URL.Path, ".webp") {
			w.Header().Set("Cache-Control", "public, max-age=86400")
		}
		fileServer.ServeHTTP(w, r)
	}))

	// Health check for Coolify zero-downtime swaps & Docker HEALTHCHECK
	s.mux.HandleFunc("GET /health", s.handleHealth)

	// Page routes
	s.mux.HandleFunc("GET /{$}", s.handleHome)
	s.mux.HandleFunc("POST /rooms/create", s.handleCreateRoom)
	s.mux.HandleFunc("POST /rooms/solo", s.handleSoloRoom)
	s.mux.HandleFunc("POST /rooms/join", s.handleJoinRoom)
	s.mux.HandleFunc("GET /room/{code}", s.handleRoomPage)

	// Datastar CQRS: long-lived compressed SSE query + short-lived POST commands
	s.mux.HandleFunc("GET /room/{code}/stream", s.handleRoomStream)
	s.mux.HandleFunc("POST /room/{code}/character", s.handleCharacter)
	s.mux.HandleFunc("POST /room/{code}/bots", s.handleBots)
	s.mux.HandleFunc("POST /room/{code}/board", s.handleBoardMode)
	s.mux.HandleFunc("POST /room/{code}/start", s.handleStart)
	s.mux.HandleFunc("POST /room/{code}/pick", s.handlePick)
	s.mux.HandleFunc("POST /room/{code}/rematch", s.handleRematch)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"status":  "ok",
		"version": s.version,
	})
}

func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	sess := getOrCreateSession(w, r)
	humans, activePlayers, phase := s.hub.PublicStats()
	data := templates.HomeData{
		PlayerName:    sess.Name,
		SelectedChar:  sess.Character,
		PublicHumans:  humans,
		PublicPlayers: activePlayers,
		PublicPhase:   phaseLabel(phase),
		JoinError:     r.URL.Query().Get("err"),
		Version:       s.version,
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	_ = templates.HomePage(data).Render(r.Context(), w)
}

func (s *Server) handleCreateRoom(w http.ResponseWriter, r *http.Request) {
	_ = getOrCreateSession(w, r)
	_ = r.ParseForm()
	mode := game.ParseBoardMode(r.FormValue("mode"))
	rm := s.hub.CreatePrivateRoom(0, mode)
	http.Redirect(w, r, "/room/"+rm.Code, http.StatusSeeOther)
}

func (s *Server) handleSoloRoom(w http.ResponseWriter, r *http.Request) {
	_ = getOrCreateSession(w, r)
	_ = r.ParseForm()
	mode := game.ParseBoardMode(r.FormValue("mode"))
	// Pre-fill 4 NPC bots so the joining human becomes seat #5 and room host immediately.
	rm := s.hub.CreatePrivateRoom(game.MaxPlayers-1, mode)
	http.Redirect(w, r, "/room/"+rm.Code, http.StatusSeeOther)
}

func (s *Server) handleJoinRoom(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Redirect(w, r, "/?err=Invalid+room+code", http.StatusSeeOther)
		return
	}
	code := room.NormalizeCode(r.FormValue("code"))
	if code == "" {
		http.Redirect(w, r, "/?err=Enter+a+room+code", http.StatusSeeOther)
		return
	}
	if s.hub.Get(code) == nil {
		http.Redirect(w, r, fmt.Sprintf("/?err=Room+%s+not+found", code), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/room/"+code, http.StatusSeeOther)
}

func (s *Server) handleRoomPage(w http.ResponseWriter, r *http.Request) {
	code := room.NormalizeCode(r.PathValue("code"))
	rm := s.hub.Get(code)
	if rm == nil {
		http.Redirect(w, r, fmt.Sprintf("/?err=Room+%s+not+found", code), http.StatusSeeOther)
		return
	}
	sess := getOrCreateSession(w, r)
	snap := rm.Snapshot()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	_ = templates.RoomPage(snap, sess.ID, sess.Name, s.inviteURLFor(r, rm.Code), s.version).Render(r.Context(), w)
}

func (s *Server) handleRoomStream(w http.ResponseWriter, r *http.Request) {
	code := room.NormalizeCode(r.PathValue("code"))
	rm := s.hub.Get(code)
	if rm == nil {
		http.NotFound(w, r)
		return
	}

	sess := getOrCreateSession(w, r)
	sub, initial := rm.Subscribe(sess.ID, sess.Name, sess.Character, sess.ColorVariant)
	defer rm.Unsubscribe(sub.ID)

	// Disable proxy buffering for SSE behind Traefik + Cloudflare Tunnel.
	w.Header().Set("X-Accel-Buffering", "no")
	w.Header().Set("Cache-Control", "no-cache, no-transform")

	inviteURL := s.inviteURLFor(r, rm.Code)
	sse := datastar.NewSSE(w, r, datastar.WithCompression())

	if err := sse.PatchElementTempl(templates.ArenaLive(initial, sess.ID, inviteURL)); err != nil {
		return
	}

	// 20s keepalive heartbeat prevents Cloudflare Tunnel from closing idle lobby/spectator streams.
	keepalive := time.NewTicker(20 * time.Second)
	defer keepalive.Stop()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-keepalive.C:
			if err := sse.MarshalAndPatchSignals(map[string]any{"_hb": time.Now().Unix()}); err != nil {
				return
			}
		case snap, ok := <-sub.Ch:
			if !ok {
				return
			}
			if err := sse.PatchElementTempl(templates.ArenaLive(snap, sess.ID, inviteURL)); err != nil {
				return
			}
		}
	}
}

func (s *Server) handleCharacter(w http.ResponseWriter, r *http.Request) {
	rm := s.hub.Get(r.PathValue("code"))
	if rm == nil {
		http.NotFound(w, r)
		return
	}
	sess := getOrCreateSession(w, r)

	type profileSignals struct {
		ProfileName string `json:"profileName"`
	}
	sig := &profileSignals{}
	_ = datastar.ReadSignals(r, sig)

	char := game.CharacterID(strings.TrimSpace(r.URL.Query().Get("char")))
	color := game.ColorVariant(strings.TrimSpace(r.URL.Query().Get("color")))
	name := strings.TrimSpace(sig.ProfileName)
	saveSessionProfile(w, name, char, color)
	rm.UpdateProfile(sess.ID, name, char, color)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleBots(w http.ResponseWriter, r *http.Request) {
	rm := s.hub.Get(r.PathValue("code"))
	if rm == nil {
		http.NotFound(w, r)
		return
	}
	sess := getOrCreateSession(w, r)
	total, err := strconv.Atoi(r.URL.Query().Get("total"))
	if err == nil {
		rm.SetTotalWithBots(sess.ID, total)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleBoardMode(w http.ResponseWriter, r *http.Request) {
	rm := s.hub.Get(r.PathValue("code"))
	if rm == nil {
		http.NotFound(w, r)
		return
	}
	sess := getOrCreateSession(w, r)
	rawMode := strings.TrimSpace(r.URL.Query().Get("mode"))
	if rawMode == "" {
		_ = r.ParseForm()
		rawMode = strings.TrimSpace(r.FormValue("mode"))
	}
	if rawMode != "" {
		rm.SetBoardMode(sess.ID, game.ParseBoardMode(rawMode))
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleStart(w http.ResponseWriter, r *http.Request) {
	rm := s.hub.Get(r.PathValue("code"))
	if rm == nil {
		http.NotFound(w, r)
		return
	}
	sess := getOrCreateSession(w, r)
	_ = rm.StartMatch(sess.ID)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handlePick(w http.ResponseWriter, r *http.Request) {
	rm := s.hub.Get(r.PathValue("code"))
	if rm == nil {
		http.NotFound(w, r)
		return
	}
	sess := getOrCreateSession(w, r)
	row, err1 := strconv.Atoi(r.URL.Query().Get("r"))
	col, err2 := strconv.Atoi(r.URL.Query().Get("c"))
	if err1 != nil || err2 != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	_ = rm.PickCell(sess.ID, row, col)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRematch(w http.ResponseWriter, r *http.Request) {
	rm := s.hub.Get(r.PathValue("code"))
	if rm == nil {
		http.NotFound(w, r)
		return
	}
	sess := getOrCreateSession(w, r)
	rm.Rematch(sess.ID)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) inviteURLFor(r *http.Request, code string) string {
	if s.baseURL != "" {
		return fmt.Sprintf("%s/room/%s", s.baseURL, code)
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s/room/%s", scheme, r.Host, code)
}

func phaseLabel(p string) string {
	switch p {
	case string(game.PhaseLobby):
		return "Lobby Open"
	case string(game.PhaseInitialPick), string(game.PhaseReselect):
		return "Picking"
	case string(game.PhaseActivation):
		return "In Battle"
	case string(game.PhaseGameOver):
		return "Victory"
	default:
		return "Live"
	}
}
