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

// MudaeCollectible is one owned collectible joined with its character row.
type MudaeCollectible struct {
	ID              int64
	CharID          int
	RarityID        int
	Owner           string
	OriginalOwner   string
	AcquiredAt      int64
	Locked          bool
	State           string
	FirstEdition    bool
	IssuanceType    string
	Points          int64
	Removed         bool
	CharacterName   string
	CharacterStatus string
	CharacterSprite string
}

const mudaeCollectibleSelect = `SELECT c.ID, c.CHAR_ID, c.RARITY_ID, c.OWNER, c.ORIGINAL_OWNER,
	c.ACQUIRED_AT, c.LOCKED, c.STATE, c.FIRST_EDITION, c.ISSUANCE_TYPE, c.POINTS, c.REMOVED,
	ch.NAME, ch.STATUS, ch.SPRITE
	FROM MUDAE_COLLECTIBLES c
	JOIN MUDAE_CHARACTERS ch ON ch.ID = c.CHAR_ID`

type mudaeRowScanner interface {
	Scan(dest ...any) error
}

func scanMudaeCollectible(row mudaeRowScanner) (MudaeCollectible, error) {
	var c MudaeCollectible
	var locked, first, removed int
	if err := row.Scan(&c.ID, &c.CharID, &c.RarityID, &c.Owner, &c.OriginalOwner,
		&c.AcquiredAt, &locked, &c.State, &first, &c.IssuanceType, &c.Points, &removed,
		&c.CharacterName, &c.CharacterStatus, &c.CharacterSprite); err != nil {
		return c, err
	}
	c.Locked = locked != 0
	c.FirstEdition = first != 0
	c.Removed = removed != 0
	return c, nil
}

// MudaeCollectibleByID loads one collectible. Removed entries are still
// returned so history can reference them; callers decide whether to show them.
func MudaeCollectibleByID(id int64) (MudaeCollectible, bool, error) {
	row := db.QueryRow(mudaeCollectibleSelect+` WHERE c.ID = ?`, id)
	c, err := scanMudaeCollectible(row)
	if err == sql.ErrNoRows {
		return MudaeCollectible{}, false, nil
	}
	if err != nil {
		return MudaeCollectible{}, false, err
	}
	return c, true, nil
}

// MudaeCollectionPage returns a page of a player's live collection ordered by
// rarity descending, then oldest acquisition first.
func MudaeCollectionPage(owner string, offset, limit int) ([]MudaeCollectible, error) {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	rows, err := db.Query(mudaeCollectibleSelect+`
		WHERE c.OWNER = ? AND c.REMOVED = 0
		ORDER BY c.RARITY_ID DESC, c.ACQUIRED_AT ASC, c.ID ASC
		LIMIT ? OFFSET ?`, owner, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeCollectible
	for rows.Next() {
		c, err := scanMudaeCollectible(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// MudaeCollectiblesByRarity returns a page of live collectibles of one rarity,
// joined with their characters and owners. It powers the global ownership
// lookup (/mudae who gold).
func MudaeCollectiblesByRarity(rarityID, offset, limit int) ([]MudaeCollectible, error) {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	rows, err := db.Query(mudaeCollectibleSelect+`
		WHERE c.RARITY_ID = ? AND c.REMOVED = 0
		ORDER BY c.ACQUIRED_AT ASC, c.ID ASC
		LIMIT ? OFFSET ?`, rarityID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeCollectible
	for rows.Next() {
		c, err := scanMudaeCollectible(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// MudaeRarestCollectibles returns the owner's rarest collectibles, using First
// Edition and acquisition date as tie-breakers. It powers /showcase auto and
// /mudae rarest.
func MudaeRarestCollectibles(owner string, limit int) ([]MudaeCollectible, error) {
	if limit <= 0 || limit > 100 {
		limit = 15
	}
	rows, err := db.Query(mudaeCollectibleSelect+`
		WHERE c.OWNER = ? AND c.REMOVED = 0
		ORDER BY c.RARITY_ID DESC, c.FIRST_EDITION DESC, c.ACQUIRED_AT ASC, c.ID ASC
		LIMIT ?`, owner, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeCollectible
	for rows.Next() {
		c, err := scanMudaeCollectible(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// MudaeCollectionCount returns the number of live collectibles an owner has.
func MudaeCollectionCount(owner string) (int64, error) {
	var n int64
	err := db.QueryRow(`SELECT COUNT(*) FROM MUDAE_COLLECTIBLES WHERE OWNER = ? AND REMOVED = 0`, owner).Scan(&n)
	return n, err
}

// MudaeSearchOwnedCollectibles searches one owner's live collection by
// character name. LIKE wildcards are escaped.
func MudaeSearchOwnedCollectibles(owner, query string, limit int) ([]MudaeCollectible, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	escaped := strings.ReplaceAll(query, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `%`, `\%`)
	escaped = strings.ReplaceAll(escaped, `_`, `\_`)
	like := "%" + strings.ToLower(escaped) + "%"
	rows, err := db.Query(mudaeCollectibleSelect+`
		WHERE c.OWNER = ? AND c.REMOVED = 0 AND ch.NAME_LOWER LIKE ? ESCAPE '\'
		ORDER BY c.RARITY_ID DESC, c.ID ASC LIMIT ?`, owner, like, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeCollectible
	for rows.Next() {
		c, err := scanMudaeCollectible(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// MudaeCollectionUniqueCount returns the number of distinct characters owned.
func MudaeCollectionUniqueCount(owner string) (int64, error) {
	var n int64
	err := db.QueryRow(`SELECT COUNT(DISTINCT CHAR_ID) FROM MUDAE_COLLECTIBLES WHERE OWNER = ? AND REMOVED = 0`, owner).Scan(&n)
	return n, err
}

// MudaeCollectionPoints returns the sum of stored rarity points.
func MudaeCollectionPoints(owner string) (int64, error) {
	var n int64
	err := db.QueryRow(`SELECT COALESCE(SUM(POINTS), 0) FROM MUDAE_COLLECTIBLES WHERE OWNER = ? AND REMOVED = 0`, owner).Scan(&n)
	return n, err
}

// MudaeHighestRarity returns the highest rarity ID owned, or -1 when empty.
func MudaeHighestRarity(owner string) (int, error) {
	var n int
	err := db.QueryRow(`SELECT COALESCE(MAX(RARITY_ID), -1) FROM MUDAE_COLLECTIBLES WHERE OWNER = ? AND REMOVED = 0`, owner).Scan(&n)
	return n, err
}

// MudaeSetLocked toggles a collectible's user lock. The owner check and state
// check are part of the conditional update, so a locked item cannot be
// unlocked by someone else and a listed item cannot be locked mid-sale.
func MudaeSetLocked(id int64, owner string, locked bool) (bool, error) {
	if db == nil {
		return false, fmt.Errorf("database unavailable")
	}
	v := 0
	if locked {
		v = 1
	}
	res, err := db.Exec(`UPDATE MUDAE_COLLECTIBLES SET LOCKED = ?
		WHERE ID = ? AND OWNER = ? AND REMOVED = 0 AND STATE = 'owned'`, v, id, owner)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// MudaeTransferCollectible atomically gifts a collectible to another account.
// It refuses locked, removed, listed, traded or auctioned collectibles. The
// previous owner's showcase and draft entries are removed in the same
// transaction so a transferred collectible can never remain displayed.
func MudaeTransferCollectible(id int64, from, to, txType, details string, now int64) error {
	if db == nil {
		return fmt.Errorf("database unavailable")
	}
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	if from == "" || to == "" {
		return fmt.Errorf("missing owner")
	}
	if strings.EqualFold(from, to) {
		return fmt.Errorf("cannot transfer to yourself")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	var owner, state string
	var locked, removed int
	if err := tx.QueryRow(`SELECT OWNER, STATE, LOCKED, REMOVED FROM MUDAE_COLLECTIBLES WHERE ID = ?`, id).
		Scan(&owner, &state, &locked, &removed); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("collectible not found")
		}
		return err
	}
	if !strings.EqualFold(owner, from) {
		return fmt.Errorf("you do not own that collectible")
	}
	if removed != 0 {
		return fmt.Errorf("collectible has been removed")
	}
	if locked != 0 {
		return fmt.Errorf("collectible is locked")
	}
	if state != "owned" {
		return fmt.Errorf("collectible is currently %s", state)
	}
	if _, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET OWNER = ? WHERE ID = ?`, to, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM MUDAE_SHOWCASE WHERE USERNAME = ? AND COLLECTIBLE_ID = ?`, from, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM MUDAE_SHOWCASE_DRAFT WHERE USERNAME = ? AND COLLECTIBLE_ID = ?`, from, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO MUDAE_TRANSACTIONS
		(COLLECTIBLE_ID, FROM_OWNER, TO_OWNER, TX_TYPE, PEBBLES, CREATED_AT, DETAILS)
		VALUES(?, ?, ?, ?, 0, ?, ?)`, id, from, to, txType, now, details); err != nil {
		return err
	}
	return tx.Commit()
}
