/* Athena - A server for Attorney Online 2 written in Go
Copyright (C) 2022 MangosArentLiterature <mango@transmenace.dev>

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published
by the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program.  If not, see <https://www.gnu.org/licenses/>. */

package bot

import (
	"fmt"
	"strings"

	"github.com/bwmarrin/discordgo"
)

// commandHelp maps command names to their usage, description, permissions, and example.
var commandHelp = map[string]struct {
	usage   string
	desc    string
	perms   string
	example string
	related []string
}{
	"help":               {"/help [command]", "Display all commands or detailed info for a specific command.", "None", "/help ban", []string{}},
	"players":            {"/players", "List all currently connected players.", "Moderator", "/players", []string{"info", "find", "status"}},
	"info":               {"/info <player>", "Get detailed information about a specific player (UID, character, area, IPID).", "Moderator", "/info 5", []string{"find", "players"}},
	"find":               {"/find <player>", "Find which area a player is currently in.", "Moderator", "/find Phoenix", []string{"info", "players"}},
	"status":             {"/status", "Get server status, player count, and area statistics.", "Moderator", "/status", []string{"players"}},
	"mute":               {"/mute <player> [duration] [reason]", "Mute a player from IC and OOC chat.", "Moderator", "/mute 3 30m Spamming", []string{"unmute", "gag"}},
	"unmute":             {"/unmute <player>", "Remove a mute from a player.", "Moderator", "/unmute 3", []string{"mute"}},
	"ban":                {"/ban <player> [duration] <reason>", "Ban a player from the server.", "Moderator", "/ban 3 3d Rule violation", []string{"unban", "kick"}},
	"unban":              {"/unban <id>", "Unban a player by their ban ID.", "Moderator", "/unban 42", []string{"ban", "banlist"}},
	"kick":               {"/kick <player> [reason]", "Kick a player from the server.", "Moderator", "/kick 3 Disconnecting", []string{"ban", "mute"}},
	"gag":                {"/gag <player>", "Prevent a player from speaking in IC chat.", "Moderator", "/gag 3", []string{"ungag", "mute"}},
	"ungag":              {"/ungag <player>", "Remove a gag from a player.", "Moderator", "/ungag 3", []string{"gag"}},
	"warn":               {"/warn <player> <reason>", "Issue a formal warning to a player.", "Moderator", "/warn 3 Spamming OOC", []string{"warnings"}},
	"warnings":           {"/warnings <player>", "View all warnings issued to a player.", "Moderator", "/warnings 3", []string{"warn"}},
	"parrot":             {"/parrot <player> [duration]", "Make a player repeat random parrot messages.", "Moderator", "/parrot 3 10m", []string{"roulette"}},
	"drunk":              {"/drunk <player> [duration]", "Apply a drunk text effect to a player's messages.", "Moderator", "/drunk 3 1h", []string{"stutterstep"}},
	"slowpoke":           {"/slowpoke <player> [duration]", "Slow down a player's message rate.", "Moderator", "/slowpoke 3 30m", []string{"roulette"}},
	"roulette":           {"/roulette <player> [duration]", "Apply a random punishment to a player.", "Moderator", "/roulette 3 15m", []string{"parrot", "drunk"}},
	"spotlight":          {"/spotlight <player> [duration]", "Force a player's messages to appear with an announcement prefix.", "Moderator", "/spotlight 3 20m", []string{"whisper"}},
	"whisper":            {"/whisper <player> [duration]", "Force a player into whisper mode.", "Moderator", "/whisper 3 10m", []string{"spotlight"}},
	"stutterstep":        {"/stutterstep <player> [duration]", "Apply a stutter effect to a player's messages.", "Moderator", "/stutterstep 3 10m", []string{"drunk"}},
	"backward":           {"/backward <player> [duration]", "Reverse all of a player's messages.", "Moderator", "/backward 3 15m", []string{"drunk"}},
	"pm":                 {"/pm <player> <message>", "Send a private server message to a player.", "Moderator", "/pm 3 Hello!", []string{"announce"}},
	"announce":           {"/announce <message>", "Send a server-wide announcement to all players.", "Moderator", "/announce Welcome everyone!", []string{"pm", "announce_player"}},
	"announce_player":    {"/announce_player <player> <message>", "Send an announcement to a specific player.", "Moderator", "/announce_player 3 You're special!", []string{"announce", "pm"}},
	"useralert":          {"/useralert <player> <message>", "Send a popup alert (BB packet) to a specific player.", "Moderator", "/useralert 3 Stop spamming OOC", []string{"useralert_global", "announce_player"}},
	"useralert_global":   {"/useralert_global <message>", "Send a popup alert (BB packet) to every connected player.", "Moderator", "/useralert_global Maintenance in 10 minutes", []string{"useralert", "announce"}},
	"forcemove":          {"/forcemove <player> <area>", "Force move a player to a specified area.", "Moderator", "/forcemove 3 Courtroom", []string{"cleararea"}},
	"cleararea":          {"/cleararea <area>", "Force move all players out of an area.", "Moderator", "/cleararea Lobby", []string{"forcemove", "lock"}},
	"lock":               {"/lock <area>", "Lock an area so only invited players can enter.", "Moderator", "/lock Courtroom", []string{"unlock"}},
	"unlock":             {"/unlock <area>", "Unlock a previously locked area.", "Moderator", "/unlock Courtroom", []string{"lock"}},
	"logs":               {"/logs <player>", "View recent activity logs for a player.", "Moderator", "/logs 3", []string{"auditlog"}},
	"auditlog":           {"/auditlog [filter] [limit]", "View the newest audit-log entries first, paged without truncation (limit defaults to 25).", "Moderator", "/auditlog ban 100", []string{"logs"}},
	"banlist":            {"/banlist", "View the full list of currently banned players.", "Moderator", "/banlist", []string{"ban", "unban"}},
	"restart":            {"/restart", "Restart the server process.", "Administrator", "/restart", []string{"status"}},
	"thesaurusoverload":  {"/thesaurusoverload [-d duration] [-r reason] <uid1>,<uid2>...", "Forces IC messages to use comically pompous synonyms and smug parentheticals (e.g. 'go' → 'peregrinate').", "Moderator", "/thesaurusoverload 5 -d 10m -r \"Stop typing like a normal person\"", []string{"valleygirl", "babytalk", "unpunish"}},
	"valleygirl":         {"/valleygirl [-d duration] [-r reason] <uid1>,<uid2>...", "Injects valley-girl filler words, vowel stretching, and dramatic tone into IC messages (e.g. 'stop' → 'Okay sooo like… literally stoppp??').", "Moderator", "/valleygirl 5 -d 30m -r \"Take a deep breath\"", []string{"thesaurusoverload", "babytalk", "unpunish"}},
	"babytalk":           {"/babytalk [-d duration] [-r reason] <uid1>,<uid2>...", "Converts IC messages to toddler-style baby talk with phonetic substitutions and stage directions (e.g. 'give it back' → 'gib it bac!! *tiny stomp*').", "Moderator", "/babytalk 5 -d 15m -r \"No more grown-up words\"", []string{"valleygirl", "uwu", "unpunish"}},
	"thirdperson":        {"/thirdperson [-d duration] [-r reason] <uid1>,<uid2>...", "Forces IC messages into third-person narration using the player's display name, with automatic mood tags (e.g. 'HELLO??' → 'Phoenix demands an explanation [feral][confused]').", "Moderator", "/thirdperson 5 -d 1h -r \"Narration arc\"", []string{"unreliablenarrator", "spotlight", "unpunish"}},
	"unreliablenarrator": {"/unreliablenarrator [-d duration] [-r reason] <uid1>,<uid2>...", "Makes IC messages sound suspiciously unreliable with hedges, contradictions, and self-doubting commentary (e.g. 'I didn't do it' → 'I allegedly didn't do it (or so I recall.)').", "Moderator", "/unreliablenarrator 5 -d 20m -r \"Stop gaslighting the courtroom\"", []string{"thirdperson", "paranoid", "unpunish"}},
	"uncannyvalley":      {"/uncannyvalley [-d duration] [-r reason] <uid1>,<uid2>...", "Adds glitchy system notes to IC messages and subtly mutates the player's display name each message (e.g. name: 'Phoenix' → 'Phœnix_', message appended with '[checksum mismatch]').", "Moderator", "/uncannyvalley 5 -d 45m -r \"Become slightly incorrect\"", []string{"unreliablenarrator", "emoji", "unpunish"}},
	"maso":               {"/maso", "Self-apply a random punishment for 10 minutes. Type /maso again while active to reroll to a different random punishment.", "None (any player)", "/maso", []string{"unpunish", "roulette"}},
	"firewall":           {"/firewall <on|off>", "Toggle the IPHub VPN/proxy firewall. Refuses to enable if iphub_api_key is unset.", "Moderator", "/firewall on", []string{"lockdown"}},
	"lockdown":           {"/lockdown <on|off|whitelist_all>", "Toggle server-wide new-IPID lockdown, or whitelist every currently-connected IPID so they can rejoin during lockdown.", "Moderator", "/lockdown on", []string{"firewall"}},
}

// handleHelp handles the /help command.
func (b *Bot) handleHelp(s *discordgo.Session, i *discordgo.InteractionCreate) {
	options := i.ApplicationCommandData().Options

	// /help <command> – detailed help for a specific command
	if len(options) > 0 {
		cmd := strings.ToLower(strings.TrimSpace(options[0].StringValue()))
		info, ok := commandHelp[cmd]
		if !ok {
			respondEmbed(s, i, errorEmbed(fmt.Sprintf("Unknown command: `%s`. Use `/help` to see all commands.", cmd)))
			return
		}

		embed := &discordgo.MessageEmbed{
			Title:       fmt.Sprintf("📖 Command: /%s", cmd),
			Description: info.desc,
			Color:       colorBlue,
			Fields: []*discordgo.MessageEmbedField{
				{Name: "Usage", Value: fmt.Sprintf("`%s`", info.usage), Inline: false},
				{Name: "Example", Value: fmt.Sprintf("`%s`", info.example), Inline: false},
				{Name: "Required Permissions", Value: info.perms, Inline: true},
			},
		}
		if len(info.related) > 0 {
			related := make([]string, len(info.related))
			for idx, r := range info.related {
				related[idx] = fmt.Sprintf("`/%s`", r)
			}
			embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
				Name:  "Related Commands",
				Value: strings.Join(related, ", "),
			})
		}
		respondEmbed(s, i, embed)
		return
	}

	// /help – categorized overview of all commands
	embed := &discordgo.MessageEmbed{
		Title:       "📋 Nyathena Moderation Bot — Help",
		Description: "Use `/help <command>` for detailed information about a specific command.\nAll commands require the **Moderator** role unless stated otherwise.",
		Color:       colorBlue,
		Fields: []*discordgo.MessageEmbedField{
			{
				Name: "📊 Player Information",
				Value: "`/players` — List connected players\n" +
					"`/info` — Get player details\n" +
					"`/find` — Find a player's area\n" +
					"`/status` — Server status & stats",
				Inline: false,
			},
			{
				Name: "🛡️ Moderation",
				Value: "`/mute` `/unmute` — Mute/unmute a player\n" +
					"`/ban` `/unban` — Ban/unban a player\n" +
					"`/kick` — Kick a player\n" +
					"`/gag` `/ungag` — Prevent/allow IC speech\n" +
					"`/warn` `/warnings` — Warnings system",
				Inline: false,
			},
			{
				Name: "🎭 Custom Punishments",
				Value: "`/parrot` `/drunk` `/slowpoke`\n" +
					"`/roulette` `/spotlight` `/whisper`\n" +
					"`/stutterstep` `/backward`\n" +
					"`/thesaurusoverload` `/valleygirl` `/babytalk`\n" +
					"`/thirdperson` `/unreliablenarrator` `/uncannyvalley`",
				Inline: false,
			},
			{
				Name: "💬 Communication",
				Value: "`/pm` — Private message a player\n" +
					"`/announce` — Server-wide announcement\n" +
					"`/announce_player` — Announcement to one player\n" +
					"`/useralert` — Popup alert to one player\n" +
					"`/useralert_global` — Popup alert to everyone",
				Inline: false,
			},
			{
				Name: "🏛️ Area Control",
				Value: "`/forcemove` — Move player to area\n" +
					"`/cleararea` — Clear an area\n" +
					"`/lock` `/unlock` — Lock/unlock an area",
				Inline: false,
			},
			{
				Name: "📝 Audit & Logs",
				Value: "`/logs` — Player activity logs\n" +
					"`/auditlog` — Server audit log\n" +
					"`/banlist` — List of banned players",
				Inline: false,
			},
			{
				Name:   "⚙️ Server Control",
				Value:  "`/restart` — Restart the server",
				Inline: false,
			},
			{
				Name: "🔒 Security Controls",
				Value: "`/firewall on|off` — Toggle the IPHub VPN/proxy firewall\n" +
					"`/lockdown on|off|whitelist_all` — Toggle new-IPID lockdown or whitelist all connected players",
				Inline: false,
			},
			{
				Name:   "🎲 Fun (All Players)",
				Value:  "`/maso` — Self-apply a random punishment for 10 min (type again to reroll)",
				Inline: false,
			},
		},
	}
	respondEmbed(s, i, embed)
}
