package athena

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/MangosArentLiterature/Athena/internal/area"
)

// extrasWorld has Anna, who speaks, and Bob, who asked for the extras.
func extrasWorld(t *testing.T) (anna, bob *Client, annaConn, bobConn *capturingConn) {
	t.Helper()
	w := newShieldTestWorld(t)
	config.MaxMsg = 256
	before := charactersPtr.Load()
	names := []string{"Phoenix", "Edgeworth"}
	charactersPtr.Store(&names)
	t.Cleanup(func() { charactersPtr.Store(before) })
	w.area = area.NewArea(area.AreaData{Name: "Extras", Bg: "default"}, 50, 10, area.EviAny)
	t.Cleanup(setupTestAreas([]*area.Area{w.area}))
	join := func(uid, char int) (*Client, *capturingConn) {
		conn := &capturingConn{}
		c := NewClient(conn, "ip-extras")
		c.sendCh = nil // written at once
		c.uid, c.char, c.charIDStr, c.area = uid, char, string(rune('0'+char)), w.area
		clients.AddClient(c)
		clients.RegisterUID(c)
		return c, conn
	}
	anna, annaConn = join(11, 0)
	bob, bobConn = join(12, 1)
	bob.receive("MEX#")
	return anna, bob, annaConn, bobConn
}

// chat is an MS as a client sends it.
func chat(text, character, charID, pair string) string {
	fields := []string{"MS", "1", "-", character, "normal", text, "def", "1", "0", charID, "0", "0", "0", "0", "0", "0", "", pair, "0", "0", "0", "0", "", "", "", "0", ""}
	return strings.Join(fields, "#") + "#"
}

// extrasOf returns the MEX right before each MS, "" for a message without one.
func extrasOf(conn *capturingConn) []string {
	var got []string
	last := ""
	for _, frame := range conn.snapshot() {
		if strings.HasPrefix(frame, "MS#") || strings.Contains(frame, `"$header":"MS"`) {
			if !strings.HasPrefix(last, "MEX#") {
				last = ""
			}
			got = append(got, last)
		}
		last = frame
	}
	conn.mu.Lock()
	conn.written = nil
	conn.mu.Unlock()
	return got
}

func wantExtras(t *testing.T, conn *capturingConn, want ...string) {
	t.Helper()
	if got := extrasOf(conn); !slices.Equal(got, want) {
		t.Errorf("messages came with %q, want %q", got, want)
	}
}

func TestExtrasGoWithTheNextMessage(t *testing.T) {
	if !slices.Contains(serverFeatures(false), "message_extras") {
		t.Fatal("message_extras is not announced")
	}
	anna, bob, annaConn, bobConn := extrasWorld(t)
	name, partner := "Phoenix", "Edgeworth"

	anna.receive("MEX#tint=ff8800#0.3.shake#")
	anna.receive(chat("one 50<percent>", name, "0", "1"))
	wantExtras(t, bobConn, "MEX#tint=ff8800#0.3.shake##%")
	wantExtras(t, annaConn, "") // never asked

	// Bob stands next to Anna, with the look of her last message.
	bob.receive(chat("two", partner, "1", "0"))
	wantExtras(t, bobConn, "MEX###tint=ff8800#%")

	// Anything in between makes a MEX void, and nothing is kept for later.
	anna.receive("MEX#glow##")
	anna.receive("XYZ#")
	anna.receive(chat("three", name, "0", "-1"))
	anna.receive("MEX#glow##")
	anna.receive(chat("four", name, "0", "-1"))
	anna.receive(chat("five", name, "0", "-1"))
	anna.receive("MEX#" + strings.Repeat("a", longestExtra+1) + "#0.3.shake#")
	anna.receive(chat("six", name, "0", "-1"))
	wantExtras(t, bobConn, "", "MEX#glow###%", "", "MEX##0.3.shake##%")

	// Like CML it is FantaCode, also when the messages are JSON.
	bob.jsonMode.Store(true)
	anna.receive("MEX#glow##")
	anna.receive(chat("seven", name, "0", "-1"))
	wantExtras(t, bobConn, "MEX#glow###%")

	// AsyncAO speaks in JSON, with its MEX in FantaCode.
	anna.receive("MEX#x=5<num><percent>#0.3.shake#")
	anna.receive(`{"$header":"MS","desk_modifier":"shown","preanim":"","character":"Phoenix","emote":"normal","message":"100% #1 & <3","side":"def","sfx_name":"1","emote_modifier":"no_preanim","char_id":0,"sfx_delay":0,"shout_modifier":"none","evidence_id":0,"flip":"none","realization":false,"text_color":"white"}`)
	wantExtras(t, bobConn, "MEX#x=5<num><percent>#0.3.shake##%")
}

// Other packets to the same player may not come between a MEX and its MS.
func TestNothingComesBetweenExtrasAndMessage(t *testing.T) {
	c := NewClient(&capturingConn{}, "ip-extras")
	c.wantsExtras.Store(true)
	ms := &MSToClient{Message: "hi", Character: "Phoenix"}
	ms.extras = messageExtras{look: "glow", message: "hi", character: "Phoenix"}
	const rounds = 500
	var others sync.WaitGroup
	for range 4 {
		others.Go(func() {
			for range rounds {
				c.SendPacket("PR", "1", "0")
				c.sendPrebuilt([]byte("ARUP#0#1#%"))
			}
		})
	}
	for range rounds {
		c.sendMessage(ms, []byte("MS#"))
	}
	others.Wait()
	close(c.sendCh)
	last, messages := "", 0
	for packet := range c.sendCh {
		if string(packet) == "MS#" {
			messages++
			if last != "MEX#glow###%" {
				t.Fatalf("%q came between", last)
			}
		}
		last = string(packet)
	}
	if messages == 0 {
		t.Error("no message arrived")
	}
}

func TestAChangedMessageLosesItsExtras(t *testing.T) {
	ms := &MSToClient{Message: " 50<percent>", Character: "Phoenix"}
	ms.extras = messageExtras{look: "glow", textEffects: "0.3.shake", partnerLook: "mirror", message: "50% ", character: "Phoenix"}
	if got := string(ms.extrasWire()); got != "MEX#glow#0.3.shake#mirror#%" {
		t.Errorf("unchanged: %q", got)
	}
	ms.Message = "other"
	if got := string(ms.extrasWire()); got != "MEX#glow##mirror#%" {
		t.Errorf("the places in another text would be wrong: %q", got)
	}
	ms.Character = "Judge"
	if got := ms.extrasWire(); got != nil {
		t.Errorf("a look would tell who is behind the other character: %q", got)
	}
}
