package athena

// Nyathena fork addition: tests for the second JSON-only custom packet, PI.
// PI replaces the raw PU type-4 IPID feed for JSON clients (aolib only models
// PU types 0-3), while FantaCode clients keep the legacy slot. Both paths must
// remain moderator-only.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/MangosArentLiterature/Athena/internal/permissions"
)

func setupPlayerInfoTest(t *testing.T) {
	t.Helper()
	orig := clients
	t.Cleanup(func() { clients = orig })
	clients = &ClientList{
		list:       make(map[*Client]struct{}),
		uidIndex:   make(map[int]*Client),
		ipidCounts: make(map[string]int),
	}
}

func decodePI(t *testing.T, frame string) map[string]any {
	t.Helper()
	if !strings.HasPrefix(frame, "{") {
		t.Fatalf("frame is not JSON: %q", frame)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(frame), &got); err != nil {
		t.Fatalf("decode PI frame %q: %v", frame, err)
	}
	return got
}

func TestPlayerInfoJSONModGetsPI(t *testing.T) {
	setupPlayerInfoTest(t)

	conn := &capturingConn{}
	mod := &Client{conn: conn, uid: 1, char: -1, perms: permissions.PermissionField["BAN_INFO"]}
	mod.jsonMode.Store(true)
	clients.AddClient(mod)
	clients.RegisterUID(mod)

	broadcastIPIDToMods(3, "target-ipid")

	frames := conn.snapshot()
	if len(frames) != 1 {
		t.Fatalf("JSON mod got %v, want exactly one PI frame", frames)
	}
	got := decodePI(t, frames[0])
	if got["$header"] != "PI" || got["ipid"] != "target-ipid" {
		t.Errorf("PI frame = %v, want header PI and ipid target-ipid", got)
	}
	if uid, ok := got["uid"].(float64); !ok || uid != 3 {
		t.Errorf("PI uid = %v, want 3", got["uid"])
	}
}

func TestPlayerInfoFantaModKeepsPUType4(t *testing.T) {
	setupPlayerInfoTest(t)

	conn := &capturingConn{}
	mod := &Client{conn: conn, uid: 1, char: -1, perms: permissions.PermissionField["BAN_INFO"]}
	clients.AddClient(mod)
	clients.RegisterUID(mod)

	broadcastIPIDToMods(3, "target-ipid")

	want := "PU#3#4#target-ipid#%"
	if got := conn.snapshot(); len(got) != 1 || got[0] != want {
		t.Errorf("Fanta mod got %v, want exactly [%q]", got, want)
	}
}

func TestPlayerInfoJSONNonModGetsNothing(t *testing.T) {
	setupPlayerInfoTest(t)

	conn := &capturingConn{}
	plain := &Client{conn: conn, uid: 1, char: -1, perms: permissions.PermissionField["NONE"]}
	plain.jsonMode.Store(true)
	clients.AddClient(plain)
	clients.RegisterUID(plain)

	broadcastIPIDToMods(3, "target-ipid")

	if got := conn.snapshot(); len(got) != 0 {
		t.Errorf("non-mod JSON recipient got %v, want nothing", got)
	}
}

func TestPlayerInfoBackfillUsesPIAndSkipsHidden(t *testing.T) {
	setupPlayerInfoTest(t)

	existingA := &Client{conn: &testConn{}, uid: 10, char: -1, ipid: "ipid-a"}
	existingB := &Client{conn: &testConn{}, uid: 11, char: -1, ipid: "ipid-b"}
	hidden := &Client{conn: &testConn{}, uid: 12, char: -1, ipid: "ipid-hidden", hidden: true}
	for _, c := range []*Client{existingA, existingB, hidden} {
		clients.AddClient(c)
		clients.RegisterUID(c)
	}

	modConn := &capturingConn{}
	mod := &Client{conn: modConn, uid: 20, char: -1, perms: permissions.PermissionField["BAN_INFO"]}
	mod.jsonMode.Store(true)
	clients.AddClient(mod)
	clients.RegisterUID(mod)

	plainConn := &capturingConn{}
	plain := &Client{conn: plainConn, uid: 21, char: -1, perms: permissions.PermissionField["NONE"]}
	plain.jsonMode.Store(true)
	clients.AddClient(plain)
	clients.RegisterUID(plain)

	sendModIPIDsToClient(mod)
	sendModIPIDsToClient(plain)

	seen := make(map[float64]string)
	for _, frame := range modConn.snapshot() {
		got := decodePI(t, frame)
		uid, ok := got["uid"].(float64)
		if !ok {
			t.Fatalf("PI uid is not numeric: %v", got)
		}
		ipid, _ := got["ipid"].(string)
		seen[uid] = ipid
	}
	if seen[10] != "ipid-a" || seen[11] != "ipid-b" {
		t.Errorf("backfill = %v, want UID 10 -> ipid-a and UID 11 -> ipid-b", seen)
	}
	if _, ok := seen[12]; ok {
		t.Errorf("backfill included hidden player: %v", seen)
	}
	if got := plainConn.snapshot(); len(got) != 0 {
		t.Errorf("non-mod recipient got %v from a backfill, want nothing", got)
	}
}
