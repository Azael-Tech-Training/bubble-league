package room

import (
	"math/rand/v2"
	"sync"
	"time"

	"github.com/historietoon-corp/bubble-league/internal/bot"
	"github.com/historietoon-corp/bubble-league/internal/game"
)

type Timings struct {
	BannerDelay    time.Duration // 3s center banner splash before docking to top
	InitialPick    time.Duration // 5s to select initial cell
	Activation     time.Duration // 10s to resolve all cell effects
	Reselect       time.Duration // 5s to select next cell
	PublicAutoWait time.Duration
	PublicReset    time.Duration
	TickInterval   time.Duration
}

func DefaultTimings() Timings {
	return Timings{
		BannerDelay:    3 * time.Second,
		InitialPick:    5 * time.Second,
		Activation:     10 * time.Second,
		Reselect:       5 * time.Second,
		PublicAutoWait: 5 * time.Second,
		PublicReset:    7 * time.Second,
		TickInterval:   200 * time.Millisecond,
	}
}

type Subscriber struct {
	ID       uint64
	ViewerID string
	Ch       chan Snapshot
}

type Room struct {
	Code     string
	IsPublic bool

	mu             sync.Mutex
	engine         *game.Engine
	rng            *rand.Rand
	timings        Timings
	subs           map[uint64]*Subscriber
	nextSubID      uint64
	botPickAt      map[string]time.Time
	bannerEndAt    time.Time
	phaseEndAt     time.Time
	nextBeatAt     time.Time
	beatInterval   time.Duration
	lobbyStartAt   time.Time
	gameOverEndAt  time.Time
	lastActivityAt time.Time
	stopCh         chan struct{}
	stopped        bool
}

func NewRoom(code string, isPublic bool, timings Timings) *Room {
	return NewRoomWithMode(code, isPublic, game.BoardClassic, timings)
}

func NewRoomWithMode(code string, isPublic bool, mode game.BoardMode, timings Timings) *Room {
	rng := rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
	r := &Room{
		Code:           code,
		IsPublic:       isPublic,
		engine:         game.NewEngineWithMode(code, isPublic, mode, rng),
		rng:            rng,
		timings:        timings,
		subs:           make(map[uint64]*Subscriber),
		botPickAt:      make(map[string]time.Time),
		lastActivityAt: time.Now(),
		stopCh:         make(chan struct{}),
	}
	if isPublic {
		r.engine.SetBotCount(game.MaxPlayers)
	}
	go r.runLoop()
	return r
}

func (r *Room) Close() {
	r.mu.Lock()
	if !r.stopped {
		r.stopped = true
		close(r.stopCh)
	}
	r.mu.Unlock()
}

func (r *Room) Subscribe(viewerID, name string, preferred game.CharacterID, preferredColor game.ColorVariant) (*Subscriber, Snapshot) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.lastActivityAt = time.Now()
	r.engine.AddPlayerOrSpectator(viewerID, name, preferred, preferredColor, false)

	if r.IsPublic && r.engine.State.Phase == game.PhaseLobby {
		r.engine.SetBotCount(game.MaxPlayers)
		if r.lobbyStartAt.IsZero() && r.engine.HumanCount() > 0 {
			r.lobbyStartAt = time.Now().Add(r.timings.PublicAutoWait)
		}
	}

	r.nextSubID++
	sub := &Subscriber{
		ID:       r.nextSubID,
		ViewerID: viewerID,
		Ch:       make(chan Snapshot, 8),
	}
	r.subs[sub.ID] = sub

	snap := r.currentSnapshotLocked(time.Now())
	r.broadcastLocked(snap)
	return sub, snap
}

func (r *Room) Unsubscribe(subID uint64) {
	r.mu.Lock()
	defer r.mu.Unlock()

	sub, ok := r.subs[subID]
	if !ok {
		return
	}
	delete(r.subs, subID)

	stillConnected := false
	for _, other := range r.subs {
		if other.ViewerID == sub.ViewerID {
			stillConnected = true
			break
		}
	}
	if !stillConnected {
		r.engine.RemoveParticipant(sub.ViewerID)
		if r.IsPublic && r.engine.State.Phase == game.PhaseLobby {
			r.engine.SetBotCount(game.MaxPlayers)
			if r.engine.HumanCount() == 0 {
				r.lobbyStartAt = time.Time{}
			}
		}
		r.broadcastLocked(r.currentSnapshotLocked(time.Now()))
	}
}

func (r *Room) Snapshot() Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.currentSnapshotLocked(time.Now())
}

func (r *Room) UpdateProfile(playerID, name string, char game.CharacterID, color game.ColorVariant) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lastActivityAt = time.Now()
	r.engine.UpdateProfile(playerID, name, char, color)
	r.broadcastLocked(r.currentSnapshotLocked(time.Now()))
}

func (r *Room) SetTotalWithBots(requesterID string, total int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.IsPublic || r.engine.State.Phase != game.PhaseLobby {
		return
	}
	if r.engine.State.HostID != "" && r.engine.State.HostID != requesterID {
		return
	}
	r.lastActivityAt = time.Now()
	r.engine.SetBotCount(total)
	r.broadcastLocked(r.currentSnapshotLocked(time.Now()))
}

func (r *Room) SetBoardMode(requesterID string, mode game.BoardMode) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.IsPublic || r.engine.State.Phase != game.PhaseLobby {
		return
	}
	if r.engine.State.HostID != "" && r.engine.State.HostID != requesterID {
		return
	}
	if !game.IsValidBoardMode(mode) || r.engine.State.BoardMode == mode {
		return
	}
	r.lastActivityAt = time.Now()
	r.engine.SetBoardMode(mode)
	r.broadcastLocked(r.currentSnapshotLocked(time.Now()))
}

func (r *Room) StartMatch(requesterID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.engine.State.Phase != game.PhaseLobby {
		return nil
	}
	if !r.IsPublic && r.engine.State.HostID != "" && r.engine.State.HostID != requesterID {
		return nil
	}
	r.lastActivityAt = time.Now()
	if len(r.engine.State.Players) < 2 {
		r.engine.SetBotCount(game.MaxPlayers)
	}
	return r.startMatchLocked(time.Now())
}

func (r *Room) PickCell(playerID string, row, col int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lastActivityAt = time.Now()

	if err := r.engine.PickCell(playerID, row, col); err != nil {
		return err
	}

	now := time.Now()
	if r.engine.State.Phase == game.PhaseInitialPick && r.engine.State.BannerMode == game.BannerTop && r.engine.AllAlivePicked() {
		soon := now.Add(450 * time.Millisecond)
		if soon.Before(r.phaseEndAt) {
			r.phaseEndAt = soon
		}
	}

	r.broadcastLocked(r.currentSnapshotLocked(now))
	return nil
}

func (r *Room) Rematch(requesterID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.engine.State.Phase != game.PhaseGameOver {
		return
	}
	r.lastActivityAt = time.Now()
	r.engine.ResetToLobby()
	if r.IsPublic {
		r.engine.SetBotCount(game.MaxPlayers)
		if r.engine.HumanCount() > 0 {
			r.lobbyStartAt = time.Now().Add(r.timings.PublicAutoWait)
		}
	}
	r.broadcastLocked(r.currentSnapshotLocked(time.Now()))
}

func (r *Room) IsIdleExpired(ttl time.Duration) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.IsPublic {
		return false
	}
	return len(r.subs) == 0 && time.Since(r.lastActivityAt) > ttl
}

func (r *Room) startMatchLocked(now time.Time) error {
	if err := r.engine.StartMatch(int(r.timings.InitialPick.Milliseconds()), int(r.timings.BannerDelay.Milliseconds())); err != nil {
		return err
	}
	r.lobbyStartAt = time.Time{}
	r.gameOverEndAt = time.Time{}
	r.bannerEndAt = now.Add(r.timings.BannerDelay)
	r.phaseEndAt = time.Time{}
	r.botPickAt = make(map[string]time.Time)
	r.broadcastLocked(r.currentSnapshotLocked(now))
	return nil
}

func (r *Room) scheduleBotsLocked(now time.Time, minDelay, maxDelay time.Duration) {
	r.botPickAt = make(map[string]time.Time)
	span := maxDelay - minDelay
	if span <= 0 {
		span = 100 * time.Millisecond
	}
	for _, p := range r.engine.AlivePlayers() {
		if !p.IsBot {
			continue
		}
		offset := minDelay + time.Duration(r.rng.Int64N(int64(span)))
		r.botPickAt[p.ID] = now.Add(offset)
	}
}

func (r *Room) runLoop() {
	ticker := time.NewTicker(r.timings.TickInterval)
	defer ticker.Stop()

	for {
		select {
		case <-r.stopCh:
			return
		case now := <-ticker.C:
			r.tick(now)
		}
	}
}

func (r *Room) tick(now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()

	changed := false

	switch r.engine.State.Phase {
	case game.PhaseLobby:
		if r.IsPublic && !r.lobbyStartAt.IsZero() {
			if !now.Before(r.lobbyStartAt) {
				if len(r.engine.State.Players) < 2 {
					r.engine.SetBotCount(game.MaxPlayers)
				}
				_ = r.startMatchLocked(now)
				return
			}
			changed = true
		}

	case game.PhaseInitialPick, game.PhaseReselect:
		// Stage 1: 3-second centered banner splash ("SELECT A CELL") before docking to top!
		if r.engine.State.BannerMode == game.BannerCenter {
			bRem := max(0, int(r.bannerEndAt.Sub(now).Milliseconds()))
			r.engine.State.BannerRemaining = bRem
			changed = true
			if !now.Before(r.bannerEndAt) {
				r.engine.State.BannerMode = game.BannerTop
				r.engine.State.BannerRemaining = 0
				dur := r.timings.InitialPick
				if r.engine.State.Phase == game.PhaseReselect {
					dur = r.timings.Reselect
				}
				r.engine.State.PhaseDuration = int(dur.Milliseconds())
				r.engine.State.PhaseRemaining = int(dur.Milliseconds())
				r.phaseEndAt = now.Add(dur)
				minD := dur / 7
				maxD := (dur * 2) / 3
				r.scheduleBotsLocked(now, minD, maxD)
				r.broadcastLocked(r.currentSnapshotLocked(now))
				return
			}
			break
		}

		// Stage 2: Banner docked at top -> full 5-second selection countdown + live NPC moves!
		for botID, due := range r.botPickAt {
			if !now.Before(due) {
				delete(r.botPickAt, botID)
				if coord, ok := bot.PickCell(r.engine, botID, r.rng); ok {
					_ = r.engine.PickCell(botID, coord.Row, coord.Col)
					changed = true
				}
			}
		}

		if r.engine.State.Phase == game.PhaseInitialPick && r.engine.AllAlivePicked() {
			soon := now.Add(450 * time.Millisecond)
			if soon.Before(r.phaseEndAt) {
				r.phaseEndAt = soon
			}
		}

		rem := max(0, int(r.phaseEndAt.Sub(now).Milliseconds()))
		r.engine.State.PhaseRemaining = rem
		changed = true

		if !now.Before(r.phaseEndAt) {
			r.beginActivationLocked(now)
			return
		}

	case game.PhaseActivation:
		// Stage 1: 3-second centered banner splash ("EFFECT OF CELL") before docking to top!
		if r.engine.State.BannerMode == game.BannerCenter {
			bRem := max(0, int(r.bannerEndAt.Sub(now).Milliseconds()))
			r.engine.State.BannerRemaining = bRem
			changed = true
			if !now.Before(r.bannerEndAt) {
				r.engine.State.BannerMode = game.BannerTop
				r.engine.State.BannerRemaining = 0
				actDur := r.timings.Activation
				r.engine.State.PhaseDuration = int(actDur.Milliseconds())
				r.engine.State.PhaseRemaining = int(actDur.Milliseconds())
				r.phaseEndAt = now.Add(actDur)

				beatCount := max(1, len(r.engine.State.PendingBeats))
				resolveWindow := time.Duration(float64(actDur) * 0.80)
				r.beatInterval = resolveWindow / time.Duration(beatCount)
				r.nextBeatAt = now.Add(time.Duration(float64(actDur) * 0.06))
				r.broadcastLocked(r.currentSnapshotLocked(now))
				return
			}
			break
		}

		// Stage 2: Banner docked at top -> 10-second choreographed cell effects!
		rem := max(0, int(r.phaseEndAt.Sub(now).Milliseconds()))
		r.engine.State.PhaseRemaining = rem
		changed = true

		if !r.nextBeatAt.IsZero() && !now.Before(r.nextBeatAt) {
			if r.engine.ResolveNextBeat() {
				r.nextBeatAt = now.Add(r.beatInterval)
			} else {
				r.nextBeatAt = time.Time{}
			}
		}

		if !now.Before(r.phaseEndAt) {
			for r.engine.ResolveNextBeat() {
			}
			gameOver := r.engine.FinishActivation(
				int(r.timings.Reselect.Milliseconds()),
				int(r.timings.BannerDelay.Milliseconds()),
			)
			if gameOver {
				if r.IsPublic {
					r.gameOverEndAt = now.Add(r.timings.PublicReset)
				}
			} else {
				r.bannerEndAt = now.Add(r.timings.BannerDelay)
				r.phaseEndAt = time.Time{}
				r.botPickAt = make(map[string]time.Time)
			}
			r.broadcastLocked(r.currentSnapshotLocked(now))
			return
		}

	case game.PhaseGameOver:
		if r.IsPublic && !r.gameOverEndAt.IsZero() && !now.Before(r.gameOverEndAt) {
			r.gameOverEndAt = time.Time{}
			r.engine.ResetToLobby()
			r.engine.SetBotCount(game.MaxPlayers)
			if r.engine.HumanCount() > 0 {
				r.lobbyStartAt = now.Add(r.timings.PublicAutoWait)
			}
			r.broadcastLocked(r.currentSnapshotLocked(now))
			return
		}
	}

	if changed && len(r.subs) > 0 {
		r.broadcastLocked(r.currentSnapshotLocked(now))
	}
}

func (r *Room) beginActivationLocked(now time.Time) {
	actDur := r.timings.Activation
	r.engine.BeginActivation(int(actDur.Milliseconds()), int(r.timings.BannerDelay.Milliseconds()))
	r.bannerEndAt = now.Add(r.timings.BannerDelay)
	r.phaseEndAt = time.Time{}
	r.nextBeatAt = time.Time{}
	r.botPickAt = make(map[string]time.Time)
	r.broadcastLocked(r.currentSnapshotLocked(now))
}

func (r *Room) currentSnapshotLocked(now time.Time) Snapshot {
	lobbyMs := 0
	if !r.lobbyStartAt.IsZero() && r.engine.State.Phase == game.PhaseLobby {
		lobbyMs = max(0, int(r.lobbyStartAt.Sub(now).Milliseconds()))
	}
	return snapshotFromEngine(r.engine, lobbyMs)
}

func (r *Room) broadcastLocked(snap Snapshot) {
	for _, sub := range r.subs {
		select {
		case sub.Ch <- snap:
		default:
			select {
			case <-sub.Ch:
			default:
			}
			select {
			case sub.Ch <- snap:
			default:
			}
		}
	}
}
