/* Athena - A server for Attorney Online 2 written in Go
Copyright (C) 2022 MangosArentLiterature <mango@transmenace.dev>

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published
by the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program.  If not, see <https://www.gnu.org/licenses/>. */

package athena

import (
	"testing"
	"time"

	"github.com/MangosArentLiterature/Athena/internal/settings"
)

// resetFirstSeenTracker clears the ipFirstSeenTracker for a clean test.
func resetFirstSeenTracker() {
	ipFirstSeenTracker.mu.Lock()
	ipFirstSeenTracker.times = make(map[string]time.Time)
	ipFirstSeenTracker.mu.Unlock()
}

// TestNewIPIDOOCCooldownDisabled tests that the OOC cooldown is skipped when set to 0.
func TestNewIPIDOOCCooldownDisabled(t *testing.T) {
	oldConfig := config
	defer func() { config = oldConfig }()

	config = &settings.Config{}
	config.NewIPIDOOCCooldown = 0

	resetFirstSeenTracker()

	ipid := "testNewIPIDOOCDisabled"
	recordIPFirstSeen(ipid)

	// With cooldown disabled, should never be limited.
	if limited, _ := checkNewIPIDOOCCooldown(ipid); limited {
		t.Errorf("OOC was blocked when new IPID OOC cooldown is disabled")
	}
}

// TestNewIPIDOOCCooldownEnforced tests that a brand-new IPID is blocked from OOC chat.
func TestNewIPIDOOCCooldownEnforced(t *testing.T) {
	oldConfig := config
	defer func() { config = oldConfig }()

	config = &settings.Config{}
	config.NewIPIDOOCCooldown = 10

	resetFirstSeenTracker()

	ipid := "testNewIPIDOOCEnforced"
	recordIPFirstSeen(ipid)

	// Should be blocked immediately after first-seen.
	if limited, remaining := checkNewIPIDOOCCooldown(ipid); !limited {
		t.Errorf("New IPID was not blocked from OOC chat immediately after joining")
	} else if remaining <= 0 || remaining > 10 {
		t.Errorf("Unexpected remaining seconds: %d (expected 1-10)", remaining)
	}
}

// TestNewIPIDOOCCooldownExpires tests that the OOC cooldown expires correctly.
func TestNewIPIDOOCCooldownExpires(t *testing.T) {
	oldConfig := config
	defer func() { config = oldConfig }()

	config = &settings.Config{}
	config.NewIPIDOOCCooldown = 1 // 1-second cooldown for a fast test

	resetFirstSeenTracker()

	ipid := "testNewIPIDOOCExpires"
	recordIPFirstSeen(ipid)

	// Should be blocked immediately.
	if limited, _ := checkNewIPIDOOCCooldown(ipid); !limited {
		t.Errorf("New IPID was not blocked from OOC chat during cooldown")
		return
	}

	// Wait for cooldown to expire.
	time.Sleep(1100 * time.Millisecond)

	// Should be allowed after cooldown expires.
	if limited, _ := checkNewIPIDOOCCooldown(ipid); limited {
		t.Errorf("New IPID was still blocked from OOC chat after cooldown expired")
	}
}

// TestNewIPIDICCooldownDisabled tests that the IC cooldown is skipped when set to 0.
func TestNewIPIDICCooldownDisabled(t *testing.T) {
	oldConfig := config
	defer func() { config = oldConfig }()

	config = &settings.Config{}
	config.NewIPIDICCooldown = 0

	resetFirstSeenTracker()

	ipid := "testNewIPIDICDisabled"
	recordIPFirstSeen(ipid)

	// With cooldown disabled, should never be limited.
	if limited, _ := checkNewIPIDICCooldown(ipid); limited {
		t.Errorf("IC was blocked when new IPID IC cooldown is disabled")
	}
}

// TestNewIPIDICCooldownEnforced tests that a brand-new IPID is blocked from speaking IC.
func TestNewIPIDICCooldownEnforced(t *testing.T) {
	oldConfig := config
	defer func() { config = oldConfig }()

	config = &settings.Config{}
	config.NewIPIDICCooldown = 10

	resetFirstSeenTracker()

	ipid := "testNewIPIDICEnforced"
	recordIPFirstSeen(ipid)

	// Should be blocked immediately after first-seen.
	if limited, remaining := checkNewIPIDICCooldown(ipid); !limited {
		t.Errorf("New IPID was not blocked from speaking IC immediately after joining")
	} else if remaining <= 0 || remaining > 10 {
		t.Errorf("Unexpected remaining seconds: %d (expected 1-10)", remaining)
	}
}

// TestNewIPIDICCooldownExpires tests that the IC cooldown expires correctly.
func TestNewIPIDICCooldownExpires(t *testing.T) {
	oldConfig := config
	defer func() { config = oldConfig }()

	config = &settings.Config{}
	config.NewIPIDICCooldown = 1 // 1-second cooldown for a fast test

	resetFirstSeenTracker()

	ipid := "testNewIPIDICExpires"
	recordIPFirstSeen(ipid)

	// Should be blocked immediately.
	if limited, _ := checkNewIPIDICCooldown(ipid); !limited {
		t.Errorf("New IPID was not blocked from speaking IC during cooldown")
		return
	}

	// Wait for cooldown to expire.
	time.Sleep(1100 * time.Millisecond)

	// Should be allowed after cooldown expires.
	if limited, _ := checkNewIPIDICCooldown(ipid); limited {
		t.Errorf("New IPID was still blocked from speaking IC after cooldown expired")
	}
}

// TestNewIPIDModcallCooldownDisabled tests that the modcall cooldown is skipped when set to 0.
func TestNewIPIDModcallCooldownDisabled(t *testing.T) {
	oldConfig := config
	defer func() { config = oldConfig }()

	config = &settings.Config{}
	config.NewIPIDModcallCooldown = 0

	resetFirstSeenTracker()

	ipid := "testNewIPIDModcallDisabled"
	recordIPFirstSeen(ipid)

	// With cooldown disabled, should never be limited.
	if limited, _ := checkNewIPIDModcallCooldown(ipid); limited {
		t.Errorf("Modcall was blocked when new IPID modcall cooldown is disabled")
	}
}

// TestNewIPIDModcallCooldownEnforced tests that a brand-new IPID is blocked from modcall.
func TestNewIPIDModcallCooldownEnforced(t *testing.T) {
	oldConfig := config
	defer func() { config = oldConfig }()

	config = &settings.Config{}
	config.NewIPIDModcallCooldown = 60

	resetFirstSeenTracker()

	ipid := "testNewIPIDModcallEnforced"
	recordIPFirstSeen(ipid)

	// Should be blocked immediately after first-seen.
	if limited, remaining := checkNewIPIDModcallCooldown(ipid); !limited {
		t.Errorf("New IPID was not blocked from modcall immediately after joining")
	} else if remaining <= 0 || remaining > 60 {
		t.Errorf("Unexpected remaining seconds: %d (expected 1-60)", remaining)
	}
}

// TestNewIPIDModcallCooldownExpires tests that the modcall cooldown expires correctly.
func TestNewIPIDModcallCooldownExpires(t *testing.T) {
	oldConfig := config
	defer func() { config = oldConfig }()

	config = &settings.Config{}
	config.NewIPIDModcallCooldown = 1 // 1-second cooldown for a fast test

	resetFirstSeenTracker()

	ipid := "testNewIPIDModcallExpires"
	recordIPFirstSeen(ipid)

	// Should be blocked immediately.
	if limited, _ := checkNewIPIDModcallCooldown(ipid); !limited {
		t.Errorf("New IPID was not blocked from modcall during cooldown")
		return
	}

	// Wait for cooldown to expire.
	time.Sleep(1100 * time.Millisecond)

	// Should be allowed after cooldown expires.
	if limited, _ := checkNewIPIDModcallCooldown(ipid); limited {
		t.Errorf("New IPID was still blocked from modcall after cooldown expired")
	}
}

// TestRecordIPFirstSeenIdempotent tests that calling recordIPFirstSeen multiple times
// does not overwrite the first-seen timestamp (i.e., the IPID stays "new" until the cooldown
// has elapsed from the *first* seen time, not from each re-connection).
func TestRecordIPFirstSeenIdempotent(t *testing.T) {
	resetFirstSeenTracker()

	ipid := "testRecordIdempotent"
	recordIPFirstSeen(ipid)

	ipFirstSeenTracker.mu.Lock()
	first := ipFirstSeenTracker.times[ipid]
	ipFirstSeenTracker.mu.Unlock()

	// Re-connect a few times.
	for i := 0; i < 5; i++ {
		recordIPFirstSeen(ipid)
	}

	ipFirstSeenTracker.mu.Lock()
	second := ipFirstSeenTracker.times[ipid]
	ipFirstSeenTracker.mu.Unlock()

	if !first.Equal(second) {
		t.Errorf("recordIPFirstSeen overwrote first-seen timestamp on subsequent call")
	}
}

// resetHDFirstSeenTracker clears the hdidFirstSeenTracker for a clean test.
func resetHDFirstSeenTracker() {
	hdidFirstSeenTracker.mu.Lock()
	hdidFirstSeenTracker.times = make(map[string]time.Time)
	hdidFirstSeenTracker.mu.Unlock()
}

// TestRecordHDFirstSeenReturnsWhetherGenuinelyNew pins the return value the
// join popup (joinpopup.go) relies on: true exactly once, for the call that
// actually creates the entry, and false for every call after that, including
// every reconnect this session.
func TestRecordHDFirstSeenReturnsWhetherGenuinelyNew(t *testing.T) {
	resetHDFirstSeenTracker()

	hdid := "testRecordReturnsNew"
	if !recordHDFirstSeen(hdid) {
		t.Error("first call for a never-seen HDID should report true")
	}
	for i := 0; i < 3; i++ {
		if recordHDFirstSeen(hdid) {
			t.Errorf("call %d for an already-seen HDID should report false", i)
		}
	}

	// A pre-seeded HDID behaves exactly like one that has already connected
	// this session, so it must never report new either.
	seeded := "testRecordSeeded"
	hdidFirstSeenTracker.mu.Lock()
	hdidFirstSeenTracker.times[seeded] = time.Unix(0, 0)
	hdidFirstSeenTracker.mu.Unlock()
	if recordHDFirstSeen(seeded) {
		t.Error("a pre-seeded HDID should not report new")
	}
}

// TestNewIPIDUnseenIsNotBlocked tests that an IPID never passed to recordIPFirstSeen
// is not blocked (e.g., if the tracker is empty for some reason).
func TestNewIPIDUnseenIsNotBlocked(t *testing.T) {
	oldConfig := config
	defer func() { config = oldConfig }()

	config = &settings.Config{}
	config.NewIPIDOOCCooldown = 10
	config.NewIPIDICCooldown = 10
	config.NewIPIDModcallCooldown = 60

	resetFirstSeenTracker()

	ipid := "testUnseenIPID"
	// Do NOT call recordIPFirstSeen – simulate a missing entry.

	if limited, _ := checkNewIPIDOOCCooldown(ipid); limited {
		t.Errorf("Unseen IPID was blocked from OOC chat unexpectedly")
	}
	if limited, _ := checkNewIPIDICCooldown(ipid); limited {
		t.Errorf("Unseen IPID was blocked from speaking IC unexpectedly")
	}
	if limited, _ := checkNewIPIDModcallCooldown(ipid); limited {
		t.Errorf("Unseen IPID was blocked from modcall unexpectedly")
	}
}

// TestNewIPIDModcallLogLimitCutoffForYoungIPID verifies a brand-new IPID --
// the throwaway connection the modcall log limit exists to stop from modcall
// spamming to invade players' privacy through the modcall webhook -- gets a
// cutoff new_ipid_modcall_buffer_hours ago under the default config (limit
// on, 10-hour age threshold, 1-hour buffer).
func TestNewIPIDModcallLogLimitCutoffForYoungIPID(t *testing.T) {
	oldConfig := config
	defer func() { config = oldConfig }()

	config = settings.DefaultConfig()

	resetFirstSeenTracker()
	ipid := "testModcallLogLimitYoung"
	recordIPFirstSeen(ipid)

	cutoff := newIPIDModcallBufferCutoff(ipid)
	if cutoff.IsZero() {
		t.Fatal("brand-new IPID got no cutoff; its modcall would carry the full 24-hour log buffer")
	}
	want := time.Now().Add(-1 * time.Hour)
	if cutoff.Before(want.Add(-5*time.Second)) || cutoff.After(want.Add(5*time.Second)) {
		t.Errorf("cutoff = %v, want about 1 hour ago (%v)", cutoff, want)
	}
}

// TestNewIPIDModcallLogLimitDisabled verifies the on/off switch: with
// new_ipid_modcall_log_limit off, a brand-new IPID gets no cutoff and its
// modcall carries the full buffer.
func TestNewIPIDModcallLogLimitDisabled(t *testing.T) {
	oldConfig := config
	defer func() { config = oldConfig }()

	config = settings.DefaultConfig()
	config.NewIPIDModcallLogLimit = false

	resetFirstSeenTracker()
	ipid := "testModcallLogLimitDisabled"
	recordIPFirstSeen(ipid)

	if cutoff := newIPIDModcallBufferCutoff(ipid); !cutoff.IsZero() {
		t.Errorf("new IPID got cutoff %v while new_ipid_modcall_log_limit is off, want zero", cutoff)
	}
}

// TestNewIPIDModcallLogLimitAgeThreshold verifies how old an IPID has to be:
// one younger than new_ipid_modcall_min_age_hours gets a cutoff, one at or
// past it does not.
func TestNewIPIDModcallLogLimitAgeThreshold(t *testing.T) {
	oldConfig := config
	defer func() { config = oldConfig }()

	config = settings.DefaultConfig() // 10-hour age threshold

	resetFirstSeenTracker()
	ipid := "testModcallLogLimitAgeThreshold"

	ipFirstSeenTracker.mu.Lock()
	ipFirstSeenTracker.times[ipid] = time.Now().Add(-9 * time.Hour)
	ipFirstSeenTracker.mu.Unlock()
	if cutoff := newIPIDModcallBufferCutoff(ipid); cutoff.IsZero() {
		t.Error("an IPID one hour below the age threshold got no cutoff, want the limited buffer")
	}

	ipFirstSeenTracker.mu.Lock()
	ipFirstSeenTracker.times[ipid] = time.Now().Add(-10 * time.Hour)
	ipFirstSeenTracker.mu.Unlock()
	if cutoff := newIPIDModcallBufferCutoff(ipid); !cutoff.IsZero() {
		t.Errorf("an IPID at the age threshold got cutoff %v, want zero (full buffer)", cutoff)
	}
}

// TestNewIPIDModcallLogLimitKnownIPIDNotLimited verifies IPIDs seeded with the
// epoch (returning players loaded from the database at startup) are never
// limited, even while the limit is on.
func TestNewIPIDModcallLogLimitKnownIPIDNotLimited(t *testing.T) {
	oldConfig := config
	defer func() { config = oldConfig }()

	config = settings.DefaultConfig()

	resetFirstSeenTracker()
	ipid := "testModcallLogLimitEpoch"
	ipFirstSeenTracker.mu.Lock()
	ipFirstSeenTracker.times[ipid] = time.Unix(0, 0)
	ipFirstSeenTracker.mu.Unlock()

	if cutoff := newIPIDModcallBufferCutoff(ipid); !cutoff.IsZero() {
		t.Errorf("an epoch-seeded known IPID got cutoff %v, want zero (full buffer)", cutoff)
	}
}

// TestNewIPIDModcallLogLimitUnseenIPIDNotLimited verifies an IPID the tracker
// has never seen gets no cutoff (the same fail-open rule as the new-IPID
// cooldowns).
func TestNewIPIDModcallLogLimitUnseenIPIDNotLimited(t *testing.T) {
	oldConfig := config
	defer func() { config = oldConfig }()

	config = settings.DefaultConfig()
	resetFirstSeenTracker()

	if cutoff := newIPIDModcallBufferCutoff("testModcallLogLimitUnseen"); !cutoff.IsZero() {
		t.Errorf("an IPID with no tracker entry got cutoff %v, want zero (full buffer)", cutoff)
	}
}

// TestNewIPIDModcallLogLimitAgeCheckDisabled verifies a 0-hour minimum age
// disables the age check, so no modcall gets a cutoff even with the limit on.
func TestNewIPIDModcallLogLimitAgeCheckDisabled(t *testing.T) {
	oldConfig := config
	defer func() { config = oldConfig }()

	config = settings.DefaultConfig()
	config.NewIPIDModcallMinAgeHours = 0

	resetFirstSeenTracker()
	ipid := "testModcallLogLimitAgeDisabled"
	recordIPFirstSeen(ipid)

	if cutoff := newIPIDModcallBufferCutoff(ipid); !cutoff.IsZero() {
		t.Errorf("a brand-new IPID got cutoff %v with new_ipid_modcall_min_age_hours = 0, want zero", cutoff)
	}
}

// TestNewIPIDModcallLogLimitBufferHoursFallback verifies a configured buffer
// below 1 hour falls back to 1 hour instead of sending no logs at all.
func TestNewIPIDModcallLogLimitBufferHoursFallback(t *testing.T) {
	oldConfig := config
	defer func() { config = oldConfig }()

	config = settings.DefaultConfig()
	config.NewIPIDModcallBufferHours = 0

	resetFirstSeenTracker()
	ipid := "testModcallLogLimitBufferFallback"
	recordIPFirstSeen(ipid)

	cutoff := newIPIDModcallBufferCutoff(ipid)
	if cutoff.IsZero() {
		t.Fatal("brand-new IPID got no cutoff")
	}
	want := time.Now().Add(-1 * time.Hour)
	if cutoff.Before(want.Add(-5*time.Second)) || cutoff.After(want.Add(5*time.Second)) {
		t.Errorf("cutoff with buffer_hours=0 = %v, want about 1 hour ago (%v)", cutoff, want)
	}
}

// TestNewIPIDModcallLogLimitCustomBufferHours verifies the configured buffer
// length is what the cutoff uses (e.g. 3 hours).
func TestNewIPIDModcallLogLimitCustomBufferHours(t *testing.T) {
	oldConfig := config
	defer func() { config = oldConfig }()

	config = settings.DefaultConfig()
	config.NewIPIDModcallBufferHours = 3

	resetFirstSeenTracker()
	ipid := "testModcallLogLimitCustomWindow"
	recordIPFirstSeen(ipid)

	cutoff := newIPIDModcallBufferCutoff(ipid)
	if cutoff.IsZero() {
		t.Fatal("brand-new IPID got no cutoff")
	}
	want := time.Now().Add(-3 * time.Hour)
	if cutoff.Before(want.Add(-5*time.Second)) || cutoff.After(want.Add(5*time.Second)) {
		t.Errorf("cutoff with buffer_hours=3 = %v, want about 3 hours ago (%v)", cutoff, want)
	}
}
