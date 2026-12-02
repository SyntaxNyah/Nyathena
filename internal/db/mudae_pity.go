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

// MudaePityFails returns the current failure count for a milestone.
func MudaePityFails(username, milestone string) (int64, error) {
	var n int64
	err := db.QueryRow(`SELECT COALESCE(FAILS, 0) FROM MUDAE_PITY WHERE USERNAME = ? AND MILESTONE = ?`,
		username, milestone).Scan(&n)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return n, nil
}

// MudaePityUpdate applies one roll to every configured milestone in one
// transaction. Milestones whose target rarity was obtained reset to zero; all
// others increment. If the variation was sold out, callers pass obtained=false
// so the pity counter keeps building.
func MudaePityUpdate(username string, rarityID int, obtained bool,
	epicTarget, legendaryTarget, mythicalTarget int) error {
	if db == nil {
		return fmt.Errorf("database unavailable")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	milestones := []struct {
		key    string
		target int
	}{
		{"epic", epicTarget},
		{"legendary", legendaryTarget},
		{"mythical", mythicalTarget},
	}
	for _, m := range milestones {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO MUDAE_PITY(USERNAME, MILESTONE, FAILS) VALUES(?, ?, 0)`,
			username, m.key); err != nil {
			return err
		}
		if obtained && rarityID >= m.target {
			if _, err := tx.Exec(`UPDATE MUDAE_PITY SET FAILS = 0 WHERE USERNAME = ? AND MILESTONE = ?`,
				username, m.key); err != nil {
				return err
			}
			continue
		}
		if _, err := tx.Exec(`UPDATE MUDAE_PITY SET FAILS = FAILS + 1 WHERE USERNAME = ? AND MILESTONE = ?`,
			username, m.key); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// MudaePityReset clears all pity counters for one account.
func MudaePityReset(username string) error {
	_, err := db.Exec(`DELETE FROM MUDAE_PITY WHERE USERNAME = ?`, username)
	return err
}
