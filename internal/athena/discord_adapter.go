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

package athena

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	aolib "github.com/AO-Underground/aolib/go/v2"
	"github.com/MangosArentLiterature/Athena/internal/area"
	"github.com/MangosArentLiterature/Athena/internal/db"
	"github.com/MangosArentLiterature/Athena/internal/discord/bot"
	"github.com/MangosArentLiterature/Athena/internal/logger"
	"github.com/MangosArentLiterature/Athena/internal/permissions"
)

// warnings is a simple in-memory warning store keyed by IPID.
var (
	warningsMu sync.RWMutex
	warnings   = make(map[string][]bot.WarnRecord)
)

// ServerAdapter implements bot.ServerInterface, bridging Discord bot commands to the AO2 server.
type ServerAdapter struct{}

// NewServerAdapter returns a new ServerAdapter.
func NewServerAdapter() *ServerAdapter {
	return &ServerAdapter{}
}

// findClientByArg finds a client by UID (numeric) or OOC name (string).
func findClientByArg(arg string) *Client {
	// Try numeric UID first.
	if uid, err := strconv.Atoi(arg); err == nil {
		c, err := getClientByUid(uid)
		if err == nil {
			return c
		}
	}
	// Fall back to OOC name search.
	arg = strings.ToLower(arg)
	var found *Client
	clients.ForEach(func(c *Client) {
		if found != nil || c.Uid() == -1 {
			return
		}
		if strings.EqualFold(c.OOCName(), arg) || strings.EqualFold(c.CurrentCharacter(), arg) {
			found = c
		}
	})
	return found
}

// discordShieldSpoof silently spoofs a Discord moderation action against a
// shielded player. It sends the sneaky popup and returns true; the caller must
// then return nil so the bot reports success without applying anything.
func discordShieldSpoof(c *Client, action string) bool {
	if c == nil || c.AntiPunishShieldMode() == antiPunishShieldOff {
		return false
	}
	sendAntiPunishShieldOutcome(c, nil, action, false)
	return true
}

// GetPlayers returns information about all connected players.
func (a *ServerAdapter) GetPlayers() []bot.PlayerInfo {
	var result []bot.PlayerInfo
	clients.ForEach(func(c *Client) {
		if c.Uid() == -1 {
			return
		}
		areaName := ""
		if c.Area() != nil {
			areaName = c.Area().Name()
		}
		result = append(result, bot.PlayerInfo{
			UID:       c.Uid(),
			Character: c.CurrentCharacter(),
			OOCName:   c.OOCName(),
			Area:      areaName,
			IPID:      c.Ipid(),
		})
	})
	return result
}

// FindPlayer finds a player by UID or name.
func (a *ServerAdapter) FindPlayer(name string) *bot.PlayerInfo {
	c := findClientByArg(name)
	if c == nil {
		return nil
	}
	areaName := ""
	if c.Area() != nil {
		areaName = c.Area().Name()
	}
	return &bot.PlayerInfo{
		UID:       c.Uid(),
		Character: c.CurrentCharacter(),
		OOCName:   c.OOCName(),
		Area:      areaName,
		IPID:      c.Ipid(),
	}
}

// GetPlayerByUID returns a player by UID.
func (a *ServerAdapter) GetPlayerByUID(uid int) *bot.PlayerInfo {
	c, err := getClientByUid(uid)
	if err != nil {
		return nil
	}
	areaName := ""
	if c.Area() != nil {
		areaName = c.Area().Name()
	}
	return &bot.PlayerInfo{
		UID:       c.Uid(),
		Character: c.CurrentCharacter(),
		OOCName:   c.OOCName(),
		Area:      areaName,
		IPID:      c.Ipid(),
	}
}

// GetAreas returns information about all server areas.
func (a *ServerAdapter) GetAreas() []bot.AreaInfo {
	list := areaList()
	result := make([]bot.AreaInfo, len(list))
	for i, ar := range list {
		result[i] = bot.AreaInfo{
			Index:       i,
			Name:        ar.Name(),
			PlayerCount: ar.PlayerCount(),
			Status:      ar.Status().String(),
			Lock:        ar.Lock().String(),
		}
	}
	return result
}

// FindArea finds an area by name.
func (a *ServerAdapter) FindArea(name string) *bot.AreaInfo {
	name = strings.ToLower(name)
	for i, ar := range areaList() {
		if strings.EqualFold(ar.Name(), name) {
			return &bot.AreaInfo{
				Index:       i,
				Name:        ar.Name(),
				PlayerCount: ar.PlayerCount(),
				Status:      ar.Status().String(),
				Lock:        ar.Lock().String(),
			}
		}
	}
	return nil
}

// MutePlayer mutes a player by UID.
func (a *ServerAdapter) MutePlayer(uid int, duration time.Duration, reason string) error {
	c, err := getClientByUid(uid)
	if err != nil {
		return fmt.Errorf("player not found: UID %d", uid)
	}
	if discordShieldSpoof(c, "mute you") {
		return nil
	}
	c.SetMuted(ICOOCMuted)
	var expires int64
	if duration > 0 {
		t := time.Now().UTC().Add(duration)
		c.SetUnmuteTime(t)
		expires = t.Unix()
	} else {
		c.SetUnmuteTime(time.Time{})
		expires = 0
	}
	if err := db.UpsertMute(c.Ipid(), int(ICOOCMuted), expires); err != nil {
		logger.LogErrorf("Failed to persist mute for %v: %v", c.Ipid(), err)
	}
	c.SendServerMessage(fmt.Sprintf("You have been muted. Reason: %s", reason))
	return nil
}

// UnmutePlayer unmutes a player by UID.
func (a *ServerAdapter) UnmutePlayer(uid int) error {
	c, err := getClientByUid(uid)
	if err != nil {
		return fmt.Errorf("player not found: UID %d", uid)
	}
	c.SetMuted(Unmuted)
	if err := db.DeleteMute(c.Ipid()); err != nil {
		logger.LogErrorf("Failed to remove persistent mute for %v: %v", c.Ipid(), err)
	}
	c.SendServerMessage("You have been unmuted.")
	return nil
}

// KickPlayer kicks a player by UID.
func (a *ServerAdapter) KickPlayer(uid int, reason string) error {
	c, err := getClientByUid(uid)
	if err != nil {
		return fmt.Errorf("player not found: UID %d", uid)
	}
	// A shielded player is never disconnected over the Discord bridge. The
	// bot still gets a nil error, so it reports the kick as successful.
	if discordShieldSpoof(c, "kick you") {
		return nil
	}
	c.SendServerMessage(fmt.Sprintf("You have been kicked. Reason: %s", reason))
	c.conn.Close()
	return nil
}

// BanPlayer bans a player by IPID.
func (a *ServerAdapter) BanPlayer(ipid string, duration time.Duration, reason string, moderator string) error {
	// A shielded player protects their whole IPID from a Discord ban. The bot
	// still gets a nil error, so it reports the ban as successful.
	if shielded := antiPunishShieldedClientOnIPID(ipid); shielded != nil {
		discordShieldSpoof(shielded, "ban you")
		return nil
	}
	var durUnix int64
	if duration <= 0 {
		durUnix = -1 // Permanent
	} else {
		durUnix = time.Now().UTC().Add(duration).Unix()
	}
	_, err := db.AddBan(ipid, "", time.Now().UTC().Unix(), durUnix, reason, moderator)
	if err != nil {
		return fmt.Errorf("failed to add ban: %w", err)
	}
	// Kick all clients with this IPID.
	for _, c := range getClientsByIpid(ipid) {
		c.SendServerMessage(fmt.Sprintf("You have been banned. Reason: %s", reason))
		c.conn.Close()
	}
	logger.WriteAudit(fmt.Sprintf("%v | BAN | IPID:%v | %v | By: %v", time.Now().UTC().Format("15:04:05"), ipid, reason, moderator))
	return nil
}

// GagPlayer mutes a player from IC chat.
func (a *ServerAdapter) GagPlayer(uid int) error {
	c, err := getClientByUid(uid)
	if err != nil {
		return fmt.Errorf("player not found: UID %d", uid)
	}
	if discordShieldSpoof(c, "gag you") {
		return nil
	}
	c.SetMuted(ICMuted)
	c.SetUnmuteTime(time.Time{})
	if err := db.UpsertMute(c.Ipid(), int(ICMuted), 0); err != nil {
		logger.LogErrorf("Failed to persist gag for %v: %v", c.Ipid(), err)
	}
	c.SendServerMessage("You have been gagged from IC chat.")
	return nil
}

// UngagPlayer removes IC mute from a player.
func (a *ServerAdapter) UngagPlayer(uid int) error {
	c, err := getClientByUid(uid)
	if err != nil {
		return fmt.Errorf("player not found: UID %d", uid)
	}
	if c.Muted() == ICMuted {
		c.SetMuted(Unmuted)
		if err := db.DeleteMute(c.Ipid()); err != nil {
			logger.LogErrorf("Failed to remove persistent gag for %v: %v", c.Ipid(), err)
		}
	}
	c.SendServerMessage("Your gag has been removed.")
	return nil
}

// WarnPlayer issues a warning to a player (stored in memory keyed by IPID).
func (a *ServerAdapter) WarnPlayer(uid int, reason string, moderator string) error {
	c, err := getClientByUid(uid)
	if err != nil {
		return fmt.Errorf("player not found: UID %d", uid)
	}
	if discordShieldSpoof(c, "warn you") {
		return nil
	}
	warningsMu.Lock()
	warnings[c.Ipid()] = append(warnings[c.Ipid()], bot.WarnRecord{
		Reason:    reason,
		Moderator: moderator,
		Time:      time.Now().UTC().Unix(),
	})
	warningsMu.Unlock()
	c.SendServerMessage(fmt.Sprintf("⚠️ Warning from moderator: %s", reason))
	logger.WriteAudit(fmt.Sprintf("%v | WARN | IPID:%v | %v | By: %v", time.Now().UTC().Format("15:04:05"), c.Ipid(), reason, moderator))
	return nil
}

// GetWarnings returns all warnings for a given IPID.
func (a *ServerAdapter) GetWarnings(ipid string) []bot.WarnRecord {
	warningsMu.RLock()
	defer warningsMu.RUnlock()
	return append([]bot.WarnRecord(nil), warnings[ipid]...)
}

// GetBanList returns all bans from the database.
func (a *ServerAdapter) GetBanList() []bot.BanRecord {
	bans, err := db.GetAllBans()
	if err != nil {
		return nil
	}
	result := make([]bot.BanRecord, len(bans))
	for i, b := range bans {
		result[i] = bot.BanRecord{
			ID:        b.Id,
			IPID:      b.Ipid,
			HDID:      b.Hdid,
			Reason:    b.Reason,
			Duration:  b.Duration,
			Moderator: b.Moderator,
			Time:      b.Time,
		}
	}
	return result
}

// UnbanByID removes a ban by its ID.
func (a *ServerAdapter) UnbanByID(id int) error {
	return db.UnBan(id)
}

// ApplyPunishment applies a named punishment to a player.
func (a *ServerAdapter) ApplyPunishment(uid int, punishmentName string, duration time.Duration) error {
	c, err := getClientByUid(uid)
	if err != nil {
		return fmt.Errorf("player not found: UID %d", uid)
	}
	// Map punishment name to PunishmentType.
	pType := punishmentNameToType(punishmentName)
	if pType == PunishmentNone {
		return fmt.Errorf("unknown punishment: %s", punishmentName)
	}
	if discordShieldSpoof(c, "punish you with '"+punishmentName+"'") {
		return nil
	}
	if punishmentsGloballyDisabled.Load() {
		return fmt.Errorf("punishments are globally disabled server-wide right now (console override)")
	}
	if punishmentSafeBlocked(c) {
		return fmt.Errorf("that player is in a punishment-safe area and cannot be punished")
	}
	// Discord-applied punishments come from a moderator with the configured
	// mod_role_id. Tag as IssuerMod (lowest staff tier) — there's no shadow/admin
	// distinction over the Discord bridge.
	c.AddPunishmentBy(pType, duration, "Applied by Discord moderator.", IssuerMod)
	var expires int64
	if duration > 0 {
		expires = time.Now().UTC().Add(duration).Unix()
	}
	if err := db.UpsertTextPunishmentBy(c.Ipid(), int(pType), expires, "Applied by Discord moderator.", int(IssuerMod)); err != nil {
		logger.LogErrorf("Failed to persist text punishment for %v: %v", c.Ipid(), err)
	}
	c.SendServerMessage(fmt.Sprintf("You have received the '%s' punishment.", punishmentName))
	return nil
}

// RemovePunishment removes a named punishment from a player.
func (a *ServerAdapter) RemovePunishment(uid int, punishmentName string) error {
	c, err := getClientByUid(uid)
	if err != nil {
		return fmt.Errorf("player not found: UID %d", uid)
	}
	pType := punishmentNameToType(punishmentName)
	if pType == PunishmentNone {
		return fmt.Errorf("unknown punishment: %s", punishmentName)
	}
	c.RemovePunishment(pType)
	if err := db.DeleteTextPunishment(c.Ipid(), int(pType)); err != nil {
		logger.LogErrorf("Failed to remove persistent text punishment for %v: %v", c.Ipid(), err)
	}
	return nil
}

// punishmentNameToType converts a string name to a PunishmentType.
func punishmentNameToType(name string) PunishmentType {
	switch strings.ToLower(name) {
	case "parrot":
		// The "parrot" Discord command applies a random text punishment effect.
		// The mute-based parrot behaviour (/parrot in-game) uses a separate MuteState
		// and is not directly accessible here. PunishmentRng is used as the closest
		// text-transformation equivalent for Discord-initiated parrot punishments.
		return PunishmentRng
	case "drunk":
		return PunishmentDrunk
	case "slowpoke":
		return PunishmentSlowpoke
	case "roulette":
		return PunishmentRoulette
	case "spotlight":
		return PunishmentSpotlight
	case "whisper":
		return PunishmentWhisper
	case "stutterstep":
		return PunishmentStutterstep
	case "backward":
		return PunishmentBackward
	}
	return PunishmentNone
}

// SendPrivateMessage sends a server message to a specific player.
func (a *ServerAdapter) SendPrivateMessage(uid int, message string) error {
	c, err := getClientByUid(uid)
	if err != nil {
		return fmt.Errorf("player not found: UID %d", uid)
	}
	c.SendServerMessage("[Discord Mod] " + message)
	return nil
}

// SendAnnouncement sends a message to all connected players.
func (a *ServerAdapter) SendAnnouncement(message string) error {
	msg := "[Announcement] " + message
	clients.ForEach(func(c *Client) {
		if c.Uid() != -1 {
			c.SendServerMessage(msg)
		}
	})
	return nil
}

// SendAnnouncementToPlayer sends a message to a specific player.
func (a *ServerAdapter) SendAnnouncementToPlayer(uid int, message string) error {
	c, err := getClientByUid(uid)
	if err != nil {
		return fmt.Errorf("player not found: UID %d", uid)
	}
	c.SendServerMessage("[Announcement] " + message)
	return nil
}

// SendUserAlert sends a BB popup to a specific player. This is the Discord
// bridge for the in-game /useralert <uid> <message> command.
func (a *ServerAdapter) SendUserAlert(uid int, message string) error {
	c, err := getClientByUid(uid)
	if err != nil {
		return fmt.Errorf("player not found: UID %d", uid)
	}
	c.Send(&aolib.BB{Message: encode(message)})
	return nil
}

// SendGlobalAlert sends a BB popup to every connected player. This is the
// Discord bridge for the in-game /useralert global <message> command.
func (a *ServerAdapter) SendGlobalAlert(message string) error {
	broadcastToAll(&aolib.BB{Message: encode(message)})
	return nil
}

// ForceMove moves a player to an area by name.
func (a *ServerAdapter) ForceMove(uid int, areaName string) error {
	c, err := getClientByUid(uid)
	if err != nil {
		return fmt.Errorf("player not found: UID %d", uid)
	}
	if discordShieldSpoof(c, "move you") {
		return nil
	}
	for _, ar := range areaList() {
		if strings.EqualFold(ar.Name(), areaName) {
			if !c.ChangeArea(ar) {
				return fmt.Errorf("could not move player to %s (area may be locked)", areaName)
			}
			c.SendServerMessage(fmt.Sprintf("You were moved to %s by a moderator.", ar.Name()))
			return nil
		}
	}
	return fmt.Errorf("area not found: %s", areaName)
}

// ClearArea moves all players out of a named area to area 0.
func (a *ServerAdapter) ClearArea(areaName string) error {
	var target *area.Area
	list := areaList()
	for _, ar := range list {
		if strings.EqualFold(ar.Name(), areaName) {
			target = ar
			break
		}
	}
	if target == nil {
		return fmt.Errorf("area not found: %s", areaName)
	}
	if len(list) == 0 {
		return fmt.Errorf("no areas configured")
	}
	lobby := list[0]
	if target == lobby {
		return fmt.Errorf("cannot clear the default area")
	}
	clients.ForEach(func(c *Client) {
		if c.Uid() != -1 && c.Area() == target {
			if discordShieldSpoof(c, "move you out of the area") {
				return
			}
			c.ChangeArea(lobby)
			c.SendServerMessage(fmt.Sprintf("You were moved out of %s by a moderator.", areaName))
		}
	})
	return nil
}

// LockArea locks a named area.
func (a *ServerAdapter) LockArea(areaName string) error {
	for _, ar := range areaList() {
		if strings.EqualFold(ar.Name(), areaName) {
			ar.SetLock(area.LockLocked)
			// Invite all current players.
			clients.ForEach(func(c *Client) {
				if c.Uid() != -1 && c.Area() == ar {
					ar.AddInvited(c.Uid())
				}
			})
			sendAreaServerMessage(ar, fmt.Sprintf("%s was locked by a Discord moderator.", ar.Name()))
			sendLockArup()
			return nil
		}
	}
	return fmt.Errorf("area not found: %s", areaName)
}

// SetFirewall toggles the IPHub VPN/proxy firewall. Mirrors in-game /firewall.
// Returns an error if the API key isn't configured (matches the in-game guard).
func (a *ServerAdapter) SetFirewall(on bool) error {
	if on {
		if config.IPHubAPIKey == "" {
			return fmt.Errorf("cannot enable firewall: no iphub_api_key configured in config.toml")
		}
		firewallActive.Store(true)
		clients.ForEach(func(c *Client) {
			if c.Uid() != -1 && permissions.HasPermission(c.Perms(), permissions.PermissionField["BAN"]) {
				c.Send(&aolib.CTToClient{Name: "OOC", Message: "🔥 VPN firewall enabled by a Discord moderator.", IsFromServer: true})
			}
		})
		return nil
	}
	firewallActive.Store(false)
	clients.ForEach(func(c *Client) {
		if c.Uid() != -1 && permissions.HasPermission(c.Perms(), permissions.PermissionField["BAN"]) {
			c.Send(&aolib.CTToClient{Name: "OOC", Message: "🔓 VPN firewall disabled by a Discord moderator.", IsFromServer: true})
		}
	})
	return nil
}

// SetLockdown toggles server-wide new-IPID lockdown. Mirrors in-game /lockdown.
func (a *ServerAdapter) SetLockdown(on bool) error {
	if on {
		engageServerLockdown()
	} else {
		liftServerLockdown()
	}
	msg := "🔓 Server lockdown lifted by a Discord moderator."
	if on {
		msg = "🔒 Server lockdown enabled by a Discord moderator."
	}
	clients.ForEach(func(c *Client) {
		if c.Uid() != -1 && permissions.IsModerator(c.Perms()) {
			c.Send(&aolib.CTToClient{Name: "OOC", Message: msg, IsFromServer: true})
		}
	})
	if on {
		go purgeLockdownFloodClients()
	}
	return nil
}

// WhitelistAllConnected adds every currently-connected player's IPID to the
// known/whitelist set so they can rejoin during lockdown. Mirrors in-game
// /lockdown whitelist all. Returns the number of IPIDs whitelisted.
func (a *ServerAdapter) WhitelistAllConnected() (int, error) {
	count := 0
	clients.ForEach(func(c *Client) {
		if c.Uid() == -1 {
			return
		}
		ipid := c.Ipid()
		recordIPFirstSeen(ipid)
		if err := db.MarkIPKnown(ipid); err != nil {
			logger.LogErrorf("WhitelistAllConnected: persist IPID %s: %v", ipid, err)
			return
		}
		count++
	})
	return count, nil
}

// UnlockArea unlocks a named area.
func (a *ServerAdapter) UnlockArea(areaName string) error {
	for _, ar := range areaList() {
		if strings.EqualFold(ar.Name(), areaName) {
			if ar.Lock() == area.LockFree {
				return fmt.Errorf("area %s is not locked", areaName)
			}
			ar.SetLock(area.LockFree)
			ar.ClearInvited()
			sendAreaServerMessage(ar, fmt.Sprintf("%s was unlocked by a Discord moderator.", ar.Name()))
			sendLockArup()
			return nil
		}
	}
	return fmt.Errorf("area not found: %s", areaName)
}

// GetPlayerLogs returns the area buffer log entries for the area the player is currently in,
// filtered to lines containing the player's IPID.
func (a *ServerAdapter) GetPlayerLogs(ipid string) []string {
	var result []string
	for _, ar := range areaList() {
		for _, line := range ar.Buffer() {
			if strings.Contains(line, ipid) {
				result = append(result, line)
			}
		}
	}
	return result
}

// auditTailChunk is the reverse-read window used by GetAuditLog. Reading from
// the end keeps a normal /auditlog cheap even when audit.log is large; a
// filter that only matches old entries walks further back until it finds
// `limit` matches or reaches the start of the file.
const auditTailChunk = 64 * 1024

// GetAuditLog returns up to limit recent audit-log lines matching filter,
// newest first. A non-positive limit falls back to 50; values above 1000 are
// capped. It reads backwards from the end of audit.log and stops as soon as
// enough matches are collected, so the common case never touches the whole
// file. Memory use is bounded by the requested limit plus one read chunk.
func (a *ServerAdapter) GetAuditLog(filter string, limit int) []string {
	if limit <= 0 {
		limit = 50
	}
	if limit > 1000 {
		limit = 1000
	}

	auditPath := logger.LogPath + "/audit.log"
	f, err := os.Open(auditPath)
	if err != nil {
		return nil
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || info.Size() == 0 {
		return nil
	}

	lines, err := readAuditTail(f, info.Size(), filter, limit)
	if err != nil {
		logger.LogWarningf("GetAuditLog: reading %s: %v", auditPath, err)
	}
	return lines
}

// readAuditTail walks f backwards from size in auditTailChunk-sized windows.
// Lines are returned newest-first. carry holds the suffix of the line that
// crosses the current window's lower boundary so it can be rejoined with the
// preceding chunk. The read buffer and join buffer are reused across windows,
// so a normal request allocates only the returned strings.
func readAuditTail(f *os.File, size int64, filter string, limit int) ([]string, error) {
	return readAuditTailSize(f, size, filter, limit, auditTailChunk)
}

// readAuditTailSize is readAuditTail with an explicit window size, kept small
// and parameterised so boundary handling can be tested with tiny chunks.
func readAuditTailSize(f *os.File, size int64, filter string, limit int, chunkSize int) ([]string, error) {
	if chunkSize <= 0 {
		chunkSize = auditTailChunk
	}
	if size > 0 && int64(chunkSize) > size {
		chunkSize = int(size)
	}
	if chunkSize < 1 {
		chunkSize = 1
	}

	needle := strings.TrimSpace(filter)
	asciiNeedle := isASCII(needle)
	needleLower := ""
	if !asciiNeedle {
		needleLower = strings.ToLower(needle)
	}

	lines := make([]string, 0, limit)
	pos := size
	carry := make([]byte, 0, 256)
	chunkBuf := make([]byte, chunkSize)
	var combined []byte

	for pos > 0 && len(lines) < limit {
		readSize := int64(len(chunkBuf))
		if pos < readSize {
			readSize = pos
		}
		pos -= readSize

		chunk := chunkBuf[:readSize]
		if _, err := f.ReadAt(chunk, pos); err != nil && err != io.EOF {
			return lines, err
		}

		data := chunk
		if len(carry) > 0 {
			if combined == nil {
				combined = make([]byte, 0, chunkSize*2)
			}
			combined = append(combined[:0], chunk...)
			combined = append(combined, carry...)
			data = combined
		}

		// Skip trailing newlines; the bytes before them are real lines.
		end := len(data)
		for end > 0 && data[end-1] == '\n' {
			end--
		}

		lineEnd := end
		carried := false
		for i := end - 1; i >= -1; i-- {
			if i >= 0 && data[i] != '\n' {
				continue
			}
			lineStart := i + 1
			if lineStart == 0 && pos > 0 {
				// The first line began before this window. Save it and
				// process it after the preceding chunk has been read.
				carry = append(carry[:0], data[:lineEnd]...)
				carried = true
				break
			}
			if lineEnd > lineStart && auditLineMatches(data[lineStart:lineEnd], needle, needleLower, asciiNeedle) {
				lines = append(lines, string(data[lineStart:lineEnd]))
				if len(lines) >= limit {
					return lines, nil
				}
			}
			lineEnd = i
			if i == -1 {
				break
			}
		}
		if carried {
			continue
		}
		if pos == 0 {
			carry = carry[:0]
		}
	}
	return lines, nil
}

func auditLineMatches(line []byte, needle, needleLower string, asciiNeedle bool) bool {
	if needle == "" {
		return true
	}
	if asciiNeedle {
		return containsFoldASCII(line, needle)
	}
	return strings.Contains(strings.ToLower(string(line)), needleLower)
}

// containsFoldASCII is a zero-allocation case-insensitive substring check for
// ordinary audit-log text. Non-ASCII filters use the Unicode-safe fallback.
func containsFoldASCII(haystack []byte, needle string) bool {
	n := len(needle)
	if n == 0 {
		return true
	}
	if len(haystack) < n {
		return false
	}
	for i := 0; i+n <= len(haystack); i++ {
		if lowerASCII(haystack[i]) != lowerASCII(needle[0]) {
			continue
		}
		j := 1
		for ; j < n; j++ {
			if lowerASCII(haystack[i+j]) != lowerASCII(needle[j]) {
				break
			}
		}
		if j == n {
			return true
		}
	}
	return false
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func lowerASCII(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

// GetServerName returns the server's name.
func (a *ServerAdapter) GetServerName() string {
	return config.Name
}

// GetPlayerCount returns the current connected player count.
func (a *ServerAdapter) GetPlayerCount() int {
	return players.GetPlayerCount()
}

// GetMaxPlayers returns the server's max player count.
func (a *ServerAdapter) GetMaxPlayers() int {
	return config.MaxPlayers
}

// Restart signals the server process to restart itself.
func (a *ServerAdapter) Restart() error {
	go RequestRestart()
	return nil
}
