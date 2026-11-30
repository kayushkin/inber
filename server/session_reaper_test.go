package server

import (
	"strings"
	"testing"
	"time"
)

// The reaper used to log only a count, so a session reaped by mistake could
// not be found in the log. Each eviction now names the session and how long it
// had been idle, and a running session is still never evicted.
func TestTheReaperNamesEachSessionItEvictsAndSkipsARunningOne(t *testing.T) {
	server := &Server{store: tempStore(t)}
	idleKey := "agent:claxon:bridge-idle"
	runningKey := "agent:claxon:bridge-running"
	mainKey := "agent:claxon:main"
	longAgo := time.Now().Add(-3 * time.Hour)
	server.sessions.Store(idleKey, &Session{Status: Completed, LastActive: longAgo})
	server.sessions.Store(runningKey, &Session{Status: Running, LastActive: longAgo})
	server.sessions.Store(mainKey, &Session{Status: Completed, LastActive: longAgo})

	output := captureLog(t, func() { server.reapBridgeSessions(time.Hour) })

	if _, stillThere := server.sessions.Load(idleKey); stillThere {
		t.Errorf("the idle bridge session %s was not evicted", idleKey)
	}
	if _, stillThere := server.sessions.Load(runningKey); !stillThere {
		t.Errorf("the running bridge session %s was evicted", runningKey)
	}
	if _, stillThere := server.sessions.Load(mainKey); !stillThere {
		t.Errorf("the non-bridge session %s was evicted", mainKey)
	}
	if !strings.Contains(output, "evicting bridge session "+idleKey+": completed, idle for 3h0m0s") {
		t.Errorf("the log does not name the evicted session and its idle time:\n%s", output)
	}
	if strings.Contains(output, runningKey) || strings.Contains(output, "WARNING") {
		t.Errorf("the log mentions a session that was not evicted, or warns with no cause:\n%s", output)
	}
	if !strings.Contains(output, "reaped 1 idle bridge session(s)") {
		t.Errorf("the summary does not count the one eviction:\n%s", output)
	}
}

// The scan and the eviction take the session's lock separately, so a turn can
// start between them. The eviction still happens (whether it should is the
// open question on todo 157703ea), but the log must say so loudly rather than
// record it as an idle session.
func TestTheReaperWarnsWhenASessionJudgedIdleStartedWorkBeforeItWasEvicted(t *testing.T) {
	server := &Server{store: tempStore(t)}
	sessionKey := "agent:claxon:bridge-raced"
	judgedLastActive := time.Now().Add(-2 * time.Hour)
	server.sessions.Store(sessionKey, &Session{Status: Running, LastActive: time.Now()})

	var evicted bool
	output := captureLog(t, func() {
		evicted = server.evictIdleBridgeSession(idleBridgeSession{sessionKey: sessionKey, lastActive: judgedLastActive}, time.Now())
	})

	if !evicted {
		t.Fatalf("the session was present and was not reported evicted")
	}
	if !strings.Contains(output, "WARNING: evicting bridge session "+sessionKey) || !strings.Contains(output, "it is now running") {
		t.Errorf("the log does not warn that a running session was evicted:\n%s", output)
	}
}

// A session that ran a whole turn between the scan and the eviction is no
// longer Running, but its LastActive moved, and that is the same race.
func TestTheReaperWarnsWhenASessionJudgedIdleWasActiveSinceTheScan(t *testing.T) {
	server := &Server{store: tempStore(t)}
	sessionKey := "agent:claxon:bridge-finished"
	judgedLastActive := time.Now().Add(-2 * time.Hour)
	server.sessions.Store(sessionKey, &Session{Status: Completed, LastActive: time.Now()})

	output := captureLog(t, func() {
		server.evictIdleBridgeSession(idleBridgeSession{sessionKey: sessionKey, lastActive: judgedLastActive}, time.Now())
	})

	if !strings.Contains(output, "WARNING: evicting bridge session "+sessionKey) {
		t.Errorf("the log does not warn about a session active since the scan:\n%s", output)
	}
}
