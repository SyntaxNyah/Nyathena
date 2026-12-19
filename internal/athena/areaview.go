package athena

import (
	"fmt"
	"strconv"
	"strings"

	aolib "github.com/AO-Underground/aolib/go/v2"
	"github.com/MangosArentLiterature/Athena/internal/area"
)

// An area view is the ordered FA list one client currently sees. AO2's ARUP
// columns are positional over the client's FA list (a client resets them on
// every FA), so the FA names and all four ARUP columns are derived from the
// same view — never from the global area list — and go out as one batch.
//
// A view has three row kinds: real areas, one expander row per collapsed
// multi-room hub, and the hub browser's back-control row.

type areaViewKind uint8

const (
	areaViewArea areaViewKind = iota
	areaViewHubExpander
	areaViewHubBack
)

type areaViewEntry struct {
	kind areaViewKind
	area *area.Area
	hub  *Hub
}

// areaViewKey identifies the view a client sees: the zero key is the normal
// collapsed list; hubID with browse=false is the expanded list for a client
// standing in that hub; hubID with browse=true is that hub's temporary
// browser list ([back] + rooms).
type areaViewKey struct {
	hubID  int
	browse bool
}

type areaView struct {
	entries []areaViewEntry
	names   []string // FA payload, one name per entry
}

// clientAreaViewKey resolves which view c currently sees from the client's
// browse state and current area.
func clientAreaViewKey(c *Client) areaViewKey {
	if c == nil || !hubViewEnabled() {
		return areaViewKey{}
	}
	if id := c.HubBrowseHubID(); id != 0 {
		return areaViewKey{hubID: id, browse: true}
	}
	if h := hubForArea(c.Area()); h != nil && h.AreaCount() > 1 {
		return areaViewKey{hubID: h.ID()}
	}
	return areaViewKey{}
}

// buildAreaView builds one client's FA view from the current topology
// snapshots. Multi-room hubs collapse to one expander row at their root's
// position, the hub a client stands in is expanded flat, and a browser list is
// the back control followed by that hub's rooms.
func buildAreaView(list []*area.Area, hubs []*Hub, key areaViewKey) *areaView {
	v := &areaView{}
	appendArea := func(a *area.Area) {
		if a == nil {
			return
		}
		v.entries = append(v.entries, areaViewEntry{kind: areaViewArea, area: a})
		v.names = append(v.names, a.Name())
	}

	if !hubViewEnabled() {
		for _, a := range list {
			appendArea(a)
		}
		return v
	}

	var selected *Hub
	if key.hubID != 0 {
		for _, h := range hubs {
			if h != nil && h.ID() == key.hubID {
				selected = h
				break
			}
		}
	}
	if key.browse && selected != nil {
		v.entries = append(v.entries, areaViewEntry{kind: areaViewHubBack})
		v.names = append(v.names, hubBackEntry)
		for _, a := range selected.Areas() {
			appendArea(a)
		}
		return v
	}

	multi := make(map[*Hub]bool, len(hubs))
	for _, h := range hubs {
		if h != nil && h.AreaCount() > 1 {
			multi[h] = true
		}
	}
	var expanded *Hub
	if selected != nil && multi[selected] {
		expanded = selected
	}
	emitted := make(map[*Hub]bool, len(hubs))
	for _, a := range list {
		h := hubForArea(a)
		if h != nil && multi[h] {
			if emitted[h] {
				continue
			}
			emitted[h] = true
			if h == expanded {
				for _, room := range h.Areas() {
					appendArea(room)
				}
			} else {
				v.entries = append(v.entries, areaViewEntry{kind: areaViewHubExpander, hub: h})
				v.names = append(v.names, hubExpandEntry(h))
			}
			continue
		}
		appendArea(a)
	}
	return v
}

// arupCell returns the value of one ARUP column for this row.
func (e areaViewEntry) arupCell(kind aolib.AreaUpdateType) string {
	switch e.kind {
	case areaViewHubExpander:
		return hubExpanderArupCell(e.hub, kind)
	case areaViewHubBack:
		// Neutral values for the browser control row: no count to show, blank
		// status and lock, and FREE so the client does not print a CM column.
		switch kind {
		case aolib.AreaUpdateTypePlayerCount:
			return "-1"
		case aolib.AreaUpdateTypeCaseManager:
			return "FREE"
		}
		return ""
	}
	a := e.area
	switch kind {
	case aolib.AreaUpdateTypePlayerCount:
		if h := hubForArea(a); h != nil && h.HideCounts() {
			return "0"
		}
		return strconv.Itoa(a.VisiblePlayerCount())
	case aolib.AreaUpdateTypeStatus:
		return a.Status().String()
	case aolib.AreaUpdateTypeCaseManager:
		return areaArupCMCell(a)
	case aolib.AreaUpdateTypeLocked:
		return areaLockDisplay(a).String()
	}
	return ""
}

// hubExpanderArupCell is the value for a collapsed hub's expander row. The
// row sits in the hub root's slot, so status, CM and lock mirror the root,
// while the player count summarises every room of the hub.
func hubExpanderArupCell(h *Hub, kind aolib.AreaUpdateType) string {
	if kind == aolib.AreaUpdateTypePlayerCount {
		if h.HideCounts() {
			return "0"
		}
		total := 0
		for _, a := range h.Areas() {
			total += a.VisiblePlayerCount()
		}
		return strconv.Itoa(total)
	}
	root := h.Root()
	if root == nil {
		if kind == aolib.AreaUpdateTypeCaseManager {
			return "FREE"
		}
		return ""
	}
	return areaViewEntry{kind: areaViewArea, area: root}.arupCell(kind)
}

// areaArupCMCell renders an area's CM column: its CMs, plus hub GMs currently
// in the area, or FREE when there are none.
func areaArupCMCell(a *area.Area) string {
	cmUIDs := a.CMs()
	gmEntries := hubGMDisplays(a)
	if len(cmUIDs) == 0 && len(gmEntries) == 0 {
		return "FREE"
	}
	cms := make([]string, 0, len(cmUIDs)+len(gmEntries))
	for _, u := range cmUIDs {
		c, err := getClientByUid(u)
		if err != nil {
			continue
		}
		cms = append(cms, fmt.Sprintf("%v (%v)", c.CurrentCharacter(), u))
	}
	cms = append(cms, gmEntries...)
	return strings.Join(cms, ", ")
}

// clientShownInCMColumn reports whether c's current character name is rendered
// in an area's CM ARUP cell: c is a CM of the area they stand in, or a hub GM
// standing in one of the hub's rooms — the only two sources areaArupCMCell
// renders. Anyone else's character change leaves every CM cell unchanged.
func clientShownInCMColumn(c *Client) bool {
	if c == nil || c.Uid() == -1 {
		return false
	}
	a := c.Area()
	return a != nil && (a.HasCM(c.Uid()) || clientIsHubGM(c))
}

// areaViewPackets lazily pre-serializes the FA packet and each ARUP column for
// one view so every client sharing the view receives the same bytes.
type areaViewPackets struct {
	view *areaView
	fa   *prebuiltPacket
	arup [4]*prebuiltPacket
}

func newAreaViewPackets(v *areaView) *areaViewPackets {
	return &areaViewPackets{view: v}
}

func arupColumnIndex(kind aolib.AreaUpdateType) int {
	switch kind {
	case aolib.AreaUpdateTypePlayerCount:
		return 0
	case aolib.AreaUpdateTypeStatus:
		return 1
	case aolib.AreaUpdateTypeCaseManager:
		return 2
	case aolib.AreaUpdateTypeLocked:
		return 3
	}
	return -1
}

func (p *areaViewPackets) faPacket() *prebuiltPacket {
	if p.fa == nil {
		p.fa = newPrebuilt(&aolib.FA{Areas: p.view.names})
	}
	return p.fa
}

func (p *areaViewPackets) arupPacket(kind aolib.AreaUpdateType) *prebuiltPacket {
	i := arupColumnIndex(kind)
	if i < 0 {
		return nil
	}
	if p.arup[i] == nil {
		data := make([]string, 0, len(p.view.entries))
		for _, e := range p.view.entries {
			data = append(data, e.arupCell(kind))
		}
		p.arup[i] = newPrebuilt(&aolib.ARUP{UpdateType: kind, UpdateData: data})
	}
	return p.arup[i]
}

// sendFAAndARUP queues the view's FA followed immediately by all four ARUP
// columns as one contiguous batch. Clients reset their ARUP state on FA, so
// the five packets are only meaningful together.
func (p *areaViewPackets) sendFAAndARUP(c *Client) {
	c.sendPrebuiltBatch([]*prebuiltPacket{
		p.faPacket(),
		p.arupPacket(aolib.AreaUpdateTypePlayerCount),
		p.arupPacket(aolib.AreaUpdateTypeStatus),
		p.arupPacket(aolib.AreaUpdateTypeCaseManager),
		p.arupPacket(aolib.AreaUpdateTypeLocked),
	})
}

// areaViewSet builds each view and its prebuilt packets at most once per
// fan-out pass.
type areaViewSet struct {
	list    []*area.Area
	hubs    []*Hub
	views   map[areaViewKey]*areaView
	packets map[areaViewKey]*areaViewPackets
}

func newAreaViewSet() *areaViewSet {
	return &areaViewSet{
		list:    areaList(),
		hubs:    hubListSnapshot(),
		views:   make(map[areaViewKey]*areaView),
		packets: make(map[areaViewKey]*areaViewPackets),
	}
}

func (s *areaViewSet) viewFor(key areaViewKey) *areaView {
	if v, ok := s.views[key]; ok {
		return v
	}
	v := buildAreaView(s.list, s.hubs, key)
	s.views[key] = v
	return v
}

func (s *areaViewSet) packetsFor(key areaViewKey) *areaViewPackets {
	if p, ok := s.packets[key]; ok {
		return p
	}
	p := newAreaViewPackets(s.viewFor(key))
	s.packets[key] = p
	return p
}

// sendFAAndARUP sends c the FA list and ARUP columns for the view c sees now.
func (s *areaViewSet) sendFAAndARUP(c *Client) {
	s.packetsFor(clientAreaViewKey(c)).sendFAAndARUP(c)
}

// sendARUPColumn sends c one ARUP column for the view c sees now.
func (s *areaViewSet) sendARUPColumn(c *Client, kind aolib.AreaUpdateType) {
	if pb := s.packetsFor(clientAreaViewKey(c)).arupPacket(kind); pb != nil {
		pb.sendTo(c)
	}
}

// sendFAAndARUPForKey sends c the FA list and ARUP columns for an explicit
// view key (used for the browser list before the client state is read back).
func (s *areaViewSet) sendFAAndARUPForKey(c *Client, key areaViewKey) {
	s.packetsFor(key).sendFAAndARUP(c)
}

// broadcastARUPColumn sends one ARUP column to every joined client, built for
// that client's own FA view so indices match the FA list the client received
// last.
func broadcastARUPColumn(kind aolib.AreaUpdateType) {
	views := newAreaViewSet()
	clients.ForEach(func(c *Client) {
		if c.Uid() == -1 {
			return
		}
		views.sendARUPColumn(c, kind)
	})
}

// sendARUPColumnTo sends one ARUP column to a single client for its view.
func sendARUPColumnTo(c *Client, kind aolib.AreaUpdateType) {
	if c == nil {
		return
	}
	newAreaViewSet().sendARUPColumn(c, kind)
}
