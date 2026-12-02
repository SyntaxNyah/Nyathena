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

// cmdMudaeAH dispatches the auction-house subcommands and publishes the board.
func cmdMudaeAH(client *Client, args []string) {
	if len(args) == 0 {
		cmdMudaeAHBoard(client, nil)
		return
	}
	switch strings.ToLower(args[0]) {
	case "view":
		cmdMudaeAHView(client, args[1:])
	case "mine":
		cmdMudaeListings(client)
	case "search":
		cmdMudaeAHSearch(client, args[1:])
	case "cancel":
		cmdMudaeAHCancel(client, args[1:])
	case "refresh":
		cmdMudaeAHBoard(client, nil)
	case "trade":
		cmdMudaeAHTrade(client, args[1:])
	default:
		cmdMudaeAHBoard(client, args)
	}
}

// cmdMudaeAHBoard builds and publishes the current board. It is paginated to
// avoid flooding OOC.
func cmdMudaeAHBoard(client *Client, args []string) {
	mudaeSweepAuctions()
	_, page := mudaeParseQueryPage(args)
	size := mudaeCollectionPageSize()
	total, err := db.MudaeAllActiveListingCount()
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read the auction house.")
		return
	}
	pages := int((total + int64(size) - 1) / int64(size))
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	listings, err := db.MudaeAllActiveListings((page-1)*size, size)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read the auction house.")
		return
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE AUCTION HOUSE] page %d/%d — %d active listing(s)\n", page, pages, total))
	if len(listings) == 0 {
		sb.WriteString("  (no active listings)")
	} else {
		for _, l := range listings {
			sb.WriteString(mudaeListingLine(l) + "\n")
		}
	}
	sb.WriteString("Use /mudae ah view <id> for details.")
	if page < pages {
		sb.WriteString(fmt.Sprintf(" Next page: /mudae ah %d", page+1))
	}
	text := strings.TrimRight(sb.String(), "\n")
	if client.Area() != nil {
		sendAreaServerMessage(client.Area(), text)
	} else {
		client.SendServerMessage(text)
	}
}

// cmdMudaeAHView shows one listing with its bids or offers.
func cmdMudaeAHView(client *Client, args []string) {
	if len(args) != 1 {
		client.SendServerMessage("Usage: /mudae ah view <listing_id>")
		return
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || id <= 0 {
		client.SendServerMessage("Invalid listing ID.")
		return
	}
	l, found, err := db.MudaeListingByID(id)
	if err != nil || !found {
		client.SendServerMessage("[MUDAE] Listing not found.")
		return
	}
	rarity := mudaeRarity(l.RarityID)
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE AH] Listing #%d — %s\n", l.ID, l.Status))
	sb.WriteString(fmt.Sprintf("  %s %s (#%d) — seller %s\n",
		strings.ToUpper(rarity.Name), mudaeCharLabel(l.CharacterName, l.CharacterStatus), l.CollectibleID, l.Seller))
	switch l.Type {
	case "auction":
		sb.WriteString(fmt.Sprintf("  Auction: starting %d, current %d, min increment %d, ends in %s\n",
			l.StartingPrice, l.CurrentBid, l.MinIncrement, mudaeTimeRemaining(l.ExpiresAt)))
		if bids, err := db.MudaeBidsFor(id); err == nil && len(bids) > 0 {
			for _, b := range bids {
				sb.WriteString(fmt.Sprintf("    bid %d by %s (%s)\n", b.Amount, b.Bidder, b.Status))
			}
		}
	case "ah_trade":
		want := "any character"
		if l.WantedCharID > 0 {
			if c, ok, _ := db.MudaeCharacterByID(l.WantedCharID); ok {
				want = mudaeCharLabel(c.Name, c.Status)
			}
		} else if l.WantedRarityID >= 0 {
			want = strings.ToUpper(mudaeRarity(l.WantedRarityID).Name) + " or higher"
		}
		sb.WriteString("  Exchange listing — WANTED: " + want + "\n")
		if offers, err := db.MudaeAHOffers(id); err == nil && len(offers) > 0 {
			sb.WriteString("  Offers:\n")
			for _, o := range offers {
				sb.WriteString(fmt.Sprintf("    offer #%d — %s %s (#%d) by %s\n",
					o.ID, strings.ToUpper(mudaeRarity(o.RarityID).Name),
					mudaeCharLabel(o.CharacterName, o.CharacterStatus), o.CollectibleID, o.Offerer))
			}
		}
	default:
		sb.WriteString(fmt.Sprintf("  Fixed price: %d Pebbles. Buy: /mudae buy %d", l.Price, l.ID))
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}

// cmdMudaeAHSearch searches every active listing by character name.
func cmdMudaeAHSearch(client *Client, args []string) {
	query, page := mudaeParseQueryPage(args)
	if query == "" {
		client.SendServerMessage("Usage: /mudae ah search <character> [page]")
		return
	}
	size := mudaeCollectionPageSize()
	total, err := db.MudaeSearchAllListingCount(query)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not search the auction house.")
		return
	}
	pages := int((total + int64(size) - 1) / int64(size))
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	listings, err := db.MudaeSearchAllListings(query, (page-1)*size, size)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not search the auction house.")
		return
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE AH] Search %q — page %d/%d (%d)\n", query, page, pages, total))
	if len(listings) == 0 {
		sb.WriteString("  (no matching listings)")
	} else {
		for _, l := range listings {
			sb.WriteString("  " + mudaeListingLine(l) + "\n")
		}
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}

// cmdMudaeAHCancel removes one of the caller's listings, choosing the correct
// underlying cancellation routine for its type.
func cmdMudaeAHCancel(client *Client, args []string) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if len(args) != 1 {
		client.SendServerMessage("Usage: /mudae ah cancel <listing_id>")
		return
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || id <= 0 {
		client.SendServerMessage("Invalid listing ID.")
		return
	}
	l, found, err := db.MudaeListingByID(id)
	if err != nil || !found {
		client.SendServerMessage("[MUDAE] Listing not found.")
		return
	}
	if !strings.EqualFold(l.Seller, username) {
		client.SendServerMessage("[MUDAE] That listing belongs to someone else.")
		return
	}
	switch l.Type {
	case "auction":
		err = db.MudaeCancelAuction(username, id)
	case "ah_trade":
		err = db.MudaeAHCancel(username, id)
	default:
		err = db.MudaeCancelListing(username, id)
	}
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not cancel that listing: " + err.Error())
		return
	}
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Listing #%d cancelled.", id))
}
