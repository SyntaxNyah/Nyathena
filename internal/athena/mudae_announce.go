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
	"math/rand"
	"strings"

	"github.com/MangosArentLiterature/Athena/internal/db"
)

// mudaeRollTemplates holds flavour variants for each rarity. {player} and
// {char} are replaced after the roll commits. The escalation is deliberate:
// Common is a plain line, Omniversal is a server event.
var mudaeRollTemplates = [mudaeRarityCount][]string{
	{
		"[MUDAE] {player} rolled COMMON {char}.",
		"[MUDAE] {player} found a COMMON {char}.",
	},
	{
		"[MUDAE] {player} rolled UNCOMMON {char}.",
		"[MUDAE] {player} picked up an UNCOMMON {char}.",
	},
	{
		"[MUDAE] {player} found a RARE {char}!",
		"[MUDAE] A RARE {char} joined {player}'s collection!",
	},
	{
		"[MUDAE] {player} pulled a SUPER RARE {char}!",
		"[MUDAE] {player} uncovered a SUPER RARE {char}!",
	},
	{
		"[MUDAE] {player} struck BRONZE — {char}!",
		"[MUDAE] A BRONZE {char} is now {player}'s.",
	},
	{
		"[MUDAE] {player} uncovered an EPIC {char}!",
		"[MUDAE] EPIC pull! {char} joins {player}!",
	},
	{
		"[MUDAE] {player} claimed a SILVER {char}!",
		"[MUDAE] A SILVER {char} shines in {player}'s collection!",
	},
	{
		"[MUDAE] {player} landed an ULTRA RARE {char}!",
		"[MUDAE] ULTRA RARE! {player} obtained {char}!",
	},
	{
		"[MUDAE] ✨ {player} struck GOLD! {char} joins their collection!",
		"[MUDAE] ✨ GOLD RUSH! {player} obtained GOLD {char}!",
	},
	{
		"[MUDAE] 🔥 {player} obtained a LEGENDARY {char}!",
		"[MUDAE] 🔥 LEGENDARY! {player} has claimed {char}!",
	},
	{
		"[MUDAE] 💠 {player} forged a PLATINUM {char}!",
		"[MUDAE] 💠 PLATINUM pull! {char} is now {player}'s!",
	},
	{
		"[MUDAE] 🌌 {player} summoned a MYTHICAL {char}!",
		"[MUDAE] 🌌 MYTHICAL! {player} has obtained {char}!",
	},
	{
		"[MUDAE] 💎 {player} unearthed a DIAMOND {char}!",
		"[MUDAE] 💎 DIAMOND! {player} has claimed {char}!",
		"[MUDAE] 💎 A DIAMOND {char} has appeared for {player}!",
	},
	{
		"[MUDAE] 🌠 {player} reached the stars — CELESTIAL {char}!",
		"[MUDAE] 🌠 CELESTIAL! {char} descends to {player}!",
		"[MUDAE] 🌠 The heavens open: {player} obtained CELESTIAL {char}!",
	},
	{
		"[MUDAE] ⚡ {player} was blessed by the DIVINE {char}!",
		"[MUDAE] ⚡ DIVINE! {char} has chosen {player}!",
		"[MUDAE] ⚡ A DIVINE {char} answers {player}'s call!",
	},
	{
		"[MUDAE] 🕊️ {player} transcended reality — TRANSCENDENT {char}!",
		"[MUDAE] 🕊️ TRANSCENDENT! {char} has entered {player}'s collection!",
		"[MUDAE] 🕊️ Reality bends: {player} obtained TRANSCENDENT {char}!",
	},
	{
		"[MUDAE] ♾️ {player} obtained the ETERNAL {char}!",
		"[MUDAE] ♾️ ETERNAL! {char} will remember {player} forever!",
		"[MUDAE] ♾️ Time stops: {player} has claimed ETERNAL {char}!",
	},
	{
		"[MUDAE] 🌌👑 THE ONLY OMNIVERSAL {char} HAS BEEN CLAIMED BY {player}!",
		"[MUDAE] 🌌👑 OMNIVERSAL! {player} has obtained the one and only {char}!",
		"[MUDAE] 🌌👑 ALL OF REALITY TREMBLES — {player} HAS OBTAINED OMNIVERSAL {char}!",
	},
}

// mudaePickAnnouncementVariant returns a template for the rarity.
func mudaePickAnnouncementVariant(rarityID int) string {
	if rarityID < 0 || rarityID >= len(mudaeRollTemplates) {
		rarityID = 0
	}
	options := mudaeRollTemplates[rarityID]
	if len(options) == 0 {
		return "[MUDAE] {player} rolled {char}."
	}
	return options[rand.Intn(len(options))]
}

// mudaeFormatAnnouncement fills a template.
func mudaeFormatAnnouncement(template, player, character, rarityName string) string {
	msg := strings.ReplaceAll(template, "{player}", player)
	msg = strings.ReplaceAll(msg, "{char}", character)
	msg = strings.ReplaceAll(msg, "{rarity}", rarityName)
	return msg
}

// mudaeRollQualifiesGlobal reports whether the selected rarity's probability
// (default) or raw weight is below the configured global threshold.
func mudaeRollQualifiesGlobal(rarityID int) bool {
	cfg := mudaeCfg()
	if cfg == nil {
		return false
	}
	threshold := cfg.GlobalAnnounceBelowPercent
	if threshold <= 0 {
		return false
	}
	d := mudaeDistributionSnapshot()
	if d == nil {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(cfg.GlobalAnnounceBasis), "weight") {
		return d.weights[rarityID] < threshold
	}
	return d.probability[rarityID]*100 < threshold
}

// mudaeGlobalRepeat returns the configured global repeat count, clamped to a
// sane maximum so a bad config can never flood OOC.
func mudaeGlobalRepeat() int {
	cfg := mudaeCfg()
	if cfg == nil {
		return 0
	}
	n := cfg.GlobalAnnounceRepeat
	if n < 0 {
		return 0
	}
	if n > 5 {
		return 5
	}
	return n
}

// mudaeAnnounceRoll sends the area announcement and, for sub-threshold
// rarities, the configured number of global announcements. It runs only after
// the roll transaction has committed.
func mudaeAnnounceRoll(client *Client, res db.MudaeRollResult) {
	if client == nil {
		return
	}
	cfg := mudaeCfg()
	if cfg == nil {
		return
	}
	player := mudaeDisplayName(client)
	rarity := mudaeRarity(res.RarityID)
	character := res.CharacterName
	var areaMsg string
	if res.SoldOut {
		if res.Compensated {
			areaMsg = fmt.Sprintf(
				"[MUDAE] %s rolled %s %s, but this variation has permanently SOLD OUT! %s received %d Pebbles instead.",
				player, strings.ToUpper(rarity.Name), character, player, res.Compensation)
		} else {
			areaMsg = fmt.Sprintf(
				"[MUDAE] %s rolled %s %s, but this variation has permanently SOLD OUT!",
				player, strings.ToUpper(rarity.Name), character)
		}
	} else {
		areaMsg = mudaeFormatAnnouncement(mudaePickAnnouncementVariant(res.RarityID), player, character, rarity.Name)
		if res.FirstEdition {
			areaMsg += " ✦ FIRST EDITION!"
		}
	}
	if cfg.AnnounceArea && client.Area() != nil {
		sendAreaServerMessage(client.Area(), areaMsg)
		if !res.SoldOut && res.Duplicate {
			if compensation := mudaeCompensationForRarity(res.RarityID); compensation > 0 {
				sendAreaServerMessage(client.Area(), fmt.Sprintf(
					"[MUDAE] Duplicate! %s — use /mudae cashout %d for %d Pebbles, or keep the extra copy.",
					player, res.CollectibleID, compensation))
			}
		}
	}
	if !mudaeRollQualifiesGlobal(res.RarityID) {
		return
	}
	n := mudaeGlobalRepeat()
	if n == 0 {
		return
	}
	globalMsg := "🌟 " + areaMsg
	for i := 0; i < n; i++ {
		sendGlobalServerMessage(globalMsg)
	}
}
