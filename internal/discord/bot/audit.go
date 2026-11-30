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
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bwmarrin/discordgo"
)

const (
	auditDefaultLimit   = 25
	auditMaxLimit       = 200
	auditPageRunes      = 3800
	auditInlineMaxRunes = auditPageRunes * 4
)

var (
	auditDateRe   = regexp.MustCompile(`^\[(\d{4}/\d{2}/\d{2})\]\s*(.*)$`)
	auditClockRe  = regexp.MustCompile(`^(\d{2}:\d{2}:\d{2})\s*\|\s*(.*)$`)
	auditActionRe = regexp.MustCompile(`^([A-Z][A-Z0-9_]*)\s*\|\s*(.*)$`)
	auditPunishRe = regexp.MustCompile(`^PUNISH:\s*(.*)$`)
)

type auditLine struct {
	when    time.Time
	hasTime bool
	action  string
	details string
	raw     string
}

// handleLogs handles the /logs command.
func (b *Bot) handleLogs(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if !b.requireMod(s, i) {
		return
	}
	playerArg := i.ApplicationCommandData().Options[0].StringValue()
	p := b.resolvePlayer(playerArg)
	if p == nil {
		respondEmbed(s, i, errorEmbed(fmt.Sprintf("Player not found: `%s`", playerArg)))
		return
	}

	logs := b.server.GetPlayerLogs(p.IPID)
	if len(logs) == 0 {
		respondEmbed(s, i, infoEmbed(fmt.Sprintf("📜 Logs — %s", p.Character), "No log entries found."))
		return
	}

	desc := strings.Join(logs, "\n")
	if len(desc) > 4000 {
		desc = desc[:4000] + "\n…(truncated)"
	}
	embed := &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("📜 Logs — %s [UID %d]", p.Character, p.UID),
		Description: fmt.Sprintf("```\n%s\n```", desc),
		Color:       colorPurple,
	}
	respondEmbed(s, i, embed)
}

// handleAuditLog handles the /auditlog command.
func (b *Bot) handleAuditLog(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if !b.requireMod(s, i) {
		return
	}
	opts := i.ApplicationCommandData().Options
	filter := optionString(opts, "filter")
	limit := optionInt(opts, "limit")
	if limit <= 0 {
		limit = auditDefaultLimit
	}
	if limit > auditMaxLimit {
		limit = auditMaxLimit
	}

	entries := b.server.GetAuditLog(filter, limit)
	if len(entries) == 0 {
		title := "📋 Audit Log"
		if filter != "" {
			title += " — filter: " + escapeDiscordMarkdown(filter)
		}
		respondEmbed(s, i, infoEmbed(title, "No audit log entries found."))
		return
	}

	title := "📋 Audit Log"
	if filter != "" {
		title += " — filter: " + escapeDiscordMarkdown(filter)
	}

	// Very large results are sent as one text attachment rather than a wall
	// of follow-up messages. Check the raw size first so we do not spend time
	// formatting content that will go into the attachment anyway.
	rawBytes := 0
	for _, raw := range entries {
		rawBytes += len(raw) + 1
		if rawBytes > auditInlineMaxRunes {
			sendAuditAttachment(s, i, title, entries, limit)
			return
		}
	}

	formatted := make([]string, 0, len(entries))
	for _, raw := range entries {
		formatted = append(formatted, formatAuditLine(raw))
	}

	// Formatting can expand entries (timestamps, escaping), so re-check the
	// actual inline budget before building pages.
	if auditOutputNeedsAttachment(formatted) {
		sendAuditAttachment(s, i, title, entries, limit)
		return
	}

	pages := chunkAuditEntries(formatted, auditPageRunes)
	if len(pages) == 0 {
		respondEmbed(s, i, infoEmbed("📋 Audit Log", "No audit log entries found."))
		return
	}
	for pageIdx, page := range pages {
		embed := &discordgo.MessageEmbed{
			Title:       title,
			Description: page,
			Color:       colorGold,
			Footer: &discordgo.MessageEmbedFooter{
				Text: auditFooter(len(entries), limit, pageIdx+1, len(pages)),
			},
		}
		if pageIdx == 0 {
			respondAuditEmbed(s, i, embed)
			continue
		}
		// Paging is deliberate: Discord's embed description cap is 4096
		// characters, so each page is sent as a follow-up instead of cutting
		// the audit trail off with a "(truncated)" marker.
		_, _ = s.FollowupMessageCreate(i.Interaction, false, &discordgo.WebhookParams{
			Embeds:          []*discordgo.MessageEmbed{embed},
			AllowedMentions: &discordgo.MessageAllowedMentions{},
		})
	}
}

// respondAuditEmbed sends the first page without allowing audit content to
// trigger @mentions.
func respondAuditEmbed(s *discordgo.Session, i *discordgo.InteractionCreate, embed *discordgo.MessageEmbed) {
	_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Embeds:          []*discordgo.MessageEmbed{embed},
			AllowedMentions: &discordgo.MessageAllowedMentions{},
		},
	})
}

func auditFooter(shown, requested, page, pages int) string {
	text := "Newest first"
	if shown < requested {
		text += fmt.Sprintf(" • %d matching entries", shown)
	} else {
		text += fmt.Sprintf(" • latest %d matching entries", shown)
	}
	if pages > 1 {
		text += fmt.Sprintf(" • page %d/%d", page, pages)
	}
	return text
}

// auditPreview returns up to three newest formatted entries within maxRunes,
// for the attachment path. It deliberately skips pathological single lines so
// a preview can never recreate the large in-memory formatting cost the
// attachment path exists to avoid.
func auditPreview(entries []string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	var b strings.Builder
	used := 0
	count := 0
	for _, raw := range entries {
		if len(raw) > 2000 {
			break
		}
		line := formatAuditLine(raw)
		n := utf8.RuneCountInString(line)
		if n > maxRunes || (count > 0 && used+1+n > maxRunes) {
			break
		}
		if count > 0 {
			b.WriteByte('\n')
			used++
		}
		b.WriteString(line)
		used += n
		count++
		if count >= 3 {
			break
		}
	}
	return b.String()
}

// auditOutputNeedsAttachment keeps a single /auditlog invocation from turning
// into an unbounded follow-up-message chain. The attachment path still returns
// every selected entry, just in one file.
func auditOutputNeedsAttachment(formatted []string) bool {
	total := 0
	for _, line := range formatted {
		total += utf8.RuneCountInString(line) + 1
		if total > auditInlineMaxRunes {
			return true
		}
	}
	return false
}

func sendAuditAttachment(s *discordgo.Session, i *discordgo.InteractionCreate, title string, entries []string, limit int) {
	count := fmt.Sprintf("%d matching entries", len(entries))
	if len(entries) >= limit {
		count = fmt.Sprintf("latest %d matching entries", len(entries))
	}
	desc := fmt.Sprintf("Newest first • %s\nThe full raw log is attached as `audit-log.txt`.", count)
	if preview := auditPreview(entries, 700); preview != "" {
		desc += "\n\n" + preview
	}
	embed := &discordgo.MessageEmbed{
		Title:       title,
		Description: desc,
		Color:       colorGold,
		Footer:      &discordgo.MessageEmbedFooter{Text: "Full output attached"},
	}
	_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Embeds: []*discordgo.MessageEmbed{embed},
			Files: []*discordgo.File{{
				Name:        "audit-log.txt",
				ContentType: "text/plain",
				Reader:      strings.NewReader(strings.Join(entries, "\n")),
			}},
			AllowedMentions: &discordgo.MessageAllowedMentions{},
		},
	})
}

// parseAuditLine splits one audit.log line into its date/time, action and
// detail parts. audit.log prefixes every write with [YYYY/MM/DD]; most entries
// then carry HH:MM:SS | ACTION | details, while PUNISH entries omit the inner
// clock and use "PUNISH: details".
func parseAuditLine(raw string) auditLine {
	entry := auditLine{raw: raw}
	m := auditDateRe.FindStringSubmatch(strings.TrimSpace(raw))
	if m == nil {
		entry.details = raw
		return entry
	}

	date := m[1]
	rest := m[2]
	if cm := auditClockRe.FindStringSubmatch(rest); cm != nil {
		if ts, err := time.ParseInLocation("2006/01/02 15:04:05", date+" "+cm[1], time.UTC); err == nil {
			entry.when = ts
			entry.hasTime = true
		}
		rest = cm[2]
	} else if ts, err := time.ParseInLocation("2006/01/02", date, time.UTC); err == nil {
		entry.when = ts
	}

	if pm := auditPunishRe.FindStringSubmatch(rest); pm != nil {
		entry.action = "PUNISH"
		entry.details = pm[1]
		return entry
	}
	if am := auditActionRe.FindStringSubmatch(rest); am != nil {
		entry.action = am[1]
		entry.details = am[2]
		return entry
	}
	entry.details = rest
	return entry
}

// formatAuditLine turns a raw audit.log line into a compact Discord-friendly
// line: a real Discord timestamp, a bold action tag, and escaped details.
func formatAuditLine(raw string) string {
	entry := parseAuditLine(raw)
	parts := make([]string, 0, 3)
	if !entry.when.IsZero() {
		if entry.hasTime {
			parts = append(parts, fmt.Sprintf("<t:%d:f>", entry.when.Unix()))
		} else {
			parts = append(parts, fmt.Sprintf("<t:%d:d>", entry.when.Unix()))
		}
	}
	if entry.action != "" {
		parts = append(parts, "**"+auditActionLabel(entry.action)+"**")
	}
	if details := formatAuditDetails(entry.action, entry.details); details != "" {
		parts = append(parts, details)
	}
	if len(parts) == 0 {
		return escapeDiscordMarkdown(entry.raw)
	}
	return strings.Join(parts, " · ")
}

// auditActionLabel makes the raw ACTION token easier to scan. Unknown actions
// still get the underscore-to-space treatment, just without an icon.
func auditActionLabel(action string) string {
	label := strings.ReplaceAll(action, "_", " ")
	icon := ""
	switch {
	case action == "PUNISH":
		icon = "🧾"
	case action == "BAN":
		icon = "🔨"
	case action == "WARN":
		icon = "⚠️"
	case action == "PANIC" || action == "PACKET_FLOOD" || action == "RATE_LIMIT_AUTOBAN":
		icon = "🚨"
	case strings.HasPrefix(action, "RAID_GUARD"):
		icon = "🛡️"
	case action == "CAPTCHA_MUTE":
		icon = "🤖"
	case action == "SHADOWUNDISCONNECT":
		icon = "👻"
	case action == "MODCALL_SWITCH":
		icon = "📬"
	case action == "LOCKDOWN_EXPIRED":
		icon = "🔓"
	case action == "TORMENT" || action == "UNTORMENT":
		icon = "😈"
	case action == "MOD" || action == "CMD":
		icon = "🛠️"
	}
	if icon != "" {
		return icon + " " + label
	}
	return label
}

var auditWhitespaceReplacer = strings.NewReplacer("\r", " ", "\n", " ")

// formatAuditDetails turns the pipe-separated tail into readable separators and
// formats IDs/issuer fields without letting audit text break Discord markdown.
func formatAuditDetails(action, details string) string {
	details = strings.TrimSpace(details)
	if details == "" {
		return ""
	}
	details = auditWhitespaceReplacer.Replace(details)
	if action == "MOD" || action == "CMD" {
		if formatted, ok := formatModAuditDetails(details); ok {
			return formatted
		}
	}
	parts := strings.Split(details, " | ")
	for idx, part := range parts {
		part = strings.TrimSpace(part)
		switch {
		case strings.HasPrefix(part, "IPID:"):
			parts[idx] = "IPID " + inlineCode(strings.TrimSpace(strings.TrimPrefix(part, "IPID:")))
		case strings.HasPrefix(part, "UID:"):
			parts[idx] = "UID " + inlineCode(strings.TrimSpace(strings.TrimPrefix(part, "UID:")))
		case strings.HasPrefix(part, "By: "):
			parts[idx] = "By **" + escapeDiscordMarkdown(strings.TrimSpace(strings.TrimPrefix(part, "By: "))) + "**"
		case strings.HasPrefix(part, "by="):
			parts[idx] = "by **" + escapeDiscordMarkdown(strings.TrimSpace(strings.TrimPrefix(part, "by="))) + "**"
		case strings.HasPrefix(part, "action="):
			parts[idx] = "action **" + escapeDiscordMarkdown(strings.TrimSpace(strings.TrimPrefix(part, "action="))) + "**"
		default:
			parts[idx] = escapeDiscordMarkdown(part)
		}
	}
	return strings.Join(parts, " · ")
}

// formatModAuditDetails renders the fixed addToBuffer audit layout:
// character | IPID | OOC name | message.
func formatModAuditDetails(details string) (string, bool) {
	parts := strings.Split(details, " | ")
	if len(parts) < 4 {
		return "", false
	}
	charName := strings.TrimSpace(parts[0])
	ipid := strings.TrimSpace(parts[1])
	oocName := strings.TrimSpace(parts[2])
	message := strings.TrimSpace(strings.Join(parts[3:], " | "))

	segments := make([]string, 0, 3)
	if charName != "" || oocName != "" {
		who := escapeDiscordMarkdown(charName)
		if oocName != "" {
			if who != "" {
				who += " (" + escapeDiscordMarkdown(oocName) + ")"
			} else {
				who = escapeDiscordMarkdown(oocName)
			}
		}
		segments = append(segments, who)
	}
	if ipid != "" {
		segments = append(segments, "IPID "+inlineCode(ipid))
	}
	if message != "" {
		segments = append(segments, escapeDiscordMarkdown(message))
	}
	return strings.Join(segments, " · "), true
}

var auditMarkdownEscaper = strings.NewReplacer(
	`\`, `\\`,
	`*`, `\*`,
	`_`, `\_`,
	`~`, `\~`,
	"`", "\\`",
	`>`, `\>`,
)

func escapeDiscordMarkdown(s string) string {
	return auditMarkdownEscaper.Replace(s)
}

func inlineCode(s string) string {
	if s == "" {
		return "`unknown`"
	}
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "`", "\\`")
	return "`" + s + "`"
}

// chunkAuditEntries groups formatted entries into embed descriptions under the
// per-description budget. Entries are never cut off by character count; a
// single oversized entry is split only as a last resort.
func chunkAuditEntries(entries []string, maxRunes int) []string {
	if maxRunes <= 0 {
		maxRunes = auditPageRunes
	}
	pages := make([]string, 0, 1)
	var page strings.Builder
	used := 0

	flush := func() {
		if used == 0 {
			return
		}
		pages = append(pages, page.String())
		page.Reset()
		used = 0
	}

	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		entryRunes := utf8.RuneCountInString(entry)
		if entryRunes > maxRunes {
			flush()
			pages = append(pages, splitRunes(entry, maxRunes)...)
			continue
		}
		if used > 0 && used+1+entryRunes > maxRunes {
			flush()
		}
		if used > 0 {
			page.WriteByte('\n')
			used++
		}
		page.WriteString(entry)
		used += entryRunes
	}
	flush()
	return pages
}

func splitRunes(s string, max int) []string {
	if max <= 0 {
		return []string{s}
	}
	runes := []rune(s)
	if len(runes) <= max {
		return []string{s}
	}
	parts := make([]string, 0, (len(runes)+max-1)/max)
	for len(runes) > max {
		parts = append(parts, string(runes[:max]))
		runes = runes[max:]
	}
	if len(runes) > 0 {
		parts = append(parts, string(runes))
	}
	return parts
}
