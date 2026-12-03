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

import (
	"errors"
	"testing"
)

func mudaeTestUser(t *testing.T, username, ipid string) {
	t.Helper()
	if err := CreateUser(username, []byte("password123"), 0); err != nil {
		t.Fatalf("CreateUser %s: %v", username, err)
	}
	if err := LinkIPIDToUser(username, ipid); err != nil {
		t.Fatalf("LinkIPIDToUser %s: %v", username, err)
	}
}

func mudaeTestCollectible(t *testing.T, username, ipid, charName string, rarityID int, now int64) int64 {
	t.Helper()
	char, ok, err := MudaeCharacterByName(charName)
	if err != nil || !ok {
		t.Fatalf("character %s: ok=%v err=%v", charName, ok, err)
	}
	res, err := MudaeRoll(username, ipid, char.ID, rarityID, 1, 0, 0, 0, false, false, 3, now)
	if err != nil {
		t.Fatalf("roll %s: %v", charName, err)
	}
	if res.CollectibleID == 0 {
		t.Fatalf("roll %s did not issue a collectible: %+v", charName, res)
	}
	return res.CollectibleID
}

func TestMudaeFixedListingTransfersOwnershipAndPebbles(t *testing.T) {
	defer setupMudaeTestDB(t)()
	now := int64(1_700_000_000)
	if _, err := MudaeSyncCharacters([]string{"AliceChar", "BobChar"}, true, now); err != nil {
		t.Fatalf("sync: %v", err)
	}
	mudaeTestUser(t, "alice", "ip-alice")
	mudaeTestUser(t, "bob", "ip-bob")
	if _, err := AddPebbles("ip-bob", 5000); err != nil {
		t.Fatalf("seed pebbles: %v", err)
	}
	cid := mudaeTestCollectible(t, "alice", "ip-alice", "AliceChar", 2, now)

	listingID, err := MudaeCreateFixedListing("alice", cid, 1500, 20, now)
	if err != nil {
		t.Fatalf("create listing: %v", err)
	}
	res, err := MudaeBuyFixedListing("bob", "ip-bob", listingID, now+1)
	if err != nil {
		t.Fatalf("buy listing: %v", err)
	}
	if res.Seller != "alice" || res.Buyer != "bob" || res.Price != 1500 {
		t.Fatalf("unexpected sale result: %+v", res)
	}
	c, ok, err := MudaeCollectibleByID(cid)
	if err != nil || !ok {
		t.Fatalf("load collectible: ok=%v err=%v", ok, err)
	}
	if c.Owner != "bob" || c.State != "owned" {
		t.Fatalf("ownership/state not transferred: %+v", c)
	}
	aliceBalance, _ := GetPebbleBalance("ip-alice")
	bobBalance, _ := GetPebbleBalance("ip-bob")
	if aliceBalance != 1500 || bobBalance != 3500 {
		t.Fatalf("unexpected balances alice=%d bob=%d", aliceBalance, bobBalance)
	}
	if _, err := MudaeBuyFixedListing("bob", "ip-bob", listingID, now+2); err == nil {
		t.Fatal("expected a second purchase of the same listing to fail")
	}
}

func TestMudaeDirectTradeRequiresBothConfirmations(t *testing.T) {
	defer setupMudaeTestDB(t)()
	now := int64(1_700_000_000)
	if _, err := MudaeSyncCharacters([]string{"AliceChar", "BobChar"}, true, now); err != nil {
		t.Fatalf("sync: %v", err)
	}
	mudaeTestUser(t, "alice", "ip-alice")
	mudaeTestUser(t, "bob", "ip-bob")
	aliceItem := mudaeTestCollectible(t, "alice", "ip-alice", "AliceChar", 2, now)
	bobItem := mudaeTestCollectible(t, "bob", "ip-bob", "BobChar", 2, now)

	tradeID, err := MudaeCreateTrade("alice", "bob", now+3600, now)
	if err != nil {
		t.Fatalf("create trade: %v", err)
	}
	if err := MudaeTradeOffer(tradeID, "alice", aliceItem); err != nil {
		t.Fatalf("alice offer: %v", err)
	}
	if err := MudaeTradeOffer(tradeID, "bob", bobItem); err != nil {
		t.Fatalf("bob offer: %v", err)
	}
	completed, err := MudaeTradeAccept(tradeID, "alice", now+1)
	if err != nil {
		t.Fatalf("alice accept: %v", err)
	}
	if completed {
		t.Fatal("trade completed before both sides confirmed")
	}
	completed, err = MudaeTradeAccept(tradeID, "bob", now+2)
	if err != nil {
		t.Fatalf("bob accept: %v", err)
	}
	if !completed {
		t.Fatal("trade did not complete after both confirmations")
	}
	aliceCollectible, _, _ := MudaeCollectibleByID(aliceItem)
	bobCollectible, _, _ := MudaeCollectibleByID(bobItem)
	if aliceCollectible.Owner != "bob" || bobCollectible.Owner != "alice" {
		t.Fatalf("trade did not swap owners: alice item=%s bob item=%s",
			aliceCollectible.Owner, bobCollectible.Owner)
	}
	if aliceCollectible.State != "owned" || bobCollectible.State != "owned" {
		t.Fatalf("trade left locks behind: %+v %+v", aliceCollectible, bobCollectible)
	}
}

func TestMudaeAuctionRefundsOutbidAndSettles(t *testing.T) {
	defer setupMudaeTestDB(t)()
	now := int64(1_700_000_000)
	if _, err := MudaeSyncCharacters([]string{"AliceChar"}, true, now); err != nil {
		t.Fatalf("sync: %v", err)
	}
	mudaeTestUser(t, "alice", "ip-alice")
	mudaeTestUser(t, "bob", "ip-bob")
	mudaeTestUser(t, "carol", "ip-carol")
	for _, ipid := range []string{"ip-bob", "ip-carol"} {
		if _, err := AddPebbles(ipid, 5000); err != nil {
			t.Fatalf("seed %s: %v", ipid, err)
		}
	}
	cid := mudaeTestCollectible(t, "alice", "ip-alice", "AliceChar", 2, now)
	auctionID, err := MudaeCreateAuction("alice", cid, 100, 10, 60, 20, now)
	if err != nil {
		t.Fatalf("create auction: %v", err)
	}
	if _, _, err := MudaeBid("bob", "ip-bob", auctionID, 100, now+1); err != nil {
		t.Fatalf("bob bid: %v", err)
	}
	prev, prevAmount, err := MudaeBid("carol", "ip-carol", auctionID, 150, now+2)
	if err != nil {
		t.Fatalf("carol bid: %v", err)
	}
	if prev != "bob" || prevAmount != 100 {
		t.Fatalf("unexpected previous bid: %q %d", prev, prevAmount)
	}
	bobBalance, _ := GetPebbleBalance("ip-bob")
	carolBalance, _ := GetPebbleBalance("ip-carol")
	if bobBalance != 5000 {
		t.Fatalf("bob was not refunded: %d", bobBalance)
	}
	if carolBalance != 4850 {
		t.Fatalf("carol escrow wrong: %d", carolBalance)
	}
	settlement, err := MudaeSettleAuction(auctionID, now+120)
	if err != nil {
		t.Fatalf("settle: %v", err)
	}
	if settlement.NoBids || settlement.Buyer != "carol" || settlement.Price != 150 {
		t.Fatalf("unexpected settlement: %+v", settlement)
	}
	aliceBalance, _ := GetPebbleBalance("ip-alice")
	if aliceBalance != 150 {
		t.Fatalf("seller payout wrong: %d", aliceBalance)
	}
	c, _, _ := MudaeCollectibleByID(cid)
	if c.Owner != "carol" || c.State != "owned" {
		t.Fatalf("auction did not transfer ownership: %+v", c)
	}
}

func TestMudaeAHTradeSwapsBothCollectibles(t *testing.T) {
	defer setupMudaeTestDB(t)()
	now := int64(1_700_000_000)
	if _, err := MudaeSyncCharacters([]string{"AliceChar", "BobChar"}, true, now); err != nil {
		t.Fatalf("sync: %v", err)
	}
	mudaeTestUser(t, "alice", "ip-alice")
	mudaeTestUser(t, "bob", "ip-bob")
	aliceItem := mudaeTestCollectible(t, "alice", "ip-alice", "AliceChar", 2, now)
	bobItem := mudaeTestCollectible(t, "bob", "ip-bob", "BobChar", 2, now)

	listingID, err := MudaeCreateAHTrade("alice", aliceItem, 0, -1, 20, now)
	if err != nil {
		t.Fatalf("create AH trade: %v", err)
	}
	offerID, err := MudaeAHOfferCollectible("bob", listingID, bobItem, now+1)
	if err != nil {
		t.Fatalf("offer: %v", err)
	}
	res, err := MudaeAHAccept("alice", offerID, now+2)
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	if res.Seller != "alice" || res.Offerer != "bob" {
		t.Fatalf("unexpected exchange result: %+v", res)
	}
	aliceCollectible, _, _ := MudaeCollectibleByID(aliceItem)
	bobCollectible, _, _ := MudaeCollectibleByID(bobItem)
	if aliceCollectible.Owner != "bob" || bobCollectible.Owner != "alice" {
		t.Fatalf("AH trade did not swap owners: alice item=%s bob item=%s",
			aliceCollectible.Owner, bobCollectible.Owner)
	}
	if aliceCollectible.State != "owned" || bobCollectible.State != "owned" {
		t.Fatalf("AH trade left locks behind: %+v %+v", aliceCollectible, bobCollectible)
	}
}
func TestMudaeManualArchiveSurvivesSync(t *testing.T) {
	defer setupMudaeTestDB(t)()
	now := int64(1_700_000_000)
	if _, err := MudaeSyncCharacters([]string{"Alpha"}, true, now); err != nil {
		t.Fatalf("sync: %v", err)
	}
	c, ok, _ := MudaeCharacterByName("Alpha")
	if !ok {
		t.Fatal("Alpha not found")
	}
	if err := MudaeAdminSetStatus(c.ID, MudaeStatusUnobtainable, now+1); err != nil {
		t.Fatalf("archive: %v", err)
	}
	if _, err := MudaeSyncCharacters([]string{"Alpha"}, true, now+2); err != nil {
		t.Fatalf("sync after archive: %v", err)
	}
	c, _, _ = MudaeCharacterByName("Alpha")
	if c.Status != MudaeStatusUnobtainable {
		t.Fatalf("manual archive was undone by sync: %q", c.Status)
	}
	if err := MudaeAdminSetStatus(c.ID, MudaeStatusActive, now+3); err != nil {
		t.Fatalf("reactivate: %v", err)
	}
	if _, err := MudaeSyncCharacters([]string{"Alpha"}, true, now+4); err != nil {
		t.Fatalf("sync after reactivate: %v", err)
	}
	c, _, _ = MudaeCharacterByName("Alpha")
	if c.Status != MudaeStatusActive {
		t.Fatalf("expected active after admin reactivate, got %q", c.Status)
	}
}

func TestMudaeAdminGrantHonoursSupplyAndExceptionFlag(t *testing.T) {
	defer setupMudaeTestDB(t)()
	now := int64(1_700_000_000)
	if _, err := MudaeSyncCharacters([]string{"Rena"}, true, now); err != nil {
		t.Fatalf("sync: %v", err)
	}
	mudaeTestUser(t, "alice", "ip-alice")
	char, ok, err := MudaeCharacterByName("Rena")
	if err != nil || !ok {
		t.Fatalf("Rena lookup: ok=%v err=%v", ok, err)
	}
	id, err := MudaeAdminGrant("alice", char.ID, 17, 1, 100000, "admin", true, now)
	if err != nil {
		t.Fatalf("grant: %v", err)
	}
	c, _, _ := MudaeCollectibleByID(id)
	if c.FirstEdition {
		t.Fatal("admin grants must not claim First Edition; it belongs to the first roll")
	}
	if _, err := MudaeAdminGrant("alice", char.ID, 17, 1, 100000, "admin", true, now); err == nil {
		t.Fatal("expected sold-out grant to fail")
	}
	exceptionID, err := MudaeAdminGrant("alice", char.ID, 17, 1, 100000, "admin_exception", false, now)
	if err != nil {
		t.Fatalf("exception grant: %v", err)
	}
	exception, _, _ := MudaeCollectibleByID(exceptionID)
	if exception.FirstEdition {
		t.Fatal("exception grant must not be First Edition")
	}
	supply, _ := MudaeSupplyFor(char.ID, 17, 1)
	if supply.TotalIssued != 1 || supply.CurrentExisting != 1 {
		t.Fatalf("exception grant touched supply: %+v", supply)
	}
	if _, err := MudaeAdminRemove(exceptionID, "tester", now); err != nil {
		t.Fatalf("remove exception: %v", err)
	}
	supply, _ = MudaeSupplyFor(char.ID, 17, 1)
	if supply.TotalIssued != 1 {
		t.Fatalf("exception removal restored lifetime issuance: %+v", supply)
	}
}

func TestMudaeFranchiseProgressCountsOwnedCharacters(t *testing.T) {
	defer setupMudaeTestDB(t)()
	now := int64(1_700_000_000)
	if _, err := MudaeSyncCharacters([]string{"Rena", "Phoenix"}, true, now); err != nil {
		t.Fatalf("sync: %v", err)
	}
	rena, ok, _ := MudaeCharacterByName("Rena")
	if !ok {
		t.Fatal("Rena not found")
	}
	phoenix, ok, _ := MudaeCharacterByName("Phoenix")
	if !ok {
		t.Fatal("Phoenix not found")
	}
	if err := MudaeReplaceFranchises(map[string][]int{"Ace Attorney": {rena.ID, phoenix.ID}}); err != nil {
		t.Fatalf("franchises: %v", err)
	}
	mudaeTestUser(t, "alice", "ip-alice")
	mudaeTestCollectible(t, "alice", "ip-alice", "Rena", 0, now)
	progress, err := MudaeFranchiseProgress("alice")
	if err != nil {
		t.Fatalf("progress: %v", err)
	}
	counts := progress["Ace Attorney"]
	if counts[0] != 1 || counts[1] != 2 {
		t.Fatalf("unexpected franchise progress: %+v", counts)
	}
}

func TestMudaeCollectiblesByRarityFiltersOwners(t *testing.T) {
	defer setupMudaeTestDB(t)()
	now := int64(1_700_000_000)
	if _, err := MudaeSyncCharacters([]string{"GoldChar", "SilverChar"}, true, now); err != nil {
		t.Fatalf("sync: %v", err)
	}
	mudaeTestUser(t, "alice", "ip-alice")
	mudaeTestUser(t, "bob", "ip-bob")
	goldID := mudaeTestCollectible(t, "alice", "ip-alice", "GoldChar", 8, now)
	silverID := mudaeTestCollectible(t, "bob", "ip-bob", "SilverChar", 6, now+1)

	rows, err := MudaeCollectiblesByRarity(8, 0, 10)
	if err != nil {
		t.Fatalf("collectibles by rarity: %v", err)
	}
	if len(rows) != 1 || rows[0].ID != goldID || rows[0].Owner != "alice" {
		t.Fatalf("unexpected gold rows: %+v", rows)
	}
	if rows[0].CharacterName != "GoldChar" || rows[0].RarityID != 8 {
		t.Fatalf("unexpected gold collectible join: %+v", rows[0])
	}
	rows, err = MudaeCollectiblesByRarity(6, 0, 10)
	if err != nil {
		t.Fatalf("collectibles by rarity: %v", err)
	}
	if len(rows) != 1 || rows[0].ID != silverID || rows[0].Owner != "bob" {
		t.Fatalf("unexpected silver rows: %+v", rows)
	}
	rows, err = MudaeCollectiblesByRarity(8, 1, 10)
	if err != nil {
		t.Fatalf("collectibles by rarity offset: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("expected no rows past the first page, got %+v", rows)
	}
}

func TestMudaeRarestCollectiblesOrdersByRarity(t *testing.T) {
	defer setupMudaeTestDB(t)()
	now := int64(1_700_000_000)
	if _, err := MudaeSyncCharacters([]string{"CommonChar", "GoldChar", "LegendaryChar"}, true, now); err != nil {
		t.Fatalf("sync: %v", err)
	}
	mudaeTestUser(t, "alice", "ip-alice")
	commonID := mudaeTestCollectible(t, "alice", "ip-alice", "CommonChar", 0, now)
	goldID := mudaeTestCollectible(t, "alice", "ip-alice", "GoldChar", 8, now+1)
	legendaryID := mudaeTestCollectible(t, "alice", "ip-alice", "LegendaryChar", 9, now+2)

	rows, err := MudaeRarestCollectibles("alice", 2)
	if err != nil {
		t.Fatalf("rarest collectibles: %v", err)
	}
	if len(rows) != 2 || rows[0].ID != legendaryID || rows[1].ID != goldID {
		t.Fatalf("unexpected top two rarest: %+v", rows)
	}
	rows, err = MudaeRarestCollectibles("alice", 10)
	if err != nil {
		t.Fatalf("rarest collectibles: %v", err)
	}
	if len(rows) != 3 || rows[0].ID != legendaryID || rows[1].ID != goldID || rows[2].ID != commonID {
		t.Fatalf("unexpected full rarity order: %+v", rows)
	}
}

func TestMudaePaidRollKeepsFreeCooldownTicking(t *testing.T) {
	defer setupMudaeTestDB(t)()
	now := int64(1_700_000_000)
	if _, err := MudaeSyncCharacters([]string{"PaidChar"}, true, now); err != nil {
		t.Fatalf("sync: %v", err)
	}
	char, ok, err := MudaeCharacterByName("PaidChar")
	if err != nil || !ok {
		t.Fatalf("character: ok=%v err=%v", ok, err)
	}
	mudaeTestUser(t, "alice", "ip-alice")
	if _, err := AddPebbles("ip-alice", 1000); err != nil {
		t.Fatalf("seed pebbles: %v", err)
	}
	const cooldown = int64(12 * 3600)
	if _, err := MudaeRoll("alice", "ip-alice", char.ID, 8, 1, 0, 0, cooldown, true, false, 3, now); err != nil {
		t.Fatalf("free roll: %v", err)
	}

	paid, err := MudaePaidRoll("alice", "ip-alice", char.ID, 8, 1, 0, 0, true, false, 3, 200, now+10*3600)
	if err != nil {
		t.Fatalf("paid roll: %v", err)
	}
	if paid.PebbleBalance != 800 {
		t.Fatalf("paid roll balance = %d, want 800", paid.PebbleBalance)
	}
	balance, err := GetPebbleBalance("ip-alice")
	if err != nil || balance != 800 {
		t.Fatalf("stored balance = %d, err=%v; want 800", balance, err)
	}
	remaining, err := MudaeCooldownRemaining("alice", cooldown, now+10*3600)
	if err != nil {
		t.Fatalf("cooldown: %v", err)
	}
	if remaining != 2*3600 {
		t.Fatalf("free cooldown remaining = %d, want %d", remaining, 2*3600)
	}
	if _, err := MudaeRoll("alice", "ip-alice", char.ID, 8, 1, 0, 0, cooldown, true, false, 3, now+10*3600+1); err == nil {
		t.Fatal("free roll should still be on cooldown after a paid roll")
	}
}

func TestMudaeDuplicateCashoutPermanentlyConsumesLimitedCopy(t *testing.T) {
	defer setupMudaeTestDB(t)()
	now := int64(1_700_000_000)
	if _, err := MudaeSyncCharacters([]string{"DupChar"}, true, now); err != nil {
		t.Fatalf("sync: %v", err)
	}
	char, ok, err := MudaeCharacterByName("DupChar")
	if err != nil || !ok {
		t.Fatalf("character: ok=%v err=%v", ok, err)
	}
	mudaeTestUser(t, "alice", "ip-alice")

	first, err := MudaeRoll("alice", "ip-alice", char.ID, 2, 5, 2, 100, 0, true, false, 3, now)
	if err != nil {
		t.Fatalf("first roll: %v", err)
	}
	if first.Duplicate {
		t.Fatal("first copy must not be flagged as a duplicate")
	}
	if _, err := MudaeCashoutDuplicate(first.CollectibleID, "alice", "ip-alice", 100, now+1); !errors.Is(err, ErrMudaeNotDuplicate) {
		t.Fatalf("solo copy cashout error = %v, want ErrMudaeNotDuplicate", err)
	}

	second, err := MudaeRoll("alice", "ip-alice", char.ID, 2, 5, 2, 100, 0, true, false, 3, now+2)
	if err != nil {
		t.Fatalf("second roll: %v", err)
	}
	if !second.Duplicate {
		t.Fatal("second copy of the same character+rarity must be a duplicate")
	}
	cashed, err := MudaeCashoutDuplicate(second.CollectibleID, "alice", "ip-alice", 100, now+3)
	if err != nil {
		t.Fatalf("cashout: %v", err)
	}
	if cashed.Compensation != 100 || cashed.PebbleBalance != 100 {
		t.Fatalf("cashout result = %+v, want 100 Pebbles", cashed)
	}
	if total, err := MudaeCollectionCount("alice"); err != nil || total != 1 {
		t.Fatalf("collection count = %d, err=%v; want 1", total, err)
	}

	third, err := MudaeRoll("alice", "ip-alice", char.ID, 2, 5, 2, 100, 0, true, false, 3, now+4)
	if err != nil {
		t.Fatalf("third roll: %v", err)
	}
	if !third.SoldOut {
		t.Fatalf("third roll = %+v, want sold out: cashed-out limited copy must not return to the pool", third)
	}
	supply, err := MudaeSupplyFor(char.ID, 2, 2)
	if err != nil {
		t.Fatalf("supply: %v", err)
	}
	if supply.TotalIssued != 2 || supply.CurrentExisting != 1 {
		t.Fatalf("supply after cashout = %+v, want total issued 2 and existing 1", supply)
	}
}

func TestMudaeFirstEditionIsPerCharacter(t *testing.T) {
	defer setupMudaeTestDB(t)()
	now := int64(1_700_000_000)
	if _, err := MudaeSyncCharacters([]string{"Alpha", "Beta"}, true, now); err != nil {
		t.Fatalf("sync: %v", err)
	}
	alpha, ok, _ := MudaeCharacterByName("Alpha")
	if !ok {
		t.Fatal("Alpha not found")
	}
	beta, ok, _ := MudaeCharacterByName("Beta")
	if !ok {
		t.Fatal("Beta not found")
	}
	first, err := MudaeRoll("alice", "ip-alice", alpha.ID, 0, 1, 0, 10, 0, true, false, 3, now)
	if err != nil || !first.FirstEdition {
		t.Fatalf("Alpha's first roll: %+v err=%v; want First Edition", first, err)
	}
	second, err := MudaeRoll("bob", "ip-bob", beta.ID, 0, 1, 0, 10, 0, true, false, 3, now+1)
	if err != nil || !second.FirstEdition {
		t.Fatalf("Beta's first roll: %+v err=%v; want First Edition", second, err)
	}
	repeat, err := MudaeRoll("alice", "ip-alice", alpha.ID, 1, 2, 0, 50, 0, true, false, 3, now+2)
	if err != nil {
		t.Fatalf("Alpha's second rarity roll: %v", err)
	}
	if repeat.FirstEdition {
		t.Fatal("a character's later copy must not be First Edition, even in another rarity")
	}
	repeat, err = MudaeRoll("bob", "ip-bob", beta.ID, 1, 2, 0, 50, 0, true, false, 3, now+3)
	if err != nil {
		t.Fatalf("Beta's second rarity roll: %v", err)
	}
	if repeat.FirstEdition {
		t.Fatal("a character's later copy must not be First Edition, even in another rarity")
	}
}

func TestMudaeFirstEditionMigrationRestoresOnePerCharacter(t *testing.T) {
	defer setupMudaeTestDB(t)()
	now := int64(1_700_000_000)
	if _, err := MudaeSyncCharacters([]string{"Alpha", "Beta", "Gamma"}, true, now); err != nil {
		t.Fatalf("sync: %v", err)
	}
	ids := make(map[string]int64)
	for i, name := range []string{"Alpha", "Beta", "Gamma"} {
		char, ok, _ := MudaeCharacterByName(name)
		if !ok {
			t.Fatalf("%s not found", name)
		}
		res, err := MudaeRoll("alice", "ip-alice", char.ID, 0, 1, 0, 10, 0, true, false, 3, now+int64(i))
		if err != nil {
			t.Fatalf("roll %s: %v", name, err)
		}
		ids[name] = res.CollectibleID
	}
	// Simulate the broken intermediate migration: only Alpha retained FE.
	if _, err := db.Exec(`DELETE FROM MUDAE_FIRST_EDITIONS_CHAR`); err != nil {
		t.Fatalf("clear claims: %v", err)
	}
	if _, err := db.Exec(`UPDATE MUDAE_COLLECTIBLES SET FIRST_EDITION = 0`); err != nil {
		t.Fatalf("clear FE: %v", err)
	}
	if _, err := db.Exec(`UPDATE MUDAE_COLLECTIBLES SET FIRST_EDITION = 1 WHERE ID = ?`, ids["Alpha"]); err != nil {
		t.Fatalf("seed legacy FE: %v", err)
	}
	if err := mudaeMigrateFirstEditions(); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, name := range []string{"Alpha", "Beta", "Gamma"} {
		c, ok, err := MudaeCollectibleByID(ids[name])
		if err != nil || !ok {
			t.Fatalf("%s collectible: ok=%v err=%v", name, ok, err)
		}
		if !c.FirstEdition {
			t.Fatalf("%s lost First Edition after per-character migration", name)
		}
	}
}
