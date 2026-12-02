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

// MudaeAHOffer is one character-for-character offer on an auction-house trade
// listing.
type MudaeAHOffer struct {
	ID              int64
	ListingID       int64
	Offerer         string
	CollectibleID   int64
	Status          string
	CreatedAt       int64
	CharacterName   string
	CharacterStatus string
	RarityID        int
}

// MudaeAHExchangeResult describes a completed character-for-character swap.
type MudaeAHExchangeResult struct {
	ListingID          int64
	OfferID            int64
	Seller             string
	Offerer            string
	SellerCollectible  int64
	OffererCollectible int64
	SellerCharacter    string
	OffererCharacter   string
	SellerRarity       int
	OffererRarity      int
}

// MudaeCreateAHTrade advertises an owned collectible in exchange for a wanted
// character or rarity. The listed collectible is locked as state='listed'.
func MudaeCreateAHTrade(seller string, collectibleID int64, wantedCharID, wantedRarityID int,
	maxListings int, now int64) (int64, error) {
	if db == nil {
		return 0, fmt.Errorf("database unavailable")
	}
	if maxListings <= 0 {
		maxListings = 20
	}
	if wantedRarityID < -1 || wantedRarityID > 17 {
		return 0, fmt.Errorf("invalid wanted rarity")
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
	if wantedCharID > 0 {
		var exists int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM MUDAE_CHARACTERS WHERE ID = ?`, wantedCharID).Scan(&exists); err != nil {
			return 0, err
		}
		if exists == 0 {
			return 0, fmt.Errorf("wanted character does not exist")
		}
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
	if removed != 0 || state != "owned" || locked != 0 {
		return 0, fmt.Errorf("collectible is not available")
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
		(COLLECTIBLE_ID, SELLER, LISTING_TYPE, WANTED_CHAR_ID, WANTED_RARITY_ID, STATUS, CREATED_AT)
		VALUES(?, ?, 'ah_trade', ?, ?, 'active', ?) RETURNING ID`,
		collectibleID, seller, wantedCharID, wantedRarityID, now).Scan(&id); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

// MudaeAHOfferCollectible offers one owned collectible on an AH trade listing.
func MudaeAHOfferCollectible(offerer string, listingID, collectibleID, now int64) (int64, error) {
	if db == nil {
		return 0, fmt.Errorf("database unavailable")
	}
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback() //nolint:errcheck
	var seller, listingType, status string
	if err := tx.QueryRow(`SELECT SELLER, LISTING_TYPE, STATUS FROM MUDAE_LISTINGS WHERE ID = ?`, listingID).
		Scan(&seller, &listingType, &status); err != nil {
		if err == sql.ErrNoRows {
			return 0, fmt.Errorf("listing not found")
		}
		return 0, err
	}
	if listingType != "ah_trade" || status != "active" {
		return 0, fmt.Errorf("listing is not active")
	}
	if strings.EqualFold(seller, offerer) {
		return 0, fmt.Errorf("you cannot offer on your own listing")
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
	if !strings.EqualFold(owner, offerer) {
		return 0, fmt.Errorf("you do not own that collectible")
	}
	if removed != 0 || state != "owned" || locked != 0 {
		return 0, fmt.Errorf("collectible is not available")
	}
	var oldID int64
	if err := tx.QueryRow(`SELECT COLLECTIBLE_ID FROM MUDAE_AH_OFFERS
		WHERE LISTING_ID = ? AND OFFERER = ? AND STATUS = 'pending'`, listingID, offerer).Scan(&oldID); err == nil {
		if _, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET STATE = 'owned'
			WHERE ID = ? AND OWNER = ? AND STATE = 'trade'`, oldID, offerer); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(`UPDATE MUDAE_AH_OFFERS SET STATUS = 'replaced'
			WHERE LISTING_ID = ? AND OFFERER = ? AND STATUS = 'pending'`, listingID, offerer); err != nil {
			return 0, err
		}
	} else if err != sql.ErrNoRows {
		return 0, err
	}
	res, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET STATE = 'trade'
		WHERE ID = ? AND OWNER = ? AND STATE = 'owned' AND LOCKED = 0 AND REMOVED = 0`,
		collectibleID, offerer)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, fmt.Errorf("collectible is no longer available")
	}
	var id int64
	if err := tx.QueryRow(`INSERT INTO MUDAE_AH_OFFERS(LISTING_ID, OFFERER, COLLECTIBLE_ID, STATUS, CREATED_AT)
		VALUES(?, ?, ?, 'pending', ?) RETURNING ID`,
		listingID, offerer, collectibleID, now).Scan(&id); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

// MudaeAHOffers returns pending offers for a listing.
func MudaeAHOffers(listingID int64) ([]MudaeAHOffer, error) {
	rows, err := db.Query(`SELECT o.ID, o.LISTING_ID, o.OFFERER, o.COLLECTIBLE_ID, o.STATUS,
		o.CREATED_AT, ch.NAME, ch.STATUS, c.RARITY_ID
		FROM MUDAE_AH_OFFERS o
		JOIN MUDAE_COLLECTIBLES c ON c.ID = o.COLLECTIBLE_ID
		JOIN MUDAE_CHARACTERS ch ON ch.ID = c.CHAR_ID
		WHERE o.LISTING_ID = ? AND o.STATUS = 'pending' ORDER BY o.ID ASC LIMIT 50`, listingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeAHOffer
	for rows.Next() {
		var o MudaeAHOffer
		if err := rows.Scan(&o.ID, &o.ListingID, &o.Offerer, &o.CollectibleID, &o.Status,
			&o.CreatedAt, &o.CharacterName, &o.CharacterStatus, &o.RarityID); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// MudaeAHOffersForSeller lists pending offers across all of a seller's active
// exchange listings.
func MudaeAHOffersForSeller(seller string) ([]MudaeAHOffer, error) {
	rows, err := db.Query(`SELECT o.ID, o.LISTING_ID, o.OFFERER, o.COLLECTIBLE_ID, o.STATUS,
		o.CREATED_AT, ch.NAME, ch.STATUS, c.RARITY_ID
		FROM MUDAE_AH_OFFERS o
		JOIN MUDAE_LISTINGS l ON l.ID = o.LISTING_ID
		JOIN MUDAE_COLLECTIBLES c ON c.ID = o.COLLECTIBLE_ID
		JOIN MUDAE_CHARACTERS ch ON ch.ID = c.CHAR_ID
		WHERE l.SELLER = ? AND l.STATUS = 'active' AND o.STATUS = 'pending'
		ORDER BY o.ID ASC LIMIT 50`, seller)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeAHOffer
	for rows.Next() {
		var o MudaeAHOffer
		if err := rows.Scan(&o.ID, &o.ListingID, &o.Offerer, &o.CollectibleID, &o.Status,
			&o.CreatedAt, &o.CharacterName, &o.CharacterStatus, &o.RarityID); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// MudaeAHAccept swaps both collectibles atomically. If either side no longer
// owns its offered collectible, the whole exchange fails safely.
func MudaeAHAccept(seller string, offerID, now int64) (MudaeAHExchangeResult, error) {
	var res MudaeAHExchangeResult
	if db == nil {
		return res, fmt.Errorf("database unavailable")
	}
	tx, err := db.Begin()
	if err != nil {
		return res, err
	}
	defer tx.Rollback() //nolint:errcheck
	var listingID, offerCollectible int64
	var offerer, offerStatus string
	if err := tx.QueryRow(`SELECT LISTING_ID, OFFERER, COLLECTIBLE_ID, STATUS FROM MUDAE_AH_OFFERS WHERE ID = ?`, offerID).
		Scan(&listingID, &offerer, &offerCollectible, &offerStatus); err != nil {
		if err == sql.ErrNoRows {
			return res, fmt.Errorf("offer not found")
		}
		return res, err
	}
	if offerStatus != "pending" {
		return res, fmt.Errorf("offer is no longer pending")
	}
	var listingSeller, listingType, listingStatus string
	var listingCollectible int64
	if err := tx.QueryRow(`SELECT SELLER, LISTING_TYPE, STATUS, COLLECTIBLE_ID FROM MUDAE_LISTINGS WHERE ID = ?`, listingID).
		Scan(&listingSeller, &listingType, &listingStatus, &listingCollectible); err != nil {
		return res, err
	}
	if listingType != "ah_trade" || listingStatus != "active" {
		return res, fmt.Errorf("listing is not active")
	}
	if !strings.EqualFold(listingSeller, seller) {
		return res, fmt.Errorf("only the listing owner can accept offers")
	}
	var sellerState, offererState string
	if err := tx.QueryRow(`SELECT OWNER, STATE FROM MUDAE_COLLECTIBLES WHERE ID = ?`, listingCollectible).
		Scan(&listingSeller, &sellerState); err != nil {
		return res, err
	}
	if sellerState != "listed" {
		return res, fmt.Errorf("listed collectible is no longer available")
	}
	var offerOwner string
	if err := tx.QueryRow(`SELECT OWNER, STATE FROM MUDAE_COLLECTIBLES WHERE ID = ?`, offerCollectible).
		Scan(&offerOwner, &offererState); err != nil {
		return res, err
	}
	if !strings.EqualFold(offerOwner, offerer) || offererState != "trade" {
		return res, fmt.Errorf("offered collectible is no longer available")
	}
	sellerTransfer, err := mudaeCompleteCollectibleTransfer(tx, listingCollectible, listingSeller, offerer,
		"ah_trade", 0, now, fmt.Sprintf("auction-house trade listing #%d", listingID))
	if err != nil {
		return res, err
	}
	offererTransfer, err := mudaeCompleteCollectibleTransfer(tx, offerCollectible, offerer, listingSeller,
		"ah_trade", 0, now, fmt.Sprintf("auction-house trade listing #%d", listingID))
	if err != nil {
		return res, err
	}
	res = MudaeAHExchangeResult{
		ListingID:          listingID,
		OfferID:            offerID,
		Seller:             listingSeller,
		Offerer:            offerer,
		SellerCollectible:  listingCollectible,
		OffererCollectible: offerCollectible,
		SellerCharacter:    sellerTransfer.CharacterName,
		OffererCharacter:   offererTransfer.CharacterName,
		SellerRarity:       sellerTransfer.RarityID,
		OffererRarity:      offererTransfer.RarityID,
	}
	if _, err := tx.Exec(`UPDATE MUDAE_AH_OFFERS SET STATUS = 'accepted' WHERE ID = ?`, offerID); err != nil {
		return res, err
	}
	if _, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET STATE = 'owned'
		WHERE STATE = 'trade' AND ID IN (
			SELECT COLLECTIBLE_ID FROM MUDAE_AH_OFFERS WHERE LISTING_ID = ? AND STATUS = 'pending' AND ID != ?
		)`, listingID, offerID); err != nil {
		return res, err
	}
	if _, err := tx.Exec(`UPDATE MUDAE_AH_OFFERS SET STATUS = 'declined'
		WHERE LISTING_ID = ? AND STATUS = 'pending' AND ID != ?`, listingID, offerID); err != nil {
		return res, err
	}
	if _, err := tx.Exec(`UPDATE MUDAE_LISTINGS SET STATUS = 'completed' WHERE ID = ?`, listingID); err != nil {
		return res, err
	}
	if err := tx.Commit(); err != nil {
		return res, err
	}
	return res, nil
}

// MudaeAHDecline declines one offer and releases the offerer's collectible.
func MudaeAHDecline(seller string, offerID int64) error {
	if db == nil {
		return fmt.Errorf("database unavailable")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	var listingID, collectibleID int64
	var offerer, offerStatus string
	if err := tx.QueryRow(`SELECT LISTING_ID, OFFERER, COLLECTIBLE_ID, STATUS FROM MUDAE_AH_OFFERS WHERE ID = ?`, offerID).
		Scan(&listingID, &offerer, &collectibleID, &offerStatus); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("offer not found")
		}
		return err
	}
	if offerStatus != "pending" {
		return fmt.Errorf("offer is no longer pending")
	}
	var listingSeller, listingType, listingStatus string
	if err := tx.QueryRow(`SELECT SELLER, LISTING_TYPE, STATUS FROM MUDAE_LISTINGS WHERE ID = ?`, listingID).
		Scan(&listingSeller, &listingType, &listingStatus); err != nil {
		return err
	}
	if listingType != "ah_trade" || !strings.EqualFold(listingSeller, seller) {
		return fmt.Errorf("only the listing owner can decline offers")
	}
	if _, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET STATE = 'owned'
		WHERE ID = ? AND OWNER = ? AND STATE = 'trade'`, collectibleID, offerer); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE MUDAE_AH_OFFERS SET STATUS = 'declined' WHERE ID = ?`, offerID); err != nil {
		return err
	}
	return tx.Commit()
}

// MudaeAHCancel removes an auction-house trade listing and releases every
// pending offer lock.
func MudaeAHCancel(seller string, listingID int64) error {
	if db == nil {
		return fmt.Errorf("database unavailable")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	var owner, listingType, status string
	var collectibleID int64
	if err := tx.QueryRow(`SELECT SELLER, LISTING_TYPE, STATUS, COLLECTIBLE_ID FROM MUDAE_LISTINGS WHERE ID = ?`, listingID).
		Scan(&owner, &listingType, &status, &collectibleID); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("listing not found")
		}
		return err
	}
	if listingType != "ah_trade" {
		return fmt.Errorf("that is not an auction-house trade listing")
	}
	if !strings.EqualFold(owner, seller) {
		return fmt.Errorf("that listing belongs to someone else")
	}
	if status != "active" {
		return fmt.Errorf("listing is no longer active")
	}
	if _, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET STATE = 'owned'
		WHERE ID = ? AND OWNER = ? AND STATE = 'listed'`, collectibleID, seller); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET STATE = 'owned'
		WHERE STATE = 'trade' AND ID IN (
			SELECT COLLECTIBLE_ID FROM MUDAE_AH_OFFERS WHERE LISTING_ID = ? AND STATUS = 'pending'
		)`, listingID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE MUDAE_AH_OFFERS SET STATUS = 'declined'
		WHERE LISTING_ID = ? AND STATUS = 'pending'`, listingID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE MUDAE_LISTINGS SET STATUS = 'cancelled' WHERE ID = ?`, listingID); err != nil {
		return err
	}
	return tx.Commit()
}

// MudaeAHOfferByID loads one offer with its collectible details.
func MudaeAHOfferByID(offerID int64) (MudaeAHOffer, bool, error) {
	var o MudaeAHOffer
	err := db.QueryRow(`SELECT o.ID, o.LISTING_ID, o.OFFERER, o.COLLECTIBLE_ID, o.STATUS,
		o.CREATED_AT, ch.NAME, ch.STATUS, c.RARITY_ID
		FROM MUDAE_AH_OFFERS o
		JOIN MUDAE_COLLECTIBLES c ON c.ID = o.COLLECTIBLE_ID
		JOIN MUDAE_CHARACTERS ch ON ch.ID = c.CHAR_ID
		WHERE o.ID = ?`, offerID).
		Scan(&o.ID, &o.ListingID, &o.Offerer, &o.CollectibleID, &o.Status,
			&o.CreatedAt, &o.CharacterName, &o.CharacterStatus, &o.RarityID)
	if err == sql.ErrNoRows {
		return MudaeAHOffer{}, false, nil
	}
	if err != nil {
		return MudaeAHOffer{}, false, err
	}
	return o, true, nil
}
