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

// MudaeAdminGrant creates a collectible for an account. When consume is true
// the lifetime supply is consumed exactly like a normal roll; otherwise the
// grant is an explicit administrative exception and does not touch lifetime
// issuance counters.
func MudaeAdminGrant(username string, characterID, rarityID int, maxSupply, points int64,
	issuanceType string, consume bool, now int64) (int64, error) {
	if db == nil {
		return 0, fmt.Errorf("database unavailable")
	}
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback() //nolint:errcheck
	var status string
	if err := tx.QueryRow(`SELECT STATUS FROM MUDAE_CHARACTERS WHERE ID = ?`, characterID).Scan(&status); err != nil {
		if err == sql.ErrNoRows {
			return 0, fmt.Errorf("character not found")
		}
		return 0, err
	}
	issued := int64(0)
	if consume {
		if maxSupply < 0 {
			maxSupply = 0
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO MUDAE_SUPPLY
			(CHAR_ID, RARITY_ID, MAX_SUPPLY, TOTAL_ISSUED, CURRENT_EXISTING, RETIRED)
			VALUES(?, ?, ?, 0, 0, 0)`, characterID, rarityID, maxSupply); err != nil {
			return 0, err
		}
		err := tx.QueryRow(`UPDATE MUDAE_SUPPLY
			SET TOTAL_ISSUED = TOTAL_ISSUED + 1,
			    CURRENT_EXISTING = CURRENT_EXISTING + 1,
			    RETIRED = CASE WHEN MAX_SUPPLY > 0 AND TOTAL_ISSUED + 1 >= MAX_SUPPLY THEN 1 ELSE RETIRED END
			WHERE CHAR_ID = ? AND RARITY_ID = ?
			  AND (MAX_SUPPLY = 0 OR (RETIRED = 0 AND TOTAL_ISSUED < MAX_SUPPLY))
			RETURNING TOTAL_ISSUED`, characterID, rarityID).Scan(&issued)
		if err == sql.ErrNoRows {
			return 0, fmt.Errorf("variation is permanently sold out")
		}
		if err != nil {
			return 0, err
		}
	}
	if issuanceType == "" {
		issuanceType = "admin"
	}
	// First Edition is reserved for the first successful roll of each rarity;
	// administrative grants never claim it.
	first := 0
	var id int64
	if err := tx.QueryRow(`INSERT INTO MUDAE_COLLECTIBLES
		(CHAR_ID, RARITY_ID, OWNER, ORIGINAL_OWNER, ACQUIRED_AT, LOCKED, STATE, FIRST_EDITION, ISSUANCE_TYPE, POINTS, REMOVED)
		VALUES(?, ?, ?, ?, ?, 0, 'owned', ?, ?, ?, 0) RETURNING ID`,
		characterID, rarityID, username, username, now, first, issuanceType, points).Scan(&id); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`INSERT INTO MUDAE_TRANSACTIONS
		(COLLECTIBLE_ID, FROM_OWNER, TO_OWNER, TX_TYPE, PEBBLES, CREATED_AT, DETAILS)
		VALUES(?, '', ?, ?, 0, ?, ?)`, id, username, issuanceType, now,
		fmt.Sprintf("char=%d rarity=%d consume=%t", characterID, rarityID, consume)); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

// MudaeAdminRemove marks a collectible removed and releases its current copy
// count without decreasing lifetime issuance. It refuses collectibles that are
// currently listed, traded or auctioned; cancel those first.
func MudaeAdminRemove(collectibleID int64, actor string, now int64) (string, error) {
	if db == nil {
		return "", fmt.Errorf("database unavailable")
	}
	tx, err := db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback() //nolint:errcheck
	var owner, state, charName, issuance string
	var charID, rarityID int
	var removed int
	if err := tx.QueryRow(`SELECT c.OWNER, c.STATE, c.REMOVED, c.CHAR_ID, c.RARITY_ID, c.ISSUANCE_TYPE, ch.NAME
		FROM MUDAE_COLLECTIBLES c JOIN MUDAE_CHARACTERS ch ON ch.ID = c.CHAR_ID WHERE c.ID = ?`, collectibleID).
		Scan(&owner, &state, &removed, &charID, &rarityID, &issuance, &charName); err != nil {
		if err == sql.ErrNoRows {
			return "", fmt.Errorf("collectible not found")
		}
		return "", err
	}
	if removed != 0 {
		return "", fmt.Errorf("collectible already removed")
	}
	if state != "owned" {
		return "", fmt.Errorf("collectible is currently %s; cancel its listing/trade first", state)
	}
	if _, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET REMOVED = 1, OWNER = '', STATE = 'owned', LOCKED = 0
		WHERE ID = ?`, collectibleID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(`DELETE FROM MUDAE_SHOWCASE WHERE COLLECTIBLE_ID = ?`, collectibleID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(`DELETE FROM MUDAE_SHOWCASE_DRAFT WHERE COLLECTIBLE_ID = ?`, collectibleID); err != nil {
		return "", err
	}
	if issuance != "admin_exception" {
		if _, err := tx.Exec(`UPDATE MUDAE_SUPPLY SET CURRENT_EXISTING = MAX(CURRENT_EXISTING - 1, 0)
			WHERE CHAR_ID = ? AND RARITY_ID = ?`, charID, rarityID); err != nil {
			return "", err
		}
	}
	if _, err := tx.Exec(`INSERT INTO MUDAE_TRANSACTIONS
		(COLLECTIBLE_ID, FROM_OWNER, TO_OWNER, TX_TYPE, PEBBLES, CREATED_AT, DETAILS)
		VALUES(?, ?, '', 'admin_remove', 0, ?, ?)`, collectibleID, owner, now, "actor="+actor); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return owner + " / " + charName, nil
}

// MudaeAdminSetSupply updates one variation's lifetime maximum. It never
// accepts a maximum below the number of copies already issued. A retired
// variation can only be reopened with reopen=true.
func MudaeAdminSetSupply(characterID, rarityID int, maxSupply int64, reopen bool) error {
	if db == nil {
		return fmt.Errorf("database unavailable")
	}
	if maxSupply < 0 {
		return fmt.Errorf("maximum supply cannot be negative")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if _, err := tx.Exec(`INSERT OR IGNORE INTO MUDAE_SUPPLY
		(CHAR_ID, RARITY_ID, MAX_SUPPLY, TOTAL_ISSUED, CURRENT_EXISTING, RETIRED)
		VALUES(?, ?, 0, 0, 0, 0)`, characterID, rarityID); err != nil {
		return err
	}
	var issued int64
	var retired int
	if err := tx.QueryRow(`SELECT TOTAL_ISSUED, RETIRED FROM MUDAE_SUPPLY WHERE CHAR_ID = ? AND RARITY_ID = ?`,
		characterID, rarityID).Scan(&issued, &retired); err != nil {
		return err
	}
	if maxSupply > 0 && maxSupply < issued {
		return fmt.Errorf("maximum supply cannot be below the %d copies already issued", issued)
	}
	if retired != 0 && maxSupply > issued {
		if !reopen {
			return fmt.Errorf("variation is permanently retired; pass --reopen explicitly")
		}
		retired = 0
	}
	if _, err := tx.Exec(`UPDATE MUDAE_SUPPLY SET MAX_SUPPLY = ?, RETIRED = ?
		WHERE CHAR_ID = ? AND RARITY_ID = ?`, maxSupply, retired, characterID, rarityID); err != nil {
		return err
	}
	return tx.Commit()
}

// MudaeAdminSetStatus changes a character's active/unobtainable status.
func MudaeAdminSetStatus(characterID int, status string, now int64) error {
	if status != MudaeStatusActive && status != MudaeStatusUnobtainable {
		return fmt.Errorf("invalid status")
	}
	manual := 0
	if status == MudaeStatusUnobtainable {
		manual = 1
	}
	_, err := db.Exec(`UPDATE MUDAE_CHARACTERS SET STATUS = ?, LAST_SYNCED_AT = ?, MANUAL_ARCHIVE = ?
		WHERE ID = ?`, status, now, manual, characterID)
	return err
}

// MudaeAdminCurrency adds or subtracts Pebbles without allowing a negative
// balance. Returns the resulting balance.
func MudaeAdminCurrency(ipid string, delta int64) (int64, error) {
	if db == nil {
		return 0, fmt.Errorf("database unavailable")
	}
	if delta == 0 {
		return GetPebbleBalance(ipid)
	}
	if delta > 0 {
		return AddPebbles(ipid, delta)
	}
	return SpendPebbles(ipid, -delta)
}
