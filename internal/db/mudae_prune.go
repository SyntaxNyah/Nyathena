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

// MudaePruneLogs removes optional roll/sync log rows older than the configured
// retention windows. Permanent collectible, supply, transaction and admin
// records are never touched. A zero retention means "keep forever".
func MudaePruneLogs(rollDays, syncDays int, now int64) (int64, error) {
	if db == nil {
		return 0, fmt.Errorf("database unavailable")
	}
	var total int64
	if rollDays > 0 {
		cutoff := now - int64(rollDays)*86400
		res, err := db.Exec(`DELETE FROM MUDAE_ROLL_LOG WHERE ROLLED_AT > 0 AND ROLLED_AT < ?`, cutoff)
		if err != nil {
			return total, err
		}
		n, _ := res.RowsAffected()
		total += n
	}
	if syncDays > 0 {
		cutoff := now - int64(syncDays)*86400
		res, err := db.Exec(`DELETE FROM MUDAE_SYNC_LOG WHERE STARTED_AT > 0 AND STARTED_AT < ?`, cutoff)
		if err != nil {
			return total, err
		}
		n, _ := res.RowsAffected()
		total += n
	}
	return total, nil
}
