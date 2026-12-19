/* Athena - A server for Attorney Online 2 written in Go
   Nyathena fork additions: tests for /charshuffle. */

package athena

import (
	"fmt"
	"strings"
	"testing"
)

// TestCharShuffleRefreshesCMColumn pins that a character shuffle and its
// restore refresh the CM column when a shuffled player is shown in it: the
// shuffle sets character IDs directly instead of going through
// ChangeCharacter, so it has to trigger the CM ARUP itself.
func TestCharShuffleRefreshesCMColumn(t *testing.T) {
	w := newShieldGatedWorld(t)
	// Struct-literal test clients skip newClient, which seeds the "not
	// shuffled" sentinel that /uncharshuffle keys on.
	for _, c := range []*Client{w.mod, w.target, w.other} {
		c.SetShuffledOrigCharID(-2)
	}
	w.area.AddCM(w.other.Uid())

	w.modConn.buf.Reset()
	cmdCharShuffle(w.mod, nil, "usage")

	pkts := parseFantaPackets(w.modConn.String())
	ti := findLastARUP(pkts, "2")
	if ti == -1 {
		t.Fatalf("charshuffle with a CM in the area sent no CM ARUP; got %q", w.modConn.String())
	}
	wantAfterShuffle := fmt.Sprintf("%v (%v)", w.other.CurrentCharacter(), w.other.Uid())
	if cm := pkts[ti].args; len(cm) < 2 || !strings.Contains(cm[1], wantAfterShuffle) {
		t.Fatalf("CM ARUP after shuffle = %v, want the shuffled CM %q", cm, wantAfterShuffle)
	}

	w.modConn.buf.Reset()
	cmdUnCharShuffle(w.mod, nil, "usage")

	pkts = parseFantaPackets(w.modConn.String())
	ti = findLastARUP(pkts, "2")
	if ti == -1 {
		t.Fatalf("uncharshuffle with a CM in the area sent no CM ARUP; got %q", w.modConn.String())
	}
	wantRestored := fmt.Sprintf("%v (%v)", w.other.CurrentCharacter(), w.other.Uid())
	if cm := pkts[ti].args; len(cm) < 2 || !strings.Contains(cm[1], wantRestored) {
		t.Fatalf("CM ARUP after uncharshuffle = %v, want the restored CM %q", cm, wantRestored)
	}
	if got := w.other.CurrentCharacter(); got != "Miles Edgeworth" {
		t.Fatalf("uncharshuffle did not restore the CM's original character: got %q, want Miles Edgeworth", got)
	}
}
