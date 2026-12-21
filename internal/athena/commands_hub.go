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

// /gm, /ungm and the /hub controller family. Every command here is gated on
// enable_hub (Command.hubCmd) and on hub membership/rank inside the handler.
// Hubs are claimed by running /gm in a plain area; there is no /hub create.
package athena

import (
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/MangosArentLiterature/Athena/internal/area"
	"github.com/MangosArentLiterature/Athena/internal/logger"
	"github.com/MangosArentLiterature/Athena/internal/permissions"
)

const hubUsage = "Usage: /hub [info|list|rename <name>|desc [-c] [text]|areas|area add <name>|area remove <#|name>|area rename <#|name> <new name>|music list|music add <track|url>|music remove <#|name>|music clear|music replace [on|off]|music refresh|hide <on|off>|move <uid> <room>|eject <uid>|transfer <uid>|demote <uid>|save [code|json|link]|import <link|json|code>|close confirm]\n/hub save prints a config you keep yourself (nothing is stored on the server): a HUB1.… code by default, the JSON itself (json), or a temporary download link (link). /hub import loads one; run it bare for the step-by-step. Moderators can /hub demote <uid> from anywhere."

// hubImportHelpText is the step-by-step shown by /hub import with no arguments.
func hubImportHelpText() string {
	return "Import a hub config with /hub import <link | json | code>\n" +
		"  1. In your hub run /hub save link — the server keeps a temporary copy of the hub's JSON for " +
		formatHubExportTTL(hubExportLinkTTL()) + " and replies with a download link.\n" +
		"     Open the link to download the .json file (the server deletes it after the first download).\n" +
		"  2. Upload that file to Discord (attach it in any channel, then Copy Link on the attachment) or to\n" +
		"     Catbox (catbox.moe) — any link on the server's CDN list works.\n" +
		"  3. Run /hub import <that link>.\n" +
		"  No hosting needed: /hub save prints a HUB1.… code and /hub save json prints the JSON itself —\n" +
		"  paste either one after /hub import (pasted text fits one chat message, about 60 KB).\n" +
		"  Outside a hub a new personal hub room is created. You must be the hub's GM (or a moderator)."
}

// hubSaveHelpText is the guide shown by /hub save with an unknown mode.
const hubSaveHelpText = "Usage: /hub save [code|json|link]\n" +
	"  code — a HUB1.… code to copy (default); paste it into /hub import anywhere\n" +
	"  json — the hub config JSON itself, one line; paste it into /hub import or edit it\n" +
	"  link — a temporary download link <base>/hub-export/<token>: open it to download the .json file\n" +
	"         (deleted after the first download or when it expires); upload the file to Discord or\n" +
	"         Catbox and /hub import that link"

// hubSharingGuide is the /help hub walkthrough: every way to export a hub and
// every way to import one back.
func hubSharingGuide() string {
	return "Sharing a hub — export and import:\n" +
		"  Export — /hub save [code|json|link] (nothing is stored on the server):\n" +
		"    /hub save        prints a HUB1.… code to copy (gzip-packed when that is shorter)\n" +
		"    /hub save json   prints the hub config JSON itself, one line (editable)\n" +
		"    /hub save link   prints a temporary download link: open it to download the .json file; the\n" +
		"                     server deletes it after the first download or in " + formatHubExportTTL(hubExportLinkTTL()) + "\n" +
		"  Import — /hub import <link | json | code> (you must be the hub's GM or a moderator; outside a\n" +
		"  hub a new personal hub room is created):\n" +
		"    1. Big hubs: /hub save link → open the link and download the .json file → upload that file to\n" +
		"       Discord (attach it in any channel, then Copy Link on the attachment) or Catbox (catbox.moe)\n" +
		"       → /hub import <that link>. Any host on the server's CDN list works.\n" +
		"    2. No hosting: paste it — /hub import HUB1.… (a code from /hub save) or /hub import {\"v\":1,…}\n" +
		"       (the JSON from /hub save json). Pasted text must fit one chat message (about 60 KB).\n" +
		"    This server's own temporary link works directly too: /hub import <temporary link>.\n" +
		"  Type /hub import with no arguments for the import steps on their own.\n\n"
}

const gmUsage = "Usage: /gm [uid1],[uid2]... | /gm * | /gm list | /gm new [name]\nRun /gm with no arguments in an area to turn it into a hub. /gm new creates your own personal hub room anywhere (useful when the area you are in is protected). One IPID can own only one hub at a time; mini-areas added inside it are part of it."

// requireHub returns the hub the caller is standing in, or reports why there is
// none.
func requireHub(client *Client) *Hub {
	h := hubForArea(client.Area())
	if h == nil {
		client.SendServerMessage("You are not in a hub. Use /gm to claim this room or /gm new [name] to create a personal one.")
	}
	return h
}

// canManageHub reports whether the caller may control h: any moderator, or a GM
// of that hub.
func canManageHub(client *Client, h *Hub) bool {
	return permissions.IsModerator(client.Perms()) || h.isGM(client.Ipid())
}

// denyHubManage reports and returns true when the caller may not control h.
func denyHubManage(client *Client, h *Hub) bool {
	if canManageHub(client, h) {
		return false
	}
	client.SendServerMessage("Only this hub's GM can do that.")
	return true
}

// resolveHubArea resolves a room token ("#1" / "1" / a room name) against h.
func resolveHubArea(h *Hub, token string) *area.Area {
	rooms := h.Areas()
	if n, err := strconv.Atoi(strings.TrimPrefix(token, "#")); err == nil {
		i := n - 1
		if i >= 0 && i < len(rooms) {
			return rooms[i]
		}
		return nil
	}
	for _, a := range rooms {
		if strings.EqualFold(a.Name(), token) {
			return a
		}
	}
	return nil
}

// hubPlayerCount returns how many joined clients are currently in h's rooms.
func hubPlayerCount(h *Hub) int {
	count := 0
	clients.ForEach(func(c *Client) {
		if c.Uid() != -1 && hubForArea(c.Area()) == h {
			count++
		}
	})
	return count
}

// hubSelfAlreadyGM returns a hub other than except that ipid is GM of, or nil.
func hubSelfAlreadyGM(ipid string, except *Hub) *Hub {
	for _, h := range hubListSnapshot() {
		if h != except && h.isGM(ipid) {
			return h
		}
	}
	return nil
}

// cmdGM handles /gm: claim the current area as a hub, list the hub's GMs, or
// nominate additional GMs.
func cmdGM(client *Client, args []string, usage string) {
	if !hubEnabled() {
		client.SendServerMessage("Hubs are disabled on this server. Areas use /cm instead.")
		return
	}
	if client.Area() == nil {
		client.SendServerMessage("You are not in an area.")
		return
	}
	h := hubForArea(client.Area())

	if len(args) > 0 && strings.EqualFold(args[0], "new") {
		newHub, room, errMsg := createPersonalHub(client, strings.Join(args[1:], " "), "", "", "")
		if newHub == nil {
			client.SendServerMessage(errMsg)
			return
		}
		hubBroadcast(newHub, fmt.Sprintf("🏨 %s created this personal hub. It is punishment-free and will be deleted when the hub has no GM left.", oocDisplayName(client)))
		sendCMArup()
		if errMsg != "" {
			client.SendServerMessage(errMsg)
		} else {
			client.SendServerMessage(fmt.Sprintf("Created and moved you into %q. Use /hub area add <name> to expand it, /hub for the controls.", room.Name()))
		}
		addToBuffer(client, "CMD", "Created a personal hub room.", false)
		logger.WriteAudit(fmt.Sprintf("HUB | %s created personal hub '%s' (id %d)", oocDisplayName(client), newHub.Name(), newHub.ID()))
		return
	}

	if len(args) > 0 && strings.EqualFold(args[0], "list") {
		if h == nil {
			client.SendServerMessage("You are not in a hub.")
			return
		}
		names := h.GMNames()
		if len(names) == 0 {
			client.SendServerMessage(fmt.Sprintf("🏨 %s has no GM right now. Run /gm to claim it.", h.Name()))
			return
		}
		client.SendServerMessage(fmt.Sprintf("🏨 %s GM(s): %s", h.Name(), strings.Join(names, ", ")))
		return
	}

	if h == nil {
		// Claim a plain area as a hub root.
		a := client.Area()
		if a == firstArea() && (config == nil || !config.AllowLobbyClaim) {
			client.SendServerMessage("The lobby (area 0) cannot become a hub. Pick another room, or use /gm new [name] to create your own.")
			return
		}
		if other := hubSelfAlreadyGM(client.Ipid(), nil); other != nil {
			client.SendServerMessage(fmt.Sprintf("You are already a GM of hub %q. Use /ungm there first.", other.Name()))
			return
		}
		newHub, errMsg := createHub(client, a)
		if errMsg != "" {
			client.SendServerMessage(errMsg)
			return
		}
		hubBroadcast(newHub, fmt.Sprintf("🏨 %s turned this area into a hub. It is punishment-free while it exists. Add rooms with /hub area add <name>.", oocDisplayName(client)))
		sendCMArup()
		client.SendServerMessage(fmt.Sprintf("You are now the GM of %q. Run /hub for the controls, /hub area add <name> to expand it.", newHub.Name()))
		addToBuffer(client, "CMD", "Claimed this area as a hub.", false)
		logger.WriteAudit(fmt.Sprintf("HUB | %s claimed hub '%s' (id %d) in area %s", oocDisplayName(client), newHub.Name(), newHub.ID(), a.Name()))
		return
	}

	// Already in a hub: report, reclaim during the grace window, or nominate.
	if len(args) == 0 {
		if h.isGM(client.Ipid()) {
			client.SendServerMessage(fmt.Sprintf("You are already a GM of %q. Use /gm <uid> to nominate someone, or /ungm to step down.", h.Name()))
			return
		}
		if h.GMCount() == 0 {
			if h.addGM(client.Ipid()) {
				hubBroadcast(h, fmt.Sprintf("🏨 %s reclaimed this hub as GM.", oocDisplayName(client)))
				sendCMArup()
				client.SendServerMessage(fmt.Sprintf("You are now the GM of %q — the collapse was cancelled.", h.Name()))
			}
			return
		}
		client.SendServerMessage(fmt.Sprintf("This hub already has a GM (%s).", strings.Join(h.GMNames(), ", ")))
		return
	}

	if denyHubManage(client, h) {
		return
	}
	var targets []*Client
	if args[0] == "*" {
		clients.ForEach(func(c *Client) {
			if c.Uid() != -1 && c.Ipid() == client.Ipid() && c.Area() != nil && h.hasArea(c.Area()) {
				targets = append(targets, c)
			}
		})
	} else {
		targets = getUidList(strings.Split(strings.Join(args, " "), ","))
	}
	var count int
	var report string
	for _, c := range targets {
		if c.Area() == nil || !h.hasArea(c.Area()) {
			client.SendServerMessage(fmt.Sprintf("You can only nominate people who are inside this hub; [%v] is not.", c.Uid()))
			continue
		}
		if h.isGM(c.Ipid()) {
			continue
		}
		if other := hubSelfAlreadyGM(c.Ipid(), h); other != nil {
			client.SendServerMessage(fmt.Sprintf("[%v] is already a GM of hub %q.", c.Uid(), other.Name()))
			continue
		}
		if h.addGM(c.Ipid()) {
			if c.Area() != nil {
				// GM and CM are the same thing inside a hub.
				c.Area().AddCM(c.Uid())
			}
			c.SendServerMessage("You are now a GM of this hub.")
			count++
			report += fmt.Sprintf("%v, ", c.Uid())
		}
	}
	report = strings.TrimSuffix(report, ", ")
	client.SendServerMessage(fmt.Sprintf("Added %v GM(s).", count))
	if count > 0 {
		hubBroadcast(h, fmt.Sprintf("🏨 %s joined as GM.", report))
		addToBuffer(client, "CMD", fmt.Sprintf("Nominated GMs: %v.", report), false)
		logger.WriteAudit(fmt.Sprintf("HUB | %s nominated GMs %v in hub '%s'", oocDisplayName(client), report, h.Name()))
	}
	sendCMArup()
}

// cmdUngm handles /ungm: step down, or (GM/mod) demote other GMs. Moderators
// can demote a GM from anywhere; everyone else must be standing in the hub they
// manage. Demotion also strips the CM rights the hub handed out, so a demoted
// GM cannot keep controlling the rooms through /cm.
func cmdUngm(client *Client, args []string, usage string) {
	if !hubEnabled() {
		client.SendServerMessage("Hubs are disabled on this server.")
		return
	}
	isMod := permissions.IsModerator(client.Perms())

	if len(args) == 0 {
		// Prefer the hub the caller is standing in; otherwise release the hub
		// they own even if they have walked out of it.
		var owned []*Hub
		if h := hubForArea(client.Area()); h != nil && h.isGM(client.Ipid()) {
			owned = append(owned, h)
		} else {
			for _, h := range hubListSnapshot() {
				if h.isGM(client.Ipid()) {
					owned = append(owned, h)
				}
			}
		}
		if len(owned) == 0 {
			client.SendServerMessage("You are not a GM of a hub.")
			return
		}
		for _, h := range owned {
			if removeHubGM(h, client.Ipid()) {
				client.SendServerMessage(fmt.Sprintf("You are no longer a GM of %q.", h.Name()))
				hubBroadcast(h, fmt.Sprintf("🏨 %s stepped down as GM.", oocDisplayName(client)))
				logger.WriteAudit(fmt.Sprintf("HUB | %s stepped down from hub '%s'", oocDisplayName(client), h.Name()))
				if h.GMCount() == 0 {
					scheduleHubCollapse(h)
					client.SendServerMessage(fmt.Sprintf("%q has no GM left — it will collapse unless a GM returns (/gm).", h.Name()))
				}
			}
		}
		sendCMArup()
		return
	}

	var scope *Hub
	if !isMod {
		scope = requireHub(client)
		if scope == nil {
			return
		}
		if denyHubManage(client, scope) {
			return
		}
	}
	targets := getUidList(strings.Split(strings.Join(args, " "), ","))
	if len(targets) == 0 {
		client.SendServerMessage("No matching GMs were found.")
		return
	}
	affected := map[*Hub]int{}
	seen := map[string]bool{}
	var removed int
	for _, c := range targets {
		if seen[c.Ipid()] {
			continue
		}
		seen[c.Ipid()] = true
		var hubs []*Hub
		if isMod {
			for _, h := range hubListSnapshot() {
				if h.isGM(c.Ipid()) {
					hubs = append(hubs, h)
				}
			}
			if len(hubs) == 0 {
				client.SendServerMessage(fmt.Sprintf("[%v] is not a GM of any hub.", c.Uid()))
				continue
			}
		} else if scope.isGM(c.Ipid()) {
			hubs = append(hubs, scope)
		} else {
			client.SendServerMessage(fmt.Sprintf("[%v] is not a GM of this hub.", c.Uid()))
			continue
		}
		for _, h := range hubs {
			if removeHubGM(h, c.Ipid()) {
				removed++
				affected[h]++
				c.SendServerMessage(fmt.Sprintf("You are no longer a GM of %q.", h.Name()))
			}
		}
	}
	if removed == 0 {
		client.SendServerMessage("No matching GMs were removed.")
		return
	}
	sendCMArup()
	for h, n := range affected {
		hubBroadcast(h, fmt.Sprintf("🏨 %d GM(s) were demoted.", n))
		logger.WriteAudit(fmt.Sprintf("HUB | %s demoted %d GM(s) in hub '%s'", oocDisplayName(client), n, h.Name()))
		if h.GMCount() == 0 {
			scheduleHubCollapse(h)
			client.SendServerMessage(fmt.Sprintf("%q has no GM left — it will collapse unless a GM returns (/gm).", h.Name()))
		}
	}
	client.SendServerMessage(fmt.Sprintf("Demoted %d GM(s).", removed))
	addToBuffer(client, "CMD", fmt.Sprintf("Demoted %d GM(s).", removed), false)
}

// cmdHub is the /hub controller router.
func cmdHub(client *Client, args []string, usage string) {
	if !hubEnabled() {
		client.SendServerMessage("Hubs are disabled on this server.")
		return
	}
	if len(args) == 0 {
		printHubInfo(client, requireHub(client))
		return
	}
	sub := strings.ToLower(args[0])
	rest := args[1:]
	switch sub {
	case "info":
		printHubInfo(client, requireHub(client))
	case "list":
		printHubList(client)
	case "rename":
		if len(rest) == 0 {
			client.SendServerMessage("Usage: /hub rename <name>")
			return
		}
		hubRename(client, strings.Join(rest, " "))
	case "desc", "description":
		hubSetDescription(client, rest)
	case "areas", "rooms":
		printHubAreas(client)
	case "area", "room":
		cmdHubArea(client, rest)
	case "music":
		cmdHubMusic(client, rest)
	case "hide":
		hubHide(client, rest)
	case "move":
		cmdHubMove(client, rest)
	case "eject", "kick":
		cmdHubEject(client, rest)
	case "transfer":
		cmdHubTransfer(client, rest)
	case "demote", "ungm":
		cmdUngm(client, rest, usage)
	case "save", "export":
		hubSaveConfig(client, rest)
	case "load", "import":
		hubLoadCode(client, rest)
	case "close":
		cmdHubClose(client, rest)
	default:
		client.SendServerMessage("Unknown /hub subcommand.\n" + hubUsage)
	}
}

// printHubInfo renders the hub card.
func printHubInfo(client *Client, h *Hub) {
	if h == nil {
		return
	}
	root := h.Root()
	rootName := "?"
	if root != nil {
		rootName = root.Name()
	}
	gms := h.GMNames()
	gmText := "FREE — /gm to claim"
	if len(gms) > 0 {
		gmText = strings.Join(gms, ", ")
	}
	desc := h.Description()
	if desc == "" {
		desc = "(no description — /hub desc <text>)"
	}
	mode := "append to the server list"
	if h.replaceMusicEnabled() {
		mode = "replace the server list"
	}
	client.SendServerMessage(fmt.Sprintf(
		"🏨 Hub [%d] %s\nGM(s): %s\nRoot room: %s\nRooms: %d\nPlayers: %d\nMusic: %d track(s), %s\n🛡 Punishment-free while the hub exists\n%s\n%s",
		h.ID(), h.Name(), gmText, rootName, h.AreaCount(), hubPlayerCount(h),
		len(h.MusicEntries()), mode, desc, hubUsage))
}

// printHubList renders every active hub.
func printHubList(client *Client) {
	hubs := hubListSnapshot()
	if len(hubs) == 0 {
		client.SendServerMessage("There are no hubs right now. Use /gm in an area to create one.")
		return
	}
	var b strings.Builder
	b.WriteString("🏨 Active hubs\n")
	for _, h := range hubs {
		gms := h.GMNames()
		gmText := "FREE"
		if len(gms) > 0 {
			gmText = strings.Join(gms, ", ")
		}
		fmt.Fprintf(&b, "[%d] %s — %d room(s), %d player(s) — GM: %s\n", h.ID(), h.Name(), h.AreaCount(), hubPlayerCount(h), gmText)
	}
	client.SendServerMessage(strings.TrimSuffix(b.String(), "\n"))
}

// printHubAreas lists the hub's rooms with their indexes.
func printHubAreas(client *Client) {
	h := requireHub(client)
	if h == nil {
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "🏨 %s rooms\n", h.Name())
	for i, a := range h.Areas() {
		marker := ""
		if a == h.Root() {
			marker = " (root)"
		}
		if client.Area() == a {
			marker += " ◽ you"
		}
		fmt.Fprintf(&b, "#%d %s — %d player(s)%s\n", i+1, a.Name(), a.PlayerCount(), marker)
	}
	client.SendServerMessage(strings.TrimSuffix(b.String(), "\n"))
}

// hubRename renames the hub after running the same censor pipeline a room name
// goes through.
func hubRename(client *Client, name string) {
	h := requireHub(client)
	if h == nil {
		return
	}
	if denyHubManage(client, h) {
		return
	}
	name = strings.TrimSpace(name)
	if reason := hubNameRejection(h, name); reason != "" {
		client.SendServerMessage(reason)
		return
	}
	m, result, kickAfter := autoModCheckTiered(client, name, "hub rename")
	if m.Matched && m.Entry.Severity == SeverityNuke {
		applyAutoModNuke(client, m, "hub rename", name)
		return
	}
	raidGuardOnWordHit(client, m)
	switch result {
	case autoModBlocked:
		if kickAfter {
			client.KickForCensorTrip()
		}
		return
	case autoModShadow:
		client.SendServerMessage(fmt.Sprintf("Renamed the hub to %q.", name))
		if kickAfter {
			client.KickForCensorTrip()
		}
		return
	}
	old := h.Name()
	h.setName(name)
	areaTopologyMu.Lock()
	republishAreaTopologyLocked()
	areaTopologyMu.Unlock()
	hubBroadcast(h, fmt.Sprintf("🏨 %s renamed the hub to %q.", oocDisplayName(client), name))
	logger.WriteAudit(fmt.Sprintf("HUB | %s renamed hub '%s' -> '%s' (id %d)", oocDisplayName(client), old, name, h.ID()))
}

// hubSetDescription sets or prints the hub description.
func hubSetDescription(client *Client, args []string) {
	h := requireHub(client)
	if h == nil {
		return
	}
	flags := flag.NewFlagSet("", 0)
	flags.SetOutput(io.Discard)
	clear := flags.Bool("c", false, "")
	flags.Parse(args)
	if len(args) == 0 {
		if desc := h.Description(); desc != "" {
			client.SendServerMessage("Hub description: " + desc)
		} else {
			client.SendServerMessage("This hub has no description. Set one with /hub desc <text>.")
		}
		return
	}
	if denyHubManage(client, h) {
		return
	}
	if *clear {
		h.setDescription("")
		hubBroadcast(h, fmt.Sprintf("🏨 %s cleared the hub description.", oocDisplayName(client)))
		return
	}
	text := strings.Join(flags.Args(), " ")
	h.setDescription(text)
	hubBroadcast(h, fmt.Sprintf("🏨 %s updated the hub description.", oocDisplayName(client)))
}

// cmdHubArea handles /hub area add|remove|rename.
func cmdHubArea(client *Client, args []string) {
	h := requireHub(client)
	if h == nil {
		return
	}
	if len(args) == 0 {
		client.SendServerMessage("Usage: /hub area add <name> | /hub area remove <#|name> | /hub area rename <#|name> <new name>")
		return
	}
	sub := strings.ToLower(args[0])
	rest := args[1:]
	if denyHubManage(client, h) {
		return
	}
	switch sub {
	case "add", "create":
		if len(rest) == 0 {
			client.SendServerMessage("Usage: /hub area add <name>")
			return
		}
		name := strings.Join(rest, " ")
		room, errMsg := createHubSubArea(h, name)
		if errMsg != "" {
			client.SendServerMessage(errMsg)
			return
		}
		hubBroadcast(h, fmt.Sprintf("🏨 %s added the room %q to this hub.", oocDisplayName(client), room.Name()))
		client.SendServerMessage(fmt.Sprintf("Added room %q. It now appears when the hub is expanded in the area list.", room.Name()))
		addToBuffer(client, "CMD", fmt.Sprintf("Added hub room %q.", room.Name()), false)
		logger.WriteAudit(fmt.Sprintf("HUB | %s added room '%s' to hub '%s'", oocDisplayName(client), room.Name(), h.Name()))
	case "remove", "delete":
		if len(rest) == 0 {
			client.SendServerMessage("Usage: /hub area remove <#|name>")
			return
		}
		token := rest[0]
		if _, err := strconv.Atoi(strings.TrimPrefix(token, "#")); err != nil {
			token = strings.Join(rest, " ")
		}
		target := resolveHubArea(h, token)
		if target == nil {
			client.SendServerMessage("No such room in this hub.")
			return
		}
		name := target.Name()
		if errMsg := removeHubSubArea(h, target); errMsg != "" {
			client.SendServerMessage(errMsg)
			return
		}
		hubBroadcast(h, fmt.Sprintf("🏨 %s removed the room %q.", oocDisplayName(client), name))
		client.SendServerMessage(fmt.Sprintf("Removed room %q; everyone inside was moved to the hub root.", name))
		addToBuffer(client, "CMD", fmt.Sprintf("Removed hub room %q.", name), false)
		logger.WriteAudit(fmt.Sprintf("HUB | %s removed room '%s' from hub '%s'", oocDisplayName(client), name, h.Name()))
	case "rename":
		if len(rest) < 2 {
			client.SendServerMessage("Usage: /hub area rename <#|name> <new name>")
			return
		}
		target := resolveHubArea(h, rest[0])
		if target == nil {
			client.SendServerMessage("No such room in this hub. Rooms with spaces in their name must be targeted by #index (see /hub areas).")
			return
		}
		newName := strings.Join(rest[1:], " ")
		if errMsg := renameHubSubArea(h, target, newName); errMsg != "" {
			client.SendServerMessage(errMsg)
			return
		}
		hubBroadcast(h, fmt.Sprintf("🏨 %s renamed the room to %q.", oocDisplayName(client), newName))
		addToBuffer(client, "CMD", fmt.Sprintf("Renamed hub room to %q.", newName), false)
		logger.WriteAudit(fmt.Sprintf("HUB | %s renamed room '%s' -> '%s' in hub '%s'", oocDisplayName(client), target.Name(), newName, h.Name()))
	default:
		client.SendServerMessage("Usage: /hub area add <name> | /hub area remove <#|name> | /hub area rename <#|name> <new name>")
	}
}

// hubHide toggles whether the hub's player counts are hidden in the area list.
func hubHide(client *Client, args []string) {
	h := requireHub(client)
	if h == nil {
		return
	}
	if denyHubManage(client, h) {
		return
	}
	state := !h.HideCounts()
	if len(args) > 0 {
		switch strings.ToLower(args[0]) {
		case "on", "true", "1":
			state = true
		case "off", "false", "0":
			state = false
		default:
			client.SendServerMessage("Usage: /hub hide <on|off>")
			return
		}
	}
	h.setHideCounts(state)
	sendPlayerArup()
	if state {
		hubBroadcast(h, "🏨 This hub's player counts are now hidden from the area list.")
	} else {
		hubBroadcast(h, "🏨 This hub's player counts are visible again.")
	}
}

// cmdHubMusic handles /hub music list|add|remove|clear|replace|refresh.
func cmdHubMusic(client *Client, args []string) {
	h := requireHub(client)
	if h == nil {
		return
	}
	if len(args) == 0 {
		client.SendServerMessage("Usage: /hub music list | add <track|url> | remove <#|name> | clear | replace [on|off] | refresh")
		return
	}
	sub := strings.ToLower(args[0])
	rest := args[1:]
	switch sub {
	case "list":
		entries := h.MusicEntries()
		mode := "append"
		if h.replaceMusicEnabled() {
			mode = "replace"
		}
		if len(entries) == 0 {
			client.SendServerMessage(fmt.Sprintf("This hub has no music of its own (mode: %s). Add one with /hub music add <track|url>.", mode))
			return
		}
		var b strings.Builder
		fmt.Fprintf(&b, "🏨 %s music (%d entries, mode: %s)\n", h.Name(), len(entries), mode)
		for i, entry := range entries {
			fmt.Fprintf(&b, "#%d %s\n", i+1, entry)
		}
		client.SendServerMessage(strings.TrimSuffix(b.String(), "\n"))
	case "add", "append":
		if denyHubManage(client, h) {
			return
		}
		entry := strings.TrimSpace(strings.Join(rest, " "))
		if entry == "" {
			client.SendServerMessage("Usage: /hub music add <track|url>")
			return
		}
		if isMusicURL(entry) {
			if !isAllowedCDN(entry) {
				client.SendServerMessage("Illegal origin: that URL's host is not whitelisted. Add the domain to config/cdns.txt to allow it.")
				return
			}
		} else {
			for _, a := range areaList() {
				if strings.EqualFold(a.Name(), entry) {
					client.SendServerMessage("That is an area name; using it as a hub track would make the room unreachable by click.")
					return
				}
			}
		}
		count, ok := h.addMusicEntry(entry)
		if !ok {
			client.SendServerMessage("This hub's music list is full.")
			return
		}
		broadcastHubMusic(h)
		client.SendServerMessage(fmt.Sprintf("Added %q to the hub music list (%d entries).", entry, count))
		addToBuffer(client, "MUSIC", fmt.Sprintf("Added hub track %q.", entry), false)
	case "remove", "delete":
		if denyHubManage(client, h) {
			return
		}
		if len(rest) == 0 {
			client.SendServerMessage("Usage: /hub music remove <#|name>")
			return
		}
		entries := h.MusicEntries()
		idx := -1
		if n, err := strconv.Atoi(strings.TrimPrefix(rest[0], "#")); err == nil {
			idx = n - 1
		} else {
			name := strings.Join(rest, " ")
			for i, entry := range entries {
				if strings.EqualFold(entry, name) {
					idx = i
					break
				}
			}
		}
		removed := h.removeMusicEntry(idx)
		if removed == "" {
			client.SendServerMessage("No such entry in this hub's music list.")
			return
		}
		broadcastHubMusic(h)
		client.SendServerMessage(fmt.Sprintf("Removed %q from the hub music list.", removed))
	case "clear":
		if denyHubManage(client, h) {
			return
		}
		h.clearMusic()
		broadcastHubMusic(h)
		client.SendServerMessage("Cleared this hub's music list.")
	case "replace":
		if denyHubManage(client, h) {
			return
		}
		state := !h.replaceMusicEnabled()
		if len(rest) > 0 {
			switch strings.ToLower(rest[0]) {
			case "on", "true", "1":
				state = true
			case "off", "false", "0":
				state = false
			default:
				client.SendServerMessage("Usage: /hub music replace [on|off]")
				return
			}
		}
		h.setReplaceMusic(state)
		broadcastHubMusic(h)
		if state {
			hubBroadcast(h, "🎵 Hub music now REPLACES the server music list for this hub.")
		} else {
			hubBroadcast(h, "🎵 Hub music now appends to the server music list for this hub.")
		}
	case "refresh":
		if denyHubManage(client, h) {
			return
		}
		broadcastHubMusic(h)
		client.SendServerMessage("Refreshed the music list for everyone in this hub.")
	default:
		client.SendServerMessage("Usage: /hub music list | add <track|url> | remove <#|name> | clear | replace [on|off] | refresh")
	}
}

// cmdToggleReplaceMusic is the KFO-parity alias for /hub music replace.
func cmdToggleReplaceMusic(client *Client, args []string, usage string) {
	h := requireHub(client)
	if h == nil {
		return
	}
	if denyHubManage(client, h) {
		return
	}
	state := !h.replaceMusicEnabled()
	if len(args) > 0 {
		switch strings.ToLower(args[0]) {
		case "on", "true", "1":
			state = true
		case "off", "false", "0":
			state = false
		default:
			client.SendServerMessage("Usage: /toggle_replace_music [on|off]")
			return
		}
	}
	h.setReplaceMusic(state)
	broadcastHubMusic(h)
	if state {
		hubBroadcast(h, "🎵 Hub music will now replace the server music list.")
	} else {
		hubBroadcast(h, "🎵 Hub music will now append to the server music list.")
	}
}

// cmdHubMove moves a player between rooms of the caller's hub. It deliberately
// refuses any source or destination outside that hub: this is an in-hub staging
// tool, not a substitute for /move.
func cmdHubMove(client *Client, args []string) {
	if len(args) < 2 {
		client.SendServerMessage("Usage: /hub move <uid> <room>")
		return
	}
	h := requireHub(client)
	if h == nil {
		return
	}
	if denyHubManage(client, h) {
		return
	}
	uid, err := strconv.Atoi(args[0])
	if err != nil {
		client.SendServerMessage("Invalid UID.")
		return
	}
	target, err := getClientByUid(uid)
	if err != nil {
		client.SendServerMessage(fmt.Sprintf("No client with UID %d.", uid))
		return
	}
	dest := resolveHubArea(h, strings.Join(args[1:], " "))
	if dest == nil {
		client.SendServerMessage("That destination is not one of this hub's areas.")
		return
	}
	if hubForArea(target.Area()) != h {
		client.SendServerMessage("That player is not in one of this hub's areas — /hub move only moves players already inside the hub.")
		return
	}
	if target.Area() == dest {
		client.SendServerMessage("That player is already in that room.")
		return
	}
	if !target.ChangeArea(dest) {
		client.SendServerMessage("Could not move that player (the room may be locked or they may be jailed).")
		return
	}
	target.SendServerMessage(fmt.Sprintf("A GM moved you to %v.", dest.Name()))
	client.SendServerMessage(fmt.Sprintf("Moved [%v] %v to %v.", target.Uid(), oocDisplayName(target), dest.Name()))
	addToBuffer(client, "CMD", fmt.Sprintf("Hub-moved [%v] to %v.", target.Uid(), dest.Name()), false)
}

// cmdHubEject removes a player from the hub by moving them to the hub root.
func cmdHubEject(client *Client, args []string) {
	if len(args) < 1 {
		client.SendServerMessage("Usage: /hub eject <uid>")
		return
	}
	h := requireHub(client)
	if h == nil {
		return
	}
	if denyHubManage(client, h) {
		return
	}
	uid, err := strconv.Atoi(args[0])
	if err != nil {
		client.SendServerMessage("Invalid UID.")
		return
	}
	target, err := getClientByUid(uid)
	if err != nil {
		client.SendServerMessage(fmt.Sprintf("No client with UID %d.", uid))
		return
	}
	if hubForArea(target.Area()) != h {
		client.SendServerMessage("That player is not in this hub.")
		return
	}
	root := h.Root()
	if root == nil || target.Area() == root {
		client.SendServerMessage("That player is already in the hub's root room.")
		return
	}
	if h.isGM(target.Ipid()) && !permissions.IsModerator(client.Perms()) {
		client.SendServerMessage("You cannot eject another GM of this hub.")
		return
	}
	if !target.ChangeArea(root) {
		client.SendServerMessage("Could not move that player out (the root room may be locked or they may be jailed).")
		return
	}
	target.SendServerMessage(fmt.Sprintf("A GM moved you out of the hub's rooms, back to %v.", root.Name()))
	client.SendServerMessage(fmt.Sprintf("Ejected [%v] %v back to the hub root.", target.Uid(), oocDisplayName(target)))
	addToBuffer(client, "CMD", fmt.Sprintf("Ejected [%v] from the hub rooms.", target.Uid()), false)
}

// cmdHubTransfer hands GM ownership to another player inside the hub.
func cmdHubTransfer(client *Client, args []string) {
	if len(args) < 1 {
		client.SendServerMessage("Usage: /hub transfer <uid>")
		return
	}
	h := requireHub(client)
	if h == nil {
		return
	}
	if denyHubManage(client, h) {
		return
	}
	uid, err := strconv.Atoi(args[0])
	if err != nil {
		client.SendServerMessage("Invalid UID.")
		return
	}
	target, err := getClientByUid(uid)
	if err != nil {
		client.SendServerMessage(fmt.Sprintf("No client with UID %d.", uid))
		return
	}
	if target == client {
		client.SendServerMessage("You are already a GM here.")
		return
	}
	if hubForArea(target.Area()) != h {
		client.SendServerMessage("You can only transfer a hub to someone inside it.")
		return
	}
	if h.isGM(target.Ipid()) {
		client.SendServerMessage("That player is already a GM of this hub.")
		return
	}
	if other := hubSelfAlreadyGM(target.Ipid(), h); other != nil {
		client.SendServerMessage(fmt.Sprintf("That player is already a GM of hub %q.", other.Name()))
		return
	}
	h.addGM(target.Ipid())
	if h.isGM(client.Ipid()) {
		removeHubGM(h, client.Ipid())
		client.SendServerMessage("You are no longer a GM of this hub.")
	}
	target.SendServerMessage("You are now a GM of this hub.")
	hubBroadcast(h, fmt.Sprintf("🏨 %s transferred the hub to %s.", oocDisplayName(client), oocDisplayName(target)))
	sendCMArup()
	logger.WriteAudit(fmt.Sprintf("HUB | %s transferred hub '%s' to %s", oocDisplayName(client), h.Name(), oocDisplayName(target)))
}

// hubSaveConfig handles /hub save [code|json|link]. The server deliberately
// writes nothing to disk: the GM keeps the code or JSON themselves, or gets a
// link to a temporary in-memory download that deletes itself.
func hubSaveConfig(client *Client, args []string) {
	h := requireHub(client)
	if h == nil {
		return
	}
	if denyHubManage(client, h) {
		return
	}
	mode := "code"
	if len(args) > 0 {
		mode = strings.ToLower(args[0])
	}
	switch mode {
	case "code", "string":
		hubSaveCode(client, h)
	case "json":
		hubSaveJSON(client, h)
	case "link", "url", "download":
		hubSaveLink(client, h)
	default:
		client.SendServerMessage(hubSaveHelpText)
	}
}

// hubSaveCode prints a copyable HUB1.… configuration code.
func hubSaveCode(client *Client, h *Hub) {
	code, err := exportHubCode(h)
	if err != nil {
		client.SendServerMessage("Could not build a hub config code: " + err.Error())
		return
	}
	client.SendServerMessage(fmt.Sprintf("Hub config code for %q (copy it somewhere safe; this server stores nothing):", h.Name()))
	client.SendServerMessage(code)
	client.SendServerMessage("Import it anywhere with: /hub import <code>")
	addToBuffer(client, "CMD", "Saved the hub configuration as a local code.", false)
	logger.WriteAudit(fmt.Sprintf("HUB | %s exported hub '%s' (id %d) as a code", oocDisplayName(client), h.Name(), h.ID()))
}

// hubSaveJSON prints the hub config JSON itself, one line, ready to paste into
// /hub import or to edit.
func hubSaveJSON(client *Client, h *Hub) {
	raw, err := exportHubJSON(h)
	if err != nil {
		client.SendServerMessage("Could not build the hub config JSON: " + err.Error())
		return
	}
	client.SendServerMessage(fmt.Sprintf("Hub config JSON for %q, one line (copy it somewhere safe; this server stores nothing):", h.Name()))
	client.SendServerMessage(string(raw))
	client.SendServerMessage("Import it anywhere with: /hub import <json> — or use /hub save link for a download file")
	addToBuffer(client, "CMD", "Saved the hub configuration as JSON.", false)
	logger.WriteAudit(fmt.Sprintf("HUB | %s exported hub '%s' (id %d) as JSON", oocDisplayName(client), h.Name(), h.ID()))
}

// hubSaveLink stores a temporary download of the hub JSON and prints its link.
func hubSaveLink(client *Client, h *Hub) {
	link, ttl, err := createHubExportLink(h)
	if err != nil {
		client.SendServerMessage("Could not create a hub download link: " + err.Error())
		return
	}
	client.SendServerMessage(fmt.Sprintf("Temporary hub download for %q (deleted after the first download or in %s):",
		h.Name(), formatHubExportTTL(ttl)))
	client.SendServerMessage(link)
	client.SendServerMessage("Download it, upload the .json file to Discord or Catbox, then run: /hub import <link> — or import this link directly: /hub import " + link)
	addToBuffer(client, "CMD", "Created a temporary hub download link.", false)
	logger.WriteAudit(fmt.Sprintf("HUB | %s exported hub '%s' (id %d) as a temporary download", oocDisplayName(client), h.Name(), h.ID()))
}

// formatHubExportTTL renders a link lifetime the way players read it.
func formatHubExportTTL(ttl time.Duration) string {
	if ttl >= time.Minute && ttl%time.Minute == 0 {
		minutes := int(ttl / time.Minute)
		if minutes == 1 {
			return "1 minute"
		}
		return fmt.Sprintf("%d minutes", minutes)
	}
	seconds := int(ttl / time.Second)
	if seconds == 1 {
		return "1 second"
	}
	return fmt.Sprintf("%d seconds", seconds)
}

// hubLoadCode restores a hub from a HUB1.… code, the hub config JSON itself, or
// a link to a JSON file (this server's temporary download, or a cdns.txt host).
// Inside a hub the caller manages, it updates that hub; outside one it creates
// a new personal hub room from the exported layout. Bare, it prints the
// step-by-step guide.
func hubLoadCode(client *Client, args []string) {
	if len(args) == 0 {
		client.SendServerMessage(hubImportHelpText())
		return
	}
	h := hubForArea(client.Area())
	if h != nil && !canManageHub(client, h) {
		client.SendServerMessage("Only this hub's GM can load a config into it. Use /gm new first, or run /hub import outside a hub.")
		return
	}
	exp, ownToken, err := resolveHubImport(strings.Join(args, " "))
	if err != nil {
		client.SendServerMessage(err.Error())
		return
	}
	newlyCreated := false
	if h == nil {
		rootName := ""
		var root hubExportRoom
		if len(exp.Rooms) > 0 {
			root = exp.Rooms[0]
			rootName = strings.TrimSpace(root.Name)
		}
		if rootName == "" {
			rootName = strings.TrimSpace(exp.Name)
		}
		bg := safeImportBackground(root.Background)
		newHub, _, errMsg := createPersonalHub(client, rootName, bg, root.Doc, root.Description)
		if newHub == nil && rootName != "" {
			// The exported root name may now be taken; fall back to the normal
			// personal-room name and keep the rest of the layout.
			newHub, _, errMsg = createPersonalHub(client, "", bg, root.Doc, root.Description)
		}
		if newHub == nil {
			client.SendServerMessage(errMsg)
			return
		}
		h = newHub
		newlyCreated = true
		if errMsg != "" {
			client.SendServerMessage(errMsg)
		}
	}
	applyHubExportMeta(h, exp)
	created, updated, skipped := applyHubExportRooms(h, exp)
	if ownToken != "" {
		// The temporary download the config came from is used up once it loaded.
		removeHubExportLink(ownToken)
	}
	areaTopologyMu.Lock()
	republishAreaTopologyLocked()
	areaTopologyMu.Unlock()
	broadcastHubMusic(h)
	sendCMArup()
	hubBroadcast(h, fmt.Sprintf("🏨 %s loaded a saved hub configuration.", oocDisplayName(client)))
	summary := fmt.Sprintf("Hub config loaded into %q: %d room(s) created, %d updated.", h.Name(), created, updated)
	if len(skipped) > 0 {
		summary += " Skipped: " + strings.Join(skipped, "; ")
	}
	client.SendServerMessage(summary)
	if newlyCreated {
		client.SendServerMessage("A personal hub room was created for it; it will be deleted when the hub has no GM left.")
	}
	addToBuffer(client, "CMD", "Loaded a hub configuration.", false)
	logger.WriteAudit(fmt.Sprintf("HUB | %s imported hub '%s' (id %d): %d created, %d updated", oocDisplayName(client), h.Name(), h.ID(), created, updated))
}

// cmdHubClose collapses the hub after an explicit confirmation.
func cmdHubClose(client *Client, args []string) {
	h := requireHub(client)
	if h == nil {
		return
	}
	if denyHubManage(client, h) {
		return
	}
	if len(args) == 0 || !strings.EqualFold(args[0], "confirm") {
		client.SendServerMessage(fmt.Sprintf("This deletes every room added to %q and moves everyone to its root room. Run /hub close confirm to proceed.", h.Name()))
		return
	}
	name := h.Name()
	collapseHub(h, "its GM closed it")
	client.SendServerMessage(fmt.Sprintf("Hub %q collapsed; this area is a normal room again.", name))
	addToBuffer(client, "CMD", fmt.Sprintf("Closed hub %q.", name), false)
	logger.WriteAudit(fmt.Sprintf("HUB | %s closed hub '%s'", oocDisplayName(client), name))
}
