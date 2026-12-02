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

// mudaePityForcedRarity returns the rarity forced by pity, or -1. Pity is
// evaluated highest milestone first and never bypasses supply or availability.
func mudaePityForcedRarity(username string) int {
	cfg := mudaeCfg()
	if cfg == nil || !cfg.PityEnabled || username == "" {
		return -1
	}
	if fails, err := db.MudaePityFails(username, "mythical"); err == nil && cfg.PityMythical > 0 && fails >= int64(cfg.PityMythical) {
		return 11
	}
	if fails, err := db.MudaePityFails(username, "legendary"); err == nil && cfg.PityLegendary > 0 && fails >= int64(cfg.PityLegendary) {
		return 9
	}
	if fails, err := db.MudaePityFails(username, "epic"); err == nil && cfg.PityEpic > 0 && fails >= int64(cfg.PityEpic) {
		return 5
	}
	return -1
}

// mudaePityApply updates all counters after a roll. A sold-out guarantee keeps
// building pity rather than resetting it.
func mudaePityApply(username string, rarityID int, obtained bool) {
	cfg := mudaeCfg()
	if cfg == nil || !cfg.PityEnabled || username == "" {
		return
	}
	db.MudaePityUpdate(username, rarityID, obtained, 5, 9, 11) //nolint:errcheck
}

// mudaePickCharacterForRarity tries a bounded number of random active
// characters and returns one whose variation still has supply. This keeps a
// pity guarantee useful when a particular character's variation is retired.
func mudaePickCharacterForRarity(rarityID int) (db.MudaeCharacter, bool) {
	pool := mudaePoolSnapshot()
	if len(pool.chars) == 0 || rarityID < 0 || rarityID >= mudaeRarityCount {
		return db.MudaeCharacter{}, false
	}
	maxSupply := mudaeSupplyForRarity(rarityID)
	if maxSupply == 0 {
		return pool.chars[rand.Intn(len(pool.chars))], true
	}
	attempts := 12
	if len(pool.chars) < attempts {
		attempts = len(pool.chars)
	}
	for i := 0; i < attempts; i++ {
		c := pool.chars[rand.Intn(len(pool.chars))]
		s, err := db.MudaeSupplyFor(c.ID, rarityID, maxSupply)
		if err != nil {
			continue
		}
		if s.Remaining() != 0 {
			return c, true
		}
	}
	return db.MudaeCharacter{}, false
}

// cmdMudaePity shows the player's pity progress.
func cmdMudaePity(client *Client) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	cfg := mudaeCfg()
	if cfg == nil {
		return
	}
	if !cfg.PityEnabled {
		client.SendServerMessage("[MUDAE] The pity system is disabled on this server.")
		return
	}
	epic, _ := db.MudaePityFails(username, "epic")
	legendary, _ := db.MudaePityFails(username, "legendary")
	mythical, _ := db.MudaePityFails(username, "mythical")
	var sb strings.Builder
	sb.WriteString("[MUDAE] Pity progress\n")
	sb.WriteString(fmt.Sprintf("  Epic:        %d/%d unsuccessful rolls\n", epic, cfg.PityEpic))
	sb.WriteString(fmt.Sprintf("  Legendary:   %d/%d unsuccessful rolls\n", legendary, cfg.PityLegendary))
	sb.WriteString(fmt.Sprintf("  Mythical:    %d/%d unsuccessful rolls\n", mythical, cfg.PityMythical))
	sb.WriteString("Pity never bypasses lifetime supply or unobtainable characters.")
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}
