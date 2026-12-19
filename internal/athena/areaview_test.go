package athena

import (
	"encoding/json"
	"strings"
	"testing"

	aolib "github.com/AO-Underground/aolib/go/v2"

	"github.com/MangosArentLiterature/Athena/internal/area"
)

// The client resets its ARUP columns whenever FA arrives (AO2 clear_areas +
// arup_clear; AsyncAO's FA case), so a server that sends FA without the four
// ARUP columns immediately after it leaves every area-list column Unknown.
// ARUP is also positional: field n belongs to row n of the FA list the client
// last received, so the columns must be built from that client's own FA view,
// not from the global area list.

type testFantaPacket struct {
	header string
	args   []string
}

func parseFantaPackets(stream string) []testFantaPacket {
	var out []testFantaPacket
	for _, raw := range strings.Split(stream, "%") {
		if raw == "" {
			continue
		}
		raw = strings.TrimSuffix(raw, "#")
		fields := strings.Split(raw, "#")
		if len(fields) == 0 || fields[0] == "" {
			continue
		}
		out = append(out, testFantaPacket{header: fields[0], args: fields[1:]})
	}
	return out
}

func testPacketHeaders(pkts []testFantaPacket) []string {
	out := make([]string, len(pkts))
	for i, p := range pkts {
		out[i] = p.header
	}
	return out
}

// findFantaPacket returns the index of the first packet with header, or -1.
func findFantaPacket(pkts []testFantaPacket, header string) int {
	for i, p := range pkts {
		if p.header == header {
			return i
		}
	}
	return -1
}

// findLastARUP returns the index of the last ARUP packet of the given update
// type, or -1.
func findLastARUP(pkts []testFantaPacket, updateType string) int {
	for i := len(pkts) - 1; i >= 0; i-- {
		p := pkts[i]
		if p.header == "ARUP" && len(p.args) > 0 && p.args[0] == updateType {
			return i
		}
	}
	return -1
}

// assertARUPColumnsFollowFA requires that the four ARUP columns (player count,
// status, CM, lock) directly follow the FA at faIdx and each carry exactly one
// value per FA row.
func assertARUPColumnsFollowFA(t *testing.T, pkts []testFantaPacket, faIdx int) {
	t.Helper()
	fa := pkts[faIdx]
	if faIdx+4 >= len(pkts) {
		t.Fatalf("FA at index %d is not followed by four ARUP packets; stream headers: %v",
			faIdx, testPacketHeaders(pkts))
	}
	for i, wantType := range []string{"0", "1", "2", "3"} {
		p := pkts[faIdx+1+i]
		if p.header != "ARUP" {
			t.Fatalf("packet after FA[%d] = %s, want ARUP type %s; headers: %v",
				i, p.header, wantType, testPacketHeaders(pkts))
		}
		if len(p.args) == 0 || p.args[0] != wantType {
			t.Fatalf("packet after FA[%d] = ARUP %v, want type %s", i, p.args, wantType)
		}
		if got := len(p.args) - 1; got != len(fa.args) {
			t.Fatalf("ARUP type %s has %d values for a %d-row FA list (FA rows: %v)",
				wantType, got, len(fa.args), fa.args)
		}
	}
}

// TestFeatureListKeepsArupWhenMultiRoomHubExists pins that a multi-room hub no
// longer strips the arup capability from FL: with arup removed, AO2 clients do
// not render the player/status/CM/lock columns at all.
func TestFeatureListKeepsArupWhenMultiRoomHubExists(t *testing.T) {
	gm, _, _, _, _, _, _ := hubTestSetup(t)
	cmdGM(gm, nil, "")
	cmdHubArea(gm, []string{"add", "RP Room"})

	conn := &captureConn{}
	c := &Client{conn: conn, uid: -1, char: -1, ipid: "handshake-ip"}
	pktId(c, &aolib.Packet{Body: []string{"desktop", "2.8"}})

	pkts := parseFantaPackets(conn.String())
	flIdx := findFantaPacket(pkts, "FL")
	if flIdx == -1 {
		t.Fatalf("pktId sent no FL packet; got %q", conn.String())
	}
	for _, feature := range pkts[flIdx].args {
		if feature == "arup" {
			return
		}
	}
	t.Fatalf("FL features %v omit arup while a multi-room hub exists", pkts[flIdx].args)
}

// TestFAFollowedByViewAlignedARUPColumnsOnAreaMove covers the hub-enabled area
// move path: onClientAreaChanged sends a fresh FA, and it must arrive together
// with ARUP columns for that exact view.
func TestFAFollowedByViewAlignedARUPColumnsOnAreaMove(t *testing.T) {
	gm, target, _, targetConn, _, root, extra := hubTestSetup(t)
	cmdGM(gm, nil, "")
	h := hubForArea(root)
	cmdHubArea(gm, []string{"add", "RP Room"})

	root.AddVisiblePlayer()
	for _, a := range h.Areas() {
		if a.Name() == "RP Room" {
			a.AddVisiblePlayer()
		}
	}

	targetConn.buf.Reset()
	if !target.ChangeArea(extra) {
		t.Fatal("ChangeArea(extra) was refused")
	}

	pkts := parseFantaPackets(targetConn.String())
	faIdx := findFantaPacket(pkts, "FA")
	if faIdx == -1 {
		t.Fatalf("area change sent no FA; got %q", targetConn.String())
	}
	fa := pkts[faIdx]
	if len(fa.args) != 3 {
		t.Fatalf("collapsed FA = %v, want 3 rows (Lobby, hub expander, Extra Room)", fa.args)
	}
	if !strings.Contains(fa.args[1], "🌍[H") {
		t.Fatalf("row 1 of the collapsed FA = %q, want the hub expander", fa.args[1])
	}
	assertARUPColumnsFollowFA(t, pkts, faIdx)

	// The expander row (row index 1 -> ARUP field index 2 including the type)
	// shows the summed population of every hub room.
	players := pkts[faIdx+1].args
	if players[2] != "2" {
		t.Fatalf("collapsed hub row player count = %q, want 2 (sum of hub rooms)", players[2])
	}
	// Status and lock come from the hub root.
	if got, want := pkts[faIdx+2].args[2], root.Status().String(); got != want {
		t.Fatalf("collapsed hub row status = %q, want root status %q", got, want)
	}
	if got, want := pkts[faIdx+4].args[2], areaLockDisplay(root).String(); got != want {
		t.Fatalf("collapsed hub row lock = %q, want root lock %q", got, want)
	}
}

// TestHubBrowseKeepsArupAlignedWithTempList covers the temporary browse FA
// list ([Back] + rooms): it must not toggle FL and the columns must map onto
// the temporary rows, with the Back control row carrying neutral values.
func TestHubBrowseKeepsArupAlignedWithTempList(t *testing.T) {
	gm, _, gmConn, _, _, root, _ := hubTestSetup(t)
	cmdGM(gm, nil, "")
	h := hubForArea(root)
	cmdHubArea(gm, []string{"add", "RP Room"})

	root.AddVisiblePlayer()
	for _, a := range h.Areas() {
		if a.Name() == "RP Room" {
			a.AddVisiblePlayer()
		}
	}

	gmConn.buf.Reset()
	if !gm.handleHubListClick(hubExpandEntry(h)) {
		t.Fatal("expander click was not consumed")
	}
	pkts := parseFantaPackets(gmConn.String())
	if idx := findFantaPacket(pkts, "FL"); idx != -1 {
		t.Fatalf("browse click re-sent FL %v; arup stays advertised and FL is static", pkts[idx].args)
	}
	faIdx := findFantaPacket(pkts, "FA")
	if faIdx == -1 {
		t.Fatalf("browse click sent no FA; got %q", gmConn.String())
	}
	fa := pkts[faIdx]
	wantRows := append([]string{hubBackEntry}, h.AreaNames()...)
	if strings.Join(fa.args, "\x00") != strings.Join(wantRows, "\x00") {
		t.Fatalf("browse FA = %v, want %v", fa.args, wantRows)
	}
	assertARUPColumnsFollowFA(t, pkts, faIdx)
	// Back control row: no player count, blank status, FREE CM, blank lock.
	if got := pkts[faIdx+1].args[1]; got != "-1" {
		t.Fatalf("Back row player count = %q, want -1", got)
	}
	if got := pkts[faIdx+2].args[1]; got != "" {
		t.Fatalf("Back row status = %q, want blank", got)
	}
	if got := pkts[faIdx+3].args[1]; got != "FREE" {
		t.Fatalf("Back row CM = %q, want FREE", got)
	}
	if got := pkts[faIdx+4].args[1]; got != "" {
		t.Fatalf("Back row lock = %q, want blank", got)
	}
	// The real rooms behind the Back row carry their own values.
	if got := pkts[faIdx+1].args[2]; got != "1" {
		t.Fatalf("browse root row player count = %q, want 1", got)
	}
	if got := pkts[faIdx+1].args[3]; got != "1" {
		t.Fatalf("browse RP Room row player count = %q, want 1", got)
	}

	// Leaving the browse list restores the expanded view (gm stands in the
	// multi-room hub) together with its own ARUP columns.
	gmConn.buf.Reset()
	if !gm.handleHubListClick(hubBackEntry) {
		t.Fatal("back click was not consumed")
	}
	pkts = parseFantaPackets(gmConn.String())
	if idx := findFantaPacket(pkts, "FL"); idx != -1 {
		t.Fatalf("leaving the browser re-sent FL %v", pkts[idx].args)
	}
	faIdx = findFantaPacket(pkts, "FA")
	if faIdx == -1 {
		t.Fatalf("leaving the browser sent no FA; got %q", gmConn.String())
	}
	if len(pkts[faIdx].args) != 4 {
		t.Fatalf("expanded FA = %v, want 4 rows (Lobby, Root Room, RP Room, Extra Room)", pkts[faIdx].args)
	}
	assertARUPColumnsFollowFA(t, pkts, faIdx)
}

// TestARUPBroadcastsUseEachClientsView verifies that the four broadcast senders
// build their columns from each recipient's own FA view: a client outside the
// hub sees the collapsed list, a client inside sees the hub's rooms flat.
func TestARUPBroadcastsUseEachClientsView(t *testing.T) {
	gm, _, gmConn, targetConn, _, root, extra := hubTestSetup(t)
	cmdGM(gm, nil, "")
	h := hubForArea(root)
	cmdHubArea(gm, []string{"add", "RP Room"})

	var room *area.Area
	for _, a := range h.Areas() {
		if a.Name() == "RP Room" {
			room = a
		}
	}
	if room == nil {
		t.Fatal("RP Room missing")
	}
	root.SetStatus(area.StatusCasing)
	room.SetStatus(area.StatusRecess)
	extra.SetStatus(area.StatusPlayers)
	root.SetLock(area.LockLocked)

	gmConn.buf.Reset()
	targetConn.buf.Reset()
	sendStatusArup()

	gmPkts := parseFantaPackets(gmConn.String())
	targetPkts := parseFantaPackets(targetConn.String())

	// target is outside the hub: collapsed view -> 3 rows.
	ti := findLastARUP(targetPkts, "1")
	if ti == -1 {
		t.Fatalf("target got no status ARUP; got %q", targetConn.String())
	}
	targetData := targetPkts[ti].args[1:]
	if len(targetData) != 3 {
		t.Fatalf("collapsed status ARUP = %v, want 3 values (Lobby, expander, Extra Room)", targetData)
	}
	if targetData[1] != root.Status().String() {
		t.Fatalf("collapsed expander status = %q, want root status %q", targetData[1], root.Status().String())
	}

	// gm is inside the hub: expanded view -> 4 rows.
	gi := findLastARUP(gmPkts, "1")
	if gi == -1 {
		t.Fatalf("gm got no status ARUP; got %q", gmConn.String())
	}
	gmData := gmPkts[gi].args[1:]
	if len(gmData) != 4 {
		t.Fatalf("expanded status ARUP = %v, want 4 values (Lobby, Root Room, RP Room, Extra Room)", gmData)
	}
	if gmData[1] != root.Status().String() || gmData[2] != room.Status().String() || gmData[3] != extra.Status().String() {
		t.Fatalf("expanded status ARUP = %v, want [%q %q %q] at the hub rows",
			gmData, root.Status().String(), room.Status().String(), extra.Status().String())
	}

	// Lock column: the collapsed expander row mirrors the root's lock state.
	gmConn.buf.Reset()
	targetConn.buf.Reset()
	sendLockArup()
	targetPkts = parseFantaPackets(targetConn.String())
	ti = findLastARUP(targetPkts, "3")
	if ti == -1 || len(targetPkts[ti].args)-1 != 3 {
		t.Fatalf("collapsed lock ARUP missing or mis-sized: %q", targetConn.String())
	}
	if got, want := targetPkts[ti].args[2], areaLockDisplay(root).String(); got != want {
		t.Fatalf("collapsed expander lock = %q, want root lock %q", got, want)
	}
}

// TestJSONClientReceivesFAThenARUPsInOrder pins the JSON wire: a browser
// parses one JSON value per WebSocket message, so the batch is five separate
// frames, FA first and the four ARUP columns directly after it.
func TestJSONClientReceivesFAThenARUPsInOrder(t *testing.T) {
	gm, _, _, _, lobby, _, _ := hubTestSetup(t)
	cmdGM(gm, nil, "")
	cmdHubArea(gm, []string{"add", "RP Room"})

	jsonConn := &capturingConn{}
	jsonClient := &Client{conn: jsonConn, uid: 99, char: -1, ipid: "json-ip", area: lobby}
	jsonClient.jsonMode.Store(true)
	clients.AddClient(jsonClient)
	clients.RegisterUID(jsonClient)

	before := len(jsonConn.snapshot())
	sendAreaListToClient(jsonClient)
	frames := jsonConn.snapshot()[before:]
	if len(frames) < 5 {
		t.Fatalf("JSON client received %d frames after a view send (%v), want FA + four ARUPs", len(frames), frames)
	}

	headers := make([]string, 0, len(frames))
	for _, frame := range frames {
		var got map[string]any
		if err := json.Unmarshal([]byte(frame), &got); err != nil {
			t.Fatalf("JSON frame is not a JSON object: %q (%v)", frame, err)
		}
		h, _ := got["$header"].(string)
		headers = append(headers, h)
	}
	for i, want := range []string{"FA", "ARUP", "ARUP", "ARUP", "ARUP"} {
		if headers[i] != want {
			t.Fatalf("JSON frame %d header = %q, want %q; all headers: %v", i, headers[i], want, headers)
		}
	}

	var fa struct {
		Areas []string `json:"areas"`
	}
	if err := json.Unmarshal([]byte(frames[0]), &fa); err != nil {
		t.Fatalf("unmarshal FA: %v", err)
	}
	// jsonClient stands in Lobby, outside the hub: collapsed view, 3 rows.
	if len(fa.Areas) != 3 {
		t.Fatalf("collapsed FA areas = %v, want 3 rows", fa.Areas)
	}
	for i, wantType := range []string{"player_count", "status", "case_manager", "locked"} {
		var arup struct {
			UpdateType string `json:"update_type"`
			UpdateData []any  `json:"update_data"`
		}
		if err := json.Unmarshal([]byte(frames[1+i]), &arup); err != nil {
			t.Fatalf("unmarshal ARUP %d: %v", i, err)
		}
		if arup.UpdateType != wantType {
			t.Fatalf("JSON ARUP %d update_type = %q, want %q", i, arup.UpdateType, wantType)
		}
		if len(arup.UpdateData) != len(fa.Areas) {
			t.Fatalf("JSON ARUP %s has %d values for a %d-row FA list", wantType, len(arup.UpdateData), len(fa.Areas))
		}
	}
}

// TestTopologyChangeSendsFAWithARUPColumns covers the hub room add/remove
// broadcast path: a topology change republishes every client's view as an
// FA + four ARUP batch instead of a bare FA followed by global-order columns.
func TestTopologyChangeSendsFAWithARUPColumns(t *testing.T) {
	gm, _, _, targetConn, _, _, _ := hubTestSetup(t)
	cmdGM(gm, nil, "")

	targetConn.buf.Reset()
	cmdHubArea(gm, []string{"add", "RP Room"})

	pkts := parseFantaPackets(targetConn.String())
	faIdx := findFantaPacket(pkts, "FA")
	if faIdx == -1 {
		t.Fatalf("topology change sent no FA; got %q", targetConn.String())
	}
	if len(pkts[faIdx].args) != 3 {
		t.Fatalf("collapsed FA after topology change = %v, want 3 rows", pkts[faIdx].args)
	}
	assertARUPColumnsFollowFA(t, pkts, faIdx)
}

// TestHiddenCountsZeroHubRows covers /hub hide: the collapsed expander row and
// the expanded rooms all report 0 players instead of leaking the real count.
func TestHiddenCountsZeroHubRows(t *testing.T) {
	gm, _, gmConn, targetConn, lobby, root, extra := hubTestSetup(t)
	cmdGM(gm, nil, "")
	h := hubForArea(root)
	cmdHubArea(gm, []string{"add", "RP Room"})

	lobby.AddVisiblePlayer()
	root.AddVisiblePlayer()
	extra.AddVisiblePlayer()
	for _, a := range h.Areas() {
		if a.Name() == "RP Room" {
			a.AddVisiblePlayer()
		}
	}
	h.setHideCounts(true)

	gmConn.buf.Reset()
	targetConn.buf.Reset()
	sendPlayerArup()

	targetPkts := parseFantaPackets(targetConn.String())
	ti := findLastARUP(targetPkts, "0")
	if ti == -1 {
		t.Fatalf("target got no player-count ARUP; got %q", targetConn.String())
	}
	// Collapsed view: Lobby, expander, Extra Room.
	targetData := targetPkts[ti].args[1:]
	if len(targetData) != 3 {
		t.Fatalf("collapsed player-count ARUP = %v, want 3 values aligned to the collapsed FA", targetData)
	}
	if targetData[0] != "1" || targetData[1] != "0" || targetData[2] != "1" {
		t.Fatalf("collapsed player-count ARUP = %v, want [1 0 1] (Lobby, hidden hub, Extra Room)", targetData)
	}

	gmPkts := parseFantaPackets(gmConn.String())
	gi := findLastARUP(gmPkts, "0")
	if gi == -1 {
		t.Fatalf("gm got no player-count ARUP; got %q", gmConn.String())
	}
	// Expanded view: Lobby, Root Room, RP Room, Extra Room.
	gmData := gmPkts[gi].args[1:]
	if len(gmData) != 4 {
		t.Fatalf("expanded player-count ARUP = %v, want 4 values", gmData)
	}
	for i, want := range []string{"1", "0", "0", "1"} {
		if gmData[i] != want {
			t.Fatalf("expanded player-count ARUP[%d] = %q, want %q (all: %v)", i, gmData[i], want, gmData)
		}
	}
}

// TestCMCharacterChangeRefreshesCMColumn covers a CM changing character: the
// CM column renders CurrentCharacter(), so a character change must re-send the
// column or every area list keeps showing the old character name until an
// unrelated CM event triggers a CM ARUP.
func TestCMCharacterChangeRefreshesCMColumn(t *testing.T) {
	_, target, gmConn, _, lobby, _, _ := hubTestSetup(t)
	origChars := getCharacters()
	t.Cleanup(func() { setCharacters(origChars) })
	setCharacters([]string{"Ushiwakamaru", "Async"})

	target.ChangeCharacter(0)
	if got := target.CurrentCharacter(); got != "Ushiwakamaru" {
		t.Fatalf("setup: target character = %q, want Ushiwakamaru", got)
	}
	lobby.AddCM(target.Uid())

	gmConn.buf.Reset()
	target.ChangeCharacter(1)

	pkts := parseFantaPackets(gmConn.String())
	ti := findLastARUP(pkts, "2")
	if ti == -1 {
		t.Fatalf("CM changing character sent no CM ARUP; got %q", gmConn.String())
	}
	cm := pkts[ti].args[1:]
	if len(cm) != 3 {
		t.Fatalf("CM ARUP = %v, want 3 values (Lobby, Root Room, Extra Room)", cm)
	}
	if cm[0] != "Async (2)" {
		t.Fatalf("lobby CM cell = %q, want %q", cm[0], "Async (2)")
	}
}

// TestCharacterChangeWithoutCMDoesNotSendCMArup guards the gate: a character
// change by a client who is not shown in any CM cell must not trigger a CM
// ARUP broadcast, which would put a full ARUP fan-out on every CC.
func TestCharacterChangeWithoutCMDoesNotSendCMArup(t *testing.T) {
	_, target, gmConn, _, _, _, _ := hubTestSetup(t)
	origChars := getCharacters()
	t.Cleanup(func() { setCharacters(origChars) })
	setCharacters([]string{"Ushiwakamaru", "Async"})

	gmConn.buf.Reset()
	target.ChangeCharacter(0)
	target.ChangeCharacter(1)

	pkts := parseFantaPackets(gmConn.String())
	if ti := findLastARUP(pkts, "2"); ti != -1 {
		t.Fatalf("non-CM character change broadcast a CM ARUP: %v", pkts[ti].args)
	}
}

// TestHubGMCharacterChangeRefreshesCMColumn covers the other source of a CM
// cell: a hub GM standing in one of the hub's rooms. The root's CM entry is
// removed first so the GM is only shown through hubGMDisplays and the
// clientIsHubGM arm is what must trigger the broadcast.
func TestHubGMCharacterChangeRefreshesCMColumn(t *testing.T) {
	gm, _, _, targetConn, _, root, _ := hubTestSetup(t)
	origChars := getCharacters()
	t.Cleanup(func() { setCharacters(origChars) })
	setCharacters([]string{"Ushiwakamaru", "Async"})

	cmdGM(gm, nil, "")
	cmdHubArea(gm, []string{"add", "RP Room"})
	root.RemoveCM(gm.Uid())

	targetConn.buf.Reset()
	gm.ChangeCharacter(1)

	pkts := parseFantaPackets(targetConn.String())
	ti := findLastARUP(pkts, "2")
	if ti == -1 {
		t.Fatalf("hub GM changing character sent no CM ARUP; got %q", targetConn.String())
	}
	cm := pkts[ti].args[1:]
	if len(cm) != 3 {
		t.Fatalf("collapsed CM ARUP = %v, want 3 values (Lobby, hub expander, Extra Room)", cm)
	}
	if !strings.Contains(cm[1], "Async (1) [GM]") {
		t.Fatalf("collapsed hub CM cell = %q, want the GM's new character name", cm[1])
	}
}
