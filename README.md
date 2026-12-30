# Bubble League

A **125-cell (`5×25`, five `5×5` colored sections)** isometric multiplayer arena game built with **Go + Datastar (SSE CQRS)** and **2.5D parallax stages + RGBA character/item sprites** powered by [`google-gemini/demolab` (`nano-banana-parallax`)](https://github.com/google-gemini/demolab/tree/main/skills/nano-banana-parallax).

## Gameplay

- **125-Cell Isometric Stadium (`5×25`):** Divided into **5 color-coded `5×5` sections** (**Red, Blue, Yellow, Green, Purple** — 25 cells each).
- **Rear-Isometric Characters:** Choose from 5 fighters (*Fizz, Blaze, Gloop, Volt, Puff*) viewed from behind as they leap onto tiles.
- **Two-Stage State Banner (`SELECT A CELL` / `EFFECT OF CELL`):** Each state opens with a big **3-second centered announcement banner** so players immediately know what's happening, then smoothly docks to the top (non-blocking `pointer-events: none`) while the timer runs.
- **Turn Loop:**
  1. **Round 1 (`SELECT A CELL` — 5s):** Characters start **outside the board** with **3 lives**; all 125 cells are hidden as **`(?)`** on the very first turn only.
  2. **`EFFECT OF CELL` (10s):** Cells flip open and trigger attacks/abilities in choreographed beats. Players caught in another fighter's bomb blast lose **1 life** (casters are immune to their own bomb).
  3. **Round 2+ (`SELECT A CELL` — 5s):** All cell items are **visible face-up** on the board (except Mystery `?` wildcards) so players race to grab bombs, Health bubbles, or color locks! Triggered **Disable `[Color]`** items lock that entire `5×5` colored section (25 cells) for the next turn.
- **Modes:**
  - **Always-Online Public Arena (`/room/PUBLIC`)** — persistent room with NPC backfill and live spectator-to-player promotion.
  - **Private Rooms (`/room/{CODE}`)** — shareable invite link & 6-char room code, host-configurable NPC count (up to 5 total fighters).
  - **Solo vs 4 Bots** — instant 5-fighter match.

## Running Locally

```bash
# 1. Regenerate Templ templates (if modified)
templ generate

# 2. Run unit, concurrency, and SSE integration tests
go test -race ./...

# 3. Start the server (defaults to http://localhost:8080)
go run ./cmd/server
```
