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
	"errors"
	"fmt"
	"strings"
)

// ErrMudaeNotDuplicate means the collectible has no sibling copy of the same
// character and rarity owned by the same account.
var ErrMudaeNotDuplicate = errors.New("collectible is not a duplicate")

// ErrMudaeNoCashoutValue means the rarity has no configured cash-out value.
var ErrMudaeNoCashoutValue = errors.New("this rarity has no cash-out value")

// MudaeCashoutResult is the outcome of exchanging a duplicate for Pebbles.
type MudaeCashoutResult struct {
	CollectibleID int64
	CharacterName string
	RarityID      int
	Compensation  int64
	PebbleBalance int64
}

// MudaeCashoutDuplicate permanently removes one duplicate copy of a character
// and rarity and credits the configured compensation to the owner. Lifetime
// issuance is not decreased, so a limited-pool copy is gone for good rather
// than being returned to the pool.
func MudaeCashoutDuplicate(collectibleID int64, owner, pebbleIPID string, compensation, now int64) (MudaeCashoutResult, error) {
	var res MudaeCashoutResult
	if db == nil {
		return res, fmt.Errorf("database unavailable")
	}
	if compensation <= 0 {
		return res, ErrMudaeNoCashoutValue
	}
	owner = strings.TrimSpace(owner)
	if owner == "" {
		return res, fmt.Errorf("missing owner")
	}
	res.CollectibleID = collectibleID
	tx, err := db.Begin()
	if err != nil {
		return res, err
	}
	defer tx.Rollback() //nolint:errcheck

	var storedOwner, state, issuance, charName string
	var charID, rarityID, locked, removed int
	if err := tx.QueryRow(`SELECT c.OWNER, c.STATE, c.LOCKED, c.REMOVED, c.CHAR_ID,
		c.RARITY_ID, c.ISSUANCE_TYPE, ch.NAME
		FROM MUDAE_COLLECTIBLES c
		JOIN MUDAE_CHARACTERS ch ON ch.ID = c.CHAR_ID
		WHERE c.ID = ?`, collectibleID).
		Scan(&storedOwner, &state, &locked, &removed, &charID, &rarityID, &issuance, &charName); err != nil {
		if err == sql.ErrNoRows {
			return res, fmt.Errorf("collectible not found")
		}
		return res, err
	}
	if removed != 0 {
		return res, fmt.Errorf("collectible was already removed")
	}
	if !strings.EqualFold(storedOwner, owner) {
		return res, fmt.Errorf("you do not own that collectible")
	}
	if locked != 0 {
		return res, fmt.Errorf("collectible is locked; unlock it first")
	}
	if state != "owned" {
		return res, fmt.Errorf("collectible is currently %s", state)
	}
	var siblings int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM MUDAE_COLLECTIBLES
		WHERE OWNER = ? AND CHAR_ID = ? AND RARITY_ID = ? AND REMOVED = 0 AND ID <> ?`,
		storedOwner, charID, rarityID, collectibleID).Scan(&siblings); err != nil {
		return res, err
	}
	if siblings == 0 {
		return res, ErrMudaeNotDuplicate
	}
	res.CharacterName = charName
	res.RarityID = rarityID
	res.Compensation = compensation

	removedRes, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES
		SET REMOVED = 1, OWNER = '', STATE = 'owned', LOCKED = 0
		WHERE ID = ? AND OWNER = ? AND REMOVED = 0 AND STATE = 'owned'`,
		collectibleID, storedOwner)
	if err != nil {
		return res, err
	}
	if n, _ := removedRes.RowsAffected(); n == 0 {
		return res, fmt.Errorf("collectible can no longer be cashed out")
	}
	if _, err := tx.Exec(`DELETE FROM MUDAE_SHOWCASE WHERE COLLECTIBLE_ID = ?`, collectibleID); err != nil {
		return res, err
	}
	if _, err := tx.Exec(`DELETE FROM MUDAE_SHOWCASE_DRAFT WHERE COLLECTIBLE_ID = ?`, collectibleID); err != nil {
		return res, err
	}
	if issuance != "admin_exception" {
		if _, err := tx.Exec(`UPDATE MUDAE_SUPPLY
			SET CURRENT_EXISTING = MAX(CURRENT_EXISTING - 1, 0)
			WHERE CHAR_ID = ? AND RARITY_ID = ?`, charID, rarityID); err != nil {
			return res, err
		}
	}
	if pebbleIPID == "" {
		return res, fmt.Errorf("no linked Pebble balance")
	}
	if _, err := tx.Exec(`INSERT OR IGNORE INTO PEBBLES(IPID, BALANCE) VALUES(?, 0)`, pebbleIPID); err != nil {
		return res, err
	}
	if err := tx.QueryRow(`UPDATE PEBBLES SET BALANCE = MIN(BALANCE + ?, ?)
		WHERE IPID = ? RETURNING BALANCE`, compensation, MaxPebbleBalance, pebbleIPID).
		Scan(&res.PebbleBalance); err != nil {
		return res, err
	}
	if _, err := tx.Exec(`INSERT INTO MUDAE_TRANSACTIONS
		(COLLECTIBLE_ID, FROM_OWNER, TO_OWNER, TX_TYPE, PEBBLES, CREATED_AT, DETAILS)
		VALUES(?, ?, '', 'duplicate_cashout', ?, ?, ?)`,
		collectibleID, storedOwner, compensation, now, fmt.Sprintf("rarity=%d", rarityID)); err != nil {
		return res, err
	}
	if err := tx.Commit(); err != nil {
		return res, err
	}
	return res, nil
}
