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

// MudaePurchaseCosmetic atomically deducts Pebbles and records a cosmetic
// purchase. The INSERT OR IGNORE inside the transaction makes duplicate
// purchases harmless and refunds nothing because nothing was taken yet.
func MudaePurchaseCosmetic(username, pebbleIPID, itemID string, cost, now int64) error {
	if db == nil {
		return fmt.Errorf("database unavailable")
	}
	if cost < 0 {
		return fmt.Errorf("invalid cost")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	var balance int64
	if err := tx.QueryRow(`SELECT COALESCE(BALANCE, 0) FROM PEBBLES WHERE IPID = ?`, pebbleIPID).Scan(&balance); err != nil {
		if err == sql.ErrNoRows {
			return ErrMudaeInsufficientPebbles
		}
		return err
	}
	if balance < cost {
		return ErrMudaeInsufficientPebbles
	}
	res, err := tx.Exec(`INSERT OR IGNORE INTO MUDAE_SHOP_PURCHASES(USERNAME, ITEM_ID, PURCHASED_AT)
		VALUES(?, ?, ?)`, username, itemID, now)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrMudaeAlreadyOwned
	}
	if _, err := tx.Exec(`UPDATE PEBBLES SET BALANCE = BALANCE - ? WHERE IPID = ?`, cost, pebbleIPID); err != nil {
		return err
	}
	return tx.Commit()
}

// MudaeHasCosmetic reports whether a player owns a cosmetic item.
func MudaeHasCosmetic(username, itemID string) bool {
	var n int
	err := db.QueryRow(`SELECT COUNT(*) FROM MUDAE_SHOP_PURCHASES WHERE USERNAME = ? AND ITEM_ID = ?`,
		username, itemID).Scan(&n)
	return err == nil && n > 0
}

// MudaeShopPurchases returns the item IDs owned by a player.
func MudaeShopPurchases(username string) ([]string, error) {
	rows, err := db.Query(`SELECT ITEM_ID FROM MUDAE_SHOP_PURCHASES WHERE USERNAME = ? ORDER BY PURCHASED_AT ASC`, username)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// MudaeGrantTitle unlocks a title permanently.
func MudaeGrantTitle(username, titleID string, now int64) error {
	_, err := db.Exec(`INSERT OR IGNORE INTO MUDAE_TITLES(USERNAME, TITLE_ID, EQUIPPED, UNLOCKED_AT)
		VALUES(?, ?, 0, ?)`, username, titleID, now)
	return err
}

// MudaeEquipTitle equips one unlocked title, clearing any previous selection.
func MudaeEquipTitle(username, titleID string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if _, err := tx.Exec(`UPDATE MUDAE_TITLES SET EQUIPPED = 0 WHERE USERNAME = ?`, username); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE MUDAE_TITLES SET EQUIPPED = 1 WHERE USERNAME = ? AND TITLE_ID = ?`,
		username, titleID); err != nil {
		return err
	}
	return tx.Commit()
}

// MudaeEquippedTitle returns the player's equipped title, if any.
func MudaeEquippedTitle(username string) (string, error) {
	var id string
	err := db.QueryRow(`SELECT TITLE_ID FROM MUDAE_TITLES WHERE USERNAME = ? AND EQUIPPED = 1`, username).Scan(&id)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return id, err
}

// MudaeTitleEntry is one unlocked title.
type MudaeTitleEntry struct {
	ID         string
	Equipped   bool
	UnlockedAt int64
}

// MudaeTitles returns every unlocked title for a player.
func MudaeTitles(username string) ([]MudaeTitleEntry, error) {
	rows, err := db.Query(`SELECT TITLE_ID, EQUIPPED, UNLOCKED_AT FROM MUDAE_TITLES
		WHERE USERNAME = ? ORDER BY UNLOCKED_AT ASC, TITLE_ID ASC`, username)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeTitleEntry
	for rows.Next() {
		var t MudaeTitleEntry
		var equipped int
		if err := rows.Scan(&t.ID, &equipped, &t.UnlockedAt); err != nil {
			return nil, err
		}
		t.Equipped = equipped != 0
		out = append(out, t)
	}
	return out, rows.Err()
}
