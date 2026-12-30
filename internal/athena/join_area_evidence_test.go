package athena

import (
	"strings"
	"testing"

	"github.com/MangosArentLiterature/Athena/internal/area"
)

// TestJoinAreaSendsJoinedAreaEvidence pins the LE a client gets when it enters
// an area: the joined area's own evidence list, not the first area's. A client
// holding another area's list presents evidence ids the server rejects as out
// of range, and the whole IC message is dropped with them.
func TestJoinAreaSendsJoinedAreaEvidence(t *testing.T) {
	newTestClients(t)
	origAreas := areas
	t.Cleanup(func() { areas = origAreas })

	lobby := area.NewArea(area.AreaData{Name: "Lobby"}, 4, 50, area.EviAny)
	lobby.AddEvidence("Lobby Item&Lobby description&lobby.png")
	room := area.NewArea(area.AreaData{Name: "Room"}, 4, 50, area.EviAny)
	room.AddEvidence("Room Item&Room description&room.png")
	areas = []*area.Area{lobby, room}

	conn := &captureConn{}
	client := &Client{conn: conn, uid: 1, char: 0, pair: ClientPairInfo{wanted_id: -1}}
	clients.AddClient(client)

	client.JoinArea(room)

	out := conn.String()
	if !strings.Contains(out, "LE#Room Item&Room description&room.png#") {
		t.Fatalf("JoinArea sent %q, want an LE with the joined area's evidence", out)
	}
	if strings.Contains(out, "Lobby Item") {
		t.Fatalf("JoinArea sent the first area's evidence to a client joining another area: %q", out)
	}
}
