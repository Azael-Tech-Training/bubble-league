package bot

import (
	"math/rand/v2"

	"github.com/historietoon-corp/bubble-league/internal/game"
)

// PickCell chooses a valid non-disabled, unoccupied cell on either the 5x25 or 8x8 arena.
func PickCell(eng *game.Engine, botID string, rng *rand.Rand) (game.Coord, bool) {
	avail := eng.AvailableCells()
	if len(avail) == 0 {
		return game.Coord{}, false
	}

	me := eng.FindPlayer(botID)
	needsHeal := me != nil && me.Lives < game.StartingLives

	dangerSections := map[game.SectionColor]bool{}
	for _, p := range eng.AlivePlayers() {
		if p.ID != botID && p.PowerReady && p.OnBoard {
			dangerSections[game.SectionForCell(eng.State.BoardMode, p.Row, p.Col)] = true
		}
	}

	rows := eng.State.BoardRows
	cols := eng.State.BoardCols

	var counterDisable []game.Coord
	var healthCells []game.Coord
	var doubleCells []game.Coord
	var bombCells []game.Coord
	var interior []game.Coord

	for _, c := range avail {
		cell := eng.State.Board[c.Row][c.Col]
		if cell.Revealed {
			if cell.Type == game.CellDisableSection && dangerSections[cell.DisableColor] {
				counterDisable = append(counterDisable, c)
			}
			if cell.Type == game.CellHealth {
				healthCells = append(healthCells, c)
			}
			if cell.Multiplier >= 2 {
				doubleCells = append(doubleCells, c)
			}
			if cell.Type == game.CellCrossBomb || cell.Type == game.CellRowBomb || cell.Type == game.CellBorderBomb || cell.Type == game.CellSquareBomb {
				bombCells = append(bombCells, c)
			}
		}
		if c.Row > 0 && c.Row < rows-1 && c.Col > 0 && c.Col < cols-1 {
			interior = append(interior, c)
		}
	}

	if len(counterDisable) > 0 && rng.IntN(100) < 75 {
		return counterDisable[rng.IntN(len(counterDisable))], true
	}
	if needsHeal && len(healthCells) > 0 && rng.IntN(100) < 70 {
		return healthCells[rng.IntN(len(healthCells))], true
	}
	if len(doubleCells) > 0 && rng.IntN(100) < 65 {
		return doubleCells[rng.IntN(len(doubleCells))], true
	}
	if len(bombCells) > 0 && rng.IntN(100) < 55 {
		return bombCells[rng.IntN(len(bombCells))], true
	}
	if len(interior) > 0 && rng.IntN(100) < 60 {
		return interior[rng.IntN(len(interior))], true
	}
	return avail[rng.IntN(len(avail))], true
}
