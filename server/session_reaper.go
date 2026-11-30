package server

// session_reaper.go — periodic cleanup of idle bridge sessions.
//
// Bridge sessions have keys of the form "agent:<name>:bridge-<timestamp>" and
// are created per request by the llm-bridge-compatible API — never explicitly
// closed by the client. Without cleanup they accumulate indefinitely.
// The reaper runs every reaperInterval and removes sessions that haven't been
// active for longer than BridgeSessionTTL (default 1 hour).
//
// Only bridge sessions (containing ":bridge-") are touched; main and named
// sessions are safe.

import (
	"context"
	"log"
	"strings"
	"time"
)

const (
	reaperInterval = 10 * time.Minute
)

// startBridgeSessionReaper launches the background reaper goroutine.
// It returns immediately; the goroutine shuts down when ctx is canceled.
func (g *Server) startBridgeSessionReaper(ctx context.Context) {
	ttl := g.config.BridgeSessionTTL
	if ttl == 0 {
		ttl = defaultBridgeSessionTTL
	}

	go func() {
		ticker := time.NewTicker(reaperInterval)
		defer ticker.Stop()

		// Run once immediately so stale sessions from a previous server run
		// are cleaned up without waiting 10 minutes.
		g.reapBridgeSessions(ttl)

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				g.reapBridgeSessions(ttl)
			}
		}
	}()
}

// idleBridgeSession is one session the reaper's scan judged idle: its key and
// the LastActive it read while judging.
type idleBridgeSession struct {
	sessionKey string
	lastActive time.Time
}

// reapBridgeSessions removes bridge sessions that have been idle longer than
// ttl, and logs each one it removes by key with how long it had been idle.
func (g *Server) reapBridgeSessions(ttl time.Duration) {
	now := time.Now()
	cutoff := now.Add(-ttl)
	var judgedIdle []idleBridgeSession

	g.sessions.Range(func(key, val any) bool {
		sessionKey := key.(string)
		if !strings.Contains(sessionKey, ":bridge-") {
			return true
		}

		s := val.(*Session)
		s.mu.Lock()
		lastActive := s.LastActive
		isRunning := s.Status == Running
		s.mu.Unlock()

		if isRunning {
			// Never evict an active session.
			return true
		}
		if lastActive.Before(cutoff) {
			judgedIdle = append(judgedIdle, idleBridgeSession{sessionKey: sessionKey, lastActive: lastActive})
		}
		return true
	})

	evicted := 0
	for _, idle := range judgedIdle {
		if g.evictIdleBridgeSession(idle, now) {
			evicted++
		}
	}

	if evicted > 0 {
		log.Printf("[reaper] reaped %d idle bridge session(s) (ttl=%s)", evicted, ttl)
	}
}

// evictIdleBridgeSession removes one session the scan judged idle, and reports
// whether it was still there to remove.
//
// The scan reads Status under the session's lock and lets go before this
// runs, so a turn can start in between. Closing the session then cancels that
// turn. Whether the reaper should skip such a session instead is an open
// question (todo 157703ea); until it is answered this keeps the old behaviour
// and says in the log when it happens, so a session reaped mid-turn can be
// told apart from an idle one.
func (g *Server) evictIdleBridgeSession(idle idleBridgeSession, now time.Time) bool {
	val, ok := g.sessions.LoadAndDelete(idle.sessionKey)
	if !ok {
		return false // already gone
	}
	s := val.(*Session)
	s.mu.Lock()
	statusAtEviction := s.Status
	lastActiveAtEviction := s.LastActive
	s.mu.Unlock()

	idleFor := now.Sub(idle.lastActive).Round(time.Second)
	if statusAtEviction == Running || !lastActiveAtEviction.Equal(idle.lastActive) {
		log.Printf("[reaper] WARNING: evicting bridge session %s, judged idle for %s, but it is now %s (last active %s); closing it cancels that work",
			idle.sessionKey, idleFor, statusAtEviction, lastActiveAtEviction.UTC().Format(time.RFC3339))
	} else {
		log.Printf("[reaper] evicting bridge session %s: %s, idle for %s", idle.sessionKey, statusAtEviction, idleFor)
	}
	s.close()

	if err := g.store.DeleteSession(idle.sessionKey); err != nil {
		log.Printf("[reaper] failed to delete bridge session %s from DB: %v", idle.sessionKey, err)
	}
	return true
}
