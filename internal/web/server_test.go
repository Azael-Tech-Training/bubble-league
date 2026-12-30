package web

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/historietoon-corp/bubble-league/internal/room"
)

func TestHTTPAndDatastarSSEFlow(t *testing.T) {
	timings := room.Timings{
		BannerDelay:    80 * time.Millisecond,
		InitialPick:    2 * time.Second,
		Activation:     2 * time.Second,
		Reselect:       2 * time.Second,
		PublicAutoWait: 2 * time.Second,
		PublicReset:    2 * time.Second,
		TickInterval:   50 * time.Millisecond,
	}
	hub := room.NewHub(timings)
	defer hub.Close()

	srv := NewServer(hub, "../../web/static")
	ts := httptest.NewServer(srv)
	defer ts.Close()

	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	// 0. Health check returns 200 OK
	hResp, err := client.Get(ts.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	hBody, _ := io.ReadAll(hResp.Body)
	hResp.Body.Close()
	if hResp.StatusCode != http.StatusOK || !strings.Contains(string(hBody), `"status":"ok"`) {
		t.Fatalf("GET /health unexpected status=%d body=%s", hResp.StatusCode, string(hBody))
	}

	// 1. Home page renders cleanly with no-cache header
	resp, err := client.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET / status=%d", resp.StatusCode)
	}
	if !strings.Contains(resp.Header.Get("Cache-Control"), "no-cache") {
		t.Fatalf("expected no-cache on HTML, got %q", resp.Header.Get("Cache-Control"))
	}
	if !strings.Contains(string(body), "BUBBLE LEAGUE") || !strings.Contains(string(body), "/room/PUBLIC") {
		t.Fatal("home page missing Bubble League title or Always-Online PUBLIC link")
	}

	// 2. Solo vs 4 bots creates room and redirects
	resp, err = client.Post(ts.URL+"/rooms/solo", "application/x-www-form-urlencoded", nil)
	if err != nil {
		t.Fatal(err)
	}
	cookies := resp.Cookies()
	loc := resp.Header.Get("Location")
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || !strings.HasPrefix(loc, "/room/") {
		t.Fatalf("expected redirect to /room/<code>, got status=%d loc=%q", resp.StatusCode, loc)
	}

	// 3. Connect to Datastar SSE stream
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+loc+"/stream", nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	sseResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer sseResp.Body.Close()

	if ct := sseResp.Header.Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("expected text/event-stream, got %q", ct)
	}

	reader := bufio.NewReader(sseResp.Body)
	var firstEvent strings.Builder
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("reading SSE stream failed: %v", err)
		}
		firstEvent.WriteString(line)
		if line == "\n" && strings.Contains(firstEvent.String(), "arena-live") {
			break
		}
	}

	ev := firstEvent.String()
	if !strings.Contains(ev, "datastar-patch-elements") {
		t.Fatalf("expected datastar-patch-elements event, got:\n%s", ev)
	}
	if !strings.Contains(ev, "cell-0-0") || !strings.Contains(ev, "cell-4-24") {
		t.Fatal("SSE payload missing 5x25 (125-cell) board cells")
	}
	// Hidden tile item types must NEVER leak in lobby/pick DOM!
	if strings.Contains(ev, "/static/assets/items/border-bomb.webp") {
		t.Fatal("hidden bomb cell leaked into unrevealed DOM!")
	}

	// 4. Start match & pick a cell via POST commands
	startReq, _ := http.NewRequest(http.MethodPost, ts.URL+loc+"/start", nil)
	for _, c := range cookies {
		startReq.AddCookie(c)
	}
	startResp, err := http.DefaultClient.Do(startReq)
	if err != nil {
		t.Fatal(err)
	}
	startResp.Body.Close()
	if startResp.StatusCode != http.StatusNoContent {
		t.Fatalf("POST /start status=%d", startResp.StatusCode)
	}

	pickReq, _ := http.NewRequest(http.MethodPost, ts.URL+loc+"/pick?r=2&c=2", nil)
	for _, c := range cookies {
		pickReq.AddCookie(c)
	}
	pickResp, err := http.DefaultClient.Do(pickReq)
	if err != nil {
		t.Fatal(err)
	}
	pickResp.Body.Close()
	if pickResp.StatusCode != http.StatusNoContent {
		t.Fatalf("POST /pick status=%d", pickResp.StatusCode)
	}
}

func TestBoardMode8x8SelectionAndSwitch(t *testing.T) {
	timings := room.Timings{
		BannerDelay:    80 * time.Millisecond,
		InitialPick:    2 * time.Second,
		Activation:     2 * time.Second,
		Reselect:       2 * time.Second,
		PublicAutoWait: 2 * time.Second,
		PublicReset:    2 * time.Second,
		TickInterval:   50 * time.Millisecond,
	}
	hub := room.NewHub(timings)
	defer hub.Close()

	srv := NewServer(hub, "../../web/static")
	ts := httptest.NewServer(srv)
	defer ts.Close()

	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	// 1. Create an 8x8 Mobile room directly from home page form
	resp, err := client.Post(ts.URL+"/rooms/solo", "application/x-www-form-urlencoded", strings.NewReader("mode=8x8"))
	if err != nil {
		t.Fatal(err)
	}
	cookies := resp.Cookies()
	loc := resp.Header.Get("Location")
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || !strings.HasPrefix(loc, "/room/") {
		t.Fatalf("expected redirect to /room/<code>, got status=%d loc=%q", resp.StatusCode, loc)
	}

	// Verify HTML renders 8x8 board (64 cells: cell-0-0..cell-7-7, no cell-0-8)
	pageReq, _ := http.NewRequest(http.MethodGet, ts.URL+loc, nil)
	for _, c := range cookies {
		pageReq.AddCookie(c)
	}
	pageResp, err := http.DefaultClient.Do(pageReq)
	if err != nil {
		t.Fatal(err)
	}
	pageBody, _ := io.ReadAll(pageResp.Body)
	pageResp.Body.Close()
	html := string(pageBody)
	if !strings.Contains(html, "mode-8x8") || !strings.Contains(html, "cell-7-7") {
		t.Fatalf("expected 8x8 mobile board markup on %s", loc)
	}
	if strings.Contains(html, "cell-0-8") {
		t.Fatalf("did not expect classic column 8 cell on 8x8 board")
	}

	// 2. Host toggles board mode in lobby via POST /room/{code}/board?mode=classic
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	streamReq, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+loc+"/stream", nil)
	for _, c := range cookies {
		streamReq.AddCookie(c)
	}
	sseResp, err := http.DefaultClient.Do(streamReq)
	if err != nil {
		t.Fatal(err)
	}
	defer sseResp.Body.Close()

	// Drain initial SSE patch so host is registered
	reader := bufio.NewReader(sseResp.Body)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("reading initial SSE failed: %v", err)
		}
		if line == "\n" {
			break
		}
	}

	switchReq, _ := http.NewRequest(http.MethodPost, ts.URL+loc+"/board?mode=classic", nil)
	for _, c := range cookies {
		switchReq.AddCookie(c)
	}
	switchResp, err := http.DefaultClient.Do(switchReq)
	if err != nil {
		t.Fatal(err)
	}
	switchResp.Body.Close()
	if switchResp.StatusCode != http.StatusNoContent {
		t.Fatalf("POST /board status=%d", switchResp.StatusCode)
	}

	// Verify an SSE patch arrives with the switched classic 5x25 board
	var nextEvent strings.Builder
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("reading switched SSE failed: %v", err)
		}
		nextEvent.WriteString(line)
		if line == "\n" {
			ev := nextEvent.String()
			if strings.Contains(ev, "mode-classic") && strings.Contains(ev, "cell-4-24") {
				break
			}
			nextEvent.Reset()
		}
	}
}
