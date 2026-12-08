package athena

import (
	"encoding/json"
	"strings"
	"testing"

	aolib "github.com/AO-Underground/aolib/go/v2"

	"github.com/MangosArentLiterature/Athena/internal/packetutil"
)

func TestBuildTopologyIncludesExactHubMembership(t *testing.T) {
	gm, _, _, _, _, root, _ := hubTestSetup(t)
	cmdGM(gm, nil, "")
	h := hubForArea(root)
	cmdHubArea(gm, []string{"add", "RP Room"})

	tp := buildTopology()
	if !containsString(tp.Areas, "Lobby") || !containsString(tp.Areas, "Root Room") || !containsString(tp.Areas, "RP Room") {
		t.Fatalf("areas = %v, want the full global list including the hub room", tp.Areas)
	}
	if !containsString(tp.View, hubExpandEntry(h)) {
		t.Fatalf("view = %v, want the collapsed hub entry %q", tp.View, hubExpandEntry(h))
	}
	if containsString(tp.View, "RP Room") {
		t.Fatalf("view = %v, the hub room should be hidden behind the expander", tp.View)
	}
	if len(tp.Hubs) != 1 {
		t.Fatalf("hubs = %v, want one hub", tp.Hubs)
	}
	got := tp.Hubs[0]
	if got.ID != h.ID() || got.Name != h.Name() || got.Entry != hubExpandEntry(h) {
		t.Errorf("hub = %+v, want id %d name %q entry %q", got, h.ID(), h.Name(), hubExpandEntry(h))
	}
	if strings.Join(got.Rooms, ",") != strings.Join(h.AreaNames(), ",") {
		t.Errorf("rooms = %v, want %v", got.Rooms, h.AreaNames())
	}
}

func TestTopologyJSONOnlyEncode(t *testing.T) {
	tp := &Topology{
		Areas: []string{"Lobby", "Root", "Room"},
		View:  []string{"Lobby", "Hub"},
		Hubs:  []TopologyHub{{ID: 1, Name: "Hub", Entry: "Hub", Rooms: []string{"Root", "Room"}}},
	}
	raw, err := packetutil.Encode(tp, aolib.WireJSON)
	if err != nil {
		t.Fatalf("Encode(TP): %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal TP: %v", err)
	}
	if got["$header"] != "TP" {
		t.Errorf("header = %v, want TP in %s", got["$header"], raw)
	}
	if _, ok := got["areas"]; !ok {
		t.Errorf("missing areas in %s", raw)
	}
}

func TestTopologyOnlyGoesToJSONClients(t *testing.T) {
	_, _, _, targetConn, _, _, _ := hubTestSetup(t)

	jsonConn := &capturingConn{}
	jsonClient := &Client{conn: jsonConn, uid: 99, char: -1}
	jsonClient.jsonMode.Store(true)
	clients.AddClient(jsonClient)
	clients.RegisterUID(jsonClient)

	broadcastTopology()

	jsonFrames := jsonConn.snapshot()
	if len(jsonFrames) != 1 {
		t.Fatalf("JSON client got %v, want one TP frame", jsonFrames)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(jsonFrames[0]), &got); err != nil {
		t.Fatalf("JSON client frame is not TP: %q (%v)", jsonFrames[0], err)
	}
	if got["$header"] != "TP" {
		t.Errorf("JSON client frame = %v, want TP", got)
	}
	if out := targetConn.String(); strings.Contains(out, "TP") {
		t.Errorf("Fanta client got a TP frame: %q", out)
	}
}

func TestHubRoomAddBroadcastsTopology(t *testing.T) {
	gm, _, _, _, _, _, _ := hubTestSetup(t)
	cmdGM(gm, nil, "")

	jsonConn := &capturingConn{}
	jsonClient := &Client{conn: jsonConn, uid: 99, char: -1}
	jsonClient.jsonMode.Store(true)
	clients.AddClient(jsonClient)
	clients.RegisterUID(jsonClient)

	// /gm itself republishes topology; start counting from after it.
	before := len(jsonConn.snapshot())
	cmdHubArea(gm, []string{"add", "RP Room"})
	frames := jsonConn.snapshot()[before:]

	var found *Topology
	for _, frame := range frames {
		var tp Topology
		if err := json.Unmarshal([]byte(frame), &tp); err != nil {
			continue
		}
		if strings.Contains(frame, `"$header":"TP"`) {
			found = &tp
			break
		}
	}
	if found == nil {
		t.Fatalf("no TP frame after adding a hub room; got %v", frames)
	}
	if len(found.Hubs) != 1 || !containsString(found.Hubs[0].Rooms, "RP Room") {
		t.Errorf("TP hubs = %+v, want the new room", found.Hubs)
	}
}

func containsString(list []string, want string) bool {
	for _, value := range list {
		if value == want {
			return true
		}
	}
	return false
}
