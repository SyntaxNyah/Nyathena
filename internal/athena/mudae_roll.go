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
	"errors"
	"fmt"
	"math/rand"
	"time"

	"github.com/MangosArentLiterature/Athena/internal/db"
)

// mudaeBaseShowcaseSlots returns the configured starting capacity.
func mudaeBaseShowcaseSlots() int {
	cfg := mudaeCfg()
	if cfg == nil || cfg.ShowcaseBaseSlots < 1 {
		return 3
	}
	return cfg.ShowcaseBaseSlots
}

// mudaeRollCooldownSeconds returns the configured per-account roll cooldown.
func mudaeRollCooldownSeconds() int64 {
	cfg := mudaeCfg()
	if cfg == nil {
		return 12 * 3600
	}
	return mudaeHoursToSeconds(cfg.RollCooldownHours)
}

// cmdMudaeRoll handles /mudae roll.
func cmdMudaeRoll(client *Client) {
	if !mudaeOn() {
		client.SendServerMessage("MUDAE is not enabled on this server.")
		return
	}
	elig, ok := mudaeRequireEligible(client)
	if !ok {
		return
	}
	if !mudaeReady.Load() {
		client.SendServerMessage("[MUDAE] MUDAE is still preparing its character database. Try again in a moment.")
		return
	}
	character, hasCharacter := mudaeRandomCharacter()
	if !hasCharacter {
		client.SendServerMessage("[MUDAE] There are no obtainable characters right now.")
		return
	}
	pityRarity := mudaePityForcedRarity(elig.Username)
	if pityRarity >= 0 {
		if c, ok := mudaePickCharacterForRarity(pityRarity); ok {
			character = c
		}
	}
	rarityID := pityRarity
	if rarityID < 0 {
		rarityID = mudaePickRarityWithWeights(mudaeEventWeightsSnapshot(), rand.Float64())
	}
	rarity := mudaeRarity(rarityID)
	cfg := mudaeCfg()
	firstEdition := cfg == nil || cfg.FirstEditionEnabled
	jackpot := rarityID >= 9
	res, err := db.MudaeRoll(
		elig.Username,
		client.Ipid(),
		character.ID,
		rarityID,
		mudaePointsForRarity(rarityID),
		mudaeSupplyForRarity(rarityID),
		mudaeCompensationForRarity(rarityID),
		mudaeRollCooldownSeconds(),
		firstEdition,
		jackpot,
		mudaeBaseShowcaseSlots(),
		time.Now().Unix(),
	)
	if err != nil {
		var cd *db.MudaeCooldownError
		if errors.As(err, &cd) {
			client.SendServerMessage(fmt.Sprintf("[MUDAE] You can roll again in %s.", formatCooldownRemaining(cd.Remaining)))
			return
		}
		if errors.Is(err, db.ErrMudaeCharacterUnavailable) {
			client.SendServerMessage("[MUDAE] That character just became unavailable. Try again.")
			return
		}
		client.SendServerMessage("[MUDAE] The roll could not be completed. Please try again later.")
		return
	}
	mudaeAnnounceRoll(client, res)
	mudaePityApply(elig.Username, res.RarityID, !res.SoldOut)
	if !res.SoldOut {
		mudaeEvaluateAchievementsAccount(elig.Username, res.RarityID, res.MaxSupply, "roll")
	}

	// A short direct confirmation keeps the roller informed even if their area
	// is quiet. It is not a second roll announcement; the OOC line above is the
	// public one.
	if res.SoldOut {
		client.SendServerMessage(fmt.Sprintf(
			"[MUDAE] %s SOLD OUT — you received %d Pebbles. Balance: %d.",
			rarity.Name, res.Compensation, res.PebbleBalance))
		return
	}
	extra := ""
	if res.FirstEdition {
		extra = " ✦ First Edition"
	}
	if res.Remaining >= 0 {
		client.SendServerMessage(fmt.Sprintf(
			"[MUDAE] You obtained %s %s (#%d)%s — %d/%d left.",
			rarity.Name, res.CharacterName, res.CollectibleID, extra, res.Remaining, res.MaxSupply))
	} else {
		client.SendServerMessage(fmt.Sprintf(
			"[MUDAE] You obtained %s %s (#%d)%s — unlimited supply.",
			rarity.Name, res.CharacterName, res.CollectibleID, extra))
	}
}
