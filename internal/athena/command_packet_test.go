package athena

import (
	"slices"
	"strings"
	"testing"

	aolib "github.com/AO-Underground/aolib/go/v2"
)

func TestCommandPacketToCT(t *testing.T) {
	for cmd, want := range map[*aolib.CMD]string{
		{Name: "Tester", Command: "about"}:                                       "/about",
		{Name: "Tester", Command: "pm", Arguments: []string{"3", "50% & #"}}:     "/pm 3 50% & #",
		{Name: "Tester", Command: "login", Arguments: []string{"name", "", "x"}}: "/login name  x",
		{Name: "Tester", Command: "pm", Arguments: []string{"3", "a#b"}}:         "/pm 3 a#b",
	} {
		ct, ok := commandPacketToCT(cmd)
		if !ok || ct.Name != "Tester" || ct.Message != want {
			t.Errorf("%+v: got %+v, %v, want the line %q", cmd, ct, ok, want)
		}
	}
	for _, cmd := range []*aolib.CMD{
		{},
		{Name: "Tester"},
		{Name: "Tester", Command: "   "},
	} {
		if _, ok := commandPacketToCT(cmd); ok {
			t.Errorf("%+v was read as a command", cmd)
		}
	}
}

// A server that announces command_packets gets its commands as CMD, so they have
// to run, and only after joining.
func TestCMDRunsACommand(t *testing.T) {
	initCommands()
	cmlAllFeaturesConfig(t)
	if !slices.Contains(serverFeatures(), "command_packets") {
		t.Fatal("command_packets is not announced")
	}
	conn := &capturingConn{}
	c := cmlAllPermsClient(conn)
	c.receive("CMD#Tester#nosuchcommand#x#%")
	if out := strings.Join(conn.snapshot(), ""); !strings.Contains(out, "Invalid command.") {
		t.Errorf("the command did not reach ParseCommand, got %q", out)
	}

	// The JSON envelope reaches the same pipeline.
	jsonConn := &capturingConn{}
	c = cmlAllPermsClient(jsonConn)
	c.jsonMode.Store(true)
	c.receive(`{"$header":"CMD","name":"Tester","command":"nosuchcommand","arguments":["x"]}`)
	if out := strings.Join(jsonConn.snapshot(), ""); !strings.Contains(out, "Invalid command.") {
		t.Errorf("the JSON command did not reach ParseCommand, got %q", out)
	}

	waiting := &capturingConn{}
	c = cmlAllPermsClient(waiting)
	c.SetUid(-1)
	c.receive("CMD#Tester#nosuchcommand#%")
	if out := waiting.snapshot(); len(out) != 0 {
		t.Errorf("a command ran before joining: %q", out)
	}
}

// A CMD frame that decodes without a command name, or is rejected at decode,
// runs nothing — and the short frames that trip aolib's ParseCMD panic are
// dropped by the decoder guard instead of crashing the read loop.
func TestCMDRejectsIncompleteFrames(t *testing.T) {
	initCommands()
	cmlAllFeaturesConfig(t)
	for _, wire := range []string{
		"CMD#%",
		"CMD#Tester#%",
		"CMD#Tester##%",
		`{"$header":"CMD"}`,
		"{",
	} {
		conn := &capturingConn{}
		c := cmlAllPermsClient(conn)
		c.receive(wire)
		if got := conn.snapshot(); len(got) != 0 {
			t.Errorf("%s ran something: %q", wire, got)
		}
	}
}
