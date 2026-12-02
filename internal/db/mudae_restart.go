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
)

// MudaeRestartCleanupResult summarises the startup auction cleanup.
type MudaeRestartCleanupResult struct {
	AuctionsCancelled int
	AHTradesCancelled int
	BidsRefunded      int
	PebblesRefunded   int64
	SkippedListings   []int64
}

// MudaeCancelActiveListingsOnStartup cancels auctions and
// character-for-character auction-house listings created before the current
// server start. Escrowed bids are refunded and every collectible is returned to
// its owner. Fixed-price listings are deliberately left alone.
func MudaeCancelActiveListingsOnStartup(createdBefore, now int64) (MudaeRestartCleanupResult, error) {
	var res MudaeRestartCleanupResult
	if db == nil {
		return res, fmt.Errorf("database unavailable")
	}
	rows, err := db.Query(`SELECT ID FROM MUDAE_LISTINGS
		WHERE STATUS = 'active' AND LISTING_TYPE IN ('auction','ah_trade') AND CREATED_AT < ?
		ORDER BY ID ASC`, createdBefore)
	if err != nil {
		return res, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return res, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		one, err := mudaeCancelListingOnStartup(id, now)
		if err != nil {
			res.SkippedListings = append(res.SkippedListings, id)
			continue
		}
		res.AuctionsCancelled += one.AuctionsCancelled
		res.AHTradesCancelled += one.AHTradesCancelled
		res.BidsRefunded += one.BidsRefunded
		res.PebblesRefunded += one.PebblesRefunded
	}
	return res, nil
}

func mudaeCancelListingOnStartup(listingID, now int64) (MudaeRestartCleanupResult, error) {
	var res MudaeRestartCleanupResult
	tx, err := db.Begin()
	if err != nil {
		return res, err
	}
	defer tx.Rollback() //nolint:errcheck
	var listingType, seller, status, bidder string
	var collectibleID, currentBid int64
	if err := tx.QueryRow(`SELECT LISTING_TYPE, STATUS, SELLER, COLLECTIBLE_ID, CURRENT_BID, CURRENT_BIDDER
		FROM MUDAE_LISTINGS WHERE ID = ?`, listingID).
		Scan(&listingType, &status, &seller, &collectibleID, &currentBid, &bidder); err != nil {
		if err == sql.ErrNoRows {
			return res, fmt.Errorf("listing not found")
		}
		return res, err
	}
	if status != "active" {
		return res, nil
	}
	switch listingType {
	case "auction":
		if bidder != "" && currentBid > 0 {
			var bidderIPID string
			if err := tx.QueryRow(`SELECT COALESCE(IPID, '') FROM USERS WHERE USERNAME = ?`, bidder).
				Scan(&bidderIPID); err != nil {
				return res, err
			}
			if bidderIPID == "" {
				return res, fmt.Errorf("bidder %s has no linked IPID", bidder)
			}
			if _, err := tx.Exec(`INSERT OR IGNORE INTO PEBBLES(IPID, BALANCE) VALUES(?, 0)`, bidderIPID); err != nil {
				return res, err
			}
			if _, err := tx.Exec(`UPDATE PEBBLES SET BALANCE = MIN(BALANCE + ?, ?) WHERE IPID = ?`,
				currentBid, MaxPebbleBalance, bidderIPID); err != nil {
				return res, err
			}
			if _, err := tx.Exec(`UPDATE MUDAE_BIDS SET STATUS = 'refunded'
				WHERE LISTING_ID = ? AND STATUS = 'active'`, listingID); err != nil {
				return res, err
			}
			res.BidsRefunded = 1
			res.PebblesRefunded = currentBid
		}
		if _, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET STATE = 'owned'
			WHERE ID = ? AND OWNER = ? AND STATE = 'auction'`, collectibleID, seller); err != nil {
			return res, err
		}
		if _, err := tx.Exec(`UPDATE MUDAE_LISTINGS SET STATUS = 'cancelled' WHERE ID = ?`, listingID); err != nil {
			return res, err
		}
		res.AuctionsCancelled = 1
	case "ah_trade":
		if _, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET STATE = 'owned'
			WHERE ID = ? AND OWNER = ? AND STATE = 'listed'`, collectibleID, seller); err != nil {
			return res, err
		}
		if _, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET STATE = 'owned'
			WHERE STATE = 'trade' AND ID IN (
				SELECT COLLECTIBLE_ID FROM MUDAE_AH_OFFERS
				WHERE LISTING_ID = ? AND STATUS = 'pending'
			)`, listingID); err != nil {
			return res, err
		}
		if _, err := tx.Exec(`UPDATE MUDAE_AH_OFFERS SET STATUS = 'cancelled'
			WHERE LISTING_ID = ? AND STATUS = 'pending'`, listingID); err != nil {
			return res, err
		}
		if _, err := tx.Exec(`UPDATE MUDAE_LISTINGS SET STATUS = 'cancelled' WHERE ID = ?`, listingID); err != nil {
			return res, err
		}
		res.AHTradesCancelled = 1
	}
	// Record the restart cancellation without changing ownership history.
	if _, err := tx.Exec(`INSERT INTO MUDAE_TRANSACTIONS
		(COLLECTIBLE_ID, FROM_OWNER, TO_OWNER, TX_TYPE, PEBBLES, CREATED_AT, DETAILS)
		VALUES(?, ?, ?, 'restart_cancel', 0, ?, ?)`,
		collectibleID, seller, seller, now, fmt.Sprintf("listing=%d type=%s", listingID, listingType)); err != nil {
		return res, err
	}
	if err := tx.Commit(); err != nil {
		return res, err
	}
	return res, nil
}
