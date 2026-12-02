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

// mudaeListingLine renders one active listing for the board and search output.
func mudaeListingLine(l db.MudaeListing) string {
	rarity := mudaeRarity(l.RarityID)
	switch l.Type {
	case "auction":
		return fmt.Sprintf("#%d [AUCTION] %s %s (#%d) — %s — starting %d Pebbles, current %d",
			l.ID, strings.ToUpper(rarity.Name), mudaeCharLabel(l.CharacterName, l.CharacterStatus),
			l.CollectibleID, l.Seller, l.StartingPrice, l.CurrentBid)
	case "ah_trade":
		want := "any character"
		if l.WantedCharID > 0 {
			if c, ok, _ := db.MudaeCharacterByID(l.WantedCharID); ok {
				want = mudaeCharLabel(c.Name, c.Status)
			}
		} else if l.WantedRarityID >= 0 {
			want = strings.ToUpper(mudaeRarity(l.WantedRarityID).Name) + " or higher"
		}
		return fmt.Sprintf("#%d [TRADE] %s %s (#%d) — %s — WANTED: %s",
			l.ID, strings.ToUpper(rarity.Name), mudaeCharLabel(l.CharacterName, l.CharacterStatus),
			l.CollectibleID, l.Seller, want)
	default:
		return fmt.Sprintf("#%d [SALE] %s %s (#%d) — %s — %d Pebbles",
			l.ID, strings.ToUpper(rarity.Name), mudaeCharLabel(l.CharacterName, l.CharacterStatus),
			l.CollectibleID, l.Seller, l.Price)
	}
}

// mudaeParseQueryPage splits a free-form query and an optional trailing page.
func mudaeParseQueryPage(args []string) (string, int) {
	query := ""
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
		if query == "" {
			query = arg
		} else {
			query += " " + arg
		}
	}
	if page < 1 {
		page = 1
	}
	if page > 10000 {
		page = 10000
	}
	if len(query) > 64 {
		query = query[:64]
	}
	return query, page
}

// cmdMudaeSell lists an owned collectible on the auction house at a fixed
// price. No server payout happens; only another player can buy it.
func cmdMudaeSell(client *Client, args []string) {
	if len(args) != 2 {
		client.SendServerMessage("Usage: /mudae sell <collectible_id> <price>")
		return
	}
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if _, ok := mudaeRequireEligible(client); !ok {
		return
	}
	id, ok := mudaeParseCollectibleID(args[0])
	if !ok {
		client.SendServerMessage("Invalid collectible ID.")
		return
	}
	price, err := strconv.ParseInt(args[1], 10, 64)
	if err != nil || price <= 0 {
		client.SendServerMessage("Invalid price.")
		return
	}
	if price > 10_000_000 {
		client.SendServerMessage("Price is too high.")
		return
	}
	cfg := mudaeCfg()
	maxListings := 20
	if cfg != nil && cfg.MaxListingsPerAccount > 0 {
		maxListings = cfg.MaxListingsPerAccount
	}
	listingID, err := db.MudaeCreateFixedListing(username, id, price, maxListings, time.Now().Unix())
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not list that collectible: " + err.Error())
		return
	}
	collectible, found, _ := db.MudaeCollectibleByID(id)
	rarity := "COLLECTIBLE"
	if found {
		rarity = strings.ToUpper(mudaeRarity(collectible.RarityID).Name) + " " + collectible.CharacterName
	}
	msg := fmt.Sprintf("[MUDAE MARKET] %s listed %s for %d Pebbles! Listing #%d.",
		username, rarity, price, listingID)
	if client.Area() != nil {
		sendAreaServerMessage(client.Area(), msg)
	} else {
		client.SendServerMessage(msg)
	}
}

// cmdMudaeMarket lists fixed-price auction-house listings.
func cmdMudaeMarket(client *Client, args []string) {
	query, page := mudaeParseQueryPage(args)
	if mudaeRateLimited(mudaeAccountName(client), "market", mudaeInfoRateLimit()) {
		client.SendServerMessage("[MUDAE] Please wait a moment before refreshing the market.")
		return
	}
	size := mudaeCollectionPageSize()
	total, err := db.MudaeListingCount("fixed", query)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read the market.")
		return
	}
	pages := int((total + int64(size) - 1) / int64(size))
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	listings, err := db.MudaeSearchListings("fixed", query, (page-1)*size, size)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read the market.")
		return
	}
	var sb strings.Builder
	if query != "" {
		sb.WriteString(fmt.Sprintf("[MUDAE] Market search %q — page %d/%d (%d listing(s))\n", query, page, pages, total))
	} else {
		sb.WriteString(fmt.Sprintf("[MUDAE] Marketplace — page %d/%d (%d listing(s))\n", page, pages, total))
	}
	if len(listings) == 0 {
		sb.WriteString("  (no active listings)")
	} else {
		for _, l := range listings {
			sb.WriteString("  " + mudaeListingLine(l) + "\n")
		}
	}
	if page < pages {
		sb.WriteString(fmt.Sprintf("Next: /mudae market %d", page+1))
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}

// cmdMudaeBuyListing purchases a fixed-price listing by numeric ID.
func cmdMudaeBuyListing(client *Client, listingID int64) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if _, ok := mudaeRequireEligible(client); !ok {
		return
	}
	res, err := db.MudaeBuyFixedListing(username, client.Ipid(), listingID, time.Now().Unix())
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not buy that listing: " + err.Error())
		return
	}
	rarity := mudaeRarity(res.RarityID)
	mudaeEvaluateAchievementsAccount(username, res.RarityID, 0, "completion")
	msg := fmt.Sprintf("[MUDAE MARKET] %s purchased %s %s from %s for %d Pebbles!",
		username, strings.ToUpper(rarity.Name), res.CharacterName, res.Seller, res.Price)
	if client.Area() != nil {
		sendAreaServerMessage(client.Area(), msg)
	}
	mudaeNotifyAccount(res.Seller, fmt.Sprintf(
		"[MUDAE MARKET] %s purchased %s %s (#%d) from you for %d Pebbles.",
		username, strings.ToUpper(rarity.Name), res.CharacterName, res.CollectibleID, res.Price))
	client.SendServerMessage(fmt.Sprintf(
		"[MUDAE] You bought %s %s (#%d) for %d Pebbles.",
		strings.ToUpper(rarity.Name), res.CharacterName, res.CollectibleID, res.Price))
}

// cmdMudaeListings shows the caller's active listings.
func cmdMudaeListings(client *Client) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	listings, err := db.MudaeListingsBySeller(username)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read your listings.")
		return
	}
	if len(listings) == 0 {
		client.SendServerMessage("[MUDAE] You have no active listings. Use /mudae sell <id> <price>.")
		return
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE] Your active listings (%d):\n", len(listings)))
	for _, l := range listings {
		sb.WriteString("  " + mudaeListingLine(l) + "\n")
	}
	sb.WriteString("Remove: /mudae unlist <listing_id>")
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}

// cmdMudaeUnlist cancels one of the caller's listings.
func cmdMudaeUnlist(client *Client, args []string) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if len(args) != 1 {
		client.SendServerMessage("Usage: /mudae unlist <listing_id>")
		return
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || id <= 0 {
		client.SendServerMessage("Invalid listing ID.")
		return
	}
	if err := db.MudaeCancelListing(username, id); err != nil {
		client.SendServerMessage("[MUDAE] Could not remove that listing: " + err.Error())
		return
	}
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Listing #%d removed.", id))
}

// cmdMudaeTransactionsHistory renders completed sales or purchases.
func cmdMudaeTransactionsHistory(client *Client, direction, label string) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	rows, err := db.MudaeTransactions(username, direction, "sale", 0, 10)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read that history.")
		return
	}
	if len(rows) == 0 {
		client.SendServerMessage(fmt.Sprintf("[MUDAE] No completed %s.", label))
		return
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE] Your %s (latest %d):\n", label, len(rows)))
	for _, t := range rows {
		rarity := mudaeRarity(t.RarityID)
		sb.WriteString(fmt.Sprintf("  %s %s (#%d) — %d Pebbles — %s → %s — %s\n",
			strings.ToUpper(rarity.Name), mudaeCharLabel(t.CharacterName, t.CharacterStatus),
			t.CollectibleID, t.Pebbles, t.FromOwner, t.ToOwner,
			time.Unix(t.CreatedAt, 0).UTC().Format("2006-01-02")))
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}
