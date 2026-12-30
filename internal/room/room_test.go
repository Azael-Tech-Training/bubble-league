package room

import (
	"testing"
	"time"

	"github.com/historietoon-corp/bubble-league/internal/game"
)

func TestRoomFullRoundLifecycleAndBannerStages(t *testing.T) {
	timings := Timings{
		BannerDelay:    60 * time.Millisecond,
		InitialPick:    120 * time.Millisecond,
		Activation:     180 * time.Millisecond,
		Reselect:       120 * time.Millisecond,
		PublicAutoWait: 60 * time.Millisecond,
		PublicReset:    100 * time.Millisecond,
		TickInterval:   15 * time.Millisecond,
	}

	hub := NewHub(timings)
	defer hub.Close()

	pub := hub.PublicRoom()
	if pub == nil {
		t.Fatal("expected Always-Online PUBLIC room")
	}

	sub, snap := pub.Subscribe("human-1", "Alice", game.CharFizz, game.ColorOriginal)
	defer pub.Unsubscribe(sub.ID)

	if len(snap.Players) != game.MaxPlayers {
		t.Fatalf("expected PUBLIC room to backfill %d seats, got %d", game.MaxPlayers, len(snap.Players))
	}

	seenPhases := map[game.Phase]bool{snap.Phase: true}
	seenBannerModes := map[game.BannerMode]bool{}
	deadline := time.After(3 * time.Second)
	for !(seenPhases[game.PhaseInitialPick] && seenPhases[game.PhaseActivation] && (seenPhases[game.PhaseReselect] || seenPhases[game.PhaseGameOver]) && seenBannerModes[game.BannerCenter] && seenBannerModes[game.BannerTop]) {
		select {
		case s := <-sub.Ch:
			seenPhases[s.Phase] = true
			if s.BannerMode != game.BannerNone {
				seenBannerModes[s.BannerMode] = true
			}
			if s.Phase == game.PhaseInitialPick || s.Phase == game.PhaseReselect {
				_ = pub.PickCell("human-1", 1, 7)
			}
		case <-deadline:
			t.Fatalf("timed out waiting for full lifecycle; phases=%v banners=%v", seenPhases, seenBannerModes)
		}
	}
}

func TestPrivateRoom8x8ModeAndLobbySwitching(t *testing.T) {
	timings := Timings{
		BannerDelay:    40 * time.Millisecond,
		InitialPick:    100 * time.Millisecond,
		Activation:     140 * time.Millisecond,
		Reselect:       100 * time.Millisecond,
		PublicAutoWait: 60 * time.Millisecond,
		PublicReset:    100 * time.Millisecond,
		TickInterval:   15 * time.Millisecond,
	}

	hub := NewHub(timings)
	defer hub.Close()

	rm := hub.CreatePrivateRoom(game.MaxPlayers-1, game.BoardClassic)
	sub, snap := rm.Subscribe("host-1", "Host", game.CharFizz, game.ColorOriginal)
	defer rm.Unsubscribe(sub.ID)

	if snap.BoardMode != game.BoardClassic || snap.BoardRows != 5 || snap.BoardCols != 25 {
		t.Fatalf("expected classic 5x25 initial room, got mode=%s %dx%d", snap.BoardMode, snap.BoardRows, snap.BoardCols)
	}

	// Host switches to 8x8 Mobile mode before match starts
	rm.SetBoardMode("host-1", game.Board8x8)
	snap = rm.Snapshot()
	if snap.BoardMode != game.Board8x8 || snap.BoardRows != 8 || snap.BoardCols != 8 || len(snap.Board) != 8 || len(snap.Board[0]) != 8 {
		t.Fatalf("expected 8x8 room after switch, got mode=%s %dx%d", snap.BoardMode, snap.BoardRows, snap.BoardCols)
	}

	// Non-host cannot switch board mode
	rm.SetBoardMode("stranger", game.BoardClassic)
	if rm.Snapshot().BoardMode != game.Board8x8 {
		t.Fatal("non-host should not be able to change board mode")
	}

	// Start match and verify board mode is locked during play and 8x8 picks work
	if err := rm.StartMatch("host-1"); err != nil {
		t.Fatalf("StartMatch failed: %v", err)
	}
	rm.SetBoardMode("host-1", game.BoardClassic)
	if rm.Snapshot().BoardMode != game.Board8x8 {
		t.Fatal("board mode should be locked once match starts")
	}
	if err := rm.PickCell("host-1", 7, 7); err != nil {
		t.Fatalf("expected (7,7) to be pickable on 8x8 board: %v", err)
	}
}
