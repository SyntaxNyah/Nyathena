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

// MudaeListing is one row from MUDAE_LISTINGS joined with its collectible and
// character. Fixed-price sales, Pebbles auctions and character-for-character
// auction-house listings all share this table and are distinguished by Type.
type MudaeListing struct {
	ID              int64
	CollectibleID   int64
	Seller          string
	Type            string
	Price           int64
	StartingPrice   int64
	MinIncrement    int64
	CurrentBid      int64
	CurrentBidder   string
	WantedCharID    int
	WantedRarityID  int
	Status          string
	CreatedAt       int64
	ExpiresAt       int64
	RarityID        int
	CharacterName   string
	CharacterStatus string
}

const mudaeListingSelect = `SELECT l.ID, l.COLLECTIBLE_ID, l.SELLER, l.LISTING_TYPE,
	l.PRICE, l.STARTING_PRICE, l.MIN_INCREMENT, l.CURRENT_BID, l.CURRENT_BIDDER,
	l.WANTED_CHAR_ID, l.WANTED_RARITY_ID, l.STATUS, l.CREATED_AT, l.EXPIRES_AT,
	c.RARITY_ID, ch.NAME, ch.STATUS
	FROM MUDAE_LISTINGS l
	JOIN MUDAE_COLLECTIBLES c ON c.ID = l.COLLECTIBLE_ID
	JOIN MUDAE_CHARACTERS ch ON ch.ID = c.CHAR_ID`

func scanMudaeListing(row mudaeRowScanner) (MudaeListing, error) {
	var l MudaeListing
	if err := row.Scan(&l.ID, &l.CollectibleID, &l.Seller, &l.Type,
		&l.Price, &l.StartingPrice, &l.MinIncrement, &l.CurrentBid, &l.CurrentBidder,
		&l.WantedCharID, &l.WantedRarityID, &l.Status, &l.CreatedAt, &l.ExpiresAt,
		&l.RarityID, &l.CharacterName, &l.CharacterStatus); err != nil {
		return l, err
	}
	return l, nil
}

// MudaeListingByID loads one listing regardless of status.
func MudaeListingByID(id int64) (MudaeListing, bool, error) {
	row := db.QueryRow(mudaeListingSelect+` WHERE l.ID = ?`, id)
	l, err := scanMudaeListing(row)
	if err == sql.ErrNoRows {
		return MudaeListing{}, false, nil
	}
	if err != nil {
		return MudaeListing{}, false, err
	}
	return l, true, nil
}

// MudaeListings returns active listings of one type, newest first.
func MudaeListings(listingType string, offset, limit int) ([]MudaeListing, error) {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	rows, err := db.Query(mudaeListingSelect+`
		WHERE l.LISTING_TYPE = ? AND l.STATUS = 'active'
		ORDER BY l.ID ASC LIMIT ? OFFSET ?`, listingType, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeListing
	for rows.Next() {
		l, err := scanMudaeListing(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// MudaeListingsBySeller returns a seller's active listings.
func MudaeListingsBySeller(seller string) ([]MudaeListing, error) {
	rows, err := db.Query(mudaeListingSelect+`
		WHERE l.SELLER = ? AND l.STATUS = 'active' ORDER BY l.ID ASC`, seller)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeListing
	for rows.Next() {
		l, err := scanMudaeListing(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// MudaeActiveListingCount returns how many active listings a seller has.
func MudaeActiveListingCount(seller string) (int, error) {
	var n int
	err := db.QueryRow(`SELECT COUNT(*) FROM MUDAE_LISTINGS WHERE SELLER = ? AND STATUS = 'active'`, seller).Scan(&n)
	return n, err
}

// MudaeSearchListings returns active listings of one type whose character name
// matches query. LIKE wildcards are escaped.
func MudaeSearchListings(listingType, query string, offset, limit int) ([]MudaeListing, error) {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	escaped := strings.ReplaceAll(query, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `%`, `\%`)
	escaped = strings.ReplaceAll(escaped, `_`, `\_`)
	like := "%" + strings.ToLower(escaped) + "%"
	rows, err := db.Query(mudaeListingSelect+`
		WHERE l.LISTING_TYPE = ? AND l.STATUS = 'active' AND ch.NAME_LOWER LIKE ? ESCAPE '\'
		ORDER BY l.ID ASC LIMIT ? OFFSET ?`, listingType, like, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeListing
	for rows.Next() {
		l, err := scanMudaeListing(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// MudaeListingCount returns the number of active listings of a type, optionally
// filtered by a character-name query.
func MudaeListingCount(listingType, query string) (int64, error) {
	if strings.TrimSpace(query) == "" {
		var n int64
		err := db.QueryRow(`SELECT COUNT(*) FROM MUDAE_LISTINGS WHERE LISTING_TYPE = ? AND STATUS = 'active'`,
			listingType).Scan(&n)
		return n, err
	}
	escaped := strings.ReplaceAll(query, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `%`, `\%`)
	escaped = strings.ReplaceAll(escaped, `_`, `\_`)
	like := "%" + strings.ToLower(escaped) + "%"
	var n int64
	err := db.QueryRow(`SELECT COUNT(*) FROM MUDAE_LISTINGS l
		JOIN MUDAE_COLLECTIBLES c ON c.ID = l.COLLECTIBLE_ID
		JOIN MUDAE_CHARACTERS ch ON ch.ID = c.CHAR_ID
		WHERE l.LISTING_TYPE = ? AND l.STATUS = 'active' AND ch.NAME_LOWER LIKE ? ESCAPE '\'`,
		listingType, like).Scan(&n)
	return n, err
}

// MudaeAllActiveListings returns every active listing type in one page.
func MudaeAllActiveListings(offset, limit int) ([]MudaeListing, error) {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	rows, err := db.Query(mudaeListingSelect+`
		WHERE l.STATUS = 'active' ORDER BY l.ID ASC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeListing
	for rows.Next() {
		l, err := scanMudaeListing(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// MudaeAllActiveListingCount returns the number of active listings of any type.
func MudaeAllActiveListingCount() (int64, error) {
	var n int64
	err := db.QueryRow(`SELECT COUNT(*) FROM MUDAE_LISTINGS WHERE STATUS = 'active'`).Scan(&n)
	return n, err
}

// MudaeSearchAllListings searches every active listing type by character name.
func MudaeSearchAllListings(query string, offset, limit int) ([]MudaeListing, error) {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	escaped := strings.ReplaceAll(query, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `%`, `\%`)
	escaped = strings.ReplaceAll(escaped, `_`, `\_`)
	like := "%" + strings.ToLower(escaped) + "%"
	rows, err := db.Query(mudaeListingSelect+`
		WHERE l.STATUS = 'active' AND ch.NAME_LOWER LIKE ? ESCAPE '\'
		ORDER BY l.ID ASC LIMIT ? OFFSET ?`, like, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeListing
	for rows.Next() {
		l, err := scanMudaeListing(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// MudaeSearchAllListingCount counts active listings matching a character name.
func MudaeSearchAllListingCount(query string) (int64, error) {
	escaped := strings.ReplaceAll(query, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `%`, `\%`)
	escaped = strings.ReplaceAll(escaped, `_`, `\_`)
	like := "%" + strings.ToLower(escaped) + "%"
	var n int64
	err := db.QueryRow(`SELECT COUNT(*) FROM MUDAE_LISTINGS l
		JOIN MUDAE_COLLECTIBLES c ON c.ID = l.COLLECTIBLE_ID
		JOIN MUDAE_CHARACTERS ch ON ch.ID = c.CHAR_ID
		WHERE l.STATUS = 'active' AND ch.NAME_LOWER LIKE ? ESCAPE '\'`, like).Scan(&n)
	return n, err
}

// MudaeTransaction is one ownership history row.
type MudaeTransaction struct {
	ID              int64
	CollectibleID   int64
	FromOwner       string
	ToOwner         string
	Type            string
	Pebbles         int64
	CreatedAt       int64
	Details         string
	CharacterName   string
	CharacterStatus string
	RarityID        int
}

// MudaeTransactions returns a player's transaction history. direction is
// "from", "to" or "" for both; txType is optional.
func MudaeTransactions(account, direction, txType string, offset, limit int) ([]MudaeTransaction, error) {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	where := []string{"(t.FROM_OWNER = ? OR t.TO_OWNER = ?)"}
	args := []any{account, account}
	switch direction {
	case "from":
		where = []string{"t.FROM_OWNER = ?"}
		args = []any{account}
	case "to":
		where = []string{"t.TO_OWNER = ?"}
		args = []any{account}
	}
	if txType != "" {
		where = append(where, "t.TX_TYPE = ?")
		args = append(args, txType)
	}
	args = append(args, limit, offset)
	query := `SELECT t.ID, t.COLLECTIBLE_ID, t.FROM_OWNER, t.TO_OWNER, t.TX_TYPE,
		t.PEBBLES, t.CREATED_AT, t.DETAILS, ch.NAME, ch.STATUS, c.RARITY_ID
		FROM MUDAE_TRANSACTIONS t
		JOIN MUDAE_COLLECTIBLES c ON c.ID = t.COLLECTIBLE_ID
		JOIN MUDAE_CHARACTERS ch ON ch.ID = c.CHAR_ID
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY t.ID DESC LIMIT ? OFFSET ?`
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeTransaction
	for rows.Next() {
		var t MudaeTransaction
		if err := rows.Scan(&t.ID, &t.CollectibleID, &t.FromOwner, &t.ToOwner, &t.Type,
			&t.Pebbles, &t.CreatedAt, &t.Details, &t.CharacterName, &t.CharacterStatus, &t.RarityID); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// MudaeCreateFixedListing locks an owned collectible and creates a fixed-price
// auction-house listing. No Pebbles move until a buyer purchases it.
func MudaeCreateFixedListing(seller string, collectibleID, price int64, maxListings int, now int64) (int64, error) {
	if db == nil {
		return 0, fmt.Errorf("database unavailable")
	}
	if price <= 0 {
		return 0, fmt.Errorf("price must be positive")
	}
	if price > 10_000_000 {
		return 0, fmt.Errorf("price is too high")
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
	if removed != 0 {
		return 0, fmt.Errorf("collectible has been removed")
	}
	if locked != 0 {
		return 0, fmt.Errorf("collectible is locked")
	}
	if state != "owned" {
		return 0, fmt.Errorf("collectible is currently %s", state)
	}
	res, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET STATE = 'listed'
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
		(COLLECTIBLE_ID, SELLER, LISTING_TYPE, PRICE, STATUS, CREATED_AT)
		VALUES(?, ?, 'fixed', ?, 'active', ?) RETURNING ID`,
		collectibleID, seller, price, now).Scan(&id); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

// MudaeCancelListing releases a seller's active listing and unlocks its
// collectible.
func MudaeCancelListing(seller string, listingID int64) error {
	if db == nil {
		return fmt.Errorf("database unavailable")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	var owner, status, listingType string
	var collectibleID int64
	if err := tx.QueryRow(`SELECT SELLER, STATUS, LISTING_TYPE, COLLECTIBLE_ID FROM MUDAE_LISTINGS WHERE ID = ?`, listingID).
		Scan(&owner, &status, &listingType, &collectibleID); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("listing not found")
		}
		return err
	}
	if listingType != "fixed" {
		return fmt.Errorf("that is not a fixed-price listing")
	}
	if !strings.EqualFold(owner, seller) {
		return fmt.Errorf("that listing belongs to someone else")
	}
	if status != "active" {
		return fmt.Errorf("listing is not active")
	}
	if _, err := tx.Exec(`UPDATE MUDAE_LISTINGS SET STATUS = 'cancelled' WHERE ID = ?`, listingID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET STATE = 'owned'
		WHERE ID = ? AND OWNER = ? AND STATE IN ('listed','trade','auction')`, collectibleID, seller); err != nil {
		return err
	}
	return tx.Commit()
}

// MudaeSaleResult summarises a completed fixed-price purchase.
type MudaeSaleResult struct {
	ListingID     int64
	CollectibleID int64
	Seller        string
	Buyer         string
	CharacterName string
	RarityID      int
	Price         int64
}

// MudaeBuyFixedListing atomically transfers Pebbles and ownership for a
// fixed-price listing. A seller cannot buy their own listing and a collectible
// cannot be sold twice.
func MudaeBuyFixedListing(buyer, buyerIPID string, listingID, now int64) (MudaeSaleResult, error) {
	var res MudaeSaleResult
	if db == nil {
		return res, fmt.Errorf("database unavailable")
	}
	tx, err := db.Begin()
	if err != nil {
		return res, err
	}
	defer tx.Rollback() //nolint:errcheck
	var listingType, status, seller string
	var collectibleID, price int64
	if err := tx.QueryRow(`SELECT LISTING_TYPE, STATUS, SELLER, COLLECTIBLE_ID, PRICE
		FROM MUDAE_LISTINGS WHERE ID = ?`, listingID).
		Scan(&listingType, &status, &seller, &collectibleID, &price); err != nil {
		if err == sql.ErrNoRows {
			return res, fmt.Errorf("listing not found")
		}
		return res, err
	}
	if listingType != "fixed" {
		return res, fmt.Errorf("that is not a fixed-price listing")
	}
	if status != "active" {
		return res, fmt.Errorf("listing is no longer active")
	}
	if strings.EqualFold(seller, buyer) {
		return res, fmt.Errorf("you cannot buy your own listing")
	}
	var owner, state string
	var locked, removed int
	if err := tx.QueryRow(`SELECT OWNER, STATE, LOCKED, REMOVED FROM MUDAE_COLLECTIBLES WHERE ID = ?`, collectibleID).
		Scan(&owner, &state, &locked, &removed); err != nil {
		return res, err
	}
	if !strings.EqualFold(owner, seller) || removed != 0 || state != "listed" || locked != 0 {
		return res, fmt.Errorf("collectible is no longer available")
	}
	var sellerIPID string
	if err := tx.QueryRow(`SELECT COALESCE(IPID, '') FROM USERS WHERE USERNAME = ?`, seller).Scan(&sellerIPID); err != nil {
		return res, err
	}
	if sellerIPID == "" {
		return res, fmt.Errorf("seller has no linked game connection for payment")
	}
	if buyerIPID == "" {
		return res, fmt.Errorf("buyer has no linked game connection for payment")
	}
	var buyerBalance int64
	if _, err := tx.Exec(`INSERT OR IGNORE INTO PEBBLES(IPID, BALANCE) VALUES(?, 0)`, buyerIPID); err != nil {
		return res, err
	}
	if err := tx.QueryRow(`SELECT BALANCE FROM PEBBLES WHERE IPID = ?`, buyerIPID).Scan(&buyerBalance); err != nil {
		return res, err
	}
	if buyerBalance < price {
		return res, fmt.Errorf("insufficient pebbles")
	}
	if buyerIPID != sellerIPID {
		var sellerBalance int64
		if _, err := tx.Exec(`INSERT OR IGNORE INTO PEBBLES(IPID, BALANCE) VALUES(?, 0)`, sellerIPID); err != nil {
			return res, err
		}
		if err := tx.QueryRow(`SELECT BALANCE FROM PEBBLES WHERE IPID = ?`, sellerIPID).Scan(&sellerBalance); err != nil {
			return res, err
		}
		if sellerBalance+price > MaxPebbleBalance {
			return res, fmt.Errorf("seller balance cap reached")
		}
		if _, err := tx.Exec(`UPDATE PEBBLES SET BALANCE = BALANCE - ? WHERE IPID = ?`, price, buyerIPID); err != nil {
			return res, err
		}
		if _, err := tx.Exec(`UPDATE PEBBLES SET BALANCE = BALANCE + ? WHERE IPID = ?`, price, sellerIPID); err != nil {
			return res, err
		}
	}
	res, err = mudaeCompleteCollectibleTransfer(tx, collectibleID, seller, buyer, "sale", price, now,
		fmt.Sprintf("auctionhouse fixed-price listing #%d", listingID))
	if err != nil {
		return res, err
	}
	res.ListingID = listingID
	res.Price = price
	if _, err := tx.Exec(`UPDATE MUDAE_LISTINGS SET STATUS = 'sold' WHERE ID = ?`, listingID); err != nil {
		return res, err
	}
	if err := tx.Commit(); err != nil {
		return res, err
	}
	return res, nil
}

// mudaeCompleteCollectibleTransfer updates ownership, clears the previous
// owner's showcase entries and records the transaction. The caller owns the
// surrounding transaction.
func mudaeCompleteCollectibleTransfer(tx *sql.Tx, collectibleID int64, from, to, txType string,
	price, now int64, details string) (MudaeSaleResult, error) {
	var res MudaeSaleResult
	res.CollectibleID = collectibleID
	res.Seller = from
	res.Buyer = to
	res.Price = price
	var rarityID int
	if err := tx.QueryRow(`SELECT RARITY_ID FROM MUDAE_COLLECTIBLES WHERE ID = ?`, collectibleID).Scan(&rarityID); err != nil {
		return res, err
	}
	res.RarityID = rarityID
	var charName string
	if err := tx.QueryRow(`SELECT ch.NAME FROM MUDAE_COLLECTIBLES c JOIN MUDAE_CHARACTERS ch ON ch.ID = c.CHAR_ID WHERE c.ID = ?`,
		collectibleID).Scan(&charName); err != nil {
		return res, err
	}
	res.CharacterName = charName
	if _, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET OWNER = ?, STATE = 'owned', LOCKED = 0 WHERE ID = ?`, to, collectibleID); err != nil {
		return res, err
	}
	if _, err := tx.Exec(`DELETE FROM MUDAE_SHOWCASE WHERE USERNAME = ? AND COLLECTIBLE_ID = ?`, from, collectibleID); err != nil {
		return res, err
	}
	if _, err := tx.Exec(`DELETE FROM MUDAE_SHOWCASE_DRAFT WHERE USERNAME = ? AND COLLECTIBLE_ID = ?`, from, collectibleID); err != nil {
		return res, err
	}
	if _, err := tx.Exec(`INSERT INTO MUDAE_TRANSACTIONS
		(COLLECTIBLE_ID, FROM_OWNER, TO_OWNER, TX_TYPE, PEBBLES, CREATED_AT, DETAILS)
		VALUES(?, ?, ?, ?, ?, ?, ?)`, collectibleID, from, to, txType, price, now, details); err != nil {
		return res, err
	}
	return res, nil
}
