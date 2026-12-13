// Copyright (C) 2026 SyntaxNyah
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published
// by the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

// Hubs: a player runs /gm in an ordinary area and that area becomes the root
// of a hub. The GM expands it with /hub area add <name>; every added room is
// owned by the same GM (see Client.HasCMPermission) and is punishment-free for
// as long as the hub exists. Hubs are deliberately ephemeral: there is no
// persistence, and when no GM remains (disconnect, demotion, or step-down) the
// hub collapses and its added rooms are deleted (see collapseHub).
//
// Hot-path rules, matching the rest of this codebase:
//   - area→hub lookups are a single atomic load of an immutable map snapshot,
//     exactly like commandGrantsPtr (command_grants.go) and areaNamesPtr
//     (livereload.go). Punishment checks and HasCMPermission call this on every
//     message, so it must never take a lock.
//   - GM membership is published the same way (a per-hub atomic set), so
//     /gm checks on the IC path are an atomic load plus a map hit.
//   - Hub music is pre-merged into an immutable slice on change; pktAM's music
//     lookups never allocate for hub tracks.
//   - Area-list/FM fan-out uses newPrebuilt/sendPrebuilt (broadcast_prebuilt.go)
//     so identical payloads are serialized once per wire format, not per client.
//   - Control-plane mutations (create areas, collapse) are serialized by
//     areaTopologyMu and never run while a hub or area lock is held by a reader.
package athena

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	aolib "github.com/AO-Underground/aolib/go/v2"
	"github.com/MangosArentLiterature/Athena/internal/area"
	"github.com/MangosArentLiterature/Athena/internal/logger"
	"github.com/MangosArentLiterature/Athena/internal/sliceutil"
)

const (
	// hubExpandPrefix marks the single collapsed entry a multi-room hub shows
	// in the area list. The ID follows immediately: 🌍[H3] Name ▸ ...
	hubExpandPrefix = "🌍[H"
	// hubBackEntry is the first entry of the temporary room list shown while a
	// client is browsing a hub.
	hubBackEntry = "◀ Back to the area list"
)

// Hub is one player-run cluster of rooms. All mutable fields are guarded by mu;
// gmsPtr and musicView are immutable snapshots published for the hot paths.
type Hub struct {
	mu            sync.Mutex
	id            int
	name          string
	description   string
	root          *area.Area
	areas         []*area.Area // root first, then created rooms in creation order
	gms           map[string]struct{}
	gmsPtr        atomic.Pointer[map[string]struct{}]
	music         []string
	replaceMusic  bool
	musicView     atomic.Pointer[[]string]
	hideCounts    bool
	rootEphemeral bool // true for /gm new personal rooms: collapse deletes the root too
	createdAt     time.Time
	collapseAt    time.Time
	collapseGen   uint64
	collapseTmr   *time.Timer
	awayTimers    map[string]*hubAwayTimer
	awayGen       uint64
}

// hubAwayTimer is the per-IPID presence timer armed when the last client of a GM
// identity walks out of the hub's rooms. Returning to any hub room cancels it;
// if it expires the GM role is released.
type hubAwayTimer struct {
	tmr *time.Timer
	gen uint64
}

var (
	// hubMu guards hubList/hubNextID. It is a control-plane lock only; readers
	// never take it (they read the snapshots below).
	hubMu     sync.RWMutex
	hubList   []*Hub
	hubNextID int

	// hubAreaIndexPtr is the immutable area→hub snapshot read on every
	// punishment/HasCMPermission check. Published whenever a hub or its rooms
	// change.
	hubAreaIndexPtr atomic.Pointer[map[*area.Area]*Hub]

	// areaTopologyMu serializes area list mutations (hub room add/remove and
	// hub collapse), so names, the SM cache, FA lists and ARUPs are republished
	// atomically with respect to each other.
	areaTopologyMu sync.Mutex
)

// hubEnabled reports whether the hub system is on. Nil-safe for early startup
// and tests.
func hubEnabled() bool { return config != nil && config.EnableHub }

// hubViewEnabled reports whether the area list may be swapped into the
// collapsed/expanded hub views.
func hubViewEnabled() bool {
	return hubEnabled() && (config == nil || config.ShowHubInAreaList)
}

// hubForArea returns the hub owning a, or nil. One atomic load plus one map
// lookup; safe on every hot path.
func hubForArea(a *area.Area) *Hub {
	if a == nil {
		return nil
	}
	m := hubAreaIndexPtr.Load()
	if m == nil {
		return nil
	}
	return (*m)[a]
}

// publishHubAreaIndexLocked rebuilds and publishes the area→hub snapshot.
// Caller must hold hubMu (read or write) so the hub list cannot change under it;
// each hub's own mutex is taken while its room list is read, which is the same
// hubMu→h.mu order used by createHub.
func publishHubAreaIndexLocked() {
	m := make(map[*area.Area]*Hub, len(hubList)*2)
	for _, h := range hubList {
		h.mu.Lock()
		for _, a := range h.areas {
			m[a] = h
		}
		h.mu.Unlock()
	}
	hubAreaIndexPtr.Store(&m)
}

// hubByID returns the hub with the given ID, or nil.
func hubByID(id int) *Hub {
	for _, h := range hubListSnapshot() {
		if h.id == id {
			return h
		}
	}
	return nil
}

// hubListSnapshot returns a copy of the current hub list for iteration without
// holding hubMu.
func hubListSnapshot() []*Hub {
	hubMu.RLock()
	hubs := append([]*Hub(nil), hubList...)
	hubMu.RUnlock()
	return hubs
}

// hubCount returns how many hubs currently exist.
func hubCount() int {
	hubMu.RLock()
	n := len(hubList)
	hubMu.RUnlock()
	return n
}

// ID/Name/Description/Root/AreaCount accessors.

func (h *Hub) ID() int { return h.id }

func (h *Hub) Name() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.name
}

func (h *Hub) Description() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.description
}

func (h *Hub) Root() *area.Area {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.root
}

func (h *Hub) AreaCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.areas)
}

// Areas returns a copy of the hub's room list (root first).
func (h *Hub) Areas() []*area.Area {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]*area.Area, len(h.areas))
	copy(out, h.areas)
	return out
}

// AreaNames returns the hub's room names in list order.
func (h *Hub) AreaNames() []string {
	areas := h.Areas()
	names := make([]string, 0, len(areas))
	for _, a := range areas {
		names = append(names, a.Name())
	}
	return names
}

// hasArea reports whether a is one of this hub's rooms.
func (h *Hub) hasArea(a *area.Area) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, ha := range h.areas {
		if ha == a {
			return true
		}
	}
	return false
}

// HideCounts reports whether this hub hides its rooms' player counts.
func (h *Hub) HideCounts() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.hideCounts
}

func (h *Hub) setHideCounts(v bool) {
	h.mu.Lock()
	h.hideCounts = v
	h.mu.Unlock()
}

// publishGMViewLocked republishes the immutable GM set. Caller holds h.mu.
func (h *Hub) publishGMViewLocked() {
	set := make(map[string]struct{}, len(h.gms))
	for ipid := range h.gms {
		set[ipid] = struct{}{}
	}
	h.gmsPtr.Store(&set)
}

// isGM reports whether ipid is a GM of this hub. Atomic snapshot read.
func (h *Hub) isGM(ipid string) bool {
	if ipid == "" {
		return false
	}
	set := h.gmsPtr.Load()
	if set == nil {
		return false
	}
	_, ok := (*set)[ipid]
	return ok
}

// GMCount returns the number of GM identities (IPIDs) in the hub.
func (h *Hub) GMCount() int {
	set := h.gmsPtr.Load()
	if set == nil {
		return 0
	}
	return len(*set)
}

// GMs returns a copy of the GM IPID list.
func (h *Hub) GMs() []string {
	set := h.gmsPtr.Load()
	if set == nil {
		return nil
	}
	out := make([]string, 0, len(*set))
	for ipid := range *set {
		out = append(out, ipid)
	}
	return out
}

// addGM grants GM to ipid and cancels any pending collapse. Returns true when
// the identity was not already a GM.
func (h *Hub) addGM(ipid string) bool {
	if ipid == "" {
		return false
	}
	h.mu.Lock()
	if _, exists := h.gms[ipid]; exists {
		h.mu.Unlock()
		return false
	}
	h.gms[ipid] = struct{}{}
	h.publishGMViewLocked()
	h.mu.Unlock()
	cancelHubCollapse(h)
	cancelHubGMAway(h, ipid)
	// GM status grants CM-gated commands through clientIsHubGM, so refresh the
	// CML list for subscribers (no-op for everyone else).
	resendCMLToAll()
	return true
}

// removeGM revokes GM from ipid. Returns true when it was present.
func (h *Hub) removeGM(ipid string) bool {
	if ipid == "" {
		return false
	}
	h.mu.Lock()
	_, exists := h.gms[ipid]
	if exists {
		delete(h.gms, ipid)
		h.publishGMViewLocked()
	}
	h.mu.Unlock()
	return exists
}

// removeHubGM revokes GM from ipid and strips the CM rights that went with it
// from every room in the hub, so a demoted GM cannot keep controlling rooms
// through /cm. Every connected client sharing that IPID loses those CM entries.
// Returns true when the identity was a GM.
func removeHubGM(h *Hub, ipid string) bool {
	if h == nil || ipid == "" {
		return false
	}
	cancelHubGMAway(h, ipid)
	if !h.removeGM(ipid) {
		return false
	}
	rooms := h.Areas()
	clients.ForEach(func(c *Client) {
		if c.Uid() == -1 || c.Ipid() != ipid {
			return
		}
		for _, a := range rooms {
			a.RemoveCM(c.Uid())
		}
	})
	// Losing GM status also drops the CM-gated commands it granted; refresh the
	// CML list for subscribers.
	resendCMLToAll()
	return true
}

// hubGMLeaveGraceSeconds returns the configured presence grace: how long a GM
// may stay out of all of the hub's rooms before the GM role is released.
func hubGMLeaveGraceSeconds() int {
	grace := 60
	if config != nil && config.GMLeaveGraceSeconds >= 0 {
		grace = config.GMLeaveGraceSeconds
	}
	return grace
}

// hubHasConnectedClientInHub reports whether any online client of ipid is inside
// h. except is skipped (the disconnecting client, when called from cleanup).
func hubHasConnectedClientInHub(h *Hub, ipid string, except *Client) bool {
	if h == nil || ipid == "" {
		return false
	}
	found := false
	clients.ForEach(func(c *Client) {
		if found || c == except || c.Uid() == -1 || c.Ipid() != ipid || c.Area() == nil {
			return
		}
		if h.hasArea(c.Area()) {
			found = true
		}
	})
	return found
}

// hubGMDisplayName resolves a GM identity to a display name for announcements.
func hubGMDisplayName(ipid string) string {
	name := ipid
	clients.ForEach(func(c *Client) {
		if c.Uid() != -1 && c.Ipid() == ipid && c.Area() != nil {
			name = oocDisplayName(c)
		}
	})
	return name
}

// scheduleHubGMAway arms/re-arms the presence timer for ipid. Repeated calls
// reset it, and the generation counter stops an older callback from acting.
func scheduleHubGMAway(h *Hub, ipid string) {
	if h == nil || ipid == "" {
		return
	}
	grace := hubGMLeaveGraceSeconds()
	h.mu.Lock()
	if h.awayTimers == nil {
		h.awayTimers = map[string]*hubAwayTimer{}
	}
	h.awayGen++
	gen := h.awayGen
	if old := h.awayTimers[ipid]; old != nil {
		old.tmr.Stop()
	}
	entry := &hubAwayTimer{gen: gen}
	entry.tmr = time.AfterFunc(time.Duration(grace)*time.Second, func() {
		hubGMAwayExpired(h, ipid, gen)
	})
	h.awayTimers[ipid] = entry
	h.mu.Unlock()
}

// cancelHubGMAway stops a pending presence timer (the GM returned or was
// removed/demoted).
func cancelHubGMAway(h *Hub, ipid string) {
	if h == nil || ipid == "" {
		return
	}
	h.mu.Lock()
	if e := h.awayTimers[ipid]; e != nil {
		e.tmr.Stop()
		delete(h.awayTimers, ipid)
	}
	h.mu.Unlock()
}

// hubGMAwayExpired releases a GM who stayed outside all of the hub's rooms for
// the configured grace. It re-checks both the generation and the presence of a
// client inside before touching GM state.
func hubGMAwayExpired(h *Hub, ipid string, gen uint64) {
	h.mu.Lock()
	entry := h.awayTimers[ipid]
	if entry == nil || entry.gen != gen {
		h.mu.Unlock()
		return
	}
	delete(h.awayTimers, ipid)
	h.mu.Unlock()

	if !hubRegistered(h) || !h.isGM(ipid) || hubHasConnectedClientInHub(h, ipid, nil) {
		return
	}
	if !removeHubGM(h, ipid) {
		return
	}
	name := hubGMDisplayName(ipid)
	hubBroadcast(h, fmt.Sprintf("🏨 %s was released as GM after leaving the hub.", name))
	clients.ForEach(func(c *Client) {
		if c.Uid() != -1 && c.Ipid() == ipid {
			c.SendServerMessage(fmt.Sprintf("You are no longer a GM of %q because you left its rooms.", h.Name()))
		}
	})
	logger.WriteAudit(fmt.Sprintf("HUB | %s released from hub '%s' (id %d): away from the hub", name, h.Name(), h.ID()))
	sendCMArup()
	if h.GMCount() == 0 {
		scheduleHubCollapse(h)
	}
}

// GMNames resolves the hub's GM identities to display names by finding any
// connected client of that IPID, preferring one inside the hub.
func (h *Hub) GMNames() []string {
	ipids := h.GMs()
	if len(ipids) == 0 {
		return nil
	}
	names := make([]string, 0, len(ipids))
	for _, ipid := range ipids {
		display := ipid
		clients.ForEach(func(c *Client) {
			if c.Uid() == -1 || c.Ipid() != ipid {
				return
			}
			if c.Area() != nil && !h.hasArea(c.Area()) {
				return
			}
			display = oocDisplayName(c)
		})
		names = append(names, display)
	}
	return names
}

// hubGMDisplays returns "[GM]" entries for the hub's GMs currently standing in
// area a, for the CM ARUP column.
func hubGMDisplays(a *area.Area) []string {
	h := hubForArea(a)
	if h == nil {
		return nil
	}
	gmIPIDs := h.GMs()
	if len(gmIPIDs) == 0 {
		return nil
	}
	out := make([]string, 0, len(gmIPIDs))
	clients.ForEach(func(c *Client) {
		if c.Uid() == -1 || c.Area() != a {
			return
		}
		for _, ipid := range gmIPIDs {
			if c.Ipid() == ipid {
				out = append(out, fmt.Sprintf("%v (%v) [GM]", c.CurrentCharacter(), c.Uid()))
				break
			}
		}
	})
	return out
}

// musicSnapshot returns the hub's effective music list (server list + hub
// entries, or just the hub entries when replaceMusic is on). Empty for hubs
// without music.
func (h *Hub) musicSnapshot() []string {
	if v := h.musicView.Load(); v != nil {
		return *v
	}
	return nil
}

// hasMusic reports whether the hub contributes any tracks at all.
func (h *Hub) hasMusic() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.music) > 0
}

// MusicEntries returns a copy of the hub's own track list.
func (h *Hub) MusicEntries() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]string, len(h.music))
	copy(out, h.music)
	return out
}

// rebuildMusicViewLocked recomputes the effective list for this hub. Caller
// holds h.mu.
func (h *Hub) rebuildMusicViewLocked() {
	hubMusic := append([]string(nil), h.music...)
	var view []string
	if len(hubMusic) > 0 {
		if h.replaceMusic {
			view = hubMusic
		} else {
			base := getMusicList()
			view = make([]string, 0, len(base)+len(hubMusic))
			view = append(view, base...)
			view = append(view, hubMusic...)
		}
	}
	h.musicView.Store(&view)
}

// rebuildHubMusicViews republishes every hub's effective music list. Called by
// setMusicList (livereload.go) so /reload of music.txt cannot leave a hub's
// merged view pointing at the old server list.
func rebuildHubMusicViews() {
	for _, h := range hubListSnapshot() {
		h.mu.Lock()
		h.rebuildMusicViewLocked()
		h.mu.Unlock()
	}
}

// clientMusicContains reports whether song is playable by c: a server track, or
// a track in the music list of the hub whose area c is standing in.
func clientMusicContains(c *Client, song string) bool {
	if sliceutil.ContainsString(getMusicList(), song) {
		return true
	}
	if h := hubForArea(c.Area()); h != nil {
		return sliceutil.ContainsString(h.musicSnapshot(), song)
	}
	return false
}

// musicListForClient returns the list an FM packet should carry for c.
func musicListForClient(c *Client) []string {
	if h := hubForArea(c.Area()); h != nil {
		if view := h.musicSnapshot(); len(view) > 0 {
			return view
		}
	}
	return getMusicList()
}

// refreshClientMusic sends c an FM packet with the music list that applies to
// their current area. Called on hub entry/exit and after hub music changes.
func refreshClientMusic(c *Client) {
	if c.Uid() == -1 {
		return
	}
	c.Send(&aolib.FM{MusicList: fmMusicListItems(musicListForClient(c))})
}

// broadcastHubMusic refreshes the music list of every member of h using one
// serialization per wire format.
func broadcastHubMusic(h *Hub) {
	list := h.musicSnapshot()
	if len(list) == 0 {
		list = getMusicList()
	}
	pb := newPrebuilt(&aolib.FM{MusicList: fmMusicListItems(list)})
	clients.ForEach(func(c *Client) {
		if c.Uid() != -1 && hubForArea(c.Area()) == h {
			c.sendPrebuilt(pb.forClient(c))
		}
	})
}

// hubBroadcast sends a server message to every room of the hub.
func hubBroadcast(h *Hub, msg string) {
	for _, a := range h.Areas() {
		sendAreaServerMessage(a, msg)
	}
}

// hubRegistered reports whether h is still in the live registry.
func hubRegistered(h *Hub) bool {
	for _, candidate := range hubListSnapshot() {
		if candidate == h {
			return true
		}
	}
	return false
}

// removeHubLocked drops h from the registry. Caller must hold hubMu.
func removeHubLocked(h *Hub) {
	for i, candidate := range hubList {
		if candidate == h {
			hubList = append(hubList[:i], hubList[i+1:]...)
			return
		}
	}
}

// hubClaimBlockedReason returns why c may not turn a into a hub, or "".
// Two rules protect a room:
//   - the area's CM rule: a room users cannot /cm in (allow_cms = false /
//     /allowcms false) cannot become a hub either;
//   - an existing CM owns the room: if the area already has a CM, only that CM
//     may claim it as a hub. A visitor cannot walk in and take a CM's room.
//
// Punishment-safe (antipunish) and admin-locked rooms are claimable when they
// allow CMs; they are not treated as protected for hub purposes.
func hubClaimBlockedReason(a *area.Area, c *Client) string {
	if a == nil {
		return "You are not in an area."
	}
	if !a.CMsAllowed() {
		return "This area does not allow CMs and cannot become a hub. Use /gm new [name] to create your own room."
	}
	if cms := a.CMs(); len(cms) > 0 {
		claimerIsCM := false
		if c != nil {
			claimerIsCM = a.HasCM(c.Uid())
		}
		if !claimerIsCM {
			return "This area is already run by a CM, and a CM's room is theirs. Use /gm new [name] to create your own room."
		}
	}
	return ""
}

// createHub claims root as a new hub owned by c. Returns the hub and an error
// message ("" on success). The caller is responsible for the announcement and
// for republishing, so a failed claim never disturbs the area list.
func createHub(c *Client, root *area.Area) (*Hub, string) {
	if reason := hubClaimBlockedReason(root, c); reason != "" {
		return nil, reason
	}
	// One hub per IPID: a GM cannot hop from room to room claiming more hubs.
	// Every mini-area added inside their hub is part of the same hub, so they
	// remain GM there without needing (or being able) to /gm again. This applies
	// to moderators too; they can /ungm (from anywhere) to free themselves.
	if other := hubSelfAlreadyGM(c.Ipid(), nil); other != nil {
		return nil, fmt.Sprintf("You are already a GM of hub %q. Use /ungm there first.", other.Name())
	}
	maxHubs := 50
	if config != nil && config.MaxHubs > 0 {
		maxHubs = config.MaxHubs
	}
	hide := false
	if config != nil {
		hide = config.HidePlayerCounts
	}
	hubMu.Lock()
	if len(hubList) >= maxHubs {
		hubMu.Unlock()
		return nil, fmt.Sprintf("The server already has the maximum number of hubs (%d).", maxHubs)
	}
	for _, h := range hubList {
		if h.hasArea(root) {
			hubMu.Unlock()
			return nil, "This area already belongs to a hub."
		}
	}
	hubNextID++
	h := &Hub{
		id:         hubNextID,
		name:       root.Name() + " Hub",
		root:       root,
		areas:      []*area.Area{root},
		gms:        map[string]struct{}{},
		hideCounts: hide,
		createdAt:  time.Now(),
	}
	h.mu.Lock()
	h.gms[c.Ipid()] = struct{}{}
	h.publishGMViewLocked()
	h.rebuildMusicViewLocked()
	h.mu.Unlock()
	hubList = append(hubList, h)
	publishHubAreaIndexLocked()
	hubMu.Unlock()
	// GM and CM are the same authority inside a hub: the claimer is also a CM
	// of the root room, so the room reads as theirs in the CM column.
	root.AddCM(c.Uid())
	return h, ""
}

// personalHubRoomName picks the name for a /gm new room. An explicit name must
// pass the normal hub-room validation; a blank one becomes "<OOC name>'s Hub",
// with a numeric suffix if that is already taken.
func personalHubRoomName(c *Client, requested string) (string, string) {
	requested = strings.TrimSpace(requested)
	if requested != "" {
		if reason := hubAreaNameRejection(requested); reason != "" {
			return "", reason
		}
		return requested, ""
	}
	base := strings.TrimSpace(oocDisplayName(c))
	base = strings.Map(func(r rune) rune {
		switch r {
		case '#', '%', '$', '&':
			return -1
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, base)
	base = strings.TrimSpace(base)
	if base == "" {
		base = "Personal"
	}
	if candidate := base + "'s Hub"; hubAreaNameRejection(candidate) == "" {
		return candidate, ""
	}
	for i := 2; i <= 99; i++ {
		if candidate := fmt.Sprintf("%s's Hub %d", base, i); hubAreaNameRejection(candidate) == "" {
			return candidate, ""
		}
	}
	return "", "Could not pick a free name for your hub room. Use /gm new <name>."
}

// createPersonalHub creates a brand-new room and makes it a personal hub owned
// by c, then moves c into it. The root is ephemeral: it is deleted with the hub
// when no GM remains, so empty personal hubs simply stop existing.
func createPersonalHub(c *Client, requested, bg, doc, description string) (*Hub, *area.Area, string) {
	if !hubEnabled() {
		return nil, nil, "Hubs are disabled on this server."
	}
	if c == nil || c.Area() == nil {
		return nil, nil, "You are not in an area."
	}
	areaTopologyMu.Lock()
	defer areaTopologyMu.Unlock()

	if other := hubSelfAlreadyGM(c.Ipid(), nil); other != nil {
		return nil, nil, fmt.Sprintf("You are already a GM of hub %q. Use /ungm there first.", other.Name())
	}
	name, reason := personalHubRoomName(c, requested)
	if reason != "" {
		return nil, nil, reason
	}
	maxHubs := 50
	if config != nil && config.MaxHubs > 0 {
		maxHubs = config.MaxHubs
	}
	hubMu.RLock()
	n := len(hubList)
	hubMu.RUnlock()
	if n >= maxHubs {
		return nil, nil, fmt.Sprintf("The server already has the maximum number of hubs (%d). Try again when one closes.", maxHubs)
	}
	cur := c.Area()
	if bg == "" {
		bg = "default"
		if cur != nil && cur.Background() != "" {
			bg = cur.Background()
		}
	}
	bufSize := 0
	voiceDefault := true
	hide := false
	if config != nil {
		bufSize = config.BufSize
		voiceDefault = config.DefaultAreaVoiceAllowed
		hide = config.HidePlayerCounts
	}
	root := area.NewAreaWithVoiceDefault(area.AreaData{
		Name:          name,
		Bg:            bg,
		Allow_cms:     true,
		Allow_iniswap: cur.IniswapAllowed(),
		Force_noint:   cur.NoInterrupt(),
	}, len(getCharacters()), bufSize, area.EviCMs, voiceDefault)
	if doc != "" {
		root.SetDoc(doc)
	}
	if description != "" {
		root.SetDescription(description)
	}

	hubMu.Lock()
	if len(hubList) >= maxHubs {
		hubMu.Unlock()
		return nil, nil, fmt.Sprintf("The server already has the maximum number of hubs (%d). Try again when one closes.", maxHubs)
	}
	hubNextID++
	h := &Hub{
		id:            hubNextID,
		name:          name,
		root:          root,
		areas:         []*area.Area{root},
		gms:           map[string]struct{}{},
		hideCounts:    hide,
		rootEphemeral: true,
		createdAt:     time.Now(),
	}
	h.mu.Lock()
	h.gms[c.Ipid()] = struct{}{}
	h.publishGMViewLocked()
	h.rebuildMusicViewLocked()
	h.mu.Unlock()
	hubList = append(hubList, h)
	publishHubAreaIndexLocked()
	hubMu.Unlock()

	setAreaList(append(append([]*area.Area(nil), areaList()...), root))
	root.AddCM(c.Uid())
	if logger.EnableAreaLogging {
		if err := logger.CreateAreaLogDirectory(root.DefaultName()); err != nil {
			logger.LogErrorf("Failed to create hub room log directory for %v: %v", root.DefaultName(), err)
		}
	}
	republishAreaTopologyLocked()
	if !c.ChangeArea(root) {
		return h, root, "The room was created, but you could not be moved into it (you may be jailed)."
	}
	return h, root, ""
}

// createHubSubArea adds a room to h. Returns the new area and an error string.
func createHubSubArea(h *Hub, name string) (*area.Area, string) {
	areaTopologyMu.Lock()
	defer areaTopologyMu.Unlock()
	if !hubRegistered(h) {
		return nil, "This hub no longer exists."
	}
	name = strings.TrimSpace(name)
	if reason := hubAreaNameRejection(name); reason != "" {
		return nil, reason
	}
	maxAreas := 8
	if config != nil && config.MaxAreas > 0 {
		maxAreas = config.MaxAreas
	}
	if h.AreaCount() >= maxAreas {
		return nil, fmt.Sprintf("This hub already has the maximum number of rooms (%d).", maxAreas)
	}
	root := h.Root()
	if root == nil {
		return nil, "This hub has no root area."
	}
	bufSize := 0
	voiceDefault := true
	if config != nil {
		bufSize = config.BufSize
		voiceDefault = config.DefaultAreaVoiceAllowed
	}
	a := area.NewAreaWithVoiceDefault(area.AreaData{
		Name:          name,
		Bg:            root.Background(),
		Allow_cms:     true,
		Allow_iniswap: root.IniswapAllowed(),
		Force_noint:   root.NoInterrupt(),
	}, len(getCharacters()), bufSize, area.EviCMs, voiceDefault)
	h.mu.Lock()
	h.areas = append(h.areas, a)
	h.mu.Unlock()
	hubMu.Lock()
	publishHubAreaIndexLocked()
	hubMu.Unlock()
	list := append(append([]*area.Area(nil), areaList()...), a)
	setAreaList(list)
	republishAreaTopologyLocked()
	return a, ""
}

// removeHubSubArea deletes one created room from h, moving its occupants to the
// hub root first. The root itself can never be removed this way.
func removeHubSubArea(h *Hub, target *area.Area) string {
	areaTopologyMu.Lock()
	defer areaTopologyMu.Unlock()
	if !hubRegistered(h) {
		return "This hub no longer exists."
	}
	root := h.Root()
	if target == nil || !h.hasArea(target) {
		return "That area is not part of this hub."
	}
	if target == root {
		return "The hub's root area cannot be removed; use /hub close to collapse the whole hub."
	}
	clients.ForEach(func(c *Client) {
		if c.Uid() != -1 && c.Area() == target {
			c.forceChangeArea(root)
		}
	})
	h.mu.Lock()
	kept := make([]*area.Area, 0, len(h.areas)-1)
	for _, a := range h.areas {
		if a != target {
			kept = append(kept, a)
		}
	}
	h.areas = kept
	h.mu.Unlock()
	hubMu.Lock()
	publishHubAreaIndexLocked()
	hubMu.Unlock()
	list := make([]*area.Area, 0, len(areaList())-1)
	for _, a := range areaList() {
		if a != target {
			list = append(list, a)
		}
	}
	setAreaList(list)
	republishAreaTopologyLocked()
	return ""
}

// renameHubSubArea renames a created room. The root keeps its own /area rename
// loan semantics and is not touched here.
func renameHubSubArea(h *Hub, target *area.Area, newName string) string {
	areaTopologyMu.Lock()
	defer areaTopologyMu.Unlock()
	if !hubRegistered(h) {
		return "This hub no longer exists."
	}
	if target == nil || !h.hasArea(target) || target == h.Root() {
		return "Only a room created inside the hub can be renamed here."
	}
	newName = strings.TrimSpace(newName)
	if strings.EqualFold(target.Name(), newName) {
		return "That room is already called that."
	}
	if reason := hubAreaNameRejectionExcept(target, newName); reason != "" {
		return reason
	}
	target.SetName(newName)
	republishAreaTopologyLocked()
	return ""
}

// scheduleHubCollapse arms the collapse countdown for a hub whose last GM has
// gone. Repeated calls re-arm from now (the generation counter invalidates any
// older timers).
func scheduleHubCollapse(h *Hub) {
	grace := 600
	announce := 10
	if config != nil {
		if config.GMGraceSeconds >= 0 {
			grace = config.GMGraceSeconds
		}
		announce = config.CollapseAnnounceSecs
	}
	h.mu.Lock()
	h.collapseGen++
	gen := h.collapseGen
	if h.collapseTmr != nil {
		h.collapseTmr.Stop()
	}
	h.collapseAt = time.Now().Add(time.Duration(grace) * time.Second)
	h.mu.Unlock()

	if grace <= 0 {
		go collapseHubIfEmpty(h, gen)
		return
	}
	announceDelay := grace - announce
	if announceDelay < 0 {
		announceDelay = 0
	}
	if announceDelay < grace {
		secs := grace - announceDelay
		time.AfterFunc(time.Duration(announceDelay)*time.Second, func() {
			announceHubCollapse(h, gen, secs)
		})
	}
	tmr := time.AfterFunc(time.Duration(grace)*time.Second, func() {
		collapseHubIfEmpty(h, gen)
	})
	h.mu.Lock()
	if h.collapseGen == gen {
		h.collapseTmr = tmr
	} else {
		tmr.Stop()
	}
	h.mu.Unlock()
}

// cancelHubCollapse disarms a pending collapse (a GM returned or was added).
func cancelHubCollapse(h *Hub) {
	h.mu.Lock()
	h.collapseGen++
	if h.collapseTmr != nil {
		h.collapseTmr.Stop()
		h.collapseTmr = nil
	}
	h.collapseAt = time.Time{}
	h.mu.Unlock()
}

// announceHubCollapse warns the hub that it is about to be deleted.
func announceHubCollapse(h *Hub, gen uint64, secs int) {
	h.mu.Lock()
	stale := h.collapseGen != gen || len(h.gms) > 0
	h.mu.Unlock()
	if stale || !hubRegistered(h) {
		return
	}
	hubBroadcast(h, fmt.Sprintf("🏨 The last GM has left — this hub collapses in %d second(s) unless a GM returns. Use /gm to reclaim it.", secs))
}

// collapseHubIfEmpty runs the scheduled collapse only while it is still valid:
// same generation, no GMs, still registered.
func collapseHubIfEmpty(h *Hub, gen uint64) {
	h.mu.Lock()
	stale := h.collapseGen != gen || len(h.gms) > 0
	h.mu.Unlock()
	if stale || !hubRegistered(h) {
		return
	}
	collapseHub(h, "its last GM left")
}

// collapseHub deletes a hub: occupants are moved out, the added rooms are
// removed from the server, and the hub record disappears. For a claimed hub the
// root is an ordinary configured area and survives; for a /gm new personal hub
// the root is itself ephemeral and is deleted with the rest.
func collapseHub(h *Hub, reason string) {
	areaTopologyMu.Lock()
	defer areaTopologyMu.Unlock()
	if !hubRegistered(h) {
		return
	}
	root := h.Root()
	rooms := h.Areas()
	deleteRoot := h.rootEphemeral
	var fallback *area.Area
	if deleteRoot {
		fallback = firstArea()
		if fallback == root {
			fallback = nil
			for _, a := range areaList() {
				if a != root {
					fallback = a
					break
				}
			}
		}
	} else {
		fallback = root
	}
	msg := "🏨 This hub is collapsing — its added rooms are being removed."
	if deleteRoot {
		msg = "🏨 This personal hub is collapsing — its rooms are being removed."
	}
	hubBroadcast(h, msg)

	// Move everyone out of every room that is about to disappear.
	clients.ForEach(func(c *Client) {
		if c.Uid() == -1 || fallback == nil {
			return
		}
		for _, room := range rooms {
			if c.Area() != room {
				continue
			}
			if room == root && !deleteRoot {
				return
			}
			if c.Area() != fallback {
				c.forceChangeArea(fallback)
			}
			return
		}
	})

	// A personal hub's root disappears with the hub; carry its in-memory log
	// into the fallback room so deleting the room cannot delete the evidence.
	if deleteRoot && root != nil && fallback != nil {
		for _, line := range root.Buffer() {
			fallback.UpdateBuffer(line + fmt.Sprintf(" [hub: %s]", h.Name()))
		}
	}

	hubMu.Lock()
	removeHubLocked(h)
	publishHubAreaIndexLocked()
	hubMu.Unlock()

	deleted := make(map[*area.Area]bool, len(rooms))
	for _, room := range rooms {
		if room == root && !deleteRoot {
			continue
		}
		deleted[room] = true
	}
	kept := make([]*area.Area, 0, len(areaList()))
	for _, a := range areaList() {
		if !deleted[a] {
			kept = append(kept, a)
		}
	}
	setAreaList(kept)
	republishAreaTopologyLocked()

	// Members who were already in a surviving root never left the hub, so
	// JoinArea never runs for them; refresh their music list explicitly now
	// that the hub's override no longer applies.
	clients.ForEach(func(c *Client) {
		if c.Uid() == -1 {
			return
		}
		for _, room := range rooms {
			if c.Area() == room && !deleted[room] {
				refreshClientMusic(c)
				break
			}
		}
	})

	h.mu.Lock()
	h.collapseGen++
	if h.collapseTmr != nil {
		h.collapseTmr.Stop()
		h.collapseTmr = nil
	}
	h.awayGen++
	for _, e := range h.awayTimers {
		e.tmr.Stop()
	}
	h.awayTimers = nil
	h.mu.Unlock()

	if deleteRoot {
		if fallback != nil {
			sendAreaServerMessage(fallback, fmt.Sprintf("🏨 Personal hub %q was removed because %s.", h.Name(), reason))
		}
	} else if root != nil {
		sendAreaServerMessage(root, fmt.Sprintf("🏨 The hub has collapsed because %s. This area is a normal room again.", reason))
	}
	logger.WriteAudit(fmt.Sprintf("HUB | collapsed hub '%s' (id %d): %s", h.Name(), h.ID(), reason))
}

// republishAreaTopologyLocked rebuilds everything derived from the area list
// after a room was added or removed: the name string pktAM matches against, the
// SM handshake cache, every client's FA list, and the four ARUP columns.
// Caller must hold areaTopologyMu.
func republishAreaTopologyLocked() {
	list := areaList()
	names := make([]string, 0, len(list))
	for _, a := range list {
		names = append(names, a.Name())
	}
	joined := strings.Join(names, "#")
	setAreaNames(joined)
	setSMPacket(buildSMPacket(joined, getMusicList()))
	invalidateSMJSONCache()
	broadcastAreaLists()
	// Movement is by area name, but clients also cache their area's numeric ID
	// (PU). That ID is positional, so deleting an earlier dynamic room shifts
	// every later one; re-send each joined client its current index after a
	// topology change so nothing keeps a stale ID.
	clients.ForEach(func(c *Client) {
		if c.Uid() == -1 || c.Area() == nil {
			return
		}
		c.Send(&aolib.PU{ID: c.Uid(), Type: aolib.PlayerDataTypeAreaID, Data: strconv.Itoa(getAreaIndex(c.Area()))})
	})
	sendPlayerArup()
	sendCMArup()
	sendStatusArup()
	sendLockArup()
}

// hubExpandEntry is the single area-list entry that represents a multi-room hub.
func hubExpandEntry(h *Hub) string {
	return fmt.Sprintf("%s%d] %s ▸ double-click to see its rooms", hubExpandPrefix, h.ID(), h.Name())
}

// parseHubExpandEntry extracts the hub ID from a collapsed hub entry.
func parseHubExpandEntry(s string) (int, bool) {
	if !strings.HasPrefix(s, hubExpandPrefix) {
		return 0, false
	}
	rest := s[len(hubExpandPrefix):]
	end := strings.IndexByte(rest, ']')
	if end <= 0 {
		return 0, false
	}
	id, err := strconv.Atoi(rest[:end])
	if err != nil {
		return 0, false
	}
	return id, true
}

// hubArupAllowed reports whether the arup feature may stay enabled. The ARUP
// columns are positional arrays over the global area list; whenever an expanded
// hub makes a client's FA list differ from that order/count, arup must be off.
func hubArupAllowed() bool {
	if !hubViewEnabled() {
		return true
	}
	for _, h := range hubListSnapshot() {
		if h.AreaCount() > 1 {
			return false
		}
	}
	return true
}

// orderedAreaView builds the area-list names for one client view. expand == nil
// collapses every multi-room hub into its single expander entry; otherwise that
// hub's rooms are listed in place of its entry.
func orderedAreaView(hubs []*Hub, expand *Hub) []string {
	multi := make(map[*Hub]bool, len(hubs))
	for _, h := range hubs {
		if h.AreaCount() > 1 {
			multi[h] = true
		}
	}
	emitted := make(map[*Hub]bool, len(hubs))
	var out []string
	for _, a := range areaList() {
		h := hubForArea(a)
		if h != nil && multi[h] {
			if emitted[h] {
				continue
			}
			emitted[h] = true
			if h == expand {
				out = append(out, h.AreaNames()...)
			} else {
				out = append(out, hubExpandEntry(h))
			}
			continue
		}
		out = append(out, a.Name())
	}
	return out
}

// allAreaNames returns every area name in server order.
func allAreaNames() []string {
	list := areaList()
	names := make([]string, 0, len(list))
	for _, a := range list {
		names = append(names, a.Name())
	}
	return names
}

// sendAreaListToClient sends c the FA list for their current view. A client in
// browse mode keeps the temporary room list until they leave it.
func sendAreaListToClient(c *Client) {
	if c.Uid() == -1 || c.HubBrowseHubID() != 0 {
		return
	}
	if !hubViewEnabled() {
		c.Send(&aolib.FA{Areas: allAreaNames()})
		return
	}
	hubs := hubListSnapshot()
	var expand *Hub
	if h := hubForArea(c.Area()); h != nil && h.AreaCount() > 1 {
		expand = h
	}
	c.Send(&aolib.FA{Areas: orderedAreaView(hubs, expand)})
}

// broadcastAreaLists republishes every client's FA view after a topology
// change. The collapsed list and each expanded variant are serialized once per
// wire format, not once per recipient.
func broadcastAreaLists() {
	if !hubViewEnabled() {
		broadcastToAllOnce(&aolib.FA{Areas: allAreaNames()})
		broadcastFeatureLists()
		broadcastTopology()
		resendCMLToAll()
		return
	}
	hubs := hubListSnapshot()
	pbCollapsed := newPrebuilt(&aolib.FA{Areas: orderedAreaView(hubs, nil)})
	expanded := make(map[*Hub]*prebuiltPacket, len(hubs))
	for _, h := range hubs {
		if h.AreaCount() > 1 {
			expanded[h] = newPrebuilt(&aolib.FA{Areas: orderedAreaView(hubs, h)})
		}
	}
	clients.ForEach(func(c *Client) {
		if c.Uid() == -1 {
			return
		}
		if c.HubBrowseHubID() != 0 {
			c.SetHubBrowseHubID(0)
		}
		pb := pbCollapsed
		if h := hubForArea(c.Area()); h != nil {
			if e := expanded[h]; e != nil {
				pb = e
			}
		}
		c.sendPrebuilt(pb.forClient(c))
	})
	broadcastFeatureLists()
	broadcastTopology()
	// Hub membership drives GM status, so a topology change can add or remove
	// hub-gated commands from a client's list.
	resendCMLToAll()
}

// broadcastFeatureLists re-sends FL to everyone. With arup disabled whenever a
// multi-room hub exists, this is one prebuilt packet for the whole server.
func broadcastFeatureLists() {
	pb := newPrebuilt(&aolib.FL{Features: serverFeatures(hubArupAllowed())})
	clients.ForEach(func(c *Client) {
		if c.Uid() != -1 {
			c.sendPrebuilt(pb.forClient(c))
		}
	})
}

// sendHubRoomList shows c the temporary FA list of h's rooms, with a back entry
// first.
func sendHubRoomList(c *Client, h *Hub) {
	names := append([]string{hubBackEntry}, h.AreaNames()...)
	c.Send(&aolib.FA{Areas: names})
}

// handleHubListClick interprets an MC "area" click as a hub-browser action. It
// returns true when the click was consumed. Room names inside the browser are
// deliberately not consumed: they are real area names, so the normal pktAM
// area-change path handles them after the browse state is cleared here.
func (c *Client) handleHubListClick(clicked string) bool {
	if !hubEnabled() {
		return false
	}
	if clicked == hubBackEntry {
		c.SetHubBrowseHubID(0)
		sendFeatureList(c, hubArupAllowed())
		sendAreaListToClient(c)
		return true
	}
	if id, ok := parseHubExpandEntry(clicked); ok {
		h := hubByID(id)
		if h == nil {
			return false
		}
		c.SetHubBrowseHubID(h.ID())
		sendFeatureList(c, false)
		sendHubRoomList(c, h)
		return true
	}
	if c.HubBrowseHubID() != 0 {
		c.SetHubBrowseHubID(0)
		sendFeatureList(c, hubArupAllowed())
		sendAreaListToClient(c)
	}
	return false
}

// hubAreaNameRejection validates a name for a room created inside a hub. It
// layers the hub-browser control prefixes and hub music entries on top of the
// existing /area rename rules (areaNameRejection), so a hub room can never
// collide with a browser control or become unclickable because its name is a
// song.
func hubAreaNameRejection(name string) string {
	return hubAreaNameRejectionExcept(nil, name)
}

func hubAreaNameRejectionExcept(self *area.Area, name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "Give the room a name: /hub area add <name>"
	}
	if strings.HasPrefix(name, "🌍[H") || strings.HasPrefix(name, "◀") {
		return "That name is reserved for the hub controls."
	}
	if reason := areaNameRejection(self, name); reason != "" {
		return reason
	}
	for _, h := range hubListSnapshot() {
		if sliceutil.ContainsString(h.MusicEntries(), name) {
			return "That name is also a track in a hub's music list, which would make the room unreachable by name."
		}
	}
	return ""
}

// hubNameRejection validates a hub's display name.
func hubNameRejection(h *Hub, name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "Give the hub a name: /hub rename <name>"
	}
	if utf8.RuneCountInString(name) > maxAreaNameLen {
		return fmt.Sprintf("That name is %d characters; the limit is %d.", utf8.RuneCountInString(name), maxAreaNameLen)
	}
	if strings.HasPrefix(name, "🌍[H") || strings.HasPrefix(name, "◀") {
		return "That name is reserved for the hub controls."
	}
	if i := strings.IndexAny(name, areaNameReserved); i >= 0 {
		return fmt.Sprintf("Hub names cannot contain %q.", string(name[i]))
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "Hub names cannot contain control characters."
		}
	}
	for _, other := range hubListSnapshot() {
		if other != h && strings.EqualFold(other.Name(), name) {
			return fmt.Sprintf("Another hub is already called %q.", other.Name())
		}
	}
	return ""
}

// onClientAreaChanged runs the hub bookkeeping for every area move. JoinArea is
// the single funnel every move path (ChangeArea, forceChangeArea, initial join)
// passes through, so GM departure, browse-state reset, music refresh and the
// per-view FA list are all handled here once.
func (c *Client) onClientAreaChanged(oldArea, newArea *area.Area) {
	if !hubEnabled() {
		return
	}
	oldHub := hubForArea(oldArea)
	newHub := hubForArea(newArea)
	if oldHub != newHub {
		// Leaving the hub's rooms starts a short presence timer instead of
		// dropping GM ownership immediately. Returning to any of the hub's
		// rooms cancels it; staying out releases the GM role. Owning a hub
		// still blocks claiming another one in the meantime.
		if oldHub != nil && oldHub.isGM(c.Ipid()) {
			if hubHasConnectedClientInHub(oldHub, c.Ipid(), nil) {
				cancelHubGMAway(oldHub, c.Ipid())
			} else {
				scheduleHubGMAway(oldHub, c.Ipid())
			}
		}
		if newHub != nil && newHub.isGM(c.Ipid()) {
			cancelHubGMAway(newHub, c.Ipid())
		}
		c.SetHubBrowseHubID(0)
		refreshClientMusic(c)
	} else if newHub != nil && newHub.hasMusic() {
		refreshClientMusic(c)
	}
	if oldHub != newHub || c.HubBrowseHubID() != 0 || hubCount() > 0 {
		sendAreaListToClient(c)
	}
}

// hubHandleClientDisconnected handles a GM leaving the server. If another client
// of the same IPID is still online inside the hub, GM ownership stays; if the
// remaining clients are all outside it, the presence timer takes over; if none
// are online, the GM is released immediately and the collapse countdown starts.
func hubHandleClientDisconnected(c *Client) {
	if c == nil || c.Ipid() == "" {
		return
	}
	stillOnline := false
	clients.ForEach(func(other *Client) {
		if other != c && other.Uid() != -1 && other.Ipid() == c.Ipid() {
			stillOnline = true
		}
	})
	for _, h := range hubListSnapshot() {
		if !h.isGM(c.Ipid()) {
			continue
		}
		if stillOnline {
			if hubHasConnectedClientInHub(h, c.Ipid(), c) {
				cancelHubGMAway(h, c.Ipid())
			} else {
				scheduleHubGMAway(h, c.Ipid())
			}
			continue
		}
		if removeHubGM(h, c.Ipid()) {
			hubBroadcast(h, fmt.Sprintf("🏨 %s is no longer a GM of this hub.", oocDisplayName(c)))
			logger.WriteAudit(fmt.Sprintf("HUB | %s removed from hub '%s' (id %d): disconnected", oocDisplayName(c), h.Name(), h.ID()))
			sendCMArup()
			if h.GMCount() == 0 {
				scheduleHubCollapse(h)
			}
		}
	}
}

// clientIsHubGM reports whether the client is a GM of the hub owning their
// current area. Atomic snapshot reads only.
func clientIsHubGM(c *Client) bool {
	h := hubForArea(c.Area())
	return h != nil && h.isGM(c.Ipid())
}

// hubLabel returns the hub name owning a, or "".
func hubLabel(a *area.Area) string {
	if h := hubForArea(a); h != nil {
		return h.Name()
	}
	return ""
}

// hubSuffix renders " (hub: Name)" for modcall/censor surfaces, or "".
func hubSuffix(a *area.Area) string {
	if name := hubLabel(a); name != "" {
		return fmt.Sprintf(" (hub: %s)", name)
	}
	return ""
}

// logTargetArea returns the area whose report buffer and area-log file should
// receive activity from a. Rooms created inside a hub log into the hub's root:
// added rooms are ephemeral (collapse deletes them), and logging them locally
// would delete the only copy of what happened there along with the room. The
// root's own log-silencing flag therefore governs the whole hub.
func logTargetArea(a *area.Area) *area.Area {
	if a == nil {
		return nil
	}
	if h := hubForArea(a); h != nil {
		if root := h.Root(); root != nil {
			return root
		}
	}
	return a
}

// Hub export/import: a compact, copyable representation of a hub's layout.
// The server never writes these codes to disk -- /hub save prints one for the
// GM to keep locally, and /hub load recreates the hub from a pasted code.
const (
	hubExportPrefix = "HUB1."
	maxHubExportLen = 64 * 1024
)

type hubExportRoom struct {
	Name        string `json:"name"`
	Background  string `json:"bg,omitempty"`
	Doc         string `json:"doc,omitempty"`
	Description string `json:"description,omitempty"`
}

type hubExport struct {
	V            int             `json:"v"`
	Name         string          `json:"name,omitempty"`
	Description  string          `json:"description,omitempty"`
	HideCounts   bool            `json:"hide_counts,omitempty"`
	ReplaceMusic bool            `json:"replace_music,omitempty"`
	Music        []string        `json:"music,omitempty"`
	Rooms        []hubExportRoom `json:"rooms"`
}

// exportHubCode serialises a hub to a HUB1.<base64url> code.
func exportHubCode(h *Hub) (string, error) {
	exp := hubExport{
		V:            1,
		Name:         h.Name(),
		Description:  h.Description(),
		HideCounts:   h.HideCounts(),
		ReplaceMusic: h.replaceMusicEnabled(),
		Music:        h.MusicEntries(),
	}
	for _, a := range h.Areas() {
		exp.Rooms = append(exp.Rooms, hubExportRoom{
			Name:        a.Name(),
			Background:  a.Background(),
			Doc:         a.Doc(),
			Description: a.Description(),
		})
	}
	raw, err := json.Marshal(exp)
	if err != nil {
		return "", err
	}
	code := hubExportPrefix + base64.RawURLEncoding.EncodeToString(raw)
	if len(code) > maxHubExportLen {
		return "", fmt.Errorf("this hub's config is too large to export as one code (reduce room docs or music entries)")
	}
	return code, nil
}

// parseHubExport decodes a HUB1.<base64url> code.
func parseHubExport(code string) (*hubExport, error) {
	code = strings.TrimSpace(code)
	if !strings.HasPrefix(code, hubExportPrefix) {
		return nil, fmt.Errorf("that is not a hub config code (it should start with %s)", hubExportPrefix)
	}
	if len(code) > maxHubExportLen {
		return nil, fmt.Errorf("that hub config code is too large")
	}
	raw, err := base64.RawURLEncoding.DecodeString(code[len(hubExportPrefix):])
	if err != nil {
		return nil, fmt.Errorf("the hub config code is damaged or incomplete")
	}
	var exp hubExport
	if err := json.Unmarshal(raw, &exp); err != nil {
		return nil, fmt.Errorf("the hub config code is damaged or incomplete")
	}
	if exp.V != 1 {
		return nil, fmt.Errorf("unsupported hub config version %d", exp.V)
	}
	if len(exp.Rooms) == 0 {
		return nil, fmt.Errorf("the hub config code has no rooms")
	}
	return &exp, nil
}

// applyHubExportRoomSettings copies background/doc/description onto a room.
func applyHubExportRoomSettings(a *area.Area, r hubExportRoom) {
	if a == nil {
		return
	}
	if r.Background != "" {
		a.SetBackground(r.Background)
	}
	a.SetDoc(r.Doc)
	a.SetDescription(r.Description)
}

// applyHubExportMeta applies hub-level settings (name, description, music,
// hidden counts) from an exported config. Invalid names are ignored.
func applyHubExportMeta(h *Hub, exp *hubExport) {
	if name := strings.TrimSpace(exp.Name); name != "" && hubNameRejection(h, name) == "" {
		h.setName(name)
	}
	h.setDescription(exp.Description)
	h.setHideCounts(exp.HideCounts)
	limit := 200
	if config != nil && config.MusicMaxEntries > 0 {
		limit = config.MusicMaxEntries
	}
	music := make([]string, 0, len(exp.Music))
	for _, entry := range exp.Music {
		entry = strings.TrimSpace(entry)
		if entry == "" || len(music) >= limit {
			continue
		}
		if isMusicURL(entry) {
			if !isAllowedCDN(entry) {
				continue
			}
		} else {
			shadowed := false
			for _, a := range areaList() {
				if strings.EqualFold(a.Name(), entry) {
					shadowed = true
					break
				}
			}
			if shadowed {
				continue
			}
		}
		music = append(music, entry)
	}
	h.mu.Lock()
	h.music = music
	h.replaceMusic = exp.ReplaceMusic
	h.rebuildMusicViewLocked()
	h.mu.Unlock()
}

// applyHubExportRooms recreates missing rooms and applies every exported room's
// settings to the matching room or root. Returns counts and skip messages.
func applyHubExportRooms(h *Hub, exp *hubExport) (created, updated int, skipped []string) {
	if len(exp.Rooms) == 0 {
		return
	}
	applyHubExportRoomSettings(h.Root(), exp.Rooms[0])
	for _, r := range exp.Rooms[1:] {
		name := strings.TrimSpace(r.Name)
		if name == "" {
			skipped = append(skipped, "(unnamed room)")
			continue
		}
		var target *area.Area
		for _, a := range h.Areas() {
			if strings.EqualFold(a.Name(), name) {
				target = a
				break
			}
		}
		if target == nil {
			a, errMsg := createHubSubArea(h, name)
			if errMsg != "" {
				skipped = append(skipped, name+": "+errMsg)
				continue
			}
			target = a
			created++
		} else {
			updated++
		}
		applyHubExportRoomSettings(target, r)
	}
	return
}

// the new entry count and false when the configured cap is reached.
func (h *Hub) addMusicEntry(entry string) (int, bool) {
	limit := 200
	if config != nil && config.MusicMaxEntries > 0 {
		limit = config.MusicMaxEntries
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.music) >= limit {
		return len(h.music), false
	}
	h.music = append(h.music, entry)
	h.rebuildMusicViewLocked()
	return len(h.music), true
}

// removeMusicEntry removes the entry at index (0-based). Returns the removed
// text, or "" when the index is invalid.
func (h *Hub) removeMusicEntry(index int) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if index < 0 || index >= len(h.music) {
		return ""
	}
	removed := h.music[index]
	h.music = append(h.music[:index], h.music[index+1:]...)
	h.rebuildMusicViewLocked()
	return removed
}

// clearMusic empties the hub's track list and rebuilds the view.
func (h *Hub) clearMusic() {
	h.mu.Lock()
	h.music = nil
	h.rebuildMusicViewLocked()
	h.mu.Unlock()
}

// setReplaceMusic turns the replace/append behaviour on or off and rebuilds the
// view. Returns the new state.
func (h *Hub) setReplaceMusic(v bool) bool {
	h.mu.Lock()
	h.replaceMusic = v
	h.rebuildMusicViewLocked()
	h.mu.Unlock()
	return v
}

// replaceMusicEnabled reports the current replace/append setting.
func (h *Hub) replaceMusicEnabled() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.replaceMusic
}

// setDescription updates the hub's info text.
func (h *Hub) setDescription(s string) {
	h.mu.Lock()
	h.description = s
	h.mu.Unlock()
}

// setName updates the hub's display name (caller republishes the area list so
// the expander entry reflects it).
func (h *Hub) setName(s string) {
	h.mu.Lock()
	h.name = s
	h.mu.Unlock()
}
