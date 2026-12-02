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

package db

import "testing"

func TestMudaeStartupCleanupRefundsBidsAndReturnsCollectibles(t *testing.T) {
	defer setupMudaeTestDB(t)()
	now := int64(1_700_000_000)
	if _, err := MudaeSyncCharacters([]string{"AuctionChar", "ExchangeChar", "ExchangeOffer", "FixedChar"}, true, now); err != nil {
		t.Fatalf("sync: %v", err)
	}
	mudaeTestUser(t, "alice", "ip-alice")
	mudaeTestUser(t, "bob", "ip-bob")
	if _, err := AddPebbles("ip-bob", 5000); err != nil {
		t.Fatalf("seed bob: %v", err)
	}

	auctionItem := mudaeTestCollectible(t, "alice", "ip-alice", "AuctionChar", 2, now)
	auctionID, err := MudaeCreateAuction("alice", auctionItem, 100, 10, 3600, 20, now)
	if err != nil {
		t.Fatalf("create auction: %v", err)
	}
	if _, _, err := MudaeBid("bob", "ip-bob", auctionID, 150, now+1); err != nil {
		t.Fatalf("bid: %v", err)
	}

	exchangeItem := mudaeTestCollectible(t, "alice", "ip-alice", "ExchangeChar", 2, now)
	offerItem := mudaeTestCollectible(t, "bob", "ip-bob", "ExchangeOffer", 2, now)
	exchangeID, err := MudaeCreateAHTrade("alice", exchangeItem, 0, -1, 20, now)
	if err != nil {
		t.Fatalf("create exchange: %v", err)
	}
	if _, err := MudaeAHOfferCollectible("bob", exchangeID, offerItem, now+1); err != nil {
		t.Fatalf("offer: %v", err)
	}

	fixedItem := mudaeTestCollectible(t, "alice", "ip-alice", "FixedChar", 2, now)
	fixedID, err := MudaeCreateFixedListing("alice", fixedItem, 500, 20, now)
	if err != nil {
		t.Fatalf("create fixed listing: %v", err)
	}

	res, err := MudaeCancelActiveListingsOnStartup(now+10, now+11)
	if err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if res.AuctionsCancelled != 1 || res.AHTradesCancelled != 1 || res.BidsRefunded != 1 || res.PebblesRefunded != 150 {
		t.Fatalf("unexpected cleanup result: %+v", res)
	}
	auctionCollectible, _, _ := MudaeCollectibleByID(auctionItem)
	if auctionCollectible.Owner != "alice" || auctionCollectible.State != "owned" {
		t.Fatalf("auction collectible not returned: %+v", auctionCollectible)
	}
	bobBalance, _ := GetPebbleBalance("ip-bob")
	if bobBalance != 5000 {
		t.Fatalf("bid was not refunded: %d", bobBalance)
	}
	auction, found, _ := MudaeListingByID(auctionID)
	if !found || auction.Status != "cancelled" {
		t.Fatalf("auction not cancelled: %+v", auction)
	}
	exchangeListing, found, _ := MudaeListingByID(exchangeID)
	if !found || exchangeListing.Status != "cancelled" {
		t.Fatalf("exchange not cancelled: %+v", exchangeListing)
	}
	for _, id := range []int64{exchangeItem, offerItem} {
		c, _, _ := MudaeCollectibleByID(id)
		if c.State != "owned" {
			t.Fatalf("exchange collectible #%d not released: %+v", id, c)
		}
	}
	fixed, found, _ := MudaeListingByID(fixedID)
	if !found || fixed.Status != "active" {
		t.Fatalf("fixed listing should survive restart: %+v", fixed)
	}
}

func TestMudaeStartupCleanupIgnoresNewerListings(t *testing.T) {
	defer setupMudaeTestDB(t)()
	now := int64(1_700_000_000)
	if _, err := MudaeSyncCharacters([]string{"NewAuction"}, true, now); err != nil {
		t.Fatalf("sync: %v", err)
	}
	mudaeTestUser(t, "alice", "ip-alice")
	item := mudaeTestCollectible(t, "alice", "ip-alice", "NewAuction", 2, now)
	id, err := MudaeCreateAuction("alice", item, 100, 10, 3600, 20, now+20)
	if err != nil {
		t.Fatalf("create auction: %v", err)
	}
	if _, err := MudaeCancelActiveListingsOnStartup(now+10, now+21); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	l, found, _ := MudaeListingByID(id)
	if !found || l.Status != "active" {
		t.Fatalf("newer auction should not be cancelled: %+v", l)
	}
}
