package game

import "fmt"

const (
	ClassicRows           = 5
	ClassicCols           = 25
	ClassicSectionCols    = 5
	CompactRows           = 8
	CompactCols           = 8
	CompactQuadSize       = 4
	MaxPlayers            = 5
	StartingLives         = 3
	MaxLives              = 6
	PowerChargeTarget     = 3
	DoubleItemsStartRound = 3
	MaxDisabledSections   = 3
)

type BoardMode string

const (
	BoardClassic BoardMode = "classic" // 5x25 = 125 cells (five 5x5 sections)
	Board8x8     BoardMode = "8x8"     // 8x8 = 64 cells (four 4x4 quadrants, fits mobile!)
)

func IsValidBoardMode(m BoardMode) bool {
	return m == BoardClassic || m == Board8x8
}

func ParseBoardMode(raw string) BoardMode {
	if BoardMode(raw) == Board8x8 {
		return Board8x8
	}
	return BoardClassic
}

func (m BoardMode) Dimensions() (rows, cols int) {
	if m == Board8x8 {
		return CompactRows, CompactCols
	}
	return ClassicRows, ClassicCols
}

func (m BoardMode) Label() string {
	if m == Board8x8 {
		return "8×8 Mobile"
	}
	return "5×25 Stadium"
}

type SectionColor string

const (
	SectionNone   SectionColor = ""
	SectionRed    SectionColor = "red"
	SectionBlue   SectionColor = "blue"
	SectionYellow SectionColor = "yellow"
	SectionGreen  SectionColor = "green"
	SectionPurple SectionColor = "purple"
)

var AllSections = []SectionColor{
	SectionRed,
	SectionBlue,
	SectionYellow,
	SectionGreen,
	SectionPurple,
}

var CompactSections = []SectionColor{
	SectionRed,
	SectionBlue,
	SectionYellow,
	SectionGreen,
}

func ActiveSections(mode BoardMode) []SectionColor {
	if mode == Board8x8 {
		return CompactSections
	}
	return AllSections
}

// SectionForCell maps (row, col) to its colored section for the given board mode:
// - classic (5x25): 5 side-by-side 5x5 vertical sections (Red, Blue, Yellow, Green, Purple)
// - 8x8 (64 cells): 4 quadrants of 4x4 (Top-Left Red, Top-Right Blue, Bottom-Left Yellow, Bottom-Right Green)
func SectionForCell(mode BoardMode, row, col int) SectionColor {
	rows, cols := mode.Dimensions()
	if row < 0 || row >= rows || col < 0 || col >= cols {
		return SectionNone
	}
	if mode == Board8x8 {
		top := row < CompactQuadSize
		left := col < CompactQuadSize
		switch {
		case top && left:
			return SectionRed
		case top && !left:
			return SectionBlue
		case !top && left:
			return SectionYellow
		default:
			return SectionGreen
		}
	}
	return AllSections[col/ClassicSectionCols]
}

// SectionCoords returns every cell belonging to `color` on the given board mode.
func SectionCoords(mode BoardMode, color SectionColor) []Coord {
	rows, cols := mode.Dimensions()
	var coords []Coord
	for r := range rows {
		for c := range cols {
			if SectionForCell(mode, r, c) == color {
				coords = append(coords, Coord{Row: r, Col: c})
			}
		}
	}
	return coords
}

// ExpandedSectionsForMode returns `count` sections starting from `color` within the active mode's palette.
func ExpandedSectionsForMode(mode BoardMode, color SectionColor, count int) []SectionColor {
	sections := ActiveSections(mode)
	idx := -1
	for i, s := range sections {
		if s == color {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil
	}
	if count <= 1 {
		return []SectionColor{color}
	}
	maxLock := MaxDisabledSections
	if maxLock >= len(sections) {
		maxLock = len(sections) - 1
	}
	if count > maxLock {
		count = maxLock
	}
	out := []SectionColor{color}
	for step := 1; len(out) < count && step < len(sections); step++ {
		if idx+step < len(sections) {
			out = append(out, sections[idx+step])
		}
		if len(out) < count && idx-step >= 0 {
			out = append(out, sections[idx-step])
		}
	}
	return out
}

func (s SectionColor) Label() string {
	switch s {
	case SectionRed:
		return "Red"
	case SectionBlue:
		return "Blue"
	case SectionYellow:
		return "Yellow"
	case SectionGreen:
		return "Green"
	case SectionPurple:
		return "Purple"
	default:
		return ""
	}
}

type CharacterID string

const (
	CharFizz  CharacterID = "fizz"
	CharBlaze CharacterID = "blaze"
	CharGloop CharacterID = "gloop"
	CharVolt  CharacterID = "volt"
	CharPuff  CharacterID = "puff"
)

type CharacterInfo struct {
	ID      CharacterID
	Name    string
	Tagline string
	Accent  string
}

var Roster = []CharacterInfo{
	{ID: CharFizz, Name: "Fizz", Tagline: "Bubble Jet Ace", Accent: "oklch(0.72 0.17 220)"},
	{ID: CharBlaze, Name: "Blaze", Tagline: "Turbo Spark Fox", Accent: "oklch(0.65 0.22 28)"},
	{ID: CharGloop, Name: "Gloop", Tagline: "Royal Slime Knight", Accent: "oklch(0.74 0.20 138)"},
	{ID: CharVolt, Name: "Volt", Tagline: "Thunder Chick", Accent: "oklch(0.84 0.18 92)"},
	{ID: CharPuff, Name: "Puff", Tagline: "Starlight Cloud Cat", Accent: "oklch(0.72 0.17 315)"},
}

func IsValidCharacter(id CharacterID) bool {
	for _, c := range Roster {
		if c.ID == id {
			return true
		}
	}
	return false
}

func CharacterMeta(id CharacterID) CharacterInfo {
	for _, c := range Roster {
		if c.ID == id {
			return c
		}
	}
	return Roster[0]
}

type ColorVariant string

const (
	ColorOriginal ColorVariant = "original"
	ColorCoral    ColorVariant = "coral"
	ColorMint     ColorVariant = "mint"
	ColorGold     ColorVariant = "gold"
	ColorViolet   ColorVariant = "violet"
	ColorOcean    ColorVariant = "ocean"
)

type ColorVariantInfo struct {
	ID       ColorVariant
	Name     string
	Swatch   string
	HueShift int
	Sat      string
}

var ColorPalette = []ColorVariantInfo{
	{ID: ColorOriginal, Name: "Classic", Swatch: "oklch(0.70 0.16 232)", HueShift: 0, Sat: "1"},
	{ID: ColorCoral, Name: "Coral", Swatch: "oklch(0.65 0.22 24)", HueShift: 130, Sat: "1.12"},
	{ID: ColorMint, Name: "Mint", Swatch: "oklch(0.73 0.19 156)", HueShift: 265, Sat: "1.08"},
	{ID: ColorGold, Name: "Gold", Swatch: "oklch(0.83 0.18 88)", HueShift: 200, Sat: "1.15"},
	{ID: ColorViolet, Name: "Violet", Swatch: "oklch(0.66 0.21 308)", HueShift: 65, Sat: "1.12"},
	{ID: ColorOcean, Name: "Aqua", Swatch: "oklch(0.74 0.16 196)", HueShift: 315, Sat: "1.1"},
}

func IsValidColorVariant(v ColorVariant) bool {
	for _, c := range ColorPalette {
		if c.ID == v {
			return true
		}
	}
	return false
}

func ColorVariantMeta(v ColorVariant, char CharacterID) ColorVariantInfo {
	for _, c := range ColorPalette {
		if c.ID == v {
			if c.ID == ColorOriginal {
				c.Swatch = CharacterMeta(char).Accent
			}
			return c
		}
	}
	def := ColorPalette[0]
	def.Swatch = CharacterMeta(char).Accent
	return def
}

type CellType string

const (
	CellBorderBomb     CellType = "border-bomb"
	CellHealth         CellType = "health"
	CellRowBomb        CellType = "row-bomb"
	CellColBomb        CellType = "col-bomb"
	CellCrossBomb      CellType = "cross-bomb"
	CellSquareBomb     CellType = "square-bomb"
	CellWildcard       CellType = "wildcard"
	CellDisableSection CellType = "disable-section"
)

func (ct CellType) Label(disableColor SectionColor) string {
	switch ct {
	case CellBorderBomb:
		return "Border Bomb"
	case CellHealth:
		return "Health"
	case CellRowBomb:
		return "Row Bomb"
	case CellColBomb:
		return "Column Bomb"
	case CellCrossBomb:
		return "Cross Bomb"
	case CellSquareBomb:
		return "Square Bomb"
	case CellWildcard:
		return "Mystery ?"
	case CellDisableSection:
		if disableColor != SectionNone {
			return fmt.Sprintf("Disable %s", disableColor.Label())
		}
		return "Disable Section"
	default:
		return "Unknown"
	}
}

func (ct CellType) IconAsset() string {
	switch ct {
	case CellBorderBomb:
		return "/static/assets/items/border-bomb.webp"
	case CellHealth:
		return "/static/assets/items/health.webp"
	case CellRowBomb:
		return "/static/assets/items/row-bomb.webp"
	case CellColBomb:
		return "/static/assets/items/col-bomb.webp"
	case CellCrossBomb:
		return "/static/assets/items/cross-bomb.webp"
	case CellSquareBomb:
		return "/static/assets/items/square-bomb.webp"
	case CellWildcard:
		return "/static/assets/items/wildcard.webp"
	case CellDisableSection:
		return "/static/assets/items/disable-lock.webp"
	default:
		return "/static/assets/items/wildcard.webp"
	}
}

func (ct CellType) IsBomb() bool {
	return ct == CellBorderBomb || ct == CellRowBomb || ct == CellColBomb || ct == CellCrossBomb || ct == CellSquareBomb
}

type Cell struct {
	Row          int
	Col          int
	Section      SectionColor
	Type         CellType
	DisableColor SectionColor
	Multiplier   int
	Disabled     bool
	Revealed     bool
}

type Phase string

const (
	PhaseLobby       Phase = "lobby"
	PhaseInitialPick Phase = "initial_pick"
	PhaseActivation  Phase = "activation"
	PhaseReselect    Phase = "reselect"
	PhaseGameOver    Phase = "game_over"
)

type ActivationSubPhase string

const (
	SubNone      ActivationSubPhase = ""
	SubReveal    ActivationSubPhase = "reveal"
	SubResolving ActivationSubPhase = "resolving"
	SubCooldown  ActivationSubPhase = "cooldown"
)

type BannerMode string

const (
	BannerNone   BannerMode = ""
	BannerCenter BannerMode = "center"
	BannerTop    BannerMode = "top"
)

type Coord struct {
	Row int
	Col int
}

type ActivationBeat struct {
	ActorID       string
	ActorName     string
	ActorChar     CharacterID
	Origin        Coord
	OriginSection SectionColor
	OriginalType  CellType
	ResolvedType  CellType
	DisableColor  SectionColor
	CellMult      int
	PowerMult     int
	UsedPowerup   bool
	Cancelled     bool
	CancelledBy   string
	AffectedCells []Coord
	HitPlayerIDs  []string
	HealedID      string
	Summary       string
}

type Player struct {
	ID              string
	Name            string
	Character       CharacterID
	ColorVariant    ColorVariant
	IsBot           bool
	Connected       bool
	Lives           int
	Eliminated      bool
	OnBoard         bool
	Row             int
	Col             int
	PickedThisRound bool
	PowerCharge     int
	PowerReady      bool
	JustHit         bool
	JustHealed      bool
	JustActed       bool
	JustCancelled   bool
	HitsDealt       int
	RoundsSurvived  int
	SidelineSlot    int
}

type Spectator struct {
	ID           string
	Name         string
	Character    CharacterID
	ColorVariant ColorVariant
}

type MatchState struct {
	RoomCode          string
	IsPublic          bool
	HostID            string
	StageID           string
	BoardMode         BoardMode
	BoardRows         int
	BoardCols         int
	Round             int
	Phase             Phase
	SubPhase          ActivationSubPhase
	BannerMode        BannerMode
	BannerRemaining   int
	PhaseRemaining    int
	PhaseDuration     int
	DoubleItemsActive bool
	DoubleItemsJustOn bool
	Board             [][]Cell
	Players           []*Player
	Spectators        []*Spectator
	DisabledCurrent   map[SectionColor]bool
	PendingBeats      []ActivationBeat
	CurrentBeat       *ActivationBeat
	Feed              []string
	WinnerIDs         []string
}
