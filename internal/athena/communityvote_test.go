package athena

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/MangosArentLiterature/Athena/internal/area"
	"github.com/MangosArentLiterature/Athena/internal/permissions"
	"github.com/MangosArentLiterature/Athena/internal/settings"
)

// cvoteTestReset installs a clean community-vote store and config, and restores
// the previous globals (stopping any timers) when the test finishes.
func cvoteTestReset(t *testing.T) {
	t.Helper()

	prevConfig := config
	prevActions := cvoteAllowedActions
	prevVotes := communityVotes

	config = settings.DefaultConfig()
	config.EnableCommunityVote = true
	config.VoteThresholdPercent = 66
	config.VoteThreshold = 3
	config.VoteDuration = 120
	config.VoteUserCooldown = 600
	config.VoteGlobalCooldown = 300
	config.VoteActions = []string{"kick", "mute", "ban", "warn", "areakick"}
	initCvote(config)
	communityVotes = &cvoteStore{
		active:        make(map[int]*cvoteEntry),
		userCooldowns: make(map[string]time.Time),
	}

	t.Cleanup(func() {
		communityVotes.mu.Lock()
		for _, entry := range communityVotes.active {
			if entry.timer != nil {
				entry.timer.Stop()
			}
		}
		communityVotes.mu.Unlock()
		communityVotes = prevVotes
		cvoteAllowedActions = prevActions
		config = prevConfig
	})
}

func cvoteTestClient(uid int, ipid string, a *area.Area, moderator bool) *Client {
	c := &Client{
		conn: &captureConn{},
		uid:  uid,
		ipid: ipid,
		area: a,
		char: -1,
	}
	if moderator {
		c.perms = permissions.PermissionField["KICK"]
		c.authenticated = true
	}
	clients.AddClient(c)
	clients.RegisterUID(c)
	return c
}

// TestCvoteRequiredVotes pins the room-majority math: a ten-person room has
// nine eligible voters (the target cannot vote), so 66% requires six yes votes.
func TestCvoteRequiredVotes(t *testing.T) {
	tests := []struct {
		name     string
		eligible int
		percent  int
		want     int
	}{
		{"ten-person room", 9, 66, 6},
		{"ten eligible voters", 10, 66, 7},
		{"three eligible voters", 3, 66, 2},
		{"one eligible voter", 1, 66, 1},
		{"no eligible voters", 0, 66, 1},
		{"unanimous", 7, 100, 7},
		{"percent capped at 100", 7, 150, 7},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cvoteRequiredVotes(tt.eligible, tt.percent); got != tt.want {
				t.Fatalf("cvoteRequiredVotes(%d, %d) = %d, want %d",
					tt.eligible, tt.percent, got, tt.want)
			}
		})
	}
}

// TestCvoteEligibleVotersRoomMath verifies the denominator only counts distinct
// non-moderator IPIDs in the target's room, excluding the target's own IPID.
func TestCvoteEligibleVotersRoomMath(t *testing.T) {
	cvoteTestReset(t)
	newTestClients(t)

	room := makeTestArea("Courtroom")
	other := makeTestArea("Lobby")

	target := cvoteTestClient(1, "target-ip", room, false)
	cvoteTestClient(2, "starter-ip", room, false)
	cvoteTestClient(3, "second-ip", room, false)
	cvoteTestClient(4, "starter-ip", room, false) // same IPID as the starter: one vote
	cvoteTestClient(5, "target-ip", room, false)  // same IPID as the target: excluded
	cvoteTestClient(6, "mod-ip", room, true)      // moderators cannot vote
	cvoteTestClient(7, "other-ip", other, false)  // not in the room

	if got := cvoteEligibleVoters(target, room); got != 2 {
		t.Fatalf("cvoteEligibleVoters = %d, want 2 (starter + second; target, alts, mod and other room excluded)", got)
	}
}

// TestCvoteRoomThresholdConfig verifies vote_threshold_percent drives the math
// and that 0 falls back to the legacy fixed vote_threshold.
func TestCvoteRoomThresholdConfig(t *testing.T) {
	prevConfig := config
	config = settings.DefaultConfig()
	t.Cleanup(func() { config = prevConfig })

	config.VoteThresholdPercent = 66
	config.VoteThreshold = 3
	if got := cvoteRoomThreshold(9); got != 6 {
		t.Fatalf("cvoteRoomThreshold(9) with 66%% = %d, want 6", got)
	}

	config.VoteThresholdPercent = 0
	if got := cvoteRoomThreshold(9); got != 3 {
		t.Fatalf("cvoteRoomThreshold(9) with percent disabled = %d, want fixed threshold 3", got)
	}
}

// TestCvoteStartCooldownWindows checks the per-player 10-minute and server-wide
// 5-minute cooldowns, including their exact expiry boundaries.
func TestCvoteStartCooldownWindows(t *testing.T) {
	prevConfig := config
	config = settings.DefaultConfig()
	t.Cleanup(func() { config = prevConfig })

	config.VoteUserCooldown = 600
	config.VoteGlobalCooldown = 300

	store := &cvoteStore{
		active:        make(map[int]*cvoteEntry),
		userCooldowns: make(map[string]time.Time),
	}
	start := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	store.cvoteRecordStartLocked("ip-a", start)

	kind, remaining := store.cvoteCheckStartCooldownLocked("ip-a", start.Add(time.Minute))
	if kind != cvoteCooldownUser || remaining != 9*time.Minute {
		t.Fatalf("after 1m starter cooldown = (%v, %v), want (user, 9m)", kind, remaining)
	}

	kind, remaining = store.cvoteCheckStartCooldownLocked("ip-b", start.Add(time.Minute))
	if kind != cvoteCooldownGlobal || remaining != 4*time.Minute {
		t.Fatalf("after 1m other player cooldown = (%v, %v), want (global, 4m)", kind, remaining)
	}

	// At five minutes the global cooldown is over, but the starter's 10-minute
	// cooldown is still active.
	kind, remaining = store.cvoteCheckStartCooldownLocked("ip-b", start.Add(5*time.Minute))
	if kind != cvoteCooldownNone || remaining != 0 {
		t.Fatalf("at 5m other player cooldown = (%v, %v), want (none, 0)", kind, remaining)
	}
	kind, remaining = store.cvoteCheckStartCooldownLocked("ip-a", start.Add(5*time.Minute))
	if kind != cvoteCooldownUser || remaining != 5*time.Minute {
		t.Fatalf("at 5m starter cooldown = (%v, %v), want (user, 5m)", kind, remaining)
	}

	kind, remaining = store.cvoteCheckStartCooldownLocked("ip-a", start.Add(10*time.Minute))
	if kind != cvoteCooldownNone || remaining != 0 {
		t.Fatalf("at 10m starter cooldown = (%v, %v), want (none, 0)", kind, remaining)
	}

	store.cvotePruneCooldownsLocked(start.Add(10 * time.Minute))
	if _, ok := store.userCooldowns["ip-a"]; ok {
		t.Fatal("expired per-player cooldown should be pruned")
	}
}

// TestCvoteStartUsesRoomMajorityAndShowsStarterUID exercises the real command
// path: ten people in the room (target + nine voters) require six yes votes,
// and the CT OOC announcement carries the starter's UID.
func TestCvoteStartUsesRoomMajorityAndShowsStarterUID(t *testing.T) {
	cvoteTestReset(t)
	newTestClients(t)

	room := makeTestArea("Courtroom")
	other := makeTestArea("Lobby")

	newRoomClient(room, 1, "Target")
	starter, starterConn := newRoomClient(room, 2, "Alice")
	voters := make([]*Client, 0, 5)
	for uid := 3; uid <= 7; uid++ {
		voter, _ := newRoomClient(room, uid, fmt.Sprintf("Player%d", uid))
		voters = append(voters, voter)
	}
	for uid := 8; uid <= 10; uid++ {
		newRoomClient(room, uid, fmt.Sprintf("Player%d", uid))
	}
	outsider, outsiderConn := newRoomClient(other, 11, "Outsider")

	cvoteStart(starter, []string{"kick", "1", "spam"})

	out := starterConn.String()
	if !strings.Contains(out, "Alice (UID 2) started a community vote") {
		t.Fatalf("CT OOC start announcement should show the starter UID; got %q", out)
	}
	if !strings.Contains(out, "[1/6]") {
		t.Fatalf("ten-person room should require 6 yes votes; got %q", out)
	}

	// A player in another room cannot join the vote.
	cvoteStart(outsider, []string{"kick", "1", "me too"})
	if out := outsiderConn.String(); !strings.Contains(out, "You must be in the same room as the target") {
		t.Fatalf("player outside the room should be refused; got %q", out)
	}

	// Five total yes votes (the starter plus four joins) must NOT pass a
	// six-vote room majority.
	for _, voter := range voters[:4] {
		cvoteStart(voter, []string{"kick", "1"})
	}
	communityVotes.mu.Lock()
	entry, ok := communityVotes.active[1]
	pendingAtFive := ok && entry.pending
	communityVotes.mu.Unlock()
	if pendingAtFive {
		t.Fatal("ten-person room vote passed at 5/6 yes votes")
	}

	// The sixth yes vote passes it and alerts moderators.
	cvoteStart(voters[4], []string{"kick", "1"})
	communityVotes.mu.Lock()
	entry, ok = communityVotes.active[1]
	pendingAtSix := ok && entry.pending
	communityVotes.mu.Unlock()
	if !pendingAtSix {
		t.Fatal("ten-person room vote should pass at 6/6 yes votes")
	}
	if !strings.Contains(starterConn.String(), "has reached the required votes") {
		t.Fatal("passing the room majority should broadcast the mod-alert message")
	}
}

// TestCvoteStartCooldownBlockedInCommand verifies the command path enforces the
// server-wide cooldown for another player and the per-player cooldown for the
// player who started the first vote.
func TestCvoteStartCooldownBlockedInCommand(t *testing.T) {
	cvoteTestReset(t)
	newTestClients(t)

	room := makeTestArea("Courtroom")
	newRoomClient(room, 1, "Target")
	starter, starterConn := newRoomClient(room, 2, "Alice")
	newRoomClient(room, 3, "Bob")
	secondStarter, secondConn := newRoomClient(room, 4, "Carol")
	newRoomClient(room, 5, "Target2")

	cvoteStart(starter, []string{"kick", "1", "first"})

	// Another player is blocked by the server-wide cooldown.
	cvoteStart(secondStarter, []string{"kick", "5", "second"})
	if out := secondConn.String(); !strings.Contains(out, "server-wide cooldown") {
		t.Fatalf("second player should be blocked by the global cooldown; got %q", out)
	}

	// The original starter is blocked by their own 10-minute cooldown.
	cvoteStart(starter, []string{"kick", "5", "again"})
	if out := starterConn.String(); !strings.Contains(out, "You are on a community vote cooldown") {
		t.Fatalf("starter should be blocked by the per-player cooldown; got %q", out)
	}
}
