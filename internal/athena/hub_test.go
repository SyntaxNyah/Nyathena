package athena

import (
	"strings"
	"testing"

	"github.com/MangosArentLiterature/Athena/internal/area"
	"github.com/MangosArentLiterature/Athena/internal/permissions"
	"github.com/MangosArentLiterature/Athena/internal/settings"
)

// resetHubRegistry clears the hub registry and its published snapshot.
func resetHubRegistry() {
	hubMu.Lock()
	hubList = nil
	hubNextID = 0
	publishHubAreaIndexLocked()
	hubMu.Unlock()
}

// hubTestSetup builds a three-area world (lobby = area 0, hub root, extra room)
// with the hub system enabled, a GM client in the root and a target in the
// lobby.
func hubTestSetup(t *testing.T) (gm, target *Client, gmConn, targetConn *captureConn, lobby, root, extra *area.Area) {
	t.Helper()
	newTestClients(t)

	origCfg := config
	conf := settings.DefaultConfig()
	conf.EnableHub = true
	conf.GMGraceSeconds = 0
	config = conf
	origAreas := areaList()
	t.Cleanup(func() {
		config = origCfg
		setAreaList(origAreas)
		resetHubRegistry()
	})
	resetHubRegistry()

	lobby = area.NewArea(area.AreaData{Name: "Lobby"}, 2, 10, area.EviCMs)
	root = area.NewArea(area.AreaData{Name: "Root Room", Allow_cms: true}, 2, 10, area.EviCMs)
	extra = area.NewArea(area.AreaData{Name: "Extra Room"}, 2, 10, area.EviCMs)
	setAreaList([]*area.Area{lobby, root, extra})

	gmConn = &captureConn{}
	targetConn = &captureConn{}
	gm = &Client{conn: gmConn, uid: 1, ipid: "gm-ip", area: root, char: -1}
	target = &Client{conn: targetConn, uid: 2, ipid: "target-ip", area: lobby, char: -1}
	for _, c := range []*Client{gm, target} {
		clients.AddClient(c)
		clients.RegisterUID(c)
	}
	return
}

func TestHubClaimCreatesHubAndGM(t *testing.T) {
	gm, _, gmConn, _, _, root, _ := hubTestSetup(t)

	cmdGM(gm, nil, "")

	h := hubForArea(root)
	if h == nil {
		t.Fatal("/gm did not turn the area into a hub")
	}
	if !h.isGM(gm.Ipid()) {
		t.Fatal("the claimer is not the hub GM")
	}
	if !strings.Contains(gmConn.String(), "You are now the GM") {
		t.Fatalf("expected a GM confirmation; got %q", gmConn.String())
	}
	if h.AreaCount() != 1 {
		t.Fatalf("a freshly claimed hub should only have its root, got %d rooms", h.AreaCount())
	}
}

func TestHubAreaAddMakesPunishmentFreeAndExpandable(t *testing.T) {
	gm, _, gmConn, _, _, root, _ := hubTestSetup(t)
	cmdGM(gm, nil, "")
	h := hubForArea(root)

	cmdHubArea(gm, []string{"add", "RP Room"})

	if h.AreaCount() != 2 {
		t.Fatalf("expected 2 rooms after /hub area add, got %d", h.AreaCount())
	}
	var created *area.Area
	for _, a := range h.Areas() {
		if a.Name() == "RP Room" {
			created = a
		}
	}
	if created == nil {
		t.Fatal("new room is not registered in the hub")
	}
	if hubForArea(created) != h {
		t.Fatal("area→hub lookup does not resolve the new room")
	}
	if !punishmentSafeArea(created) {
		t.Fatal("hub rooms must be punishment-free")
	}
	if !strings.Contains(gmConn.String(), "Added room") {
		t.Fatalf("expected an add confirmation; got %q", gmConn.String())
	}
	view := strings.Join(buildAreaView(areaList(), hubListSnapshot(), areaViewKey{}).names, "\n")
	if !strings.Contains(view, "🌍[H") {
		t.Fatalf("expected a collapsed hub entry, got %q", view)
	}
	if strings.Contains(view, "RP Room") {
		t.Fatalf("added room should be hidden behind the expander, got %q", view)
	}
	viewIn := strings.Join(buildAreaView(areaList(), hubListSnapshot(), areaViewKey{hubID: h.ID()}).names, "\n")
	if !strings.Contains(viewIn, "RP Room") {
		t.Fatalf("expanded view is missing the added room: %q", viewIn)
	}
}

func TestHubMusicReplaceSendsFM(t *testing.T) {
	gm, _, gmConn, _, _, root, _ := hubTestSetup(t)
	cmdGM(gm, nil, "")
	h := hubForArea(root)

	cmdHubMusic(gm, []string{"add", "hub-theme.opus"})
	if got := h.MusicEntries(); len(got) != 1 || got[0] != "hub-theme.opus" {
		t.Fatalf("hub music list = %v", got)
	}
	cmdToggleReplaceMusic(gm, []string{"on"}, "")
	if !h.replaceMusicEnabled() {
		t.Fatal("replace mode did not turn on")
	}
	if !strings.Contains(strings.Join(musicListForClient(gm), "\n"), "hub-theme.opus") {
		t.Fatal("client music list does not contain the hub track")
	}
	if !strings.Contains(gmConn.String(), "FM#") {
		t.Fatalf("expected an FM packet after the music toggle; got %q", gmConn.String())
	}
}

func TestHubMoveIsStrictlyInsideTheHub(t *testing.T) {
	gm, target, gmConn, _, lobby, root, extra := hubTestSetup(t)
	cmdGM(gm, nil, "")
	h := hubForArea(root)
	cmdHubArea(gm, []string{"add", "RP Room"})
	var rpRoom *area.Area
	for _, a := range h.Areas() {
		if a.Name() == "RP Room" {
			rpRoom = a
		}
	}
	if rpRoom == nil {
		t.Fatal("RP Room missing")
	}

	cmdHubMove(gm, []string{"2", "RP Room"})
	if target.Area() != lobby {
		t.Fatal("outside target was moved by /hub move")
	}
	if !strings.Contains(gmConn.String(), "not in one of this hub's areas") {
		t.Fatalf("expected the strict refusal; got %q", gmConn.String())
	}

	target.SetArea(root)
	cmdHubMove(gm, []string{"2", "RP Room"})
	if target.Area() != rpRoom {
		t.Fatalf("in-hub target did not move; in %v", target.Area().Name())
	}

	gmConn.buf.Reset()
	cmdHubMove(gm, []string{"2", extra.Name()})
	if !strings.Contains(gmConn.String(), "not one of this hub's areas") {
		t.Fatalf("expected the destination refusal; got %q", gmConn.String())
	}
}

func TestHubCollapseDeletesAddedRoomsAndClearsImmunity(t *testing.T) {
	gm, target, _, _, _, root, _ := hubTestSetup(t)
	cmdGM(gm, nil, "")
	h := hubForArea(root)
	cmdHubArea(gm, []string{"add", "Temporary Room"})
	var temp *area.Area
	for _, a := range h.Areas() {
		if a.Name() == "Temporary Room" {
			temp = a
		}
	}
	if temp == nil {
		t.Fatal("Temporary Room missing")
	}
	target.SetArea(temp)

	collapseHub(h, "test collapse")

	if hubForArea(root) != nil {
		t.Fatal("hub survived its collapse")
	}
	if hubForArea(temp) != nil {
		t.Fatal("deleted room still resolves to a hub")
	}
	found := false
	for _, a := range areaList() {
		if a == temp {
			found = true
		}
	}
	if found {
		t.Fatal("added room is still in the server area list")
	}
	if target.Area() != root {
		t.Fatalf("occupant was not moved to the hub root; in %v", target.Area().Name())
	}
	if punishmentSafeArea(root) {
		t.Fatal("root area is still punishment-free after the collapse")
	}
}

func TestDocKeepsFullTextAndAreaDescAllowsCM(t *testing.T) {
	newTestClients(t)
	a := makeTestArea("Doc Room")
	origAreas := areaList()
	setAreaList([]*area.Area{a})
	t.Cleanup(func() { setAreaList(origAreas) })

	cm := &Client{conn: &captureConn{}, uid: 1, ipid: "doc-cm", area: a, char: -1}
	clients.AddClient(cm)
	clients.RegisterUID(cm)
	a.AddCM(cm.Uid())

	cmdDoc(cm, []string{"the", "whole", "doc", "text"}, "")
	if got := a.Doc(); got != "the whole doc text" {
		t.Fatalf("/doc stored %q, want the whole text", got)
	}

	cmdAreaDesc(cm, []string{"full", "description"}, "")
	if got := a.Description(); got != "full description" {
		t.Fatalf("/areadesc stored %q — an area CM should be allowed", got)
	}
}

func TestPersonalHubCreatesAndDeletesItsRoot(t *testing.T) {
	gm, target, _, _, lobby, _, _ := hubTestSetup(t)

	cmdGM(gm, []string{"new", "Private Room"}, "")

	hubs := hubListSnapshot()
	if len(hubs) != 1 {
		t.Fatalf("expected exactly one hub, got %d", len(hubs))
	}
	h := hubs[0]
	root := h.Root()
	if root == nil || root.Name() != "Private Room" {
		t.Fatalf("personal hub root = %v", root)
	}
	if !h.rootEphemeral {
		t.Fatal("/gm new should create an ephemeral root")
	}
	if gm.Area() != root {
		t.Fatal("GM was not moved into their personal room")
	}
	if hubForArea(root) != h {
		t.Fatal("personal room is not registered as the hub root")
	}

	target.SetArea(root)
	addToBuffer(target, "IC", "secret evidence", false)

	collapseHub(h, "test collapse")

	if hubForArea(root) != nil {
		t.Fatal("personal hub survived its collapse")
	}
	for _, a := range areaList() {
		if a == root {
			t.Fatal("personal hub root still exists as an area")
		}
	}
	if gm.Area() != lobby {
		t.Fatalf("GM was not moved to the fallback area; in %v", gm.Area().Name())
	}
	if !strings.Contains(strings.Join(lobby.Buffer(), "\n"), "secret evidence") {
		t.Fatal("personal hub log evidence was not carried into the fallback area")
	}
}

func TestHubExportImportRoundTrip(t *testing.T) {
	gm, _, _, _, lobby, root, _ := hubTestSetup(t)
	cmdGM(gm, nil, "")
	h := hubForArea(root)
	cmdHubArea(gm, []string{"add", "Room A"})
	cmdHubMusic(gm, []string{"add", "theme.opus"})
	h.setDescription("my saved hub")
	h.setHideCounts(true)

	code, err := exportHubCode(h)
	if err != nil {
		t.Fatalf("exportHubCode: %v", err)
	}
	if !strings.HasPrefix(code, hubExportPrefix) {
		t.Fatalf("unexpected code prefix: %q", code)
	}

	collapseHub(h, "test collapse")
	gm.SetArea(lobby)

	cmdHub(gm, []string{"load", code}, "")

	hubs := hubListSnapshot()
	if len(hubs) != 1 {
		t.Fatalf("import did not create a hub (got %d)", len(hubs))
	}
	h2 := hubs[0]
	if h2.Name() != "Root Room Hub" {
		t.Fatalf("imported hub name = %q", h2.Name())
	}
	if h2.AreaCount() != 2 {
		t.Fatalf("imported hub has %d rooms, want 2", h2.AreaCount())
	}
	if !h2.HideCounts() {
		t.Fatal("imported hub lost hide-counts")
	}
	if h2.Description() != "my saved hub" {
		t.Fatalf("imported hub description = %q", h2.Description())
	}
	music := strings.Join(h2.MusicEntries(), "\n")
	if !strings.Contains(music, "theme.opus") {
		t.Fatalf("imported hub lost its music: %q", music)
	}
	if !h2.isGM(gm.Ipid()) {
		t.Fatal("loader is not the GM of the imported hub")
	}
}

func TestOneHubPerIPIDAndGMInMiniAreas(t *testing.T) {
	gm, _, gmConn, _, _, root, extra := hubTestSetup(t)

	cmdGM(gm, nil, "")
	h := hubForArea(root)
	if h == nil {
		t.Fatal("initial /gm did not create a hub")
	}
	cmdHubArea(gm, []string{"add", "Mini Room"})
	var mini *area.Area
	for _, a := range h.Areas() {
		if a.Name() == "Mini Room" {
			mini = a
		}
	}
	if mini == nil {
		t.Fatal("mini area missing")
	}

	// The same IPID cannot claim a second hub in another area. Walking out of
	// the hub must NOT drop the GM role (that was the /gm-new bombing bug).
	extra.SetCMsAllowed(true)
	if !gm.ChangeArea(extra) {
		t.Fatal("GM could not leave the hub for the extra area")
	}
	if !h.isGM(gm.Ipid()) {
		t.Fatal("leaving the hub dropped GM ownership")
	}

	// The screenshot bug: walking out and running /gm new must not mint a second
	// personal hub for the same IPID.
	gmConn.buf.Reset()
	cmdGM(gm, []string{"new", "Second Room"}, "")
	if len(hubListSnapshot()) != 1 {
		t.Fatalf(" /gm new after leaving created another hub; got %d", len(hubListSnapshot()))
	}
	for _, other := range hubListSnapshot() {
		for _, a := range other.Areas() {
			if a.Name() == "Second Room" {
				t.Fatal("/gm new created a second personal room for the same IPID")
			}
		}
	}
	if !strings.Contains(gmConn.String(), "already a GM") {
		t.Fatalf("expected the one-hub refusal from /gm new; got %q", gmConn.String())
	}

	gmConn.buf.Reset()
	cmdGM(gm, nil, "")
	if hubForArea(extra) != nil {
		t.Fatal("the same IPID claimed a second hub in another area")
	}
	if len(hubListSnapshot()) != 1 {
		t.Fatalf("expected exactly one hub, got %d", len(hubListSnapshot()))
	}
	if !strings.Contains(gmConn.String(), "already a GM") {
		t.Fatalf("expected the one-hub-per-IPID refusal; got %q", gmConn.String())
	}

	// Inside their own hub's mini-area they are already GM: /gm reports the hub
	// rather than creating another one.
	if !gm.ChangeArea(mini) {
		t.Fatal("GM could not return to their mini-area")
	}
	gmConn.buf.Reset()
	cmdGM(gm, nil, "")
	if len(hubListSnapshot()) != 1 {
		t.Fatalf("a /gm in a mini-area created a second hub; got %d", len(hubListSnapshot()))
	}
	if !clientIsHubGM(gm) {
		t.Fatal("GM status does not extend to the mini-area")
	}
	if !gm.HasCMPermission() {
		t.Fatal("a hub GM should have CM authority inside the mini-area")
	}
	if !strings.Contains(gmConn.String(), "already a GM") {
		t.Fatalf("expected the already-GM report in the mini-area; got %q", gmConn.String())
	}

	// All clients sharing the IPID are GM; none of them can claim a new hub.
	alt := &Client{conn: &captureConn{}, uid: 3, ipid: gm.Ipid(), area: mini, char: -1}
	clients.AddClient(alt)
	clients.RegisterUID(alt)
	if !clientIsHubGM(alt) {
		t.Fatal("a second client of the same IPID is not GM of the shared hub")
	}
	cmdGM(alt, nil, "")
	if len(hubListSnapshot()) != 1 {
		t.Fatalf("a second client of the same IPID claimed another hub; got %d", len(hubListSnapshot()))
	}

	// Disconnecting one client while another shares the IPID keeps the GM role.
	config.GMGraceSeconds = 3600 // keep a collapse timer from firing during the test
	hubHandleClientDisconnected(gm)
	if !h.isGM(gm.Ipid()) {
		t.Fatal("disconnecting one shared-IPID client dropped GM ownership")
	}

	// With no client of that IPID left online, the GM role is released and the
	// collapse countdown starts.
	clients.RemoveClient(alt)
	hubHandleClientDisconnected(gm)
	if h.isGM(gm.Ipid()) {
		t.Fatal("GM ownership survived the last client of the IPID disconnecting")
	}
	if h.GMCount() != 0 {
		t.Fatalf("hub still has %d GMs after the IPID went offline", h.GMCount())
	}
}

func TestGMCanStepDownAfterLeavingHub(t *testing.T) {
	gm, _, gmConn, _, _, root, extra := hubTestSetup(t)
	config.GMGraceSeconds = 3600 // keep the abandoned hub around during the test

	cmdGM(gm, nil, "")
	h := hubForArea(root)
	if h == nil {
		t.Fatal("initial /gm did not create a hub")
	}
	extra.SetCMsAllowed(true)
	if !gm.ChangeArea(extra) {
		t.Fatal("GM could not leave the hub")
	}

	gmConn.buf.Reset()
	cmdUngm(gm, nil, "")
	if h.isGM(gm.Ipid()) {
		t.Fatal("/ungm from outside the hub did not release GM ownership")
	}

	// Once explicitly released, the same IPID can claim a different hub.
	cmdGM(gm, nil, "")
	if hubForArea(extra) == nil {
		t.Fatal("GM could not claim a new hub after stepping down")
	}
}

func TestGMReleasedAfterLeavingHubPresenceGrace(t *testing.T) {
	gm, _, _, _, _, root, extra := hubTestSetup(t)
	config.GMGraceSeconds = 3600 // the collapse after release is not under test
	if got := hubGMLeaveGraceSeconds(); got != 60 {
		t.Fatalf("default hub_gm_leave_grace_seconds = %d, want 60", got)
	}

	cmdGM(gm, nil, "")
	h := hubForArea(root)
	if h == nil {
		t.Fatal("setup failed: no hub")
	}
	cmdHubArea(gm, []string{"add", "Presence Room"})
	var mini *area.Area
	for _, a := range h.Areas() {
		if a.Name() == "Presence Room" {
			mini = a
		}
	}
	if mini == nil {
		t.Fatal("Presence Room missing")
	}
	extra.SetCMsAllowed(true)

	pending := func() (uint64, bool) {
		h.mu.Lock()
		defer h.mu.Unlock()
		e := h.awayTimers[gm.Ipid()]
		if e == nil {
			return 0, false
		}
		return e.gen, true
	}

	// Leaving all hub rooms arms the presence timer.
	if !gm.ChangeArea(extra) {
		t.Fatal("GM could not leave the hub")
	}
	if _, ok := pending(); !ok {
		t.Fatal("leaving the hub did not arm the presence timer")
	}

	// Returning to any hub room cancels it.
	if !gm.ChangeArea(mini) {
		t.Fatal("GM could not return to the hub")
	}
	if _, ok := pending(); ok {
		t.Fatal("returning to a hub room did not cancel the presence timer")
	}

	// Another client of the same IPID still inside means the GM is not away.
	alt := &Client{conn: &captureConn{}, uid: 3, ipid: gm.Ipid(), area: mini, char: -1}
	clients.AddClient(alt)
	clients.RegisterUID(alt)
	if !gm.ChangeArea(extra) {
		t.Fatal("GM could not leave while a second client stayed inside")
	}
	if _, ok := pending(); ok {
		t.Fatal("presence timer armed even though another client remained inside")
	}

	// When that last client also leaves, the timer arms; expiry releases the GM.
	if !alt.ChangeArea(extra) {
		t.Fatal("second client could not leave the hub")
	}
	gen, ok := pending()
	if !ok {
		t.Fatal("the last client leaving the hub did not arm the presence timer")
	}
	hubGMAwayExpired(h, gm.Ipid(), gen)
	if h.isGM(gm.Ipid()) {
		t.Fatal("GM ownership survived the presence grace")
	}
	if h.GMCount() != 0 {
		t.Fatalf("hub still has %d GMs after the presence grace", h.GMCount())
	}
	if _, ok := pending(); ok {
		t.Fatal("presence timer entry survived the release")
	}
}

func TestModeratorAlsoLimitedToOneHub(t *testing.T) {
	gm, _, gmConn, _, _, root, extra := hubTestSetup(t)
	gm.SetPerms(permissions.PermissionField["BAN"])

	cmdGM(gm, nil, "")
	if hubForArea(root) == nil {
		t.Fatal("moderator could not claim the first hub")
	}

	extra.SetCMsAllowed(true)
	if !gm.ChangeArea(extra) {
		t.Fatal("moderator could not move to the extra area")
	}
	gmConn.buf.Reset()
	cmdGM(gm, nil, "")
	if hubForArea(extra) != nil {
		t.Fatal("a moderator claimed a second hub")
	}
	if !strings.Contains(gmConn.String(), "already a GM") {
		t.Fatalf("expected the one-hub refusal for a moderator; got %q", gmConn.String())
	}
}

func TestModeratorCanDemoteGMRemotely(t *testing.T) {
	gm, mod, _, modConn, lobby, root, _ := hubTestSetup(t)
	config.GMGraceSeconds = 3600 // keep the pending collapse from firing mid-test

	cmdGM(gm, nil, "")
	h := hubForArea(root)
	if h == nil || !h.isGM(gm.Ipid()) {
		t.Fatal("setup failed: GM did not claim the hub")
	}
	if !root.HasCM(gm.Uid()) {
		t.Fatal("claiming a hub should have made the GM a CM of the root")
	}

	// The moderator is in the lobby, not the hub, and demotes by UID via the
	// /hub demote alias.
	mod.SetPerms(permissions.PermissionField["BAN"])
	mod.SetArea(lobby)
	modConn.buf.Reset()
	cmdHub(mod, []string{"demote", "1"}, "")

	if h.isGM(gm.Ipid()) {
		t.Fatal("remote /hub demote did not remove the GM")
	}
	if h.GMCount() != 0 {
		t.Fatalf("hub still has %d GMs after demotion", h.GMCount())
	}
	if root.HasCM(gm.Uid()) {
		t.Fatal("demoted GM kept their CM rights in the hub root")
	}
	if !strings.Contains(modConn.String(), "Demoted 1 GM(s).") {
		t.Fatalf("expected a demotion confirmation; got %q", modConn.String())
	}
}

func TestGMRefusedWhenAreaHasCM(t *testing.T) {
	newTestClients(t)

	origCfg := config
	conf := settings.DefaultConfig()
	conf.EnableHub = true
	config = conf
	origAreas := areaList()
	t.Cleanup(func() {
		config = origCfg
		setAreaList(origAreas)
		resetHubRegistry()
	})
	resetHubRegistry()

	lobby := area.NewArea(area.AreaData{Name: "Lobby"}, 2, 10, area.EviCMs)
	room := area.NewArea(area.AreaData{Name: "CM Room", Allow_cms: true}, 2, 10, area.EviCMs)
	setAreaList([]*area.Area{lobby, room})

	conn := &captureConn{}
	ownerConn := &captureConn{}
	visitor := &Client{conn: conn, uid: 1, ipid: "visitor-ip", area: room, char: -1}
	owner := &Client{conn: ownerConn, uid: 2, ipid: "owner-ip", area: room, char: -1}
	for _, c := range []*Client{visitor, owner} {
		clients.AddClient(c)
		clients.RegisterUID(c)
	}
	room.AddCM(owner.Uid())

	// A visitor cannot take a room that already has a CM.
	cmdGM(visitor, nil, "")
	if hubForArea(room) != nil {
		t.Fatal("a visitor claimed a room that already had a CM")
	}
	if !strings.Contains(conn.String(), "already run by a CM") {
		t.Fatalf("expected the CM-owns-this-room refusal; got %q", conn.String())
	}

	// The room's own CM can claim it.
	cmdGM(owner, nil, "")
	if hubForArea(room) == nil {
		t.Fatalf("the room's CM could not claim their own room; got %q", ownerConn.String())
	}
}

func TestOnlyNoCMAreasCannotBeClaimed(t *testing.T) {
	newTestClients(t)

	origCfg := config
	conf := settings.DefaultConfig()
	conf.EnableHub = true
	config = conf
	origAreas := areaList()
	t.Cleanup(func() {
		config = origCfg
		setAreaList(origAreas)
		resetHubRegistry()
	})
	resetHubRegistry()

	lobby := area.NewArea(area.AreaData{Name: "Lobby"}, 2, 10, area.EviCMs)
	safe := area.NewArea(area.AreaData{Name: "Safe Room", Allow_cms: true}, 2, 10, area.EviCMs)
	locked := area.NewArea(area.AreaData{Name: "Locked Room", Allow_cms: true}, 2, 10, area.EviCMs)
	noCMs := area.NewArea(area.AreaData{Name: "No CM Room"}, 2, 10, area.EviCMs)
	setAreaList([]*area.Area{lobby, safe, locked, noCMs})
	safe.SetPunishmentSafe(true)
	locked.SetAdminLocked(true)

	conn := &captureConn{}
	// A moderator so anti-hoarding does not block the second claim.
	gm := &Client{conn: conn, uid: 1, ipid: "gm-ip", area: safe, char: -1, perms: permissions.PermissionField["ADMIN"]}
	clients.AddClient(gm)
	clients.RegisterUID(gm)

	// A punishment-safe room is not protected from /gm.
	cmdGM(gm, nil, "")
	h := hubForArea(safe)
	if h == nil {
		t.Fatalf("punishment-safe area did not become a hub; got %q", conn.String())
	}
	if strings.Contains(conn.String(), "punishment-safe") {
		t.Fatalf("punishment-safe area was refused: %q", conn.String())
	}
	collapseHub(h, "test")

	// An admin-locked room that allows CMs is not protected either.
	conn.buf.Reset()
	gm.SetArea(locked)
	cmdGM(gm, nil, "")
	h = hubForArea(locked)
	if h == nil {
		t.Fatalf("admin-locked area did not become a hub; got %q", conn.String())
	}
	collapseHub(h, "test")

	// Only the CM rule blocks a claim.
	conn.buf.Reset()
	gm.SetArea(noCMs)
	cmdGM(gm, nil, "")
	if hubForArea(noCMs) != nil {
		t.Fatal("an area that disallows CMs became a hub")
	}
	if !strings.Contains(conn.String(), "does not allow CMs") {
		t.Fatalf("expected the no-CM refusal; got %q", conn.String())
	}
}

func TestHubRoomActivityLogsToRootAndSurvivesCollapse(t *testing.T) {
	gm, target, _, _, _, root, _ := hubTestSetup(t)
	cmdGM(gm, nil, "")
	h := hubForArea(root)
	cmdHubArea(gm, []string{"add", "Log Room"})
	var room *area.Area
	for _, a := range h.Areas() {
		if a.Name() == "Log Room" {
			room = a
		}
	}
	if room == nil {
		t.Fatal("Log Room missing")
	}
	target.SetArea(room)

	addToBuffer(target, "IC", "evidence line", false)

	buf := strings.Join(root.Buffer(), "\n")
	if !strings.Contains(buf, "evidence line") {
		t.Fatalf("activity in a hub room did not reach the root buffer: %q", buf)
	}
	if !strings.Contains(buf, "[hub room: Log Room]") {
		t.Fatalf("root log line lost the room attribution: %q", buf)
	}
	if got := room.Buffer(); len(got) != 0 {
		t.Fatalf("hub room kept its own buffer instead of logging to the root: %v", got)
	}

	collapseHub(h, "test collapse")

	buf = strings.Join(root.Buffer(), "\n")
	if !strings.Contains(buf, "evidence line") {
		t.Fatalf("collapsing the hub deleted the logged evidence: %q", buf)
	}
}

func TestHubBrowserSwapsAreaList(t *testing.T) {
	gm, _, gmConn, _, _, root, _ := hubTestSetup(t)
	cmdGM(gm, nil, "")
	h := hubForArea(root)
	cmdHubArea(gm, []string{"add", "Browser Room"})

	gmConn.buf.Reset()
	if !gm.handleHubListClick(hubExpandEntry(h)) {
		t.Fatal("expander click was not consumed")
	}
	if gm.HubBrowseHubID() != h.ID() {
		t.Fatalf("browse state = %d, want hub %d", gm.HubBrowseHubID(), h.ID())
	}
	out := gmConn.String()
	if !strings.Contains(out, "FA#") || !strings.Contains(out, "Browser Room") {
		t.Fatalf("browser list missing the room: %q", out)
	}
	pkts := parseFantaPackets(out)
	if idx := findFantaPacket(pkts, "FL"); idx != -1 {
		t.Fatalf("browse view must not re-send FL: %v", pkts[idx].args)
	}
	faIdx := findFantaPacket(pkts, "FA")
	if faIdx == -1 {
		t.Fatalf("browser list has no FA packet: %q", out)
	}
	assertARUPColumnsFollowFA(t, pkts, faIdx)

	if !gm.handleHubListClick(hubBackEntry) {
		t.Fatal("back click was not consumed")
	}
	if gm.HubBrowseHubID() != 0 {
		t.Fatal("browse state did not reset")
	}
}

func TestHubCommandsAreInOwnHelpCategory(t *testing.T) {
	initCommands()
	gm, _, gmConn, _, _, _, _ := hubTestSetup(t)
	cmdGM(gm, nil, "")

	for _, name := range []string{"gm", "ungm", "hub", "toggle_replace_music"} {
		cmd, ok := Commands[name]
		if !ok {
			t.Fatalf("/%s is not registered", name)
		}
		if cmd.category != "hubs" {
			t.Fatalf("/%s category = %q, want hubs", name, cmd.category)
		}
		if !cmd.hubCmd {
			t.Fatalf("/%s is missing the hub gateway flag", name)
		}
	}

	gmConn.buf.Reset()
	ParseCommand(gm, "help", []string{"hubs"})
	if !strings.Contains(gmConn.String(), "Hubs") || !strings.Contains(gmConn.String(), "Commands") {
		t.Fatalf("/help hubs did not render the hub category: %q", gmConn.String())
	}

	gmConn.buf.Reset()
	ParseCommand(gm, "help", []string{"gm"})
	if !strings.Contains(gmConn.String(), "GM Controller") || !strings.Contains(gmConn.String(), "/gm") {
		t.Fatalf("/help gm did not render the GM guide: %q", gmConn.String())
	}
}
