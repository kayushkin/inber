package server

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A spawn accepted over HTTP does its work after the handler has returned, and
// net/http cancels the request's context at that moment. These tests stand up
// a real HTTP server, because that cancellation is net/http's and a handler
// called directly with an httptest.ResponseRecorder never sees it (todo
// 656ff657).

// spawnThroughHTTP serves one handler on a real server, posts body to it, and
// returns the context the handler handed to the spawn seam.
func spawnThroughHTTP(t *testing.T, g *Server, handler http.HandlerFunc, body string) context.Context {
	t.Helper()
	contexts := make(chan context.Context, 8)
	g.spawnChildSession = func(ctx context.Context, req SpawnRequest) (*SpawnResponse, error) {
		contexts <- ctx
		return &SpawnResponse{Status: "accepted", ChildKey: req.ParentKey + ":sub:" + req.Agent}, nil
	}

	srv := httptest.NewServer(handler)
	defer srv.Close()
	resp, err := http.Post(srv.URL, "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, want 200", resp.StatusCode)
	}

	select {
	case ctx := <-contexts:
		return ctx
	default:
		t.Fatal("the handler never asked for a spawn")
		return nil
	}
}

func TestTheSpawnRouteHandsTheSpawnAContextTheRequestCannotCancel(t *testing.T) {
	g := &Server{}
	ctx := spawnThroughHTTP(t, g, g.handleSpawn,
		`{"parent_key":"main","agent":"brigid","task":"read the logs"}`)

	// A nil Done channel is the only proof that nothing will ever cancel it;
	// a context that is merely not cancelled yet would pass a check of Err.
	if ctx.Done() != nil {
		t.Errorf("the spawn's context can still be cancelled (err now: %v); net/http cancels it when the handler returns", ctx.Err())
	}
}

func TestTheForkSpawnRouteHandsEveryTaskAContextTheRequestCannotCancel(t *testing.T) {
	g := &Server{}
	ctx := spawnThroughHTTP(t, g, g.handleForkSpawn,
		`{"parent_key":"main","tasks":[{"agent":"brigid","task":"one"}]}`)

	if ctx.Done() != nil {
		t.Errorf("the fork-spawn task's context can still be cancelled (err now: %v)", ctx.Err())
	}
}

// The consequence the card measured, end to end through the real queue: a
// spawn waits for a full subagent lane after the handler has answered. It must
// get the slot when one frees, not be refused with context.Canceled.
func TestASpawnAcceptedOverHTTPStillGetsALaneSlotAfterTheHandlerReturns(t *testing.T) {
	queue := NewQueue(map[string]int{"subagent": 1})
	occupant := make(chan struct{})
	occupantRunning := make(chan struct{})
	go queue.Enqueue(context.Background(), "subagent", "busy-child", func(context.Context) error {
		close(occupantRunning)
		<-occupant
		return nil
	})
	<-occupantRunning

	g := &Server{}
	enqueued := make(chan error, 1)
	g.spawnChildSession = func(ctx context.Context, req SpawnRequest) (*SpawnResponse, error) {
		// What Spawn does: answer now, wait for the lane on a goroutine.
		go func() {
			enqueued <- queue.Enqueue(ctx, "subagent", "new-child", func(context.Context) error { return nil })
		}()
		return &SpawnResponse{Status: "accepted"}, nil
	}

	srv := httptest.NewServer(http.HandlerFunc(g.handleSpawn))
	defer srv.Close()
	resp, err := http.Post(srv.URL, "application/json",
		bytes.NewBufferString(`{"parent_key":"main","agent":"brigid","task":"read the logs"}`))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	resp.Body.Close()

	// With the request's context, Enqueue gives up within milliseconds of the
	// handler returning, while the lane is still full.
	select {
	case err := <-enqueued:
		t.Fatalf("the spawn left the queue while the lane was full: %v", err)
	case <-time.After(300 * time.Millisecond):
	}

	close(occupant)
	select {
	case err := <-enqueued:
		if err != nil {
			t.Fatalf("the spawn was refused once the lane freed: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the spawn never got the freed lane slot")
	}
}
