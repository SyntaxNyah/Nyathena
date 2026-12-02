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

// ── Wishlist ─────────────────────────────────────────────────────────────────

// MudaeWishlistAdd adds a character to the wishlist if the cap has not been
// reached. The count check and insert are one statement.
func MudaeWishlistAdd(username string, charID, max int, now int64) (bool, error) {
	if max <= 0 {
		max = 50
	}
	res, err := db.Exec(`INSERT INTO MUDAE_WISHLIST(USERNAME, CHAR_ID, ADDED_AT)
		SELECT ?, ?, ? WHERE (SELECT COUNT(*) FROM MUDAE_WISHLIST WHERE USERNAME = ?) < ?`,
		username, charID, now, username, max)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// MudaeWishlistRemove removes a character from the wishlist.
func MudaeWishlistRemove(username string, charID int) error {
	_, err := db.Exec(`DELETE FROM MUDAE_WISHLIST WHERE USERNAME = ? AND CHAR_ID = ?`, username, charID)
	return err
}

// MudaeWishlist returns the character rows on a player's wishlist.
func MudaeWishlist(username string) ([]MudaeCharacter, error) {
	rows, err := db.Query(`SELECT ch.ID, ch.NAME, ch.NAME_LOWER, ch.SPRITE, ch.SOURCE_INDEX, ch.STATUS,
		ch.FIRST_IMPORTED_AT, ch.LAST_SYNCED_AT, ch.UNOBTAINABLE_AT, ch.REACTIVATED_AT, ch.FRANCHISE
		FROM MUDAE_WISHLIST w JOIN MUDAE_CHARACTERS ch ON ch.ID = w.CHAR_ID
		WHERE w.USERNAME = ? ORDER BY w.ADDED_AT ASC, ch.NAME ASC`, username)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeCharacter
	for rows.Next() {
		var c MudaeCharacter
		if err := rows.Scan(&c.ID, &c.Name, &c.NameLower, &c.Sprite, &c.SourceIndex, &c.Status,
			&c.FirstImportedAt, &c.LastSyncedAt, &c.UnobtainableAt, &c.ReactivatedAt, &c.Franchise); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ── Showcase ─────────────────────────────────────────────────────────────────

func mudaeShowcaseIDs(username, table string) ([]int64, error) {
	rows, err := db.Query(fmt.Sprintf(`SELECT COLLECTIBLE_ID FROM %s WHERE USERNAME = ? ORDER BY POSITION ASC`, table), username)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// MudaeShowcase returns the saved showcase collectible IDs in display order.
func MudaeShowcase(username string) ([]int64, error) {
	return mudaeShowcaseIDs(username, "MUDAE_SHOWCASE")
}

// MudaeShowcaseDraft returns the build-mode draft IDs.
func MudaeShowcaseDraft(username string) ([]int64, error) {
	return mudaeShowcaseIDs(username, "MUDAE_SHOWCASE_DRAFT")
}

// mudaeShowcaseReplace validates ownership and replaces one showcase table.
func mudaeShowcaseReplace(tx *sql.Tx, table, username string, ids []int64, max int) error {
	if max <= 0 {
		return fmt.Errorf("showcase capacity is zero")
	}
	if len(ids) > max {
		return fmt.Errorf("showcase capacity is %d", max)
	}
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return fmt.Errorf("invalid collectible ID")
		}
		if _, dup := seen[id]; dup {
			return fmt.Errorf("duplicate collectible #%d", id)
		}
		seen[id] = struct{}{}
		var owner string
		var removed int
		if err := tx.QueryRow(`SELECT OWNER, REMOVED FROM MUDAE_COLLECTIBLES WHERE ID = ?`, id).
			Scan(&owner, &removed); err != nil {
			if err == sql.ErrNoRows {
				return fmt.Errorf("collectible #%d does not exist", id)
			}
			return err
		}
		if owner != username || removed != 0 {
			return fmt.Errorf("you do not own collectible #%d", id)
		}
	}
	if _, err := tx.Exec(fmt.Sprintf(`DELETE FROM %s WHERE USERNAME = ?`, table), username); err != nil {
		return err
	}
	for i, id := range ids {
		if _, err := tx.Exec(fmt.Sprintf(`INSERT INTO %s(USERNAME, POSITION, COLLECTIBLE_ID) VALUES(?, ?, ?)`, table),
			username, i+1, id); err != nil {
			return err
		}
	}
	return nil
}

// MudaeShowcaseSet replaces the saved showcase.
func MudaeShowcaseSet(username string, ids []int64, max int) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if err := mudaeShowcaseReplace(tx, "MUDAE_SHOWCASE", username, ids, max); err != nil {
		return err
	}
	return tx.Commit()
}

// MudaeShowcaseDraftSet replaces the build-mode draft.
func MudaeShowcaseDraftSet(username string, ids []int64, max int) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if err := mudaeShowcaseReplace(tx, "MUDAE_SHOWCASE_DRAFT", username, ids, max); err != nil {
		return err
	}
	return tx.Commit()
}

// MudaeShowcaseSave copies the draft into the live showcase atomically.
func MudaeShowcaseSave(username string, max int) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	ids, err := func() ([]int64, error) {
		rows, err := tx.Query(`SELECT COLLECTIBLE_ID FROM MUDAE_SHOWCASE_DRAFT WHERE USERNAME = ? ORDER BY POSITION ASC`, username)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []int64
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return nil, err
			}
			out = append(out, id)
		}
		return out, rows.Err()
	}()
	if err != nil {
		return err
	}
	if err := mudaeShowcaseReplace(tx, "MUDAE_SHOWCASE", username, ids, max); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM MUDAE_SHOWCASE_DRAFT WHERE USERNAME = ?`, username); err != nil {
		return err
	}
	return tx.Commit()
}

// MudaeSetShowcaseMode switches between manual and automatic showcases.
func MudaeSetShowcaseMode(username, mode string) error {
	_, err := db.Exec(`UPDATE MUDAE_ACCOUNTS SET SHOWCASE_MODE = ? WHERE USERNAME = ?`, mode, username)
	return err
}

// MudaeSetShowPebbles updates the profile privacy flag.
func MudaeSetShowPebbles(username string, show bool) error {
	v := 0
	if show {
		v = 1
	}
	_, err := db.Exec(`UPDATE MUDAE_ACCOUNTS SET SHOW_PEBBLES = ? WHERE USERNAME = ?`, v, username)
	return err
}

// MudaePurchaseShowcaseUpgrade atomically deducts the Pebble cost and unlocks
// the next capacity. expectedSlots prevents two concurrent purchases from
// buying the same tier twice.
func MudaePurchaseShowcaseUpgrade(username, pebbleIPID string, expectedSlots, newSlots int, cost, now int64) error {
	if db == nil {
		return fmt.Errorf("database unavailable")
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
	res, err := tx.Exec(`UPDATE MUDAE_ACCOUNTS SET SHOWCASE_SLOTS = ?
		WHERE USERNAME = ? AND SHOWCASE_SLOTS = ?`, newSlots, username, expectedSlots)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("showcase capacity already changed")
	}
	if _, err := tx.Exec(`UPDATE PEBBLES SET BALANCE = BALANCE - ? WHERE IPID = ?`, cost, pebbleIPID); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT OR IGNORE INTO MUDAE_SHOP_PURCHASES(USERNAME, ITEM_ID, PURCHASED_AT)
		VALUES(?, ?, ?)`, username, fmt.Sprintf("showcase_%d", newSlots), now); err != nil {
		return err
	}
	return tx.Commit()
}
