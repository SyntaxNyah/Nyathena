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
	"github.com/MangosArentLiterature/Athena/internal/logger"
)

// mudaeSweepAuctions settles due auctions lazily. It is called at the start of
// auction/board commands; the optional background loop uses the same path.
func mudaeSweepAuctions() {
	settlements, errs := db.MudaeExpireAuctions(time.Now().Unix(), 10)
	for _, s := range settlements {
		if s.NoBids {
			mudaeNotifyAccount(s.Seller, fmt.Sprintf(
				"[MUDAE AH] Auction #%d ended with no bids; your collectible has been returned.", s.ListingID))
			continue
		}
		rarity := mudaeRarity(s.RarityID)
		mudaeNotifyAccount(s.Seller, fmt.Sprintf(
			"[MUDAE AH] Auction #%d sold %s %s to %s for %d Pebbles.",
			s.ListingID, strings.ToUpper(rarity.Name), s.CharacterName, s.Buyer, s.Price))
		mudaeNotifyAccount(s.Buyer, fmt.Sprintf(
			"[MUDAE AH] You won %s %s (#%d) for %d Pebbles in auction #%d.",
			strings.ToUpper(rarity.Name), s.CharacterName, s.CollectibleID, s.Price, s.ListingID))
		mudaeEvaluateAchievementsAccount(s.Buyer, s.RarityID, 0, "completion")
	}
	for _, err := range errs {
		logger.LogErrorf("MUDAE auction sweep: %v", err)
	}
}

// mudaeAuctionSweepLoop is only started when auction_sweep_seconds > 0.
func mudaeAuctionSweepLoop(interval time.Duration) {
	if interval < 5*time.Second {
		interval = 5 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for range ticker.C {
		if !mudaeOn() {
			return
		}
		mudaeSweepAuctions()
	}
}

// cmdMudaeAuction handles /mudae auction <collectible_id> <starting_price>.
func cmdMudaeAuction(client *Client, args []string) {
	if len(args) != 2 {
		client.SendServerMessage("Usage: /mudae auction <collectible_id> <starting_price>")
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
	starting, err := strconv.ParseInt(args[1], 10, 64)
	if err != nil || starting <= 0 || starting > 10_000_000 {
		client.SendServerMessage("Invalid starting price.")
		return
	}
	cfg := mudaeCfg()
	durationHours := 24
	increment := int64(10)
	maxListings := 20
	if cfg != nil {
		if cfg.AuctionDurationHours > 0 {
			durationHours = cfg.AuctionDurationHours
		}
		if cfg.AuctionMinIncrement > 0 {
			increment = cfg.AuctionMinIncrement
		}
		if cfg.MaxListingsPerAccount > 0 {
			maxListings = cfg.MaxListingsPerAccount
		}
	}
	listingID, err := db.MudaeCreateAuction(username, id, starting, increment,
		int64(durationHours)*3600, maxListings, time.Now().Unix())
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not start that auction: " + err.Error())
		return
	}
	c, _, _ := db.MudaeCollectibleByID(id)
	rarity := mudaeRarity(c.RarityID)
	msg := fmt.Sprintf("[MUDAE AH] %s listed %s %s for auction #%d — starting %d Pebbles, %dh.",
		username, strings.ToUpper(rarity.Name), c.CharacterName, listingID, starting, durationHours)
	if client.Area() != nil {
		sendAreaServerMessage(client.Area(), msg)
	} else {
		client.SendServerMessage(msg)
	}
}

// cmdMudaeBid handles /mudae bid <auction_id> <amount>.
func cmdMudaeBid(client *Client, args []string) {
	if len(args) != 2 {
		client.SendServerMessage("Usage: /mudae bid <auction_id> <amount>")
		return
	}
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if _, ok := mudaeRequireEligible(client); !ok {
		return
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || id <= 0 {
		client.SendServerMessage("Invalid auction ID.")
		return
	}
	amount, err := strconv.ParseInt(args[1], 10, 64)
	if err != nil || amount <= 0 || amount > 10_000_000 {
		client.SendServerMessage("Invalid bid amount.")
		return
	}
	mudaeSweepAuctions()
	previousBidder, previousAmount, err := db.MudaeBid(username, client.Ipid(), id, amount, time.Now().Unix())
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not place that bid: " + err.Error())
		return
	}
	l, found, _ := db.MudaeListingByID(id)
	if found {
		rarity := mudaeRarity(l.RarityID)
		msg := fmt.Sprintf("[MUDAE AH] %s bid %d Pebbles on %s %s (auction #%d).",
			username, amount, strings.ToUpper(rarity.Name), l.CharacterName, id)
		if client.Area() != nil {
			sendAreaServerMessage(client.Area(), msg)
		}
	} else {
		client.SendServerMessage(fmt.Sprintf("[MUDAE] Bid %d placed on auction #%d.", amount, id))
	}
	if previousBidder != "" && !strings.EqualFold(previousBidder, username) && previousAmount > 0 {
		mudaeNotifyAccount(previousBidder, fmt.Sprintf(
			"[MUDAE AH] You were outbid on auction #%d; %d Pebbles have been refunded.", id, previousAmount))
	}
}

// mudaeTimeRemaining renders a Unix expiry as a short countdown.
func mudaeTimeRemaining(expires int64) string {
	if expires <= 0 {
		return "no expiry"
	}
	remaining := expires - time.Now().Unix()
	if remaining <= 0 {
		return "ended"
	}
	return formatCooldownRemaining(remaining)
}

// cmdMudaeAuctions lists active Pebbles auctions.
func cmdMudaeAuctions(client *Client, args []string) {
	mudaeSweepAuctions()
	_, page := mudaeParseQueryPage(args)
	size := mudaeCollectionPageSize()
	total, err := db.MudaeListingCount("auction", "")
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read the auction list.")
		return
	}
	pages := int((total + int64(size) - 1) / int64(size))
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	listings, err := db.MudaeListings("auction", (page-1)*size, size)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read the auction list.")
		return
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE] Active auctions — page %d/%d (%d)\n", page, pages, total))
	if len(listings) == 0 {
		sb.WriteString("  (no active auctions)")
	} else {
		for _, l := range listings {
			rarity := mudaeRarity(l.RarityID)
			sb.WriteString(fmt.Sprintf("  #%d %s %s — seller %s — %d Pebbles — ends in %s\n",
				l.ID, strings.ToUpper(rarity.Name), mudaeCharLabel(l.CharacterName, l.CharacterStatus),
				l.Seller, l.CurrentBid, mudaeTimeRemaining(l.ExpiresAt)))
		}
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}

// cmdMudaeAuctionInfo displays one auction and its recent bids.
func cmdMudaeAuctionInfo(client *Client, args []string) {
	if len(args) != 1 {
		client.SendServerMessage("Usage: /mudae auctioninfo <auction_id>")
		return
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || id <= 0 {
		client.SendServerMessage("Invalid auction ID.")
		return
	}
	mudaeSweepAuctions()
	l, found, err := db.MudaeListingByID(id)
	if err != nil || !found || l.Type != "auction" {
		client.SendServerMessage("[MUDAE] Auction not found.")
		return
	}
	rarity := mudaeRarity(l.RarityID)
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE] Auction #%d\n", l.ID))
	sb.WriteString(fmt.Sprintf("  %s %s (#%d) — seller %s\n",
		strings.ToUpper(rarity.Name), mudaeCharLabel(l.CharacterName, l.CharacterStatus), l.CollectibleID, l.Seller))
	sb.WriteString(fmt.Sprintf("  Starting %d · current %d · minimum increment %d\n",
		l.StartingPrice, l.CurrentBid, l.MinIncrement))
	if l.CurrentBidder != "" {
		sb.WriteString(fmt.Sprintf("  Leading bidder: %s\n", l.CurrentBidder))
	}
	sb.WriteString(fmt.Sprintf("  Status: %s · ends in %s", l.Status, mudaeTimeRemaining(l.ExpiresAt)))
	if bids, err := db.MudaeBidsFor(id); err == nil && len(bids) > 0 {
		sb.WriteString("\n  Recent bids:")
		for _, b := range bids {
			sb.WriteString(fmt.Sprintf("\n    %s — %d Pebbles (%s)", b.Bidder, b.Amount, b.Status))
		}
	}
	client.SendServerMessage(sb.String())
}

// cmdMudaeCancelAuction cancels an auction that has no bids.
func cmdMudaeCancelAuction(client *Client, args []string) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if len(args) != 1 {
		client.SendServerMessage("Usage: /mudae cancelauction <auction_id>")
		return
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || id <= 0 {
		client.SendServerMessage("Invalid auction ID.")
		return
	}
	if err := db.MudaeCancelAuction(username, id); err != nil {
		client.SendServerMessage("[MUDAE] Could not cancel that auction: " + err.Error())
		return
	}
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Auction #%d cancelled.", id))
}
