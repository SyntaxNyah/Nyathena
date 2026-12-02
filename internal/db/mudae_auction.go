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
	"database/sql"
	"fmt"
	"strings"
)

// MudaeAuctionSettlement describes a settled auction for announcements.
type MudaeAuctionSettlement struct {
	ListingID     int64
	CollectibleID int64
	Seller        string
	Buyer         string
	CharacterName string
	RarityID      int
	Price         int64
	NoBids        bool
}

// MudaeCreateAuction locks a collectible and opens a timed Pebbles auction.
func MudaeCreateAuction(seller string, collectibleID, startingPrice, minIncrement, durationSeconds int64,
	maxListings int, now int64) (int64, error) {
	if db == nil {
		return 0, fmt.Errorf("database unavailable")
	}
	if startingPrice <= 0 {
		return 0, fmt.Errorf("starting price must be positive")
	}
	if startingPrice > 10_000_000 {
		return 0, fmt.Errorf("starting price is too high")
	}
	if minIncrement < 0 {
		return 0, fmt.Errorf("invalid minimum increment")
	}
	if durationSeconds <= 0 {
		return 0, fmt.Errorf("invalid auction duration")
	}
	if maxListings <= 0 {
		maxListings = 20
	}
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback() //nolint:errcheck
	var active int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM MUDAE_LISTINGS WHERE SELLER = ? AND STATUS = 'active'`, seller).Scan(&active); err != nil {
		return 0, err
	}
	if active >= maxListings {
		return 0, fmt.Errorf("you already have %d active listings", active)
	}
	var owner, state string
	var locked, removed int
	if err := tx.QueryRow(`SELECT OWNER, STATE, LOCKED, REMOVED FROM MUDAE_COLLECTIBLES WHERE ID = ?`, collectibleID).
		Scan(&owner, &state, &locked, &removed); err != nil {
		if err == sql.ErrNoRows {
			return 0, fmt.Errorf("collectible not found")
		}
		return 0, err
	}
	if !strings.EqualFold(owner, seller) {
		return 0, fmt.Errorf("you do not own that collectible")
	}
	if removed != 0 || state != "owned" {
		return 0, fmt.Errorf("collectible is not available for auction")
	}
	if locked != 0 {
		return 0, fmt.Errorf("collectible is locked")
	}
	res, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET STATE = 'auction'
		WHERE ID = ? AND OWNER = ? AND STATE = 'owned' AND LOCKED = 0 AND REMOVED = 0`,
		collectibleID, seller)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, fmt.Errorf("collectible is no longer available")
	}
	var id int64
	if err := tx.QueryRow(`INSERT INTO MUDAE_LISTINGS
		(COLLECTIBLE_ID, SELLER, LISTING_TYPE, STARTING_PRICE, MIN_INCREMENT, STATUS, CREATED_AT, EXPIRES_AT)
		VALUES(?, ?, 'auction', ?, ?, 'active', ?, ?) RETURNING ID`,
		collectibleID, seller, startingPrice, minIncrement, now, now+durationSeconds).Scan(&id); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

// MudaeBid places an escrowed bid. The bidder's Pebbles are deducted
// immediately and the previous bidder is refunded atomically.
func MudaeBid(bidder, bidderIPID string, listingID, amount, now int64) (string, int64, error) {
	if db == nil {
		return "", 0, fmt.Errorf("database unavailable")
	}
	if amount <= 0 || bidderIPID == "" {
		return "", 0, fmt.Errorf("invalid bid")
	}
	if amount > 10_000_000 {
		return "", 0, fmt.Errorf("bid is too high")
	}
	tx, err := db.Begin()
	if err != nil {
		return "", 0, err
	}
	defer tx.Rollback() //nolint:errcheck
	var listingType, status, seller, currentBidder string
	var collectibleID, starting, minInc, currentBid, expires int64
	if err := tx.QueryRow(`SELECT LISTING_TYPE, STATUS, SELLER, COLLECTIBLE_ID, STARTING_PRICE,
		MIN_INCREMENT, CURRENT_BID, CURRENT_BIDDER, EXPIRES_AT
		FROM MUDAE_LISTINGS WHERE ID = ?`, listingID).
		Scan(&listingType, &status, &seller, &collectibleID, &starting,
			&minInc, &currentBid, &currentBidder, &expires); err != nil {
		if err == sql.ErrNoRows {
			return "", 0, fmt.Errorf("auction not found")
		}
		return "", 0, err
	}
	if listingType != "auction" {
		return "", 0, fmt.Errorf("that is not a Pebbles auction")
	}
	if status != "active" {
		return "", 0, fmt.Errorf("auction is no longer active")
	}
	if expires > 0 && now >= expires {
		return "", 0, fmt.Errorf("auction has ended")
	}
	if strings.EqualFold(bidder, seller) {
		return "", 0, fmt.Errorf("you cannot bid on your own auction")
	}
	var state string
	if err := tx.QueryRow(`SELECT STATE FROM MUDAE_COLLECTIBLES WHERE ID = ?`, collectibleID).Scan(&state); err != nil {
		return "", 0, err
	}
	if state != "auction" {
		return "", 0, fmt.Errorf("collectible is no longer available")
	}
	if amount < starting {
		return "", 0, fmt.Errorf("bid must be at least %d", starting)
	}
	if currentBid > 0 && amount < currentBid+minInc {
		return "", 0, fmt.Errorf("bid must be at least %d", currentBid+minInc)
	}
	if _, err := tx.Exec(`INSERT OR IGNORE INTO PEBBLES(IPID, BALANCE) VALUES(?, 0)`, bidderIPID); err != nil {
		return "", 0, err
	}
	var bidderBalance int64
	if err := tx.QueryRow(`SELECT BALANCE FROM PEBBLES WHERE IPID = ?`, bidderIPID).Scan(&bidderBalance); err != nil {
		return "", 0, err
	}
	previousBidder := currentBidder
	previousAmount := currentBid
	if strings.EqualFold(previousBidder, bidder) {
		due := amount - previousAmount
		if due < 0 {
			due = 0
		}
		if bidderBalance < due {
			return "", 0, fmt.Errorf("insufficient pebbles")
		}
		if _, err := tx.Exec(`UPDATE PEBBLES SET BALANCE = BALANCE - ? WHERE IPID = ?`, due, bidderIPID); err != nil {
			return "", 0, err
		}
	} else {
		if bidderBalance < amount {
			return "", 0, fmt.Errorf("insufficient pebbles")
		}
		if _, err := tx.Exec(`UPDATE PEBBLES SET BALANCE = BALANCE - ? WHERE IPID = ?`, amount, bidderIPID); err != nil {
			return "", 0, err
		}
		if previousBidder != "" && previousAmount > 0 {
			var prevIPID string
			if err := tx.QueryRow(`SELECT COALESCE(IPID, '') FROM USERS WHERE USERNAME = ?`, previousBidder).Scan(&prevIPID); err != nil {
				return "", 0, err
			}
			if prevIPID == "" {
				return "", 0, fmt.Errorf("previous bidder has no linked game connection for a refund")
			}
			if _, err := tx.Exec(`INSERT OR IGNORE INTO PEBBLES(IPID, BALANCE) VALUES(?, 0)`, prevIPID); err != nil {
				return "", 0, err
			}
			if _, err := tx.Exec(`UPDATE PEBBLES SET BALANCE = MIN(BALANCE + ?, ?) WHERE IPID = ?`,
				previousAmount, MaxPebbleBalance, prevIPID); err != nil {
				return "", 0, err
			}
		}
	}
	if _, err := tx.Exec(`UPDATE MUDAE_LISTINGS SET CURRENT_BID = ?, CURRENT_BIDDER = ? WHERE ID = ? AND STATUS = 'active'`,
		amount, bidder, listingID); err != nil {
		return "", 0, err
	}
	if _, err := tx.Exec(`INSERT INTO MUDAE_BIDS(LISTING_ID, BIDDER, AMOUNT, STATUS, CREATED_AT)
		VALUES(?, ?, ?, 'active', ?)`, listingID, bidder, amount, now); err != nil {
		return "", 0, err
	}
	if err := tx.Commit(); err != nil {
		return "", 0, err
	}
	return previousBidder, previousAmount, nil
}

// MudaeSettleAuction settles one due auction. A winning bid is already escrowed
// from the bidder, so settlement credits the seller and transfers ownership.
func MudaeSettleAuction(listingID, now int64) (MudaeAuctionSettlement, error) {
	var res MudaeAuctionSettlement
	if db == nil {
		return res, fmt.Errorf("database unavailable")
	}
	tx, err := db.Begin()
	if err != nil {
		return res, err
	}
	defer tx.Rollback() //nolint:errcheck
	var listingType, status, seller, bidder string
	var collectibleID, currentBid, expires int64
	if err := tx.QueryRow(`SELECT LISTING_TYPE, STATUS, SELLER, COLLECTIBLE_ID, CURRENT_BID, CURRENT_BIDDER, EXPIRES_AT
		FROM MUDAE_LISTINGS WHERE ID = ?`, listingID).
		Scan(&listingType, &status, &seller, &collectibleID, &currentBid, &bidder, &expires); err != nil {
		if err == sql.ErrNoRows {
			return res, fmt.Errorf("auction not found")
		}
		return res, err
	}
	if listingType != "auction" || status != "active" {
		return res, fmt.Errorf("auction is not active")
	}
	if expires > 0 && now < expires {
		return res, fmt.Errorf("auction has not ended")
	}
	res.ListingID = listingID
	res.CollectibleID = collectibleID
	res.Seller = seller
	if bidder == "" || currentBid <= 0 {
		res.NoBids = true
		if _, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET STATE = 'owned'
			WHERE ID = ? AND OWNER = ? AND STATE = 'auction'`, collectibleID, seller); err != nil {
			return res, err
		}
		if _, err := tx.Exec(`UPDATE MUDAE_LISTINGS SET STATUS = 'expired' WHERE ID = ?`, listingID); err != nil {
			return res, err
		}
		if err := tx.Commit(); err != nil {
			return res, err
		}
		return res, nil
	}
	var sellerIPID, bidderIPID string
	if err := tx.QueryRow(`SELECT COALESCE(IPID, '') FROM USERS WHERE USERNAME = ?`, seller).Scan(&sellerIPID); err != nil {
		return res, err
	}
	if err := tx.QueryRow(`SELECT COALESCE(IPID, '') FROM USERS WHERE USERNAME = ?`, bidder).Scan(&bidderIPID); err != nil {
		return res, err
	}
	if sellerIPID == "" || bidderIPID == "" {
		return res, fmt.Errorf("settlement requires both accounts to have linked game connections")
	}
	var sellerBalance int64
	if _, err := tx.Exec(`INSERT OR IGNORE INTO PEBBLES(IPID, BALANCE) VALUES(?, 0)`, sellerIPID); err != nil {
		return res, err
	}
	if err := tx.QueryRow(`SELECT BALANCE FROM PEBBLES WHERE IPID = ?`, sellerIPID).Scan(&sellerBalance); err != nil {
		return res, err
	}
	if sellerBalance+currentBid > MaxPebbleBalance {
		return res, fmt.Errorf("seller balance cap reached")
	}
	if _, err := tx.Exec(`UPDATE PEBBLES SET BALANCE = BALANCE + ? WHERE IPID = ?`, currentBid, sellerIPID); err != nil {
		return res, err
	}
	transfer, err := mudaeCompleteCollectibleTransfer(tx, collectibleID, seller, bidder, "auction",
		currentBid, now, fmt.Sprintf("auction #%d", listingID))
	if err != nil {
		return res, err
	}
	res = MudaeAuctionSettlement{
		ListingID:     listingID,
		CollectibleID: collectibleID,
		Seller:        seller,
		Buyer:         bidder,
		CharacterName: transfer.CharacterName,
		RarityID:      transfer.RarityID,
		Price:         currentBid,
	}
	if _, err := tx.Exec(`UPDATE MUDAE_LISTINGS SET STATUS = 'sold' WHERE ID = ?`, listingID); err != nil {
		return res, err
	}
	if _, err := tx.Exec(`UPDATE MUDAE_BIDS SET STATUS = CASE WHEN BIDDER = ? THEN 'won' ELSE 'lost' END
		WHERE LISTING_ID = ? AND STATUS = 'active'`, bidder, listingID); err != nil {
		return res, err
	}
	if err := tx.Commit(); err != nil {
		return res, err
	}
	return res, nil
}

// MudaeExpireAuctions settles a bounded batch of due auctions. Each auction is
// its own transaction, so one broken settlement cannot block the rest.
func MudaeExpireAuctions(now int64, limit int) ([]MudaeAuctionSettlement, []error) {
	if db == nil {
		return nil, nil
	}
	if limit <= 0 || limit > 50 {
		limit = 25
	}
	rows, err := db.Query(`SELECT ID FROM MUDAE_LISTINGS
		WHERE LISTING_TYPE = 'auction' AND STATUS = 'active' AND EXPIRES_AT > 0 AND EXPIRES_AT <= ?
		ORDER BY EXPIRES_AT ASC LIMIT ?`, now, limit)
	if err != nil {
		return nil, []error{err}
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, []error{err}
		}
		ids = append(ids, id)
	}
	rows.Close()
	var out []MudaeAuctionSettlement
	var errs []error
	for _, id := range ids {
		settlement, err := MudaeSettleAuction(id, now)
		if err != nil {
			errs = append(errs, fmt.Errorf("auction %d: %w", id, err))
			continue
		}
		out = append(out, settlement)
	}
	return out, errs
}

// MudaeCancelAuction releases an auction with no bids. Auctions with bids must
// be settled instead of cancelled.
func MudaeCancelAuction(seller string, listingID int64) error {
	if db == nil {
		return fmt.Errorf("database unavailable")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	var owner, status, listingType string
	var collectibleID, currentBid int64
	if err := tx.QueryRow(`SELECT SELLER, STATUS, LISTING_TYPE, COLLECTIBLE_ID, CURRENT_BID
		FROM MUDAE_LISTINGS WHERE ID = ?`, listingID).
		Scan(&owner, &status, &listingType, &collectibleID, &currentBid); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("auction not found")
		}
		return err
	}
	if listingType != "auction" {
		return fmt.Errorf("that is not an auction")
	}
	if !strings.EqualFold(owner, seller) {
		return fmt.Errorf("that auction belongs to someone else")
	}
	if status != "active" {
		return fmt.Errorf("auction is no longer active")
	}
	if currentBid > 0 {
		return fmt.Errorf("auction already has bids and cannot be cancelled")
	}
	if _, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET STATE = 'owned'
		WHERE ID = ? AND OWNER = ? AND STATE = 'auction'`, collectibleID, seller); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE MUDAE_LISTINGS SET STATUS = 'cancelled' WHERE ID = ?`, listingID); err != nil {
		return err
	}
	return tx.Commit()
}

// MudaeBidEntry is one bid row for auction detail display.
type MudaeBidEntry struct {
	Bidder    string
	Amount    int64
	Status    string
	CreatedAt int64
}

// MudaeBidsFor returns the bids for an auction, newest first.
func MudaeBidsFor(listingID int64) ([]MudaeBidEntry, error) {
	rows, err := db.Query(`SELECT BIDDER, AMOUNT, STATUS, CREATED_AT
		FROM MUDAE_BIDS WHERE LISTING_ID = ? ORDER BY ID DESC LIMIT 20`, listingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeBidEntry
	for rows.Next() {
		var b MudaeBidEntry
		if err := rows.Scan(&b.Bidder, &b.Amount, &b.Status, &b.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
