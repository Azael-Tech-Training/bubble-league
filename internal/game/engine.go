package game

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
)

var (
	ErrRoomFull       = errors.New("room is full")
	ErrInvalidCell    = errors.New("invalid board cell")
	ErrCellDisabled   = errors.New("cell section is disabled this turn")
	ErrCellOccupied   = errors.New("cell is already occupied")
	ErrWrongPhase     = errors.New("cannot pick a cell in the current phase")
	ErrNotActive      = errors.New("player is not active in this match")
	ErrNotEnoughAlive = errors.New("need at least 2 participants to start")
)

type Engine struct {
	State MatchState
	rng   *rand.Rand
}

func NewEngine(roomCode string, isPublic bool, rng *rand.Rand) *Engine {
	return NewEngineWithMode(roomCode, isPublic, BoardClassic, rng)
}

func NewEngineWithMode(roomCode string, isPublic bool, mode BoardMode, rng *rand.Rand) *Engine {
	if rng == nil {
		rng = rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
	}
	if !IsValidBoardMode(mode) {
		mode = BoardClassic
	}
	rows, cols := mode.Dimensions()
	e := &Engine{
		State: MatchState{
			RoomCode:        roomCode,
			IsPublic:        isPublic,
			StageID:         "sky-stadium",
			BoardMode:       mode,
			BoardRows:       rows,
			BoardCols:       cols,
			Phase:           PhaseLobby,
			BannerMode:      BannerNone,
			DisabledCurrent: map[SectionColor]bool{},
		},
		rng: rng,
	}
	e.dealBoard(false, false)
	return e
}

// SetBoardMode switches between 5x25 Classic (125 cells) and 8x8 Mobile (64 cells) while in LOBBY.
func (e *Engine) SetBoardMode(mode BoardMode) {
	if e.State.Phase != PhaseLobby || !IsValidBoardMode(mode) {
		return
	}
	rows, cols := mode.Dimensions()
	e.State.BoardMode = mode
	e.State.BoardRows = rows
	e.State.BoardCols = cols
	e.dealBoard(false, false)
}

func (e *Engine) dealBoard(itemsVisible bool, allowDouble bool) {
	rows, cols := e.State.BoardMode.Dimensions()
	e.State.BoardRows = rows
	e.State.BoardCols = cols

	deck := buildRoundDeck(e.rng, e.State.BoardMode, allowDouble)
	e.State.DisabledCurrent = map[SectionColor]bool{}

	board := make([][]Cell, rows)
	idx := 0
	for r := range rows {
		board[r] = make([]Cell, cols)
		for c := range cols {
			sec := SectionForCell(e.State.BoardMode, r, c)
			bp := deck[idx]
			idx++
			mult := bp.Multiplier
			if mult < 1 {
				mult = 1
			}
			board[r][c] = Cell{
				Row:          r,
				Col:          c,
				Section:      sec,
				Type:         bp.CellType,
				DisableColor: bp.DisableColor,
				Multiplier:   mult,
				Disabled:     false,
				Revealed:     itemsVisible,
			}
		}
	}
	e.State.Board = board
}

func (e *Engine) FindPlayer(id string) *Player {
	for _, p := range e.State.Players {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func (e *Engine) FindSpectator(id string) *Spectator {
	for _, s := range e.State.Spectators {
		if s.ID == id {
			return s
		}
	}
	return nil
}

func (e *Engine) nextFreeCharacter() CharacterID {
	used := map[CharacterID]bool{}
	for _, p := range e.State.Players {
		used[p.Character] = true
	}
	for _, c := range Roster {
		if !used[c.ID] {
			return c.ID
		}
	}
	return Roster[len(e.State.Players)%len(Roster)].ID
}

func (e *Engine) resolveDistinctColor(excludePlayerID string, char CharacterID, preferred ColorVariant) ColorVariant {
	usedOnSameChar := map[ColorVariant]bool{}
	usedColors := map[ColorVariant]bool{}
	for _, p := range e.State.Players {
		if p.ID == excludePlayerID {
			continue
		}
		if p.Character == char {
			usedOnSameChar[p.ColorVariant] = true
		}
		if p.ColorVariant != ColorOriginal {
			usedColors[p.ColorVariant] = true
		}
	}

	if IsValidColorVariant(preferred) && !usedOnSameChar[preferred] {
		return preferred
	}
	if !usedOnSameChar[ColorOriginal] && (preferred == "" || preferred == ColorOriginal) {
		return ColorOriginal
	}

	var candidates []ColorVariant
	for _, c := range ColorPalette {
		if c.ID == ColorOriginal && usedOnSameChar[ColorOriginal] {
			continue
		}
		if !usedOnSameChar[c.ID] && !usedColors[c.ID] {
			candidates = append(candidates, c.ID)
		}
	}
	if len(candidates) == 0 {
		for _, c := range ColorPalette {
			if !usedOnSameChar[c.ID] {
				candidates = append(candidates, c.ID)
			}
		}
	}
	if len(candidates) == 0 {
		return ColorPalette[e.rng.IntN(len(ColorPalette))].ID
	}
	return candidates[e.rng.IntN(len(candidates))]
}

func (e *Engine) AddPlayerOrSpectator(id, name string, preferred CharacterID, preferredColor ColorVariant, isBot bool) (joinedAsPlayer bool) {
	if existing := e.FindPlayer(id); existing != nil {
		existing.Connected = true
		if name != "" {
			existing.Name = name
		}
		return true
	}
	if existingSpec := e.FindSpectator(id); existingSpec != nil {
		if name != "" {
			existingSpec.Name = name
		}
		return false
	}

	char := preferred
	if !IsValidCharacter(char) {
		char = e.nextFreeCharacter()
	}
	if name == "" {
		name = CharacterMeta(char).Name
	}

	canSit := e.State.Phase == PhaseLobby && len(e.State.Players) < MaxPlayers
	if !canSit && e.State.Phase == PhaseLobby && !isBot {
		if e.RemoveOneBot() {
			canSit = true
		}
	}

	color := e.resolveDistinctColor(id, char, preferredColor)

	if canSit {
		p := &Player{
			ID:           id,
			Name:         name,
			Character:    char,
			ColorVariant: color,
			IsBot:        isBot,
			Connected:    true,
			Lives:        StartingLives,
			OnBoard:      false,
			Row:          -1,
			Col:          -1,
			SidelineSlot: len(e.State.Players),
		}
		e.State.Players = append(e.State.Players, p)
		e.reindexSidelineSlots()
		if e.State.HostID == "" && !isBot {
			e.State.HostID = id
		}
		return true
	}

	if !isBot {
		e.State.Spectators = append(e.State.Spectators, &Spectator{
			ID:           id,
			Name:         name,
			Character:    char,
			ColorVariant: color,
		})
	}
	return false
}

func (e *Engine) RemoveOneBot() bool {
	for i := len(e.State.Players) - 1; i >= 0; i-- {
		if e.State.Players[i].IsBot {
			e.State.Players = append(e.State.Players[:i], e.State.Players[i+1:]...)
			e.reindexSidelineSlots()
			return true
		}
	}
	return false
}

func (e *Engine) RemoveParticipant(id string) {
	for i, s := range e.State.Spectators {
		if s.ID == id {
			e.State.Spectators = append(e.State.Spectators[:i], e.State.Spectators[i+1:]...)
			return
		}
	}
	for i, p := range e.State.Players {
		if p.ID == id {
			if e.State.Phase == PhaseLobby {
				e.State.Players = append(e.State.Players[:i], e.State.Players[i+1:]...)
				e.reindexSidelineSlots()
			} else {
				p.Connected = false
			}
			if e.State.HostID == id {
				e.reassignHost()
			}
			return
		}
	}
}

func (e *Engine) reassignHost() {
	e.State.HostID = ""
	for _, p := range e.State.Players {
		if !p.IsBot && p.Connected {
			e.State.HostID = p.ID
			return
		}
	}
}

func (e *Engine) reindexSidelineSlots() {
	for i, p := range e.State.Players {
		p.SidelineSlot = i
	}
}

func (e *Engine) UpdateProfile(id, name string, char CharacterID, color ColorVariant) {
	if p := e.FindPlayer(id); p != nil {
		if trimmed := strings.TrimSpace(name); trimmed != "" {
			if len(trimmed) > 16 {
				trimmed = trimmed[:16]
			}
			p.Name = trimmed
		}
		if e.State.Phase == PhaseLobby {
			if IsValidCharacter(char) && char != p.Character {
				p.Character = char
				desired := color
				if !IsValidColorVariant(desired) {
					desired = p.ColorVariant
				}
				p.ColorVariant = e.resolveDistinctColor(p.ID, p.Character, desired)
			} else if IsValidColorVariant(color) {
				p.ColorVariant = e.resolveDistinctColor(p.ID, p.Character, color)
			}
		}
		return
	}
	if s := e.FindSpectator(id); s != nil {
		if trimmed := strings.TrimSpace(name); trimmed != "" {
			if len(trimmed) > 16 {
				trimmed = trimmed[:16]
			}
			s.Name = trimmed
		}
		if IsValidCharacter(char) {
			s.Character = char
		}
		if IsValidColorVariant(color) {
			s.ColorVariant = color
		}
	}
}

func (e *Engine) SetBotCount(targetTotal int) {
	if e.State.Phase != PhaseLobby {
		return
	}
	if targetTotal < 0 {
		targetTotal = 0
	}
	if targetTotal > MaxPlayers {
		targetTotal = MaxPlayers
	}
	for len(e.State.Players) < targetTotal {
		char := e.nextFreeCharacter()
		botID := fmt.Sprintf("bot-%d-%d", e.rng.IntN(100000), len(e.State.Players))
		botName := fmt.Sprintf("CPU %s", CharacterMeta(char).Name)
		e.AddPlayerOrSpectator(botID, botName, char, ColorOriginal, true)
	}
	for len(e.State.Players) > targetTotal {
		if !e.RemoveOneBot() {
			break
		}
	}
}

func (e *Engine) HumanCount() int {
	n := 0
	for _, p := range e.State.Players {
		if !p.IsBot && p.Connected {
			n++
		}
	}
	return n + len(e.State.Spectators)
}

func (e *Engine) AlivePlayers() []*Player {
	var out []*Player
	for _, p := range e.State.Players {
		if !p.Eliminated && p.Lives > 0 {
			out = append(out, p)
		}
	}
	return out
}

func (e *Engine) StartMatch(initialPickDurationMs int, bannerDelayMs int) error {
	if len(e.State.Players) < 2 {
		return ErrNotEnoughAlive
	}
	totalCells := e.State.BoardRows * e.State.BoardCols
	e.State.Round = 1
	e.State.Phase = PhaseInitialPick
	e.State.SubPhase = SubNone
	e.State.BannerMode = BannerCenter
	e.State.BannerRemaining = bannerDelayMs
	e.State.PhaseDuration = initialPickDurationMs
	e.State.PhaseRemaining = initialPickDurationMs
	e.State.DoubleItemsActive = false
	e.State.DoubleItemsJustOn = false
	e.State.PendingBeats = nil
	e.State.CurrentBeat = nil
	e.State.WinnerIDs = nil
	e.State.Feed = []string{fmt.Sprintf("Round 1 — All %d cells are hidden (?)! Pick any cell!", totalCells)}

	for i, p := range e.State.Players {
		p.Lives = StartingLives
		p.Eliminated = false
		p.OnBoard = false
		p.Row = -1
		p.Col = -1
		p.PickedThisRound = false
		p.PowerCharge = 0
		p.PowerReady = false
		p.JustHit = false
		p.JustHealed = false
		p.JustActed = false
		p.JustCancelled = false
		p.HitsDealt = 0
		p.RoundsSurvived = 0
		p.SidelineSlot = i
	}
	e.dealBoard(false, false)
	return nil
}

func (e *Engine) CellOccupant(row, col int) *Player {
	for _, p := range e.State.Players {
		if !p.Eliminated && p.OnBoard && p.Row == row && p.Col == col {
			return p
		}
	}
	return nil
}

func (e *Engine) PickCell(playerID string, row, col int) error {
	if e.State.Phase != PhaseInitialPick && e.State.Phase != PhaseReselect {
		return ErrWrongPhase
	}
	p := e.FindPlayer(playerID)
	if p == nil || p.Eliminated {
		return ErrNotActive
	}
	if row < 0 || row >= e.State.BoardRows || col < 0 || col >= e.State.BoardCols {
		return ErrInvalidCell
	}
	cell := e.State.Board[row][col]
	if cell.Disabled {
		return ErrCellDisabled
	}
	if occ := e.CellOccupant(row, col); occ != nil && occ.ID != playerID {
		return ErrCellOccupied
	}

	p.OnBoard = true
	p.Row = row
	p.Col = col
	p.PickedThisRound = true
	return nil
}

func (e *Engine) AvailableCells() []Coord {
	var coords []Coord
	for r := range e.State.BoardRows {
		for c := range e.State.BoardCols {
			if e.State.Board[r][c].Disabled {
				continue
			}
			if e.CellOccupant(r, c) != nil {
				continue
			}
			coords = append(coords, Coord{Row: r, Col: c})
		}
	}
	return coords
}

func (e *Engine) AutoPlaceUnpicked() {
	for _, p := range e.AlivePlayers() {
		if p.PickedThisRound && p.OnBoard && p.Row < e.State.BoardRows && p.Col < e.State.BoardCols && !e.State.Board[p.Row][p.Col].Disabled {
			continue
		}
		avail := e.AvailableCells()
		if len(avail) == 0 {
			continue
		}
		pick := avail[e.rng.IntN(len(avail))]
		p.OnBoard = true
		p.Row = pick.Row
		p.Col = pick.Col
		p.PickedThisRound = true
	}
}

func (e *Engine) AllAlivePicked() bool {
	alive := e.AlivePlayers()
	if len(alive) == 0 {
		return false
	}
	for _, p := range alive {
		if !p.PickedThisRound || !p.OnBoard {
			return false
		}
	}
	return true
}

func (e *Engine) BeginActivation(activationDurationMs int, bannerDelayMs int) {
	e.AutoPlaceUnpicked()
	e.State.Phase = PhaseActivation
	e.State.SubPhase = SubReveal
	e.State.BannerMode = BannerCenter
	e.State.BannerRemaining = bannerDelayMs
	e.State.PhaseDuration = activationDurationMs
	e.State.PhaseRemaining = activationDurationMs
	e.State.DisabledCurrent = map[SectionColor]bool{}
	e.State.CurrentBeat = nil
	e.clearTransientFlags()

	for r := range e.State.BoardRows {
		for c := range e.State.BoardCols {
			e.State.Board[r][c].Revealed = true
		}
	}

	alive := e.AlivePlayers()
	order := make([]*Player, len(alive))
	copy(order, alive)
	e.rng.Shuffle(len(order), func(i, j int) {
		order[i], order[j] = order[j], order[i]
	})

	disableBeats := make([]ActivationBeat, 0, len(order))
	otherBeats := make([]ActivationBeat, 0, len(order))

	for _, p := range order {
		if !p.OnBoard {
			continue
		}
		cell := &e.State.Board[p.Row][p.Col]

		resolvedType := cell.Type
		disableColor := cell.DisableColor
		if cell.Type == CellWildcard {
			resolvedType, disableColor = rollWildcardEffect(e.rng, e.State.BoardMode)
		}

		cellMult := cell.Multiplier
		if cellMult < 1 {
			cellMult = 1
		}
		powerMult := cellMult
		usedPowerup := false
		if p.PowerReady || p.PowerCharge >= PowerChargeTarget {
			powerMult = 3
			usedPowerup = true
		}

		beat := ActivationBeat{
			ActorID:       p.ID,
			ActorName:     p.Name,
			ActorChar:     p.Character,
			Origin:        Coord{Row: p.Row, Col: p.Col},
			OriginSection: cell.Section,
			OriginalType:  cell.Type,
			ResolvedType:  resolvedType,
			DisableColor:  disableColor,
			CellMult:      cellMult,
			PowerMult:     powerMult,
			UsedPowerup:   usedPowerup,
		}

		if resolvedType == CellDisableSection {
			disableBeats = append(disableBeats, beat)
		} else {
			otherBeats = append(otherBeats, beat)
		}
	}

	e.State.PendingBeats = append(disableBeats, otherBeats...)
	e.pushFeed(fmt.Sprintf("Round %d — Effect of Cell! Disable locks fire first!", e.State.Round))
}

func (e *Engine) clearTransientFlags() {
	for _, p := range e.State.Players {
		p.JustHit = false
		p.JustHealed = false
		p.JustActed = false
		p.JustCancelled = false
	}
}

func (e *Engine) ResolveNextBeat() bool {
	e.clearTransientFlags()
	for len(e.State.PendingBeats) > 0 {
		beat := e.State.PendingBeats[0]
		e.State.PendingBeats = e.State.PendingBeats[1:]

		actor := e.FindPlayer(beat.ActorID)
		if actor == nil || actor.Eliminated {
			continue
		}

		e.State.SubPhase = SubResolving

		if beat.Cancelled {
			actor.JustCancelled = true
			if beat.UsedPowerup {
				actor.PowerCharge = 0
				actor.PowerReady = false
			}
			e.State.CurrentBeat = &beat
			e.pushFeed(beat.Summary)
			return true
		}

		actor.JustActed = true
		e.executeBeat(actor, &beat)
		e.State.CurrentBeat = &beat
		e.pushFeed(beat.Summary)
		return true
	}

	e.State.SubPhase = SubCooldown
	e.State.CurrentBeat = nil
	return false
}

func (e *Engine) executeBeat(actor *Player, beat *ActivationBeat) {
	mult := beat.PowerMult
	if mult < 1 {
		mult = 1
	}

	if beat.UsedPowerup {
		actor.PowerCharge = 0
		actor.PowerReady = false
	}

	prefix := ""
	if beat.UsedPowerup {
		prefix = "3× SUPER "
	} else if mult == 2 {
		prefix = "2× "
	}
	if beat.OriginalType == CellWildcard {
		prefix += "Mystery ? → "
	}

	switch beat.ResolvedType {
	case CellHealth:
		beat.AffectedCells = []Coord{beat.Origin}
		gain := mult
		before := actor.Lives
		actor.Lives = min(MaxLives, actor.Lives+gain)
		actual := actor.Lives - before
		actor.JustHealed = true
		beat.HealedID = actor.ID
		if actual > 0 {
			beat.Summary = fmt.Sprintf("%s: %sHealth! +%d life (%d/%d)", actor.Name, prefix, actual, actor.Lives, MaxLives)
		} else {
			beat.Summary = fmt.Sprintf("%s: %sHealth! Max lives (%d/%d)", actor.Name, prefix, actor.Lives, MaxLives)
		}

	case CellDisableSection:
		color := beat.DisableColor
		sections := ActiveSections(e.State.BoardMode)
		if color == SectionNone {
			color = sections[e.rng.IntN(len(sections))]
			beat.DisableColor = color
		}
		targetSections := ExpandedSectionsForMode(e.State.BoardMode, color, mult)
		sectionNames := make([]string, 0, len(targetSections))
		lockedMap := make(map[SectionColor]bool, len(targetSections))

		maxLocks := min(MaxDisabledSections, len(sections)-1)
		for _, sec := range targetSections {
			if len(e.State.DisabledCurrent) >= maxLocks && !e.State.DisabledCurrent[sec] {
				continue
			}
			e.State.DisabledCurrent[sec] = true
			lockedMap[sec] = true
			sectionNames = append(sectionNames, sec.Label())

			for _, co := range SectionCoords(e.State.BoardMode, sec) {
				e.State.Board[co.Row][co.Col].Disabled = true
				beat.AffectedCells = append(beat.AffectedCells, co)
			}
		}

		var cancelledNames []string
		for i := range e.State.PendingBeats {
			pb := &e.State.PendingBeats[i]
			if pb.Cancelled || pb.ActorID == actor.ID {
				continue
			}
			if lockedMap[pb.OriginSection] {
				pb.Cancelled = true
				pb.CancelledBy = actor.Name
				pb.AffectedCells = []Coord{pb.Origin}
				if pb.UsedPowerup {
					pb.Summary = fmt.Sprintf("%s's 3× %s was DISABLED by %s!", pb.ActorName, pb.ResolvedType.Label(pb.DisableColor), actor.Name)
					cancelledNames = append(cancelledNames, pb.ActorName+" (3×)")
				} else {
					pb.Summary = fmt.Sprintf("%s's %s was DISABLED by %s!", pb.ActorName, pb.ResolvedType.Label(pb.DisableColor), actor.Name)
					cancelledNames = append(cancelledNames, pb.ActorName)
				}
			}
		}

		if len(cancelledNames) > 0 {
			beat.Summary = fmt.Sprintf("%s: %sDisable %s! Blocked %s this turn!", actor.Name, prefix, strings.Join(sectionNames, "+"), strings.Join(cancelledNames, ", "))
		} else {
			beat.Summary = fmt.Sprintf("%s: %sDisable %s Section! Sealed this turn!", actor.Name, prefix, strings.Join(sectionNames, "+"))
		}

	case CellBorderBomb, CellRowBomb, CellColBomb, CellCrossBomb, CellSquareBomb:
		zone := BlastZone(e.State.BoardMode, beat.ResolvedType, beat.Origin, mult)
		beat.AffectedCells = zone
		zoneMap := make(map[Coord]bool, len(zone))
		for _, c := range zone {
			zoneMap[c] = true
		}

		var hitNames []string
		for _, target := range e.AlivePlayers() {
			if target.ID == actor.ID || !target.OnBoard {
				continue
			}
			if zoneMap[Coord{Row: target.Row, Col: target.Col}] {
				target.Lives--
				target.JustHit = true
				actor.HitsDealt++
				beat.HitPlayerIDs = append(beat.HitPlayerIDs, target.ID)
				if target.Lives <= 0 {
					target.Lives = 0
					target.Eliminated = true
					target.OnBoard = false
					target.Row = -1
					target.Col = -1
					hitNames = append(hitNames, target.Name+" (KO!)")
				} else {
					hitNames = append(hitNames, fmt.Sprintf("%s (%d lives)", target.Name, target.Lives))
				}
			}
		}

		chargedNotice := ""
		if len(beat.HitPlayerIDs) > 0 && !beat.UsedPowerup {
			if actor.PowerCharge < PowerChargeTarget {
				actor.PowerCharge++
			}
			if actor.PowerCharge >= PowerChargeTarget {
				actor.PowerReady = true
				chargedNotice = " — 3× POWER READY NEXT TURN!"
			} else {
				chargedNotice = fmt.Sprintf(" [%d/%d charge]", actor.PowerCharge, PowerChargeTarget)
			}
		}

		label := beat.ResolvedType.Label(SectionNone)
		if len(hitNames) == 0 {
			beat.Summary = fmt.Sprintf("%s: %s%s — whiffed!", actor.Name, prefix, label)
		} else {
			beat.Summary = fmt.Sprintf("%s: %s%s hit %s!%s", actor.Name, prefix, label, strings.Join(hitNames, ", "), chargedNotice)
		}
	}
}

func bandRange(center, width, limit int) (int, int) {
	if width <= 1 {
		return center, center
	}
	if width >= limit {
		return 0, limit - 1
	}
	start := center - (width-1)/2
	end := start + width - 1
	if start < 0 {
		end += -start
		start = 0
	}
	if end >= limit {
		start -= end - (limit - 1)
		end = limit - 1
	}
	if start < 0 {
		start = 0
	}
	return start, end
}

// BlastZone returns every coordinate hit by a bomb centered at origin with strength mult (1..3) on the active board mode.
func BlastZone(mode BoardMode, ct CellType, origin Coord, mult int) []Coord {
	rows, cols := mode.Dimensions()
	if mult < 1 {
		mult = 1
	}
	if mult > 3 {
		mult = 3
	}

	seen := map[Coord]bool{}
	var cells []Coord
	add := func(r, c int) {
		if r < 0 || r >= rows || c < 0 || c >= cols {
			return
		}
		co := Coord{Row: r, Col: c}
		if !seen[co] {
			seen[co] = true
			cells = append(cells, co)
		}
	}

	switch ct {
	case CellBorderBomb:
		// 1x: 1-layer outer perimeter; 2x: 2-layer perimeter; 3x: 3-layer inward corner-to-center crush
		// (always keeping at least a small safe center eye!).
		maxRowDepth := (rows - 1) / 2
		rowDepth := min(mult, maxRowDepth)
		colDepth := min(mult, (cols-1)/2)
		for r := range rows {
			for c := range cols {
				if r < rowDepth || r >= rows-rowDepth || c < colDepth || c >= cols-colDepth {
					add(r, c)
				}
			}
		}
		// On wide 5x25 at 3x, sweep 3-layer corner rays inward along the middle row too!
		if mode == BoardClassic && mult >= 3 {
			for step := range 5 {
				add(2, colDepth+step)
				add(2, cols-1-colDepth-step)
			}
		}

	case CellRowBomb:
		r0, r1 := bandRange(origin.Row, mult, rows)
		for r := r0; r <= r1; r++ {
			for c := range cols {
				add(r, c)
			}
		}

	case CellColBomb:
		c0, c1 := bandRange(origin.Col, mult, cols)
		for r := range rows {
			for c := c0; c <= c1; c++ {
				add(r, c)
			}
		}

	case CellCrossBomb:
		r0, r1 := bandRange(origin.Row, mult, rows)
		for r := r0; r <= r1; r++ {
			for c := range cols {
				add(r, c)
			}
		}
		c0, c1 := bandRange(origin.Col, mult, cols)
		for r := range rows {
			for c := c0; c <= c1; c++ {
				add(r, c)
			}
		}

	case CellSquareBomb:
		rad := mult
		for dr := -rad; dr <= rad; dr++ {
			for dc := -rad; dc <= rad; dc++ {
				if dr == 0 && dc == 0 {
					continue
				}
				add(origin.Row+dr, origin.Col+dc)
			}
		}
	}
	return cells
}

func (e *Engine) FinishActivation(reselectDurationMs int, bannerDelayMs int) (gameOver bool) {
	e.clearTransientFlags()
	e.State.CurrentBeat = nil
	e.State.PendingBeats = nil

	alive := e.AlivePlayers()
	for _, p := range alive {
		p.RoundsSurvived++
	}

	if len(alive) <= 1 {
		e.State.Phase = PhaseGameOver
		e.State.SubPhase = SubNone
		e.State.BannerMode = BannerNone
		e.State.BannerRemaining = 0
		e.State.PhaseDuration = 0
		e.State.PhaseRemaining = 0
		if len(alive) == 1 {
			e.State.WinnerIDs = []string{alive[0].ID}
			e.pushFeed(fmt.Sprintf("%s wins Bubble League!", alive[0].Name))
		} else {
			e.State.WinnerIDs = nil
			e.pushFeed("Double KO! Nobody survived!")
		}
		return true
	}

	e.State.Round++
	e.State.Phase = PhaseReselect
	e.State.SubPhase = SubNone
	e.State.BannerMode = BannerCenter
	e.State.BannerRemaining = bannerDelayMs
	e.State.PhaseDuration = reselectDurationMs
	e.State.PhaseRemaining = reselectDurationMs

	justUnlockedDouble := !e.State.DoubleItemsActive && e.State.Round >= DoubleItemsStartRound
	if e.State.Round >= DoubleItemsStartRound {
		e.State.DoubleItemsActive = true
	}
	e.State.DoubleItemsJustOn = justUnlockedDouble

	e.dealBoard(true, e.State.DoubleItemsActive)

	for _, p := range alive {
		p.PickedThisRound = false
	}

	if justUnlockedDouble {
		e.pushFeed(fmt.Sprintf("Round %d — 2× BOOSTED ITEMS UNLOCKED! Grab 2× cells for double power!", e.State.Round))
	} else {
		e.pushFeed(fmt.Sprintf("Round %d — Select a Cell (5s)! All items visible!", e.State.Round))
	}
	return false
}

func (e *Engine) ResetToLobby() {
	e.State.Phase = PhaseLobby
	e.State.SubPhase = SubNone
	e.State.BannerMode = BannerNone
	e.State.BannerRemaining = 0
	e.State.Round = 0
	e.State.PhaseDuration = 0
	e.State.PhaseRemaining = 0
	e.State.DoubleItemsActive = false
	e.State.DoubleItemsJustOn = false
	e.State.DisabledCurrent = map[SectionColor]bool{}
	e.State.PendingBeats = nil
	e.State.CurrentBeat = nil
	e.State.WinnerIDs = nil
	e.State.Feed = nil

	kept := make([]*Player, 0, len(e.State.Players))
	for _, p := range e.State.Players {
		if !p.IsBot && !p.Connected {
			continue
		}
		p.Lives = StartingLives
		p.Eliminated = false
		p.OnBoard = false
		p.Row = -1
		p.Col = -1
		p.PickedThisRound = false
		p.PowerCharge = 0
		p.PowerReady = false
		p.JustHit = false
		p.JustHealed = false
		p.JustActed = false
		p.JustCancelled = false
		p.HitsDealt = 0
		p.RoundsSurvived = 0
		kept = append(kept, p)
	}
	e.State.Players = kept

	remainingSpecs := make([]*Spectator, 0, len(e.State.Spectators))
	for _, s := range e.State.Spectators {
		if len(e.State.Players) >= MaxPlayers {
			e.RemoveOneBot()
		}
		if len(e.State.Players) < MaxPlayers {
			color := e.resolveDistinctColor(s.ID, s.Character, s.ColorVariant)
			e.State.Players = append(e.State.Players, &Player{
				ID:           s.ID,
				Name:         s.Name,
				Character:    s.Character,
				ColorVariant: color,
				Connected:    true,
				Lives:        StartingLives,
				Row:          -1,
				Col:          -1,
			})
		} else {
			remainingSpecs = append(remainingSpecs, s)
		}
	}
	e.State.Spectators = remainingSpecs
	e.reindexSidelineSlots()
	if e.State.HostID == "" || e.FindPlayer(e.State.HostID) == nil {
		e.reassignHost()
	}
	e.dealBoard(false, false)
}

func (e *Engine) pushFeed(msg string) {
	if msg == "" {
		return
	}
	e.State.Feed = append(e.State.Feed, msg)
	if len(e.State.Feed) > 6 {
		e.State.Feed = e.State.Feed[len(e.State.Feed)-6:]
	}
}
