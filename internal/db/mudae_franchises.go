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

// MudaeReplaceFranchises replaces the franchise metadata atomically. The map is
// franchise name -> character IDs. A character listed in multiple franchises
// keeps the first franchise name for display, but completion counts every
// configured membership.
func MudaeReplaceFranchises(entries map[string][]int) error {
	if db == nil {
		return fmt.Errorf("database unavailable")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if _, err := tx.Exec(`DELETE FROM MUDAE_FRANCHISE_CHARACTERS`); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE MUDAE_CHARACTERS SET FRANCHISE = ''`); err != nil {
		return err
	}
	insert, err := tx.Prepare(`INSERT OR IGNORE INTO MUDAE_FRANCHISE_CHARACTERS(FRANCHISE, CHAR_ID) VALUES(?, ?)`)
	if err != nil {
		return err
	}
	defer insert.Close()
	update, err := tx.Prepare(`UPDATE MUDAE_CHARACTERS SET FRANCHISE = ?
		WHERE ID = ? AND (FRANCHISE = '' OR FRANCHISE IS NULL)`)
	if err != nil {
		return err
	}
	defer update.Close()
	for franchise, ids := range entries {
		if franchise == "" {
			continue
		}
		for _, id := range ids {
			if _, err := insert.Exec(franchise, id); err != nil {
				return err
			}
			if _, err := update.Exec(franchise, id); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// MudaeFranchiseProgress returns owned/total counts for one account across all
// configured franchises.
func MudaeFranchiseProgress(username string) (map[string][2]int, error) {
	out := make(map[string][2]int)
	rows, err := db.Query(`SELECT f.FRANCHISE,
			COUNT(DISTINCT f.CHAR_ID),
			COUNT(DISTINCT CASE WHEN c.OWNER = ? AND c.REMOVED = 0 THEN c.CHAR_ID END)
		FROM MUDAE_FRANCHISE_CHARACTERS f
		LEFT JOIN MUDAE_COLLECTIBLES c ON c.CHAR_ID = f.CHAR_ID
		GROUP BY f.FRANCHISE ORDER BY f.FRANCHISE ASC`, username)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var franchise string
		var total, owned int
		if err := rows.Scan(&franchise, &total, &owned); err != nil {
			return nil, err
		}
		out[franchise] = [2]int{owned, total}
	}
	return out, rows.Err()
}
