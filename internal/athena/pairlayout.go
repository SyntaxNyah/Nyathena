package athena

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	aolib "github.com/AO-Underground/aolib/go/v2"

	"github.com/MangosArentLiterature/Athena/internal/packetutil"
)

// Pair group layouts (FL feature "pair_groups", also in Akashi). They say how a
// group is shown; docs/GROUP_PAIRING.md describes them and the packets:
//
//	PG#%                                        a client asks for them
//	PGP#<offset>#<flip>#%                       where a member will stand, as in an MS
//	PG#<layout>#<admin>#<focus>#<name>#<member>...#%   to the members, on every change
//	PGI#<uid>#<name>#<layout>#<members>#<seconds>#<group>#%   to an invited player
//	PGS#<layout>#<focus>#<speaker>#<member>...#%      right before an MS and its MEX
//
// Like MEX they are always FantaCode, also on a connection that uses JSON.
// GP and additional_chars stay as they are.
const (
	layoutTogether   = "together"
	layoutFollow     = "follow"
	layoutCommentary = "commentary"
	layoutWide       = "wide"
)

func pairGroupsOn() bool { return config != nil && config.EnablePairGroups }

// pairLayouts returns the layouts that the server has turned on.
func pairLayouts() []string {
	layouts := []string{layoutTogether}
	if !pairGroupsOn() {
		return layouts
	}
	if config.PairFollow {
		layouts = append(layouts, layoutFollow)
	}
	if config.PairCommentary {
		layouts = append(layouts, layoutCommentary)
	}
	if config.PairWide {
		layouts = append(layouts, layoutWide)
	}
	return layouts
}

// pairFeatures returns what FL says about pair groups.
func pairFeatures() []string {
	if !pairGroupsOn() {
		return nil
	}
	features := []string{"pair_groups"}
	for _, layout := range pairLayouts()[1:] {
		features = append(features, "pair_"+layout)
	}
	return features
}

// wirePacket returns a FantaCode packet of values that are not encoded yet.
func wirePacket(header string, values ...string) []byte {
	var b strings.Builder
	b.WriteString(header)
	for _, value := range values {
		b.WriteString("#" + encode(value))
	}
	b.WriteString("#%")
	return []byte(b.String())
}

// groupMember is a member in PG. Without a place they stand in the middle, and a
// pending one has not answered yet.
type groupMember struct {
	UID     int  `json:"uid"`
	X       int  `json:"x,omitempty"`
	Y       int  `json:"y,omitempty"`
	Flip    bool `json:"flip,omitempty"`
	Pending bool `json:"pending,omitempty"`
}

// pairMember is a member in PGS.
type pairMember struct {
	UID             int `json:"uid"`
	*pairMemberLook     // not for the speaker, who is in the MS
}

type pairMemberLook struct {
	Name  string `json:"name"`
	Emote string `json:"emote"`
	Pos   string `json:"pos"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	Flip  bool   `json:"flip"`
	Look  string `json:"look"`
}

// jsonText is a member as text, for one field of a packet.
func jsonText(member any) string {
	b, err := json.Marshal(member)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// layoutLocked is the layout that counts. It may have been turned off since.
func (g *PairGroup) layoutLocked() string {
	if slices.Contains(pairLayouts(), g.layout) {
		return g.layout
	}
	return layoutTogether
}

// fixRolesLocked gives the roles of somebody who left to the member who is
// there the longest. joined has only members who accepted.
func (g *PairGroup) fixRolesLocked() {
	g.joined = slices.DeleteFunc(g.joined, func(c *Client) bool { return !slices.Contains(g.members, c) })
	g.spoke = slices.DeleteFunc(g.spoke, func(c *Client) bool { return !slices.Contains(g.members, c) })
	if len(g.joined) == 0 {
		return
	}
	if !slices.Contains(g.joined, g.admin) {
		g.admin = g.joined[0]
	}
	if !slices.Contains(g.joined, g.focus) {
		g.focus = g.admin
	}
}

// sendGroup sends every member who asked for it the group as it is now.
func (g *PairGroup) sendGroup() {
	g.mu.Lock()
	g.fixRolesLocked()
	if g.admin == nil {
		g.mu.Unlock()
		return
	}
	values := []string{g.layoutLocked(), strconv.Itoa(g.admin.Uid()), strconv.Itoa(g.focus.Uid()), g.name}
	members, joined := slices.Clone(g.members), slices.Clone(g.joined)
	g.mu.Unlock()
	for _, m := range members {
		member := groupMember{UID: m.Uid(), Pending: !slices.Contains(joined, m)}
		if !member.Pending {
			info := m.PairInfo()
			offset := parseOffset(info.nextOffset)
			member.X, member.Y, member.Flip = offset.X, offset.Y, info.nextFlip == "1"
		}
		values = append(values, jsonText(member))
	}
	packet := wirePacket("PG", values...)
	for _, m := range joined {
		if m.wantsGroups.Load() {
			m.sendPrebuilt(packet)
		}
	}
}

// sendNoGroup tells a client that it is in no group and has no invitation.
func sendNoGroup(c *Client) {
	if c.wantsGroups.Load() {
		c.sendPrebuilt(wirePacket("PG", "", "-1", "-1", ""))
		c.sendPrebuilt(wirePacket("PGI", "-1", "", "", "0", "0", ""))
	}
}

// invite asks a member who has not accepted yet. No answer counts as a no.
func (g *PairGroup) invite(from, to *Client) {
	const defaultSeconds = 60
	seconds := defaultSeconds
	if config != nil && config.PairInvitationSeconds > 0 {
		seconds = config.PairInvitationSeconds
	}
	g.mu.Lock()
	name, layout, size := g.name, g.layoutLocked(), len(g.joined)
	g.mu.Unlock()
	if to.wantsGroups.Load() {
		to.sendPrebuilt(wirePacket("PGI", strconv.Itoa(from.Uid()), oocDisplayName(from), layout, strconv.Itoa(size), strconv.Itoa(seconds), name))
	} else {
		called := ""
		if name != "" {
			called = fmt.Sprintf(" called %q", name)
		}
		to.SendServerMessage(fmt.Sprintf("%v wants to form a pairing group%s with you. Members: %s. Choose them as your partner or type /accept to accept, or /deny to decline.", oocDisplayName(from), called, g.roster()))
	}
	uid := to.Uid()
	time.AfterFunc(time.Duration(seconds)*time.Second, func() {
		g.mu.Lock()
		answered := g.accepted[uid]
		g.mu.Unlock()
		if !answered && to.PairGroup() == g {
			g.remove(to, oocDisplayName(to)+" did not answer the pairing group request.")
		}
	})
}

// isAdmin reports whether c decides about the group.
func (g *PairGroup) isAdmin(c *Client) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.fixRolesLocked()
	return g.admin == c
}

// isComment reports whether c speaks from the corner, next to the focused
// member. That one has to be on the main stage: nobody comments on others.
func (g *PairGroup) isComment(c *Client) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.fixRolesLocked()
	return len(g.joined) > 1 && slices.Contains(g.joined, c) && g.layoutLocked() == layoutCommentary &&
		g.focus != c && c.Area().OnStage() == g.focus.Uid()
}

// giveStageToFocus lets the others comment before the focused member has said
// anything, when somebody of the group was the last on the main stage.
func (g *PairGroup) giveStageToFocus() {
	g.mu.Lock()
	g.fixRolesLocked()
	layout, focus, joined := g.layoutLocked(), g.focus, slices.Clone(g.joined)
	g.mu.Unlock()
	if layout != layoutCommentary || focus == nil {
		return
	}
	a := focus.Area()
	onStage := a.OnStage()
	if slices.ContainsFunc(joined, func(c *Client) bool { return c.Uid() == onStage && looksOf(focus, c) != nil }) {
		a.SetOnStage(focus.Uid())
	}
}

// refusesComment tells the client when a comment is too long.
func refusesComment(client *Client, text string) bool {
	g := client.PairGroup()
	if g == nil || !g.isComment(client) || utf8.RuneCountInString(text) <= config.PairCommentLength {
		return false
	}
	client.SendServerMessage(fmt.Sprintf("A comment can have at most %d characters.", config.PairCommentLength))
	return true
}

// hasSpoken puts c in front of those who spoke before.
func (g *PairGroup) hasSpoken(c *Client) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.accepted[c.Uid()] {
		g.spoke = append([]*Client{c}, slices.DeleteFunc(g.spoke, func(other *Client) bool { return other == c })...)
	}
}

// looksOf returns how a member looks, nil when nobody knows: they are
// elsewhere, or have not spoken as this character yet.
func looksOf(member, speaker *Client) *pairMemberLook {
	info := member.PairInfo()
	if member.Area() != speaker.Area() || info.emote == "" || info.charID != member.CharID() {
		return nil
	}
	offset := parseOffset(info.offset)
	return &pairMemberLook{
		Name: decode(info.name), Emote: decode(info.emote), Pos: member.Pos(), X: offset.X, Y: offset.Y,
		Flip: info.flip == "1", Look: info.look,
	}
}

// applyPairScene adds the PGS to a message of a group, and picks who is shown
// next to the speaker for clients that don't know groups.
func applyPairScene(client *Client, ms *MSToClient) {
	g := client.PairGroup()
	if g == nil || !pairGroupsOn() {
		return
	}
	g.mu.Lock()
	g.fixRolesLocked()
	layout, focus := g.layoutLocked(), g.focus
	members, spoke := slices.Clone(g.members), slices.Clone(g.spoke)
	joined := slices.Clone(g.joined)
	g.mu.Unlock()
	if len(joined) < 2 || !slices.Contains(joined, client) {
		return
	}
	if layout == layoutCommentary && !g.isComment(client) {
		focus = client // who has the main stage for this message
	}
	if g.isPair() {
		members = speakerOrder(members, client, ms.behind)
	}

	values := []string{layout, strconv.Itoa(focus.Uid()), strconv.Itoa(client.Uid())}
	for _, m := range members {
		if m == client {
			values = append(values, jsonText(pairMember{UID: m.Uid()}))
		} else if look := looksOf(m, client); look != nil && slices.Contains(joined, m) {
			values = append(values, jsonText(pairMember{UID: m.Uid(), pairMemberLook: look}))
		}
	}
	ms.scene = wirePacket("PGS", values...)

	// The one who spoke last, or else anybody who has spoken before the group.
	var partner *Client
	for _, m := range append(spoke, joined...) {
		// As in every pair, only somebody at the same position.
		if m != client && looksOf(m, client) != nil && m.Pos() == client.Pos() {
			partner = m
			break
		}
	}
	if layout == layoutCommentary {
		partner = nil
	}
	showPartner(ms, partner)
	if partner != nil && slices.Index(members, partner) < slices.Index(members, client) {
		ms.PairedCharID += "^1"
	}
	if layout == layoutFollow {
		ms.centred = centredMessage(ms, partner != nil)
	}
}

// isPair reports whether these are two players who chose each other. The one
// who speaks says who of them is in front, as with every client of AO2.
func (g *PairGroup) isPair() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return pairGroupsOn() && !g.forced && len(g.members) == 2
}

func speakerOrder(pair []*Client, speaker *Client, behind bool) []*Client {
	if (pair[0] == speaker) == behind {
		return []*Client{pair[1], pair[0]}
	}
	return pair
}

// isWantedBack reports whether client was invited to the group and now asks
// the one who invited them, so both want the same.
func (g *PairGroup) isWantedBack(client *Client, uids []string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return pairGroupsOn() && !g.accepted[client.Uid()] && len(uids) == 1 &&
		slices.ContainsFunc(g.joined, func(c *Client) bool { return strconv.Itoa(c.Uid()) == uids[0] })
}

// isInvitation reports whether client still has to answer.
func (g *PairGroup) isInvitation(client *Client) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return !g.accepted[client.Uid()]
}

// acceptIfChosen accepts for the players whose old client has from as the
// partner already.
func acceptIfChosen(from *Client, invited []*Client) {
	for _, c := range invited {
		if g := c.PairGroup(); g != nil && c.partnerWanted.Load() && c.PairWantedID() == from.CharID() {
			g.accept(c)
		}
	}
}

// playerAs returns the player with a character in the area of client.
func playerAs(char int, client *Client) *Client {
	var found *Client
	if char >= 0 {
		clients.ForEach(func(c *Client) {
			if found == nil && c != client && c.CharID() == char && c.Area() == client.Area() {
				found = c
			}
		})
	}
	return found
}

// choosePartner takes the partner out of the message of an old client, which
// names a character, or -1, every time. A new choice invites the player with
// that character, and no choice ends the pair. Other clients invite players.
func choosePartner(client *Client, ms *MSToClient) {
	char := -1
	if ms.PairedCharID != "" {
		char, _ = splitPairedID(ms.PairedCharID)
	}
	showPartner(ms, nil)
	if client.wantsGroups.Load() || char == client.PairWantedID() {
		return
	}
	hadChosen := client.PairWantedID() >= 0
	// Without that player it counts as no choice, until they are there.
	partner := playerAs(char, client)
	if partner == nil {
		char = -1
	}
	client.SetPairWantedID(char)

	if g := client.PairGroup(); g != nil && slices.Contains(g.acceptedMembers(), client) {
		// The client may have had that choice since before the group.
		if g.IsForced() || !hadChosen || (partner != nil && partner.PairGroup() == g) {
			return
		}
		g.remove(client, oocDisplayName(client)+" left — the pairing group has been updated.")
	}
	client.partnerWanted.Store(partner != nil)
	if partner != nil {
		startGroupPair(client, []string{strconv.Itoa(partner.Uid())}, false)
	}
}

// showPartner fills the pair of an MS. nil shows the speaker alone.
func showPartner(ms *MSToClient, partner *Client) {
	if partner == nil {
		ms.PairedCharID, ms.PairedName, ms.PairedEmote, ms.PairedOffset = "-1", "", "", ""
		ms.PairedFlip = packetutil.FlipFromWire[0]
		ms.extras.partnerLook = ""
		return
	}
	info := partner.PairInfo()
	ms.PairedCharID, ms.PairedName, ms.PairedEmote, ms.PairedOffset = partner.CharIDStr(), info.name, info.emote, info.offset
	ms.PairedFlip = parsePairFlip(info.flip)
	ms.extras.partnerLook = info.look
}

// centredMessage returns the message for clients that cannot move the picture:
// the speaker goes to the middle, and the partner keeps the distance.
func centredMessage(ms *MSToClient, hasPartner bool) *MSToClient {
	centred := *ms
	centred.centred = nil
	distance := parseOffset(ms.Offset).X
	move := func(text string) string {
		offset := parseOffset(text)
		return encode(fmt.Sprintf("%d&%d", offset.X-distance, offset.Y))
	}
	centred.Offset = move(ms.Offset)
	if hasPartner {
		centred.PairedOffset = move(ms.PairedOffset)
	}
	return &centred
}

// wireFor returns a message as this client gets it, when that is not what all
// the others get.
func (client *Client) wireFor(ms *MSToClient, wire []byte) []byte {
	if ms.centred == nil || client.wantsGroups.Load() {
		return wire
	}
	if !client.jsonMode.Load() {
		return encodeFanta(ms.centred)
	}
	if b, err := packetutil.Encode(ms.centred, aolib.WireJSON); err == nil {
		return b
	}
	return wire
}

// pktPG notes that the client knows pair groups.
func pktPG(client *Client, _ *aolib.Packet) {
	client.wantsGroups.Store(true)
	if g := client.PairGroup(); g != nil {
		g.sendGroup()
	}
}

// pktPGP is where a member will stand with their next message. Only the
// previews of the group show it: the stage stays as it is until then.
func pktPGP(client *Client, p *aolib.Packet) {
	const farthest = 100
	g := client.PairGroup()
	if g == nil || !pairGroupsOn() || len(p.Body) < 2 {
		return
	}
	offset := parseOffset(p.Body[0])
	x, y := max(-farthest, min(farthest, offset.X)), max(-farthest, min(farthest, offset.Y))
	flip := "0"
	if p.Body[1] == "1" {
		flip = "1"
	}
	before := client.PairInfo()
	client.SetNextPairPlace(flip, fmt.Sprintf("%d<and>%d", x, y))
	g.sendIfMoved(client, before)
}

// sendIfMoved sends the group again when c will stand elsewhere than before.
func (g *PairGroup) sendIfMoved(c *Client, before ClientPairInfo) {
	now := c.PairInfo()
	if parseOffset(now.nextOffset) != parseOffset(before.nextOffset) || (now.nextFlip == "1") != (before.nextFlip == "1") {
		g.sendGroup()
	}
}

// leaveGroupOfArea takes a client that moved out of the group of players it
// left behind. Forced groups and leashes go on across areas.
func leaveGroupOfArea(client *Client) {
	g := client.PairGroup()
	if g == nil || g.IsForced() {
		return
	}
	g.mu.Lock()
	others := slices.Clone(g.members)
	g.mu.Unlock()
	if slices.ContainsFunc(others, func(c *Client) bool { return c.Area() != client.Area() }) {
		g.remove(client, oocDisplayName(client)+" left the area — the pairing group has been updated.")
	}
}

// groupOfAdmin returns the group that client decides about, or tells it why not.
func groupOfAdmin(client *Client) *PairGroup {
	g := client.PairGroup()
	if g == nil {
		client.SendServerMessage("You are not in a pairing group.")
		return nil
	}
	if !g.isAdmin(client) {
		client.SendServerMessage("Only the admin of your pairing group can do that.")
		return nil
	}
	return g
}

// memberOf returns the member with a UID, or tells the client that there is none.
func (g *PairGroup) memberOf(client *Client, uid string) *Client {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, m := range g.members {
		if strconv.Itoa(m.Uid()) == uid {
			return m
		}
	}
	client.SendServerMessage("That player is not in your pairing group.")
	return nil
}

func (g *PairGroup) tell(text string) {
	for _, m := range g.acceptedMembers() {
		m.SendServerMessage(text)
	}
}

// cmdPairLayout handles /pairlayout.
func cmdPairLayout(client *Client, args []string, _ string) {
	g := groupOfAdmin(client)
	if g == nil {
		return
	}
	layout := strings.ToLower(args[0])
	if !slices.Contains(pairLayouts(), layout) {
		client.SendServerMessage("The layouts are: " + strings.Join(pairLayouts(), ", ") + ".")
		return
	}
	g.mu.Lock()
	g.layout = layout
	g.mu.Unlock()
	g.giveStageToFocus()
	g.sendGroup()
	g.tell("The pairing group is shown like this now: " + layout + ".")
}

// cmdPairName handles /pairname: it names the group of an admin, or the next one
// of somebody in none. Two groups can have the same name. Empty is no name.
func cmdPairName(client *Client, args []string, _ string) {
	const longest = 40
	name := strings.Join(strings.Fields(decode(strings.Join(args, " "))), " ")
	if utf8.RuneCountInString(name) > longest {
		client.SendServerMessage(fmt.Sprintf("The name of a pairing group can have at most %d characters.", longest))
		return
	}
	if client.PairGroup() == nil {
		client.nextGroupName.Store(&name)
		if name == "" {
			client.SendServerMessage("Your next pairing group has no name.")
		} else {
			client.SendServerMessage(fmt.Sprintf("Your next pairing group is called %q.", name))
		}
		return
	}
	g := groupOfAdmin(client)
	if g == nil {
		return
	}
	g.mu.Lock()
	changed := g.name != name
	g.name = name
	g.mu.Unlock()
	if !changed {
		return
	}
	g.sendGroup()
	if name == "" {
		g.tell("The pairing group has no name now.")
	} else {
		g.tell(fmt.Sprintf("The pairing group is called %q now.", name))
	}
}

// cmdPairFocus handles /pairfocus.
func cmdPairFocus(client *Client, args []string, _ string) {
	g := groupOfAdmin(client)
	if g == nil {
		return
	}
	member := g.memberOf(client, args[0])
	if member == nil {
		return
	}
	g.mu.Lock()
	joined := slices.Contains(g.joined, member)
	if joined {
		g.focus = member
	}
	g.mu.Unlock()
	if !joined {
		client.SendServerMessage("That player has not accepted yet.")
		return
	}
	g.giveStageToFocus()
	g.sendGroup()
	g.tell(oocDisplayName(member) + " has the main stage now.")
}

// cmdPairRemove handles /pairremove.
func cmdPairRemove(client *Client, args []string, _ string) {
	if client.refuseIfLeashed() {
		return
	}
	g := groupOfAdmin(client)
	if g == nil {
		return
	}
	if member := g.memberOf(client, args[0]); member != nil {
		g.remove(member, oocDisplayName(member)+" was removed — the pairing group has been updated.")
	}
}
