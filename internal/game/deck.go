package game

import "math/rand/v2"

type cellBlueprint struct {
	CellType     CellType
	DisableColor SectionColor
	Multiplier   int
}

// buildRoundDeck builds a balanced deck sized to the active BoardMode:
// - classic (5x25 = 125 cells): 75 bombs, 15 health, 15 wildcard, 20 disable (4 per 5 colors), 30 2x cells on Round 3+
// - 8x8 (64 cells): 36 bombs, 8 health, 8 wildcard, 12 disable (3 per 4 quadrant colors), 16 2x cells on Round 3+
func buildRoundDeck(rng *rand.Rand, mode BoardMode, allowDouble bool) []cellBlueprint {
	rows, cols := mode.Dimensions()
	total := rows * cols
	deck := make([]cellBlueprint, 0, total)

	addMany := func(ct CellType, count int, disableColor SectionColor) {
		for range count {
			deck = append(deck, cellBlueprint{
				CellType:     ct,
				DisableColor: disableColor,
				Multiplier:   1,
			})
		}
	}

	var doubleCount int
	if mode == Board8x8 {
		// 64 cells total
		addMany(CellBorderBomb, 7, SectionNone)
		addMany(CellRowBomb, 8, SectionNone)
		addMany(CellColBomb, 7, SectionNone)
		addMany(CellCrossBomb, 7, SectionNone)
		addMany(CellSquareBomb, 7, SectionNone)
		addMany(CellHealth, 8, SectionNone)
		addMany(CellWildcard, 8, SectionNone)
		for _, color := range ActiveSections(mode) {
			addMany(CellDisableSection, 3, color) // 4 colors * 3 = 12
		}
		doubleCount = 16
	} else {
		// 125 cells total
		addMany(CellBorderBomb, 14, SectionNone)
		addMany(CellRowBomb, 16, SectionNone)
		addMany(CellColBomb, 14, SectionNone)
		addMany(CellCrossBomb, 15, SectionNone)
		addMany(CellSquareBomb, 16, SectionNone)
		addMany(CellHealth, 15, SectionNone)
		addMany(CellWildcard, 15, SectionNone)
		for _, color := range ActiveSections(mode) {
			addMany(CellDisableSection, 4, color) // 5 colors * 4 = 20
		}
		doubleCount = 30
	}

	rng.Shuffle(len(deck), func(i, j int) {
		deck[i], deck[j] = deck[j], deck[i]
	})

	if allowDouble {
		for i := range min(doubleCount, len(deck)) {
			deck[i].Multiplier = 2
		}
		rng.Shuffle(len(deck), func(i, j int) {
			deck[i], deck[j] = deck[j], deck[i]
		})
	}

	return deck
}

func rollWildcardEffect(rng *rand.Rand, mode BoardMode) (CellType, SectionColor) {
	roll := rng.IntN(7)
	switch roll {
	case 0:
		return CellBorderBomb, SectionNone
	case 1:
		return CellHealth, SectionNone
	case 2:
		return CellRowBomb, SectionNone
	case 3:
		return CellColBomb, SectionNone
	case 4:
		return CellCrossBomb, SectionNone
	case 5:
		return CellSquareBomb, SectionNone
	default:
		sections := ActiveSections(mode)
		color := sections[rng.IntN(len(sections))]
		return CellDisableSection, color
	}
}
