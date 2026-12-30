package game

import (
	"math/rand/v2"
	"testing"
)

func TestBoard125CrossBombAndMultipliers(t *testing.T) {
	rows, cols := BoardClassic.Dimensions()
	if rows*cols != 125 {
		t.Fatalf("expected 125 cells (5x25), got %d", rows*cols)
	}

	cross1 := BlastZone(BoardClassic, CellCrossBomb, Coord{Row: 2, Col: 12}, 1)
	if len(cross1) != 29 {
		t.Fatalf("expected 29 cells for 1x Cross Bomb on 5x25, got %d", len(cross1))
	}

	row3 := BlastZone(BoardClassic, CellRowBomb, Coord{Row: 0, Col: 5}, 3)
	if len(row3) != 75 {
		t.Fatalf("expected 75 cells (3 rows) for 3x Row Bomb on 5x25, got %d", len(row3))
	}

	col3 := BlastZone(BoardClassic, CellColBomb, Coord{Row: 2, Col: 0}, 3)
	if len(col3) != 15 {
		t.Fatalf("expected 15 cells (3 cols) for 3x Col Bomb on 5x25, got %d", len(col3))
	}

	border1 := BlastZone(BoardClassic, CellBorderBomb, Coord{Row: 2, Col: 12}, 1)
	border3 := BlastZone(BoardClassic, CellBorderBomb, Coord{Row: 2, Col: 12}, 3)
	if len(border1) != 56 {
		t.Fatalf("expected 56 cells for 1x Border Bomb on 5x25, got %d", len(border1))
	}
	if len(border3) <= len(border1) {
		t.Fatalf("expected 3x Border Bomb (%d) > 1x (%d)", len(border3), len(border1))
	}
}

func TestBoard8x8MobileModeQuadrantsAndBlastZones(t *testing.T) {
	rng := rand.New(rand.NewPCG(31, 41))
	eng := NewEngineWithMode("MOB8", false, Board8x8, rng)

	if eng.State.BoardRows != 8 || eng.State.BoardCols != 8 || len(eng.State.Board) != 8 || len(eng.State.Board[0]) != 8 {
		t.Fatalf("expected 8x8 board, got %dx%d", eng.State.BoardRows, eng.State.BoardCols)
	}

	// Verify 4x4 colored quadrants
	if SectionForCell(Board8x8, 0, 0) != SectionRed || SectionForCell(Board8x8, 3, 3) != SectionRed {
		t.Fatal("top-left 4x4 must be Red")
	}
	if SectionForCell(Board8x8, 0, 4) != SectionBlue || SectionForCell(Board8x8, 3, 7) != SectionBlue {
		t.Fatal("top-right 4x4 must be Blue")
	}
	if SectionForCell(Board8x8, 4, 0) != SectionYellow || SectionForCell(Board8x8, 7, 3) != SectionYellow {
		t.Fatal("bottom-left 4x4 must be Yellow")
	}
	if SectionForCell(Board8x8, 4, 4) != SectionGreen || SectionForCell(Board8x8, 7, 7) != SectionGreen {
		t.Fatal("bottom-right 4x4 must be Green")
	}

	// No Disable Purple cells should spawn on 8x8!
	for r := range 8 {
		for c := range 8 {
			if eng.State.Board[r][c].DisableColor == SectionPurple {
				t.Fatalf("unexpected Purple disable cell on 8x8 board at (%d,%d)", r, c)
			}
		}
	}

	// Blast zones on 8x8:
	// Border 1x = 28, Border 2x = 48, Border 3x = 60 (center 2x2 safe)
	if n := len(BlastZone(Board8x8, CellBorderBomb, Coord{3, 3}, 1)); n != 28 {
		t.Fatalf("expected 28 cells for 1x Border Bomb on 8x8, got %d", n)
	}
	if n := len(BlastZone(Board8x8, CellBorderBomb, Coord{3, 3}, 2)); n != 48 {
		t.Fatalf("expected 48 cells for 2x Border Bomb on 8x8, got %d", n)
	}
	if n := len(BlastZone(Board8x8, CellBorderBomb, Coord{3, 3}, 3)); n != 60 {
		t.Fatalf("expected 60 cells for 3x Border Bomb on 8x8, got %d", n)
	}
	// Cross 1x = 8 + 8 - 1 = 15 cells
	if n := len(BlastZone(Board8x8, CellCrossBomb, Coord{4, 4}, 1)); n != 15 {
		t.Fatalf("expected 15 cells for 1x Cross Bomb on 8x8, got %d", n)
	}

	// Switching board mode in lobby works cleanly before StartMatch
	eng.SetBoardMode(BoardClassic)
	if eng.State.BoardRows != 5 || eng.State.BoardCols != 25 {
		t.Fatal("expected switching back to Classic 5x25 in lobby")
	}
	eng.SetBoardMode(Board8x8)
	if eng.State.BoardRows != 8 || eng.State.BoardCols != 8 {
		t.Fatal("expected switching to 8x8 in lobby")
	}

	// Verify same-turn Disable Green cancels an opponent inside Bottom-Right Green 4x4 quadrant!
	eng.AddPlayerOrSpectator("p1", "Fizz", CharFizz, ColorOriginal, false)
	eng.AddPlayerOrSpectator("p2", "Blaze", CharBlaze, ColorOriginal, false)
	if err := eng.StartMatch(5000, 3000); err != nil {
		t.Fatal(err)
	}
	eng.State.Board[1][1].Type = CellDisableSection
	eng.State.Board[1][1].DisableColor = SectionGreen
	eng.State.Board[6][6].Type = CellCrossBomb
	_ = eng.PickCell("p1", 1, 1)
	_ = eng.PickCell("p2", 6, 6)
	eng.BeginActivation(10000, 3000)
	eng.ResolveNextBeat() // Disable Green fires first
	eng.ResolveNextBeat() // Blaze in (6,6) Green quadrant must be cancelled!
	if !eng.State.CurrentBeat.Cancelled {
		t.Fatal("expected Blaze inside disabled Green 4x4 quadrant to be cancelled")
	}
}

func TestDisableSectionPrecedenceSameTurnCancelsPowerupAndBomb(t *testing.T) {
	rng := rand.New(rand.NewPCG(9, 17))
	eng := NewEngine("PREC", false, rng)
	eng.AddPlayerOrSpectator("p1", "Fizz", CharFizz, ColorOriginal, false)
	eng.AddPlayerOrSpectator("p2", "Blaze", CharBlaze, ColorOriginal, false)

	if err := eng.StartMatch(5000, 3000); err != nil {
		t.Fatal(err)
	}

	bl := eng.FindPlayer("p2")
	bl.PowerCharge = PowerChargeTarget
	bl.PowerReady = true

	eng.State.Board[1][2].Type = CellDisableSection
	eng.State.Board[1][2].DisableColor = SectionBlue
	eng.State.Board[1][7].Type = CellRowBomb

	_ = eng.PickCell("p1", 1, 2)
	_ = eng.PickCell("p2", 1, 7)

	eng.BeginActivation(10000, 3000)

	if len(eng.State.PendingBeats) != 2 || eng.State.PendingBeats[0].ResolvedType != CellDisableSection {
		t.Fatalf("expected DisableSection beat first, got %+v", eng.State.PendingBeats)
	}

	eng.ResolveNextBeat()
	if !eng.State.DisabledCurrent[SectionBlue] {
		t.Fatal("expected Blue section disabled immediately same turn")
	}

	eng.ResolveNextBeat()
	if eng.FindPlayer("p1").Lives != StartingLives {
		t.Fatalf("expected Fizz unharmed, got lives=%d", eng.FindPlayer("p1").Lives)
	}
	if !eng.State.CurrentBeat.Cancelled || bl.PowerReady || bl.PowerCharge != 0 {
		t.Fatal("expected Blaze's 3x powerup beat to be cancelled and reset")
	}
}

func TestPowerChargeReaches3AndGrants3xHealthAnd3xBombs(t *testing.T) {
	rng := rand.New(rand.NewPCG(42, 99))
	eng := NewEngine("PWR", false, rng)
	eng.AddPlayerOrSpectator("p1", "Fizz", CharFizz, ColorOriginal, false)
	eng.AddPlayerOrSpectator("p2", "Blaze", CharBlaze, ColorOriginal, false)
	eng.AddPlayerOrSpectator("p3", "Gloop", CharGloop, ColorOriginal, false)

	_ = eng.StartMatch(5000, 3000)
	p1 := eng.FindPlayer("p1")
	p2 := eng.FindPlayer("p2")
	p2.Lives = 6

	for range 3 {
		eng.State.Phase = PhaseInitialPick
		eng.State.Board[2][2].Type = CellRowBomb
		eng.State.Board[2][10].Type = CellHealth
		eng.State.Board[4][20].Type = CellColBomb
		_ = eng.PickCell("p1", 2, 2)
		_ = eng.PickCell("p2", 2, 10)
		_ = eng.PickCell("p3", 4, 20)
		eng.BeginActivation(10000, 3000)
		eng.State.PendingBeats = []ActivationBeat{
			{
				ActorID: "p1", ActorName: "Fizz", Origin: Coord{2, 2}, OriginSection: SectionRed,
				OriginalType: CellRowBomb, ResolvedType: CellRowBomb, CellMult: 1, PowerMult: 1,
			},
		}
		eng.ResolveNextBeat()
	}

	if p1.PowerCharge != 3 || !p1.PowerReady {
		t.Fatalf("expected PowerCharge=3 PowerReady=true, got %d/%v", p1.PowerCharge, p1.PowerReady)
	}

	p1.Lives = 2
	eng.State.Phase = PhaseReselect
	eng.State.Board[1][1].Type = CellHealth
	_ = eng.PickCell("p1", 1, 1)
	eng.BeginActivation(10000, 3000)
	eng.State.PendingBeats = []ActivationBeat{
		{
			ActorID: "p1", ActorName: "Fizz", Origin: Coord{1, 1}, OriginSection: SectionRed,
			OriginalType: CellHealth, ResolvedType: CellHealth, CellMult: 1, PowerMult: 3, UsedPowerup: true,
		},
	}
	eng.ResolveNextBeat()
	if p1.Lives != 5 || p1.PowerReady {
		t.Fatalf("expected 3x Health to heal 2->5 and reset powerup, got lives=%d ready=%v", p1.Lives, p1.PowerReady)
	}
}

func TestDoubleItemsUnlockOnRound3AndDistinctCharacterColors(t *testing.T) {
	rng := rand.New(rand.NewPCG(11, 22))
	eng := NewEngine("COL", false, rng)

	eng.AddPlayerOrSpectator("p1", "Alice", CharFizz, ColorOriginal, false)
	eng.AddPlayerOrSpectator("p2", "Bob", CharFizz, ColorOriginal, false)

	if eng.FindPlayer("p1").ColorVariant == eng.FindPlayer("p2").ColorVariant {
		t.Fatal("expected duplicate character picks to get distinct colors")
	}

	eng.UpdateProfile("p2", "Bob", CharFizz, ColorGold)
	if eng.FindPlayer("p2").ColorVariant != ColorGold {
		t.Fatal("expected manual color switch to ColorGold")
	}

	_ = eng.StartMatch(5000, 3000)
	eng.FinishActivation(5000, 3000) // Round 2
	eng.FinishActivation(5000, 3000) // Round 3
	if !eng.State.DoubleItemsActive || !eng.State.DoubleItemsJustOn {
		t.Fatal("expected 2x items to unlock on Round 3")
	}
}
