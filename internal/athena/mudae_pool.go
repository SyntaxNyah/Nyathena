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
	"strconv"
	"strings"

	"github.com/MangosArentLiterature/Athena/internal/db"
)

// mudaeFormatSupply renders one rarity's lifetime-supply status.
func mudaeFormatSupply(s db.MudaeSupply) string {
	if s.MaxSupply == 0 {
		return fmt.Sprintf("UNLIMITED (issued %d, existing %d)", s.TotalIssued, s.CurrentExisting)
	}
	remaining := s.Remaining()
	state := ""
	if s.Retired || remaining <= 0 {
		state = " — SOLD OUT / PERMANENTLY RETIRED"
	}
	return fmt.Sprintf("%d/%d left (issued %d, existing %d)%s",
		remaining, s.MaxSupply, s.TotalIssued, s.CurrentExisting, state)
}

// mudaeSupplyRows returns all 18 supply rows for a character, filling in
// configured defaults for variations that have never been rolled.
func mudaeSupplyRows(characterID int) ([]db.MudaeSupply, error) {
	persisted, err := db.MudaeSuppliesFor(characterID)
	if err != nil {
		return nil, err
	}
	byRarity := make(map[int]db.MudaeSupply, len(persisted))
	for _, s := range persisted {
		byRarity[s.RarityID] = s
	}
	out := make([]db.MudaeSupply, 0, mudaeRarityCount)
	for id := 0; id < mudaeRarityCount; id++ {
		if s, ok := byRarity[id]; ok {
			out = append(out, s)
			continue
		}
		out = append(out, db.MudaeSupply{
			CharacterID: characterID,
			RarityID:    id,
			MaxSupply:   mudaeSupplyForRarity(id),
		})
	}
	return out, nil
}

// mudaeSupplyTable renders every rarity supply for a character.
func mudaeSupplyTable(char db.MudaeCharacter) string {
	rows, err := mudaeSupplyRows(char.ID)
	if err != nil {
		return "[MUDAE] Could not read supply data."
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE] %s — lifetime supply\n", strings.ToUpper(mudaeCharLabel(char.Name, char.Status))))
	for _, s := range rows {
		r := mudaeRarity(s.RarityID)
		sb.WriteString(fmt.Sprintf("  %-14s %s\n", strings.ToUpper(r.Name), mudaeFormatSupply(s)))
	}
	return strings.TrimRight(sb.String(), "\n")
}

// mudaeSupplyLine renders one character/rarity supply line.
func mudaeSupplyLine(char db.MudaeCharacter, rarityID int) string {
	rows, err := mudaeSupplyRows(char.ID)
	if err != nil {
		return "[MUDAE] Could not read supply data."
	}
	for _, s := range rows {
		if s.RarityID == rarityID {
			r := mudaeRarity(rarityID)
			return fmt.Sprintf("[MUDAE] %s %s — %s",
				strings.ToUpper(mudaeCharLabel(char.Name, char.Status)),
				strings.ToUpper(r.Name), mudaeFormatSupply(s))
		}
	}
	return "[MUDAE] Unknown rarity."
}

// parseMudaeCharacterAndRarity splits "Name Here rarity" into a character name
// and optional rarity. Rarity is only recognised as the final token.
func parseMudaeCharacterAndRarity(args []string) (string, int, bool) {
	if len(args) == 0 {
		return "", -1, false
	}
	rarityID := -1
	nameParts := args
	if len(args) >= 2 {
		if r, ok := mudaeRarityByKey(args[len(args)-1]); ok {
			rarityID = r.ID
			nameParts = args[:len(args)-1]
		}
	}
	name := strings.TrimSpace(strings.Join(nameParts, " "))
	if name == "" {
		return "", -1, false
	}
	return name, rarityID, true
}

// parseMudaeWhoArgs accepts both "<character> [rarity]" and
// "[rarity] <character>" for ownership lookups, so /mudae who Rena gold and
// /mudae who gold Rena both work.
func parseMudaeWhoArgs(args []string) (string, int, bool) {
	if len(args) == 0 {
		return "", -1, false
	}
	if len(args) >= 2 {
		if r, ok := mudaeRarityByKey(args[0]); ok {
			name := strings.TrimSpace(strings.Join(args[1:], " "))
			if name != "" {
				return name, r.ID, true
			}
			return "", -1, false
		}
	}
	return parseMudaeCharacterAndRarity(args)
}

// parseMudaeRarityPage recognises a rarity-only ownership query, optionally
// followed by a page number: "gold" or "gold 2".
func parseMudaeRarityPage(args []string) (int, int, bool) {
	if len(args) == 0 || len(args) > 2 {
		return -1, 0, false
	}
	r, ok := mudaeRarityByKey(args[0])
	if !ok {
		return -1, 0, false
	}
	page := 1
	if len(args) == 2 {
		n, err := strconv.Atoi(args[1])
		if err != nil || n < 1 {
			return -1, 0, false
		}
		page = n
	}
	if page > 100000 {
		page = 100000
	}
	return r.ID, page, true
}

// mudaeFindCharacter resolves a character by exact name, then by the first
// partial match. It reports candidates only through the caller's message.
func mudaeFindCharacter(name string) (db.MudaeCharacter, bool) {
	if c, ok, err := db.MudaeCharacterByName(name); err == nil && ok {
		return c, true
	}
	matches, err := db.MudaeSearchCharacters(name, 2)
	if err != nil || len(matches) == 0 {
		return db.MudaeCharacter{}, false
	}
	if len(matches) > 1 {
		return db.MudaeCharacter{}, false
	}
	return matches[0], true
}

// cmdMudaePool handles /mudae pool and /mudae supply. It intentionally works
// for archived characters too, so players can inspect historical supply.
func cmdMudaePool(client *Client, args []string) {
	if !mudaeOn() {
		client.SendServerMessage("MUDAE is not enabled on this server.")
		return
	}
	name, rarityID, ok := parseMudaeCharacterAndRarity(args)
	if !ok {
		client.SendServerMessage("Usage: /mudae pool <character> [rarity]\nExample: /mudae pool Rena gold")
		return
	}
	char, found := mudaeFindCharacter(name)
	if !found {
		client.SendServerMessage(fmt.Sprintf("[MUDAE] No character matched %q.", name))
		return
	}
	if rarityID >= 0 {
		client.SendServerMessage(mudaeSupplyLine(char, rarityID))
		return
	}
	client.SendServerMessage(mudaeSupplyTable(char))
}
