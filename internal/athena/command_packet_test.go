package athena

import (
	"slices"
	"strings"
	"testing"
)

func TestCommandPacketToCT(t *testing.T) {
	for wire, want := range map[string]string{
		"CMD#Tester#about#%":                        "/about",
		"CMD#Tester#pm#3#50<percent> <and> <num>#%": "/pm 3 50% & #",
		"CMD#Tester#login#name##x#%":                "/login name  x",
		`{"$header":"CMD","name":"Tester","command":"pm","arguments":["3","a#b"]}`: "/pm 3 a#b",
	} {
		ct, ok := commandPacketToCT([]byte(wire))
		if !ok || ct.Name != "Tester" || ct.Message != want {
			t.Errorf("%s: got %+v, %v, want the line %q", wire, ct, ok, want)
		}
	}
	for _, wire := range []string{"CMD#%", "CMD#Tester#%", "CMD#Tester##%", `{"$header":"CMD"}`, "{"} {
		if _, ok := commandPacketToCT([]byte(wire)); ok {
			t.Errorf("%s was read as a command", wire)
		}
	}
}

// A server that announces command_packets gets its commands as CMD, so they have
// to run, and only after joining.
func TestCMDRunsACommand(t *testing.T) {
	initCommands()
	cmlAllFeaturesConfig(t)
	if !slices.Contains(serverFeatures(false), "command_packets") {
		t.Fatal("command_packets is not announced")
	}
	conn := &capturingConn{}
	c := cmlAllPermsClient(conn)
	c.handleUnknownHeader("CMD", []byte("CMD#Tester#nosuchcommand#x#%"))
	if out := strings.Join(conn.snapshot(), ""); !strings.Contains(out, "Invalid command.") {
		t.Errorf("the command did not reach ParseCommand, got %q", out)
	}

	waiting := &capturingConn{}
	c = cmlAllPermsClient(waiting)
	c.SetUid(-1)
	c.handleUnknownHeader("CMD", []byte("CMD#Tester#nosuchcommand#%"))
	if out := waiting.snapshot(); len(out) != 0 {
		t.Errorf("a command ran before joining: %q", out)
	}
}
