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

// MudaePopularityEntry is one row from the character popularity board.
type MudaePopularityEntry struct {
	CharacterID     int
	CharacterName   string
	CharacterStatus string
	Votes           int64
}

// MudaeVote records or replaces one player's vote for a character.
func MudaeVote(username string, charID int, now int64) error {
	_, err := db.Exec(`INSERT INTO MUDAE_VOTES(USERNAME, CHAR_ID, VOTED_AT) VALUES(?, ?, ?)
		ON CONFLICT(USERNAME, CHAR_ID) DO UPDATE SET VOTED_AT = excluded.VOTED_AT`,
		username, charID, now)
	return err
}

// MudaePopularity returns the most-voted characters.
func MudaePopularity(limit int) ([]MudaePopularityEntry, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	rows, err := db.Query(`SELECT ch.ID, ch.NAME, ch.STATUS, COUNT(v.USERNAME)
		FROM MUDAE_VOTES v JOIN MUDAE_CHARACTERS ch ON ch.ID = v.CHAR_ID
		GROUP BY ch.ID, ch.NAME, ch.STATUS
		ORDER BY COUNT(v.USERNAME) DESC, ch.NAME ASC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaePopularityEntry
	for rows.Next() {
		var e MudaePopularityEntry
		if err := rows.Scan(&e.CharacterID, &e.CharacterName, &e.CharacterStatus, &e.Votes); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// MudaeVotesFor returns how many votes a character has.
func MudaeVotesFor(charID int) (int64, error) {
	var n int64
	err := db.QueryRow(`SELECT COUNT(*) FROM MUDAE_VOTES WHERE CHAR_ID = ?`, charID).Scan(&n)
	return n, err
}

// MudaeLevel returns a collectible's level and XP (default 1/0).
func MudaeLevel(collectibleID int64) (int, int64, error) {
	var level int
	var xp int64
	err := db.QueryRow(`SELECT LEVEL, XP FROM MUDAE_LEVELS WHERE COLLECTIBLE_ID = ?`, collectibleID).
		Scan(&level, &xp)
	if err == sql.ErrNoRows {
		return 1, 0, nil
	}
	if err != nil {
		return 1, 0, err
	}
	return level, xp, nil
}

// MudaeUpgradeLevel spends Pebbles to raise a collectible's cosmetic level.
func MudaeUpgradeLevel(owner, pebbleIPID string, collectibleID, cost, now int64) (int, error) {
	if db == nil {
		return 0, fmt.Errorf("database unavailable")
	}
	if cost < 0 {
		return 0, fmt.Errorf("invalid cost")
	}
	if cost > 10_000_000 {
		return 0, fmt.Errorf("cost is too high")
	}
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback() //nolint:errcheck
	var ownerCheck string
	var removed int
	if err := tx.QueryRow(`SELECT OWNER, REMOVED FROM MUDAE_COLLECTIBLES WHERE ID = ?`, collectibleID).
		Scan(&ownerCheck, &removed); err != nil {
		if err == sql.ErrNoRows {
			return 0, fmt.Errorf("collectible not found")
		}
		return 0, err
	}
	if ownerCheck != owner || removed != 0 {
		return 0, fmt.Errorf("you do not own that collectible")
	}
	var balance int64
	if err := tx.QueryRow(`SELECT COALESCE(BALANCE, 0) FROM PEBBLES WHERE IPID = ?`, pebbleIPID).Scan(&balance); err != nil {
		if err == sql.ErrNoRows {
			return 0, ErrMudaeInsufficientPebbles
		}
		return 0, err
	}
	if balance < cost {
		return 0, ErrMudaeInsufficientPebbles
	}
	if _, err := tx.Exec(`INSERT OR IGNORE INTO MUDAE_LEVELS(COLLECTIBLE_ID, XP, LEVEL) VALUES(?, 0, 1)`,
		collectibleID); err != nil {
		return 0, err
	}
	var level int
	if err := tx.QueryRow(`SELECT LEVEL FROM MUDAE_LEVELS WHERE COLLECTIBLE_ID = ?`, collectibleID).Scan(&level); err != nil {
		return 0, err
	}
	newLevel := level + 1
	if newLevel > 1000 {
		return 0, fmt.Errorf("maximum level reached")
	}
	if _, err := tx.Exec(`UPDATE MUDAE_LEVELS SET LEVEL = ?, XP = XP + 100 WHERE COLLECTIBLE_ID = ?`,
		newLevel, collectibleID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`UPDATE PEBBLES SET BALANCE = BALANCE - ? WHERE IPID = ?`, cost, pebbleIPID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`INSERT INTO MUDAE_TRANSACTIONS
		(COLLECTIBLE_ID, FROM_OWNER, TO_OWNER, TX_TYPE, PEBBLES, CREATED_AT, DETAILS)
		VALUES(?, ?, ?, 'level_up', ?, ?, ?)`, collectibleID, owner, owner, cost, now,
		fmt.Sprintf("level=%d", newLevel)); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return newLevel, nil
}
