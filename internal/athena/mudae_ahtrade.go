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

// cmdMudaeAHTrade handles /mudae auctionhouse trade ...
func cmdMudaeAHTrade(client *Client, args []string) {
	if len(args) == 0 {
		cmdMudaeAHTradeBrowse(client, nil)
		return
	}
	switch strings.ToLower(args[0]) {
	case "mine":
		cmdMudaeAHTradeMine(client)
	case "view":
		cmdMudaeAHView(client, args[1:])
	case "offer":
		cmdMudaeAHTradeOffer(client, args[1:])
	case "accept":
		cmdMudaeAHTradeAccept(client, args[1:])
	case "decline":
		cmdMudaeAHTradeDecline(client, args[1:])
	case "cancel":
		cmdMudaeAHTradeCancel(client, args[1:])
	default:
		cmdMudaeAHTradeCreate(client, args)
	}
}

// cmdMudaeAHTradeBrowse lists active exchange listings.
func cmdMudaeAHTradeBrowse(client *Client, args []string) {
	_, page := mudaeParseQueryPage(args)
	size := mudaeCollectionPageSize()
	total, err := db.MudaeListingCount("ah_trade", "")
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read exchange listings.")
		return
	}
	pages := int((total + int64(size) - 1) / int64(size))
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	listings, err := db.MudaeListings("ah_trade", (page-1)*size, size)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read exchange listings.")
		return
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE AH] Character-for-character listings — page %d/%d (%d)\n", page, pages, total))
	if len(listings) == 0 {
		sb.WriteString("  (no active exchange listings)")
	} else {
		for _, l := range listings {
			sb.WriteString("  " + mudaeListingLine(l) + "\n")
		}
	}
	sb.WriteString("Offer: /mudae auctionhouse trade offer <listing_id> <your_collectible_id>")
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}

// cmdMudaeAHTradeCreate creates an exchange listing:
//
//	trade <collectible_id>                  any character
//	trade <collectible_id> <character name> wanted character
//	trade <collectible_id> <rarity>         wanted rarity or higher
func cmdMudaeAHTradeCreate(client *Client, args []string) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if _, ok := mudaeRequireEligible(client); !ok {
		return
	}
	if len(args) == 0 {
		client.SendServerMessage("Usage: /mudae auctionhouse trade <collectible_id> [wanted character|rarity]")
		return
	}
	id, ok := mudaeParseCollectibleID(args[0])
	if !ok {
		client.SendServerMessage("Invalid collectible ID.")
		return
	}
	wantedCharID := 0
	wantedRarityID := -1
	if len(args) > 1 {
		wanted := strings.TrimSpace(strings.Join(args[1:], " "))
		if r, ok := mudaeRarityByName(wanted); ok {
			wantedRarityID = r.ID
		} else if c, found := mudaeFindCharacter(wanted); found {
			wantedCharID = c.ID
		} else {
			client.SendServerMessage(fmt.Sprintf("[MUDAE] No character or rarity matched %q.", wanted))
			return
		}
	}
	cfg := mudaeCfg()
	maxListings := 20
	if cfg != nil && cfg.MaxListingsPerAccount > 0 {
		maxListings = cfg.MaxListingsPerAccount
	}
	listingID, err := db.MudaeCreateAHTrade(username, id, wantedCharID, wantedRarityID, maxListings, time.Now().Unix())
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not create that exchange listing: " + err.Error())
		return
	}
	c, _, _ := db.MudaeCollectibleByID(id)
	rarity := mudaeRarity(c.RarityID)
	want := "any character"
	if wantedCharID > 0 {
		if wc, ok, _ := db.MudaeCharacterByID(wantedCharID); ok {
			want = wc.Name
		}
	} else if wantedRarityID >= 0 {
		want = mudaeRarity(wantedRarityID).Name + " or higher"
	}
	msg := fmt.Sprintf("[MUDAE AH] %s is offering %s %s (#%d) in exchange for %s! Listing #%d.",
		username, strings.ToUpper(rarity.Name), c.CharacterName, id, want, listingID)
	if client.Area() != nil {
		sendAreaServerMessage(client.Area(), msg)
	} else {
		client.SendServerMessage(msg)
	}
}

// cmdMudaeAHTradeOffer handles trade offer <listing_id> <collectible_id>.
func cmdMudaeAHTradeOffer(client *Client, args []string) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if _, ok := mudaeRequireEligible(client); !ok {
		return
	}
	if len(args) != 2 {
		client.SendServerMessage("Usage: /mudae auctionhouse trade offer <listing_id> <your_collectible_id>")
		return
	}
	listingID, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || listingID <= 0 {
		client.SendServerMessage("Invalid listing ID.")
		return
	}
	collectibleID, ok := mudaeParseCollectibleID(args[1])
	if !ok {
		client.SendServerMessage("Invalid collectible ID.")
		return
	}
	offerID, err := db.MudaeAHOfferCollectible(username, listingID, collectibleID, time.Now().Unix())
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not make that offer: " + err.Error())
		return
	}
	l, found, _ := db.MudaeListingByID(listingID)
	if found {
		rarity := mudaeRarity(l.RarityID)
		msg := fmt.Sprintf("[MUDAE AH] %s has offered a collectible for %s %s (listing #%d, offer #%d).",
			username, strings.ToUpper(rarity.Name), l.CharacterName, listingID, offerID)
		if client.Area() != nil {
			sendAreaServerMessage(client.Area(), msg)
		}
		mudaeNotifyAccount(l.Seller, fmt.Sprintf(
			"[MUDAE AH] %s made offer #%d on your listing #%d. Use /mudae auctionhouse trade accept %d to accept it.",
			username, offerID, listingID, offerID))
	}
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Offer #%d submitted on listing #%d.", offerID, listingID))
}

// cmdMudaeAHTradeAccept accepts one incoming exchange offer.
func cmdMudaeAHTradeAccept(client *Client, args []string) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if _, ok := mudaeRequireEligible(client); !ok {
		return
	}
	if len(args) != 1 {
		cmdMudaeAHTradeMine(client)
		return
	}
	offerID, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || offerID <= 0 {
		client.SendServerMessage("Invalid offer ID.")
		return
	}
	res, err := db.MudaeAHAccept(username, offerID, time.Now().Unix())
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not accept that offer: " + err.Error())
		return
	}
	sellerName := res.SellerCharacter
	offererName := res.OffererCharacter
	if c, ok, _ := db.MudaeCollectibleByID(res.SellerCollectible); ok {
		sellerName = mudaeCharLabel(c.CharacterName, c.CharacterStatus)
	}
	if c, ok, _ := db.MudaeCollectibleByID(res.OffererCollectible); ok {
		offererName = mudaeCharLabel(c.CharacterName, c.CharacterStatus)
	}
	msg := fmt.Sprintf("[MUDAE AH] %s accepted %s's offer! %s %s and %s %s have been exchanged.",
		res.Seller, res.Offerer,
		strings.ToUpper(mudaeRarity(res.SellerRarity).Name), sellerName,
		strings.ToUpper(mudaeRarity(res.OffererRarity).Name), offererName)
	mudaeEvaluateAchievementsAccount(res.Seller, res.SellerRarity, 0, "trade")
	mudaeEvaluateAchievementsAccount(res.Offerer, res.OffererRarity, 0, "trade")
	if client.Area() != nil {
		sendAreaServerMessage(client.Area(), msg)
	}
	mudaeNotifyAccount(res.Offerer, msg)
	client.SendServerMessage(msg)
}

// cmdMudaeAHTradeDecline declines one incoming offer.
func cmdMudaeAHTradeDecline(client *Client, args []string) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if len(args) != 1 {
		client.SendServerMessage("Usage: /mudae auctionhouse trade decline <offer_id>")
		return
	}
	offerID, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || offerID <= 0 {
		client.SendServerMessage("Invalid offer ID.")
		return
	}
	offer, found, _ := db.MudaeAHOfferByID(offerID)
	if err := db.MudaeAHDecline(username, offerID); err != nil {
		client.SendServerMessage("[MUDAE] Could not decline that offer: " + err.Error())
		return
	}
	if found {
		mudaeNotifyAccount(offer.Offerer, fmt.Sprintf(
			"[MUDAE AH] %s declined your offer #%d.", username, offerID))
	}
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Offer #%d declined.", offerID))
}

// cmdMudaeAHTradeCancel cancels one exchange listing.
func cmdMudaeAHTradeCancel(client *Client, args []string) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if len(args) != 1 {
		client.SendServerMessage("Usage: /mudae auctionhouse trade cancel <listing_id>")
		return
	}
	listingID, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || listingID <= 0 {
		client.SendServerMessage("Invalid listing ID.")
		return
	}
	if err := db.MudaeAHCancel(username, listingID); err != nil {
		client.SendServerMessage("[MUDAE] Could not cancel that listing: " + err.Error())
		return
	}
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Exchange listing #%d cancelled.", listingID))
}

// cmdMudaeAHTradeMine shows the caller's exchange listings and offers.
func cmdMudaeAHTradeMine(client *Client) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	listings, err := db.MudaeListingsBySeller(username)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read your exchange listings.")
		return
	}
	offers, err := db.MudaeAHOffersForSeller(username)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read your exchange offers.")
		return
	}
	var sb strings.Builder
	sb.WriteString("[MUDAE AH] Your exchange listings:\n")
	shown := 0
	for _, l := range listings {
		if l.Type != "ah_trade" {
			continue
		}
		shown++
		sb.WriteString("  " + mudaeListingLine(l) + "\n")
	}
	if shown == 0 {
		sb.WriteString("  (none)\n")
	}
	sb.WriteString("Pending offers:\n")
	if len(offers) == 0 {
		sb.WriteString("  (none)")
	} else {
		for _, o := range offers {
			sb.WriteString(fmt.Sprintf("  offer #%d — %s %s (#%d) by %s for listing #%d\n",
				o.ID, strings.ToUpper(mudaeRarity(o.RarityID).Name),
				mudaeCharLabel(o.CharacterName, o.CharacterStatus), o.CollectibleID, o.Offerer, o.ListingID))
		}
		sb.WriteString("Accept: /mudae auctionhouse trade accept <offer_id>")
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}
