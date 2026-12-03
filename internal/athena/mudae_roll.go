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
	"strings"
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

// mudaePaidRollCost returns the configured Pebble price for one paid pull.
// Zero means paid pulls are disabled.
func mudaePaidRollCost() int64 {
	cfg := mudaeCfg()
	if cfg == nil || cfg.PaidRollCost <= 0 {
		return 0
	}
	return cfg.PaidRollCost
}

// cmdMudaeRoll handles /mudae roll and /mudae roll paid. The free roll keeps
// its cooldown; a paid roll costs Pebbles and is available immediately without
// resetting the free cooldown.
func cmdMudaeRoll(client *Client, args []string) {
	if len(args) > 1 {
		client.SendServerMessage("Usage: /mudae roll [paid]")
		return
	}
	paid := false
	if len(args) == 1 {
		switch strings.ToLower(args[0]) {
		case "paid", "buy", "pull", "pebbles":
			paid = true
		default:
			client.SendServerMessage("Usage: /mudae roll [paid]")
			return
		}
	}
	if !mudaeOn() {
		client.SendServerMessage("MUDAE is not enabled on this server.")
		return
	}
	paidCost := mudaePaidRollCost()
	if paid && paidCost <= 0 {
		client.SendServerMessage("[MUDAE] Paid pulls are disabled on this server.")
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
	var res db.MudaeRollResult
	var err error
	if paid {
		res, err = db.MudaePaidRoll(
			elig.Username,
			client.Ipid(),
			character.ID,
			rarityID,
			mudaePointsForRarity(rarityID),
			mudaeSupplyForRarity(rarityID),
			mudaeCompensationForRarity(rarityID),
			firstEdition,
			jackpot,
			mudaeBaseShowcaseSlots(),
			paidCost,
			time.Now().Unix(),
		)
	} else {
		res, err = db.MudaeRoll(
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
	}
	if err != nil {
		var cd *db.MudaeCooldownError
		if errors.As(err, &cd) {
			msg := fmt.Sprintf("[MUDAE] You can roll again in %s.", formatCooldownRemaining(cd.Remaining))
			if paidCost > 0 {
				msg += fmt.Sprintf(" Use /mudae roll paid to pull now for %d Pebbles.", paidCost)
			}
			client.SendServerMessage(msg)
			return
		}
		if errors.Is(err, db.ErrMudaeInsufficientPebbles) {
			balance, _ := db.GetPebbleBalance(client.Ipid())
			client.SendServerMessage(fmt.Sprintf(
				"[MUDAE] A paid pull costs %d Pebbles. Your balance: %d.", paidCost, balance))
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
		msg := fmt.Sprintf(
			"[MUDAE] %s SOLD OUT — you received %d Pebbles. Balance: %d.",
			rarity.Name, res.Compensation, res.PebbleBalance)
		if paid {
			msg += fmt.Sprintf(" Paid pull: %d Pebbles.", paidCost)
		}
		client.SendServerMessage(msg)
		return
	}
	extra := ""
	if res.FirstEdition {
		extra = " ✦ First Edition"
	}
	duplicateHint := ""
	if res.Duplicate {
		if compensation := mudaeCompensationForRarity(res.RarityID); compensation > 0 {
			duplicateHint = fmt.Sprintf(" Duplicate! Use /mudae cashout %d for %d Pebbles, or keep it.",
				res.CollectibleID, compensation)
		}
	}
	if res.Remaining >= 0 {
		msg := fmt.Sprintf(
			"[MUDAE] You obtained %s %s (#%d)%s — %d/%d left.",
			rarity.Name, res.CharacterName, res.CollectibleID, extra, res.Remaining, res.MaxSupply)
		if paid {
			msg += fmt.Sprintf(" Paid %d Pebbles. Balance: %d.", paidCost, res.PebbleBalance)
		}
		msg += duplicateHint
		client.SendServerMessage(msg)
	} else {
		msg := fmt.Sprintf(
			"[MUDAE] You obtained %s %s (#%d)%s — unlimited supply.",
			rarity.Name, res.CharacterName, res.CollectibleID, extra)
		if paid {
			msg += fmt.Sprintf(" Paid %d Pebbles. Balance: %d.", paidCost, res.PebbleBalance)
		}
		msg += duplicateHint
		client.SendServerMessage(msg)
	}
}
