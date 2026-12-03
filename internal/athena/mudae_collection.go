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
	"strconv"
	"strings"
	"time"

	"github.com/MangosArentLiterature/Athena/internal/db"
)

// mudaeCollectibleLine renders one collectible consistently across collection,
// inventory, showcase and marketplace output. The character name is quoted and
// separated from its rarity, tags and acquisition date so it cannot be read as
// one phrase.
func mudaeCollectibleLine(c db.MudaeCollectible) string {
	rarity := mudaeRarity(c.RarityID)
	var meta []string
	meta = append(meta, strings.ToUpper(rarity.Name))
	if c.CharacterStatus == db.MudaeStatusUnobtainable {
		meta = append(meta, "[UNOBTAINABLE]")
	}
	if c.FirstEdition {
		meta = append(meta, "✦FE")
	}
	if c.Locked {
		meta = append(meta, "🔒")
	}
	if c.State != "owned" {
		meta = append(meta, "["+strings.ToUpper(c.State)+"]")
	}
	if c.Removed {
		meta = append(meta, "[REMOVED]")
	}
	if c.AcquiredAt > 0 {
		meta = append(meta, time.Unix(c.AcquiredAt, 0).UTC().Format("2006-01-02"))
	}
	return fmt.Sprintf("#%d \"%s\" — %s", c.ID, c.CharacterName, strings.Join(meta, " · "))
}

// mudaeCollectionPageSize returns the configured page size, clamped.
func mudaeCollectionPageSize() int {
	cfg := mudaeCfg()
	if cfg == nil || cfg.CollectionPageSize <= 0 {
		return 10
	}
	if cfg.CollectionPageSize > 25 {
		return 25
	}
	return cfg.CollectionPageSize
}

// mudaeParseAccountPage parses an optional account and page number.
func mudaeParseAccountPage(args []string) (string, int, error) {
	account := ""
	page := 1
	for _, arg := range args {
		arg = strings.TrimSpace(arg)
		if arg == "" {
			continue
		}
		if n, err := strconv.Atoi(arg); err == nil {
			page = n
			continue
		}
		if account == "" {
			account = arg
			continue
		}
		return "", 0, fmt.Errorf("too many arguments")
	}
	if page < 1 {
		page = 1
	}
	if page > 10000 {
		return "", 0, fmt.Errorf("page number is too large")
	}
	return account, page, nil
}

// cmdMudaeCollection handles /mudae collection [account] [page].
func cmdMudaeCollection(client *Client, args []string) {
	if !mudaeOn() {
		client.SendServerMessage("MUDAE is not enabled on this server.")
		return
	}
	account, page, err := mudaeParseAccountPage(args)
	if err != nil {
		client.SendServerMessage("Usage: /mudae collection [account] [page]")
		return
	}
	if account == "" {
		account = mudaeAccountName(client)
		if account == "" {
			client.SendServerMessage("Usage: /mudae collection <account> [page]\nLog in to view your own collection.")
			return
		}
	} else {
		resolved, err := mudaeResolveAccount(account)
		if err != nil {
			client.SendServerMessage("No such account. MUDAE collections are keyed by AO account name.")
			return
		}
		account = resolved
	}
	if mudaeRateLimited(mudaeAccountName(client), "collection", mudaeInfoRateLimit()) {
		client.SendServerMessage("[MUDAE] Please wait a moment before checking collections again.")
		return
	}
	size := mudaeCollectionPageSize()
	total, err := db.MudaeCollectionCount(account)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read that collection.")
		return
	}
	pages := int((total + int64(size) - 1) / int64(size))
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	rows, err := db.MudaeCollectionPage(account, (page-1)*size, size)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read that collection.")
		return
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE] %s's collection — page %d/%d (%d collectible(s))\n", account, page, pages, total))
	if len(rows) == 0 {
		sb.WriteString("  (empty)")
	} else {
		for _, c := range rows {
			sb.WriteString("  " + mudaeCollectibleLine(c) + "\n")
		}
	}
	if page < pages {
		sb.WriteString(fmt.Sprintf("Next: /mudae collection %s %d", account, page+1))
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}

// cmdMudaeRarest handles /mudae rarest [account]. It is a read-only view of a
// player's ten rarest collectibles, ordered by rarity, First Edition, then
// acquisition date.
func cmdMudaeRarest(client *Client, args []string) {
	if !mudaeOn() {
		client.SendServerMessage("MUDAE is not enabled on this server.")
		return
	}
	if len(args) > 1 {
		client.SendServerMessage("Usage: /mudae rarest [account]")
		return
	}
	account := ""
	if len(args) == 1 {
		account = strings.TrimSpace(args[0])
	}
	if account == "" {
		account = mudaeAccountName(client)
		if account == "" {
			client.SendServerMessage("Usage: /mudae rarest <account>\nLog in to view your own rarest collectibles.")
			return
		}
	} else {
		resolved, err := mudaeResolveAccount(account)
		if err != nil {
			client.SendServerMessage("No such account. MUDAE collections are keyed by AO account name.")
			return
		}
		account = resolved
	}
	if mudaeRateLimited(mudaeAccountName(client), "rarest", mudaeInfoRateLimit()) {
		client.SendServerMessage("[MUDAE] Please wait a moment before checking collections again.")
		return
	}
	rows, err := db.MudaeRarestCollectibles(account, 10)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read that collection.")
		return
	}
	if len(rows) == 0 {
		client.SendServerMessage(fmt.Sprintf("[MUDAE] %s has no collectibles yet.", account))
		return
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE] %s's 10 rarest collectibles:\n", account))
	for i, c := range rows {
		sb.WriteString(fmt.Sprintf("  %d. %s\n", i+1, mudaeCollectibleLine(c)))
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}

// cmdMudaeCount handles /mudae count [account].
func cmdMudaeCount(client *Client, args []string) {
	account := ""
	if len(args) > 0 {
		account = strings.TrimSpace(args[0])
	}
	if account == "" {
		account = mudaeAccountName(client)
		if account == "" {
			client.SendServerMessage("Usage: /mudae count <account>")
			return
		}
	} else if resolved, err := mudaeResolveAccount(account); err == nil {
		account = resolved
	} else {
		client.SendServerMessage("No such account.")
		return
	}
	total, err := db.MudaeCollectionCount(account)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not count that collection.")
		return
	}
	unique, _ := db.MudaeCollectionUniqueCount(account)
	points, _ := db.MudaeCollectionPoints(account)
	client.SendServerMessage(fmt.Sprintf("[MUDAE] %s — %d collectible(s), %d unique character(s), %d rarity points.",
		account, total, unique, points))
}

// cmdMudaeInventory is an alias of /mudae collection. It accepts
// [account] [page], so any player's collection can be viewed.
func cmdMudaeInventory(client *Client, args []string) {
	if len(args) == 0 {
		cmdMudaeCollection(client, nil)
		return
	}
	cmdMudaeCollection(client, args)
}

// cmdMudaeCashout exchanges one duplicate copy for the rarity's configured
// Pebble compensation. The duplicate is removed permanently; limited-pool
// lifetime issuance is not restored.
func cmdMudaeCashout(client *Client, args []string) {
	if len(args) != 1 {
		client.SendServerMessage("Usage: /mudae cashout <collectible_id>")
		return
	}
	elig, ok := mudaeRequireEligible(client)
	if !ok {
		return
	}
	id, ok := mudaeParseCollectibleID(args[0])
	if !ok {
		client.SendServerMessage("Invalid collectible ID.")
		return
	}
	collectible, found, err := db.MudaeCollectibleByID(id)
	if err != nil || !found {
		client.SendServerMessage("[MUDAE] Collectible not found.")
		return
	}
	compensation := mudaeCompensationForRarity(collectible.RarityID)
	res, err := db.MudaeCashoutDuplicate(id, elig.Username, client.Ipid(), compensation, time.Now().Unix())
	if err != nil {
		switch {
		case errors.Is(err, db.ErrMudaeNotDuplicate):
			client.SendServerMessage("[MUDAE] That collectible is not a duplicate, so it cannot be cashed out.")
		case errors.Is(err, db.ErrMudaeNoCashoutValue):
			client.SendServerMessage("[MUDAE] That rarity has no cash-out value configured.")
		default:
			client.SendServerMessage("[MUDAE] Could not cash out that collectible: " + err.Error())
		}
		return
	}
	msg := fmt.Sprintf("[MUDAE] Cashed out duplicate %s %s (#%d) for %d Pebbles. Balance: %d.",
		strings.ToUpper(mudaeRarity(res.RarityID).Name), res.CharacterName, res.CollectibleID,
		res.Compensation, res.PebbleBalance)
	if mudaeSupplyForRarity(res.RarityID) > 0 {
		msg += " The limited-pool copy was permanently removed."
	} else {
		msg += " The extra copy was removed."
	}
	client.SendServerMessage(msg)
}

// cmdMudaeSearch handles /mudae search <name>.
func cmdMudaeSearch(client *Client, args []string) {
	if len(args) == 0 {
		client.SendServerMessage("Usage: /mudae search <name>")
		return
	}
	query := strings.TrimSpace(strings.Join(args, " "))
	if len(query) > 64 {
		query = query[:64]
	}
	matches, err := db.MudaeSearchCharacters(query, 15)
	if err != nil {
		client.SendServerMessage("[MUDAE] Search failed.")
		return
	}
	if len(matches) == 0 {
		client.SendServerMessage(fmt.Sprintf("[MUDAE] No characters matched %q.", query))
		return
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE] Search results for %q:\n", query))
	for _, c := range matches {
		sb.WriteString(fmt.Sprintf("  %s — /mudae pool %s\n", mudaeCharLabel(c.Name, c.Status), c.Name))
	}
	if account := mudaeAccountName(client); account != "" {
		if owned, err := db.MudaeSearchOwnedCollectibles(account, query, 10); err == nil && len(owned) > 0 {
			sb.WriteString("  Your matching collectibles:\n")
			for _, c := range owned {
				sb.WriteString("    " + mudaeCollectibleLine(c) + "\n")
			}
		}
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}

// cmdMudaeLock handles /mudae lock and /mudae unlock.
func cmdMudaeLock(client *Client, args []string, locked bool) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if len(args) != 1 {
		if locked {
			client.SendServerMessage("Usage: /mudae lock <collectible_id>")
		} else {
			client.SendServerMessage("Usage: /mudae unlock <collectible_id>")
		}
		return
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || id <= 0 {
		client.SendServerMessage("Invalid collectible ID.")
		return
	}
	changed, err := db.MudaeSetLocked(id, username, locked)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not update that collectible.")
		return
	}
	if !changed {
		client.SendServerMessage("[MUDAE] That collectible is not owned by you, is removed, or is currently listed in a trade/sale.")
		return
	}
	if locked {
		client.SendServerMessage(fmt.Sprintf("[MUDAE] Collectible #%d is now locked and cannot be traded or listed.", id))
	} else {
		client.SendServerMessage(fmt.Sprintf("[MUDAE] Collectible #%d is now unlocked.", id))
	}
}

// mudaeInfoRateLimit returns the configured read-command rate limit.
func mudaeInfoRateLimit() int {
	cfg := mudaeCfg()
	if cfg == nil {
		return 1
	}
	if cfg.InfoRateLimitSeconds < 0 {
		return 0
	}
	return cfg.InfoRateLimitSeconds
}
