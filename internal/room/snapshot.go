package room

import "github.com/historietoon-corp/bubble-league/internal/game"

// Snapshot is an immutable deep copy of room state safe to render concurrently across SSE connections.
type Snapshot struct {
	RoomCode          string
	IsPublic          bool
	HostID            string
	StageID           string
	BoardMode         game.BoardMode
	BoardRows         int
	BoardCols         int
	Round             int
	Phase             game.Phase
	SubPhase          game.ActivationSubPhase
	BannerMode        game.BannerMode
	BannerRemaining   int
	PhaseRemaining    int
	PhaseDuration     int
	DoubleItemsActive bool
	DoubleItemsJustOn bool
	Board             [][]game.Cell
	Players           []game.Player
	Spectators        []game.Spectator
	DisabledCurrent   map[game.SectionColor]bool
	CurrentBeat       *game.ActivationBeat
	Feed              []string
	WinnerIDs         []string
	LobbyCountdown    int
}

func snapshotFromEngine(eng *game.Engine, lobbyCountdownMs int) Snapshot {
	st := eng.State
	boardCopy := make([][]game.Cell, len(st.Board))
	for r := range st.Board {
		boardCopy[r] = append([]game.Cell(nil), st.Board[r]...)
	}
	snap := Snapshot{
		RoomCode:          st.RoomCode,
		IsPublic:          st.IsPublic,
		HostID:            st.HostID,
		StageID:           st.StageID,
		BoardMode:         st.BoardMode,
		BoardRows:         st.BoardRows,
		BoardCols:         st.BoardCols,
		Round:             st.Round,
		Phase:             st.Phase,
		SubPhase:          st.SubPhase,
		BannerMode:        st.BannerMode,
		BannerRemaining:   st.BannerRemaining,
		PhaseRemaining:    st.PhaseRemaining,
		PhaseDuration:     st.PhaseDuration,
		DoubleItemsActive: st.DoubleItemsActive,
		DoubleItemsJustOn: st.DoubleItemsJustOn,
		Board:             boardCopy,
		DisabledCurrent:   make(map[game.SectionColor]bool, len(st.DisabledCurrent)),
		Feed:              append([]string(nil), st.Feed...),
		WinnerIDs:         append([]string(nil), st.WinnerIDs...),
		LobbyCountdown:    lobbyCountdownMs,
	}
	for k, v := range st.DisabledCurrent {
		snap.DisabledCurrent[k] = v
	}
	snap.Players = make([]game.Player, len(st.Players))
	for i, p := range st.Players {
		snap.Players[i] = *p
	}
	snap.Spectators = make([]game.Spectator, len(st.Spectators))
	for i, s := range st.Spectators {
		snap.Spectators[i] = *s
	}
	if st.CurrentBeat != nil {
		b := *st.CurrentBeat
		b.AffectedCells = append([]game.Coord(nil), st.CurrentBeat.AffectedCells...)
		b.HitPlayerIDs = append([]string(nil), st.CurrentBeat.HitPlayerIDs...)
		snap.CurrentBeat = &b
	}
	return snap
}

func (s Snapshot) PlayerByID(id string) *game.Player {
	for i := range s.Players {
		if s.Players[i].ID == id {
			return &s.Players[i]
		}
	}
	return nil
}

func (s Snapshot) IsSpectator(id string) bool {
	for _, sp := range s.Spectators {
		if sp.ID == id {
			return true
		}
	}
	return false
}

func (s Snapshot) OccupantAt(row, col int) *game.Player {
	for i := range s.Players {
		p := &s.Players[i]
		if !p.Eliminated && p.OnBoard && p.Row == row && p.Col == col {
			return p
		}
	}
	return nil
}

func (s Snapshot) IsAffectedCell(row, col int) bool {
	if s.CurrentBeat == nil {
		return false
	}
	for _, c := range s.CurrentBeat.AffectedCells {
		if c.Row == row && c.Col == col {
			return true
		}
	}
	return false
}
