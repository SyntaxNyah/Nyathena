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
	"time"

	"github.com/MangosArentLiterature/Athena/internal/db"
)

// cmdMudaeInfo shows character metadata and lifetime supply.
func cmdMudaeInfo(client *Client, args []string) {
	if len(args) == 0 {
		client.SendServerMessage("Usage: /mudae info <character>")
		return
	}
	name := strings.TrimSpace(strings.Join(args, " "))
	char, found := mudaeFindCharacter(name)
	if !found {
		client.SendServerMessage(fmt.Sprintf("[MUDAE] No single character matched %q.", name))
		return
	}
	owners, _ := db.MudaeCharacterOwners(char.ID)
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE] %s\n", mudaeCharLabel(char.Name, char.Status)))
	sb.WriteString(fmt.Sprintf("  Status: %s · sprite: %s · source index: %d\n",
		char.Status, char.Sprite, char.SourceIndex))
	if char.Franchise != "" {
		sb.WriteString("  Franchise: " + char.Franchise + "\n")
	}
	sb.WriteString(fmt.Sprintf("  First imported: %s · last synced: %s\n",
		mudaeDate(char.FirstImportedAt), mudaeDate(char.LastSyncedAt)))
	if char.Status == db.MudaeStatusUnobtainable && char.UnobtainableAt > 0 {
		sb.WriteString("  Archived: " + mudaeDate(char.UnobtainableAt) + "\n")
	}
	sb.WriteString("  Current owners: " + strconv.Itoa(len(owners)) + "\n")
	sb.WriteString(mudaeSupplyTable(char))
	client.SendServerMessage(sb.String())
}

// cmdMudaeWaifu is an alias for the all-variations view.
func cmdMudaeWaifu(client *Client, args []string) {
	cmdMudaeInfo(client, args)
}

// cmdMudaeOwner lists current owners of a character or of a whole rarity.
// Examples: /mudae who Rena gold and /mudae who gold.
func cmdMudaeOwner(client *Client, args []string) {
	if len(args) == 0 {
		client.SendServerMessage("Usage: /mudae who <character> [rarity] or /mudae who <rarity> [page]")
		return
	}
	name := strings.TrimSpace(strings.Join(args, " "))
	if char, exact, err := db.MudaeCharacterByName(name); err == nil && exact {
		mudaePrintCharacterOwners(client, char, -1)
		return
	}
	if rarityID, page, ok := parseMudaeRarityPage(args); ok {
		mudaePrintRarityOwners(client, rarityID, page)
		return
	}
	name, rarityID, ok := parseMudaeWhoArgs(args)
	if !ok {
		client.SendServerMessage("Usage: /mudae who <character> [rarity] (example: /mudae who Rena gold)")
		return
	}
	char, found := mudaeFindCharacter(name)
	if !found {
		client.SendServerMessage(fmt.Sprintf("[MUDAE] No single character matched %q.", name))
		return
	}
	mudaePrintCharacterOwners(client, char, rarityID)
}

// mudaePrintCharacterOwners renders the owners of one character, optionally
// filtered to a single rarity.
func mudaePrintCharacterOwners(client *Client, char db.MudaeCharacter, rarityID int) {
	owners, err := db.MudaeCharacterOwners(char.ID)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read owners.")
		return
	}
	if rarityID >= 0 {
		filtered := owners[:0]
		for _, c := range owners {
			if c.RarityID == rarityID {
				filtered = append(filtered, c)
			}
		}
		owners = filtered
	}
	label := mudaeCharLabel(char.Name, char.Status)
	if rarityID >= 0 {
		label = strings.ToUpper(mudaeRarity(rarityID).Name) + " " + label
	}
	if len(owners) == 0 {
		client.SendServerMessage(fmt.Sprintf("[MUDAE] Nobody currently owns %s.", label))
		return
	}
	limit := 30
	if len(owners) > limit {
		owners = owners[:limit]
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE] Current owners of %s:\n", label))
	for _, c := range owners {
		sb.WriteString("  " + mudaeCollectibleLine(c) + " · owner: " + c.Owner + "\n")
	}
	if len(owners) == limit {
		sb.WriteString("  (showing the first 30)")
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}

// mudaePrintRarityOwners renders a paginated global list of who owns a rarity,
// for example every Gold collectible in the server.
func mudaePrintRarityOwners(client *Client, rarityID, page int) {
	const pageSize = 25
	r := mudaeRarity(rarityID)
	rows, err := db.MudaeCollectiblesByRarity(rarityID, (page-1)*pageSize, pageSize+1)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read owners.")
		return
	}
	hasMore := len(rows) > pageSize
	if hasMore {
		rows = rows[:pageSize]
	}
	label := strings.ToUpper(r.Name)
	if len(rows) == 0 {
		if page > 1 {
			client.SendServerMessage(fmt.Sprintf("[MUDAE] No %s collectibles on page %d.", label, page))
		} else {
			client.SendServerMessage(fmt.Sprintf("[MUDAE] Nobody currently owns a %s collectible.", label))
		}
		return
	}
	var sb strings.Builder
	if page > 1 {
		sb.WriteString(fmt.Sprintf("[MUDAE] Current owners of %s collectibles (page %d):\n", label, page))
	} else {
		sb.WriteString(fmt.Sprintf("[MUDAE] Current owners of %s collectibles:\n", label))
	}
	for _, c := range rows {
		sb.WriteString("  " + mudaeCollectibleLine(c) + " · owner: " + c.Owner + "\n")
	}
	if page > 1 {
		sb.WriteString(fmt.Sprintf("  Previous page: /mudae who %s %d\n", r.Key, page-1))
	}
	if hasMore {
		sb.WriteString(fmt.Sprintf("  Next page: /mudae who %s %d\n", r.Key, page+1))
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}

// cmdMudaeRarity shows rarity configuration or one character's supply.
func cmdMudaeRarity(client *Client, args []string) {
	if len(args) > 0 {
		cmdMudaePool(client, args)
		return
	}
	weights := mudaeWeights()
	supplies := mudaeSupplies()
	points := mudaePoints()
	comp := mudaeCompensations()
	d := mudaeDistributionSnapshot()
	var sb strings.Builder
	sb.WriteString("[MUDAE] Rarity tiers\n")
	for i, r := range mudaeRarities {
		supply := "UNLIMITED"
		if supplies[i] > 0 {
			supply = strconv.FormatInt(supplies[i], 10) + " per character"
		}
		sb.WriteString(fmt.Sprintf("  %-13s weight %.3f (%.3f%%) · supply %s · %d pts · %d Pebbles compensation\n",
			r.Name, weights[i], d.probability[i]*100, supply, points[i], comp[i]))
	}
	client.SendServerMessage(sb.String())
}

// cmdMudaeHistory shows a character's ownership and transaction history.
func cmdMudaeHistory(client *Client, args []string) {
	if len(args) == 0 {
		client.SendServerMessage("Usage: /mudae history <character> [page]")
		return
	}
	name := strings.TrimSpace(strings.Join(args, " "))
	page := 1
	parts := strings.Fields(name)
	if len(parts) > 1 {
		if n, err := strconv.Atoi(parts[len(parts)-1]); err == nil {
			page = n
			name = strings.Join(parts[:len(parts)-1], " ")
		}
	}
	char, found := mudaeFindCharacter(name)
	if !found {
		client.SendServerMessage(fmt.Sprintf("[MUDAE] No single character matched %q.", name))
		return
	}
	if page < 1 {
		page = 1
	}
	size := mudaeCollectionPageSize()
	rows, err := db.MudaeCharacterTransactions(char.ID, (page-1)*size, size)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read history.")
		return
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE] %s — history page %d\n", mudaeCharLabel(char.Name, char.Status), page))
	if len(rows) == 0 {
		sb.WriteString("  (no recorded transactions)")
	} else {
		for _, t := range rows {
			from := t.FromOwner
			if from == "" {
				from = "roll"
			}
			to := t.ToOwner
			if to == "" {
				to = "removed"
			}
			sb.WriteString(fmt.Sprintf("  %s %s (#%d) — %s → %s — %d Pebbles — %s\n",
				strings.ToUpper(mudaeRarity(t.RarityID).Name), t.Type, t.CollectibleID,
				from, to, t.Pebbles, mudaeDate(t.CreatedAt)))
		}
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}

// cmdMudaeValue shows one collectible's information.
func cmdMudaeValue(client *Client, args []string) {
	if len(args) != 1 {
		client.SendServerMessage("Usage: /mudae value <collectible_id>")
		return
	}
	id, ok := mudaeParseCollectibleID(args[0])
	if !ok {
		client.SendServerMessage("Invalid collectible ID.")
		return
	}
	c, found, err := db.MudaeCollectibleByID(id)
	if err != nil || !found {
		client.SendServerMessage("[MUDAE] Collectible not found.")
		return
	}
	rarity := mudaeRarity(c.RarityID)
	estimated := mudaeCompensationForRarity(c.RarityID)
	if estimated <= 0 {
		estimated = c.Points
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE] Collectible #%d\n", c.ID))
	sb.WriteString("  " + mudaeCollectibleLine(c) + "\n")
	sb.WriteString(fmt.Sprintf("  Rarity: %s · owner: %s · original owner: %s\n",
		rarity.Name, c.Owner, c.OriginalOwner))
	sb.WriteString(fmt.Sprintf("  Acquired: %s · state: %s · locked: %t · first edition: %t\n",
		mudaeDate(c.AcquiredAt), c.State, c.Locked, c.FirstEdition))
	sb.WriteString(fmt.Sprintf("  Issuance: %s · points: %d · estimated value: %d Pebbles\n",
		c.IssuanceType, c.Points, estimated))
	sb.WriteString("  Sprite: " + c.CharacterSprite)
	client.SendServerMessage(sb.String())
}

// cmdMudaeSerial is an alias of /mudae value.
func cmdMudaeSerial(client *Client, args []string) {
	cmdMudaeValue(client, args)
}

// cmdMudaeActive lists active characters.
func cmdMudaeActive(client *Client, args []string) {
	_, page := mudaeParseQueryPage(args)
	mudaeListCharactersByStatus(client, db.MudaeStatusActive, "Active characters", page)
}

// cmdMudaeArchived lists unobtainable characters.
func cmdMudaeArchived(client *Client, args []string) {
	_, page := mudaeParseQueryPage(args)
	mudaeListCharactersByStatus(client, db.MudaeStatusUnobtainable, "Unobtainable characters", page)
}

func mudaeListCharactersByStatus(client *Client, status, label string, page int) {
	size := mudaeCollectionPageSize()
	total, err := db.MudaeCharacterStatusCount(status)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read the character database.")
		return
	}
	pages := int((total + int64(size) - 1) / int64(size))
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	chars, err := db.MudaeCharactersByStatus(status, (page-1)*size, size)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read the character database.")
		return
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE] %s — page %d/%d (%d)\n", label, page, pages, total))
	if len(chars) == 0 {
		sb.WriteString("  (none)")
	} else {
		for _, c := range chars {
			sb.WriteString("  " + mudaeCharLabel(c.Name, c.Status) + "\n")
		}
	}
	if page < pages {
		sb.WriteString(fmt.Sprintf("Next page: %d", page+1))
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}

func mudaeDate(unix int64) string {
	if unix <= 0 {
		return "unknown"
	}
	return time.Unix(unix, 0).UTC().Format("2006-01-02")
}
