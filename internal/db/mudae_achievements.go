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

import "fmt"

// MudaeUnlockAchievement permanently records an achievement. The bool reports
// whether this call was the first unlock.
func MudaeUnlockAchievement(username, achievementID string, now int64) (bool, error) {
	res, err := db.Exec(`INSERT OR IGNORE INTO MUDAE_ACHIEVEMENTS(USERNAME, ACHIEVEMENT_ID, UNLOCKED_AT)
		VALUES(?, ?, ?)`, username, achievementID, now)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// MudaeUnlockAchievementReward records an achievement and credits its Pebble
// reward in one transaction. A duplicate unlock pays nothing.
func MudaeUnlockAchievementReward(username, achievementID, pebbleIPID string, reward, now int64) (bool, int64, error) {
	if db == nil {
		return false, 0, fmt.Errorf("database unavailable")
	}
	tx, err := db.Begin()
	if err != nil {
		return false, 0, err
	}
	defer tx.Rollback() //nolint:errcheck
	res, err := tx.Exec(`INSERT OR IGNORE INTO MUDAE_ACHIEVEMENTS(USERNAME, ACHIEVEMENT_ID, UNLOCKED_AT)
		VALUES(?, ?, ?)`, username, achievementID, now)
	if err != nil {
		return false, 0, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return false, 0, nil
	}
	var balance int64
	if reward > 0 && pebbleIPID != "" {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO PEBBLES(IPID, BALANCE) VALUES(?, 0)`, pebbleIPID); err != nil {
			return false, 0, err
		}
		if err := tx.QueryRow(`UPDATE PEBBLES SET BALANCE = MIN(BALANCE + ?, ?)
			WHERE IPID = ? RETURNING BALANCE`, reward, MaxPebbleBalance, pebbleIPID).Scan(&balance); err != nil {
			return false, 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, 0, err
	}
	return true, balance, nil
}

// MudaeAchievements returns a player's unlocked achievement IDs.
func MudaeAchievements(username string) ([]string, error) {
	rows, err := db.Query(`SELECT ACHIEVEMENT_ID FROM MUDAE_ACHIEVEMENTS
		WHERE USERNAME = ? ORDER BY UNLOCKED_AT ASC, ACHIEVEMENT_ID ASC`, username)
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

// MudaeAchievementCount returns how many achievements a player has unlocked.
func MudaeAchievementCount(username string) (int, error) {
	var n int
	err := db.QueryRow(`SELECT COUNT(*) FROM MUDAE_ACHIEVEMENTS WHERE USERNAME = ?`, username).Scan(&n)
	return n, err
}

// MudaeCompletedFranchises returns franchises the player has fully collected.
func MudaeCompletedFranchises(username string) ([]string, error) {
	rows, err := db.Query(`SELECT owner, franchise FROM (
			SELECT c.OWNER AS owner, f.FRANCHISE AS franchise,
				COUNT(DISTINCT c.CHAR_ID) AS owned,
				(SELECT COUNT(*) FROM MUDAE_FRANCHISE_CHARACTERS f2 WHERE f2.FRANCHISE = f.FRANCHISE) AS total
			FROM MUDAE_COLLECTIBLES c
			JOIN MUDAE_FRANCHISE_CHARACTERS f ON f.CHAR_ID = c.CHAR_ID
			WHERE c.REMOVED = 0 AND c.OWNER = ?
			GROUP BY c.OWNER, f.FRANCHISE
			HAVING owned >= total
		) ORDER BY franchise ASC`, username)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var owner, franchise string
		if err := rows.Scan(&owner, &franchise); err != nil {
			return nil, err
		}
		out = append(out, franchise)
	}
	return out, rows.Err()
}

// MudaeCompletedTradeCount returns the number of completed trades involving a
// player.
func MudaeCompletedTradeCount(username string) (int, error) {
	var n int
	err := db.QueryRow(`SELECT COUNT(*) FROM MUDAE_TRADES
		WHERE STATUS = 'completed' AND (INITIATOR = ? OR TARGET = ?)`, username, username).Scan(&n)
	return n, err
}
