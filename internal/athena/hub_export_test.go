package athena

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"github.com/MangosArentLiterature/Athena/internal/area"
)

// hubRoomByName finds a room in h's room list by its (case-insensitive) name.
func hubRoomByName(t *testing.T, h *Hub, name string) *area.Area {
	t.Helper()
	for _, a := range h.Areas() {
		if strings.EqualFold(a.Name(), name) {
			return a
		}
	}
	t.Fatalf("room %q not found in hub %q", name, h.Name())
	return nil
}

// hubCodeForRawJSON wraps a raw JSON payload as a HUB1 code, the way a
// hand-built or third-party export would arrive.
func hubCodeForRawJSON(raw string) string {
	return hubExportPrefix + base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// A saved hub must come back with its evidence, evidence mode, motd, background,
// doc and description intact on every room, not just the text fields.
func TestHubExportImportPreservesRoomState(t *testing.T) {
	gm, _, _, _, lobby, root, _ := hubTestSetup(t)
	cmdGM(gm, nil, "")
	h := hubForArea(root)
	cmdHubArea(gm, []string{"add", "Evidence Room"})
	room := hubRoomByName(t, h, "Evidence Room")

	root.SetDoc("root doc")
	root.SetDescription("root description")
	root.SetMotd("root motd")
	root.SetEvidenceMode(area.EviAny)
	root.AddEvidence("Knife&A bloody knife&knife.png")

	room.SetBackground("gs4")
	room.SetDoc("room doc")
	room.SetDescription("room description")
	room.SetMotd("room motd")
	room.SetEvidenceMode(area.EviMods)
	room.AddEvidence("Gun&A smoking gun&gun.png")
	room.AddEvidence("Note&A handwritten note&note.png")

	code, err := exportHubCode(h)
	if err != nil {
		t.Fatalf("exportHubCode: %v", err)
	}

	collapseHub(h, "test collapse")
	gm.SetArea(lobby)
	cmdHub(gm, []string{"load", code}, "")

	hubs := hubListSnapshot()
	if len(hubs) != 1 {
		t.Fatalf("import did not create a hub (got %d)", len(hubs))
	}
	h2 := hubs[0]
	// The collapsed root area still holds the "Root Room" name, so the fresh
	// personal root gets another name; its state must still be the exported one.
	rootOut := h2.Root()
	roomOut := hubRoomByName(t, h2, "Evidence Room")

	if rootOut.Doc() != "root doc" || rootOut.Description() != "root description" {
		t.Fatalf("root text fields lost: doc=%q desc=%q", rootOut.Doc(), rootOut.Description())
	}
	if rootOut.Motd() != "root motd" {
		t.Fatalf("root motd lost: %q", rootOut.Motd())
	}
	if rootOut.EvidenceMode() != area.EviAny {
		t.Fatalf("root evidence mode lost: %v", rootOut.EvidenceMode())
	}
	if got := rootOut.Evidence(); len(got) != 1 || got[0] != "Knife&A bloody knife&knife.png" {
		t.Fatalf("root evidence lost: %v", got)
	}

	if roomOut.Background() != "gs4" || roomOut.Doc() != "room doc" || roomOut.Description() != "room description" {
		t.Fatalf("room text fields lost: bg=%q doc=%q desc=%q", roomOut.Background(), roomOut.Doc(), roomOut.Description())
	}
	if roomOut.Motd() != "room motd" {
		t.Fatalf("room motd lost: %q", roomOut.Motd())
	}
	if roomOut.EvidenceMode() != area.EviMods {
		t.Fatalf("room evidence mode lost: %v", roomOut.EvidenceMode())
	}
	ev := roomOut.Evidence()
	if len(ev) != 2 || ev[0] != "Gun&A smoking gun&gun.png" || ev[1] != "Note&A handwritten note&note.png" {
		t.Fatalf("room evidence lost or reordered: %v", ev)
	}
}

// An imported background name that /bg itself would refuse must not be applied.
func TestHubLoadIgnoresInvalidBackgroundName(t *testing.T) {
	gm, _, _, _, lobby, root, _ := hubTestSetup(t)
	cmdGM(gm, nil, "")
	h := hubForArea(root)

	bad := hubCodeForRawJSON(`{"v":1,"rooms":[{"name":"Root Room","bg":"bad#bg","doc":"d"}]}`)
	cmdHub(gm, []string{"load", bad}, "")
	if got := h.Root().Background(); got == "bad#bg" {
		t.Fatalf("invalid background name was applied: %q", got)
	}
	if h.Root().Doc() != "d" {
		t.Fatalf("doc next to an invalid bg was dropped: %q", h.Root().Doc())
	}

	good := hubCodeForRawJSON(`{"v":1,"rooms":[{"name":"Root Room","bg":"gs4"}]}`)
	cmdHub(gm, []string{"load", good}, "")
	if got := h.Root().Background(); got != "gs4" {
		t.Fatalf("valid background name was not applied: %q", got)
	}

	// The same validation must hold when the code creates a fresh personal hub.
	collapseHub(h, "test collapse")
	gm.SetArea(lobby)
	cmdHub(gm, []string{"load", bad}, "")
	hubs := hubListSnapshot()
	if len(hubs) != 1 {
		t.Fatalf("import did not create a hub (got %d)", len(hubs))
	}
	if got := hubs[0].Root().Background(); got == "bad#bg" {
		t.Fatalf("invalid background name was applied to the personal hub root: %q", got)
	}
}

// /hub import takes the JSON itself, not only the HUB1 code.
func TestParseHubExportAcceptsPastedJSON(t *testing.T) {
	const raw = `{"v":1,"name":"Movie Studio 3 Hub","rooms":[{"name":"Movie Studio 3","bg":"gs4"},{"name":"boo1","bg":"gs4"}]}`
	exp, err := parseHubExport(raw)
	if err != nil {
		t.Fatalf("pasted JSON rejected: %v", err)
	}
	if exp.V != 1 || exp.Name != "Movie Studio 3 Hub" || len(exp.Rooms) != 2 {
		t.Fatalf("pasted JSON misread: %+v", exp)
	}
	if exp.Rooms[0].Name != "Movie Studio 3" || exp.Rooms[0].Background != "gs4" {
		t.Fatalf("pasted JSON room misread: %+v", exp.Rooms[0])
	}

	for _, bad := range []string{
		`{"v":2,"rooms":[{"name":"x"}]}`,
		`{"v":1,"rooms":[]}`,
		`{"v":1}`,
		`{"v":1,"rooms":[{"name":"x"}]`,
	} {
		if _, err := parseHubExport(bad); err == nil {
			t.Fatalf("parseHubExport(%s) succeeded, want an error", bad)
		}
	}
}

// Codes exported before this format existed must keep loading.
func TestParseHubExportAcceptsLegacyHUB1(t *testing.T) {
	const legacy = "HUB1.eyJ2IjoxLCJuYW1lIjoiTW92aWUgU3R1ZGlvIDMgSHViIiwicm9vbXMiOlt7Im5hbWUiOiJNb3ZpZSBTdHVkaW8gMyIsImJnIjoiZ3M0In0seyJuYW1lIjoiYm9vMSIsImJnIjoiZ3M0In0seyJuYW1lIjoiYm9vMiIsImJnIjoiZ3M0In1dfQ"
	exp, err := parseHubExport(legacy)
	if err != nil {
		t.Fatalf("legacy code rejected: %v", err)
	}
	if exp.Name != "Movie Studio 3 Hub" || len(exp.Rooms) != 3 {
		t.Fatalf("legacy code misread: %+v", exp)
	}
	if exp.Rooms[2].Name != "boo2" || exp.Rooms[2].Background != "gs4" {
		t.Fatalf("legacy code room misread: %+v", exp.Rooms[2])
	}
}

// An evidence-heavy hub is exported as a gzip code (shorter than plain JSON)
// and comes back with every evidence entry intact.
func TestHubExportCodeGzipRoundTrip(t *testing.T) {
	gm, _, _, _, _, root, _ := hubTestSetup(t)
	cmdGM(gm, nil, "")
	h := hubForArea(root)
	for i := 0; i < 40; i++ {
		root.AddEvidence(fmt.Sprintf("Evidence %d&%s&evi%d.png", i, strings.Repeat("description text ", 8), i))
	}

	code, err := exportHubCode(h)
	if err != nil {
		t.Fatalf("exportHubCode: %v", err)
	}
	if len(code) > maxHubExportLen {
		t.Fatalf("code is %d bytes, cap is %d", len(code), maxHubExportLen)
	}
	raw, err := base64.RawURLEncoding.DecodeString(code[len(hubExportPrefix):])
	if err != nil {
		t.Fatalf("code is not base64url: %v", err)
	}
	if len(raw) < 2 || raw[0] != 0x1f || raw[1] != 0x8b {
		t.Fatal("expected the shorter gzip form to be chosen for an evidence-heavy hub")
	}

	exp, err := parseHubExport(code)
	if err != nil {
		t.Fatalf("gzip code rejected: %v", err)
	}
	if len(exp.Rooms) != 1 || len(exp.Rooms[0].Evidence) != 40 {
		t.Fatalf("gzip code lost evidence: rooms=%d evidence=%d", len(exp.Rooms), len(exp.Rooms[0].Evidence))
	}
	if exp.Rooms[0].Evidence[7].Name != "Evidence 7" || exp.Rooms[0].Evidence[7].Image != "evi7.png" {
		t.Fatalf("gzip code evidence misread: %+v", exp.Rooms[0].Evidence[7])
	}
}

// A small gzip code must not be able to unpack past the JSON cap.
func TestParseHubExportRejectsGzipBomb(t *testing.T) {
	huge := `{"v":1,"rooms":[{"name":"x","doc":"` + strings.Repeat("a", maxHubExportJSON+16) + `"}]}`
	gz, ok := gzipHubJSON([]byte(huge))
	if !ok {
		t.Fatal("gzipHubJSON failed")
	}
	code := hubExportPrefix + base64.RawURLEncoding.EncodeToString(gz)
	if len(code) > maxHubExportLen {
		t.Fatalf("test setup: bomb code too large: %d bytes", len(code))
	}
	_, err := parseHubExport(code)
	if err == nil {
		t.Fatal("a gzip code that unpacks past the JSON cap was accepted")
	}
	if !strings.Contains(err.Error(), "unpacks") {
		t.Fatalf("unexpected bomb error: %v", err)
	}
}

// Codes and JSON over the caps are refused with a clear message, not truncated.
func TestHubExportCaps(t *testing.T) {
	overCode := hubExportPrefix + strings.Repeat("A", maxHubExportLen)
	if _, err := parseHubExport(overCode); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("over-long code: got %v", err)
	}

	gm, _, _, _, _, root, _ := hubTestSetup(t)
	cmdGM(gm, nil, "")
	h := hubForArea(root)
	root.SetDoc(strings.Repeat("a", maxHubExportJSON))
	if _, err := exportHubJSON(h); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("over-size export JSON: got %v", err)
	}

	for _, bad := range []string{"", "garbage", "HUB1.!!!", "not a link"} {
		if _, err := parseHubExport(bad); err == nil {
			t.Fatalf("parseHubExport(%q) succeeded, want an error", bad)
		}
	}
}

// Link detection: full URLs and bare host/path pastes normalize to https.
func TestHubImportLinkShapes(t *testing.T) {
	if !looksLikeHubLink("https://cdn.discordapp.com/attachments/1/2/hub.json") {
		t.Fatal("https URL not detected as a link")
	}
	if !looksLikeHubLink("cdn.discordapp.com/attachments/1/2/hub.json") {
		t.Fatal("bare host/path not detected as a link")
	}
	if looksLikeHubLink(`{"v":1}`) {
		t.Fatal("JSON must not be mistaken for a link")
	}
	// A code is routed to the code parser even though it contains a dot.
	if _, _, err := resolveHubImport("HUB1.eyJ2Ijox"); err == nil || !strings.Contains(err.Error(), "damaged or incomplete") {
		t.Fatalf("a HUB1 code was not routed to the code parser: %v", err)
	}
	if got := normalizeHubLink("cdn.discordapp.com/x.json"); got != "https://cdn.discordapp.com/x.json" {
		t.Fatalf("normalizeHubLink = %q", got)
	}
	if got := normalizeHubLink("http://host/x.json"); got != "http://host/x.json" {
		t.Fatalf("normalizeHubLink changed an http link: %q", got)
	}
}

// /hub import (and /hub load) accept the JSON form, bare JSON, and the code.
func TestHubImportAcceptsJSONAndBareShowsSteps(t *testing.T) {
	gm, _, gmConn, _, _, root, _ := hubTestSetup(t)
	cmdGM(gm, nil, "")
	h := hubForArea(root)

	gmConn.buf.Reset()
	cmdHub(gm, []string{"import"}, "")
	out := gmConn.String()
	for _, want := range []string{"/hub save link", "Discord", "Catbox", "/hub import", "HUB1."} {
		if !strings.Contains(out, want) {
			t.Fatalf("bare /hub import guide is missing %q: %q", want, out)
		}
	}

	raw := `{"v":1,"name":"JSON Hub","rooms":[{"name":"Root Room","bg":"gs4","motd":"hi","evi_mode":"any","evidence":[{"name":"Note","description":"A note","image":"note.png"}]}]}`
	// /hub import is typed in OOC, where the args come back space-joined.
	args := append([]string{"import"}, strings.Split(raw, " ")...)
	gmConn.buf.Reset()
	cmdHub(gm, args, "")
	if !strings.Contains(gmConn.String(), "Hub config loaded into") {
		t.Fatalf("JSON import did not load: %q", gmConn.String())
	}
	if h.Name() != "JSON Hub" {
		t.Fatalf("hub name from JSON = %q", h.Name())
	}
	if got := h.Root().Evidence(); len(got) != 1 || got[0] != "Note&A note&note.png" {
		t.Fatalf("evidence from JSON = %v", got)
	}
	if h.Root().Motd() != "hi" || h.Root().Background() != "gs4" {
		t.Fatalf("room state from JSON: motd=%q bg=%q", h.Root().Motd(), h.Root().Background())
	}
}

// /help hub and /help hubs carry the export/import walkthrough, and the GM
// guide keeps its own header.
func TestHelpHubExplainsExportAndImport(t *testing.T) {
	initCommands()
	gm, _, gmConn, _, _, _, _ := hubTestSetup(t)
	cmdGM(gm, nil, "")

	for _, arg := range []string{"hub", "hubs", "gm"} {
		gmConn.buf.Reset()
		ParseCommand(gm, "help", []string{arg})
		out := gmConn.String()
		for _, want := range []string{"Sharing a hub", "/hub save link", "/hub save json", "Discord", "Catbox", "/hub import"} {
			if !strings.Contains(out, want) {
				t.Fatalf("/help %s is missing %q: %q", arg, want, out)
			}
		}
	}
}
