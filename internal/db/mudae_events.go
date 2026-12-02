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

// MudaeEvent is one configured seasonal event.
type MudaeEvent struct {
	ID                int64
	Name              string
	StartsAt          int64
	EndsAt            int64
	WeightMultipliers string
	Reward            string
}

// MudaeCreateEvent stores a new event.
func MudaeCreateEvent(name string, startsAt, endsAt int64, multipliers, reward string) (int64, error) {
	if name == "" {
		return 0, fmt.Errorf("event name is required")
	}
	if endsAt <= startsAt {
		return 0, fmt.Errorf("event end must be after start")
	}
	var id int64
	err := db.QueryRow(`INSERT INTO MUDAE_EVENTS(NAME, STARTS_AT, ENDS_AT, WEIGHT_MULTIPLIERS, REWARD)
		VALUES(?, ?, ?, ?, ?) RETURNING ID`, name, startsAt, endsAt, multipliers, reward).Scan(&id)
	return id, err
}

// MudaeActiveEvents returns events active at now.
func MudaeActiveEvents(now int64) ([]MudaeEvent, error) {
	rows, err := db.Query(`SELECT ID, NAME, STARTS_AT, ENDS_AT, WEIGHT_MULTIPLIERS, REWARD
		FROM MUDAE_EVENTS WHERE STARTS_AT <= ? AND ENDS_AT > ? ORDER BY ID ASC`, now, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeEvent
	for rows.Next() {
		var e MudaeEvent
		if err := rows.Scan(&e.ID, &e.Name, &e.StartsAt, &e.EndsAt, &e.WeightMultipliers, &e.Reward); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// MudaeEvents returns all events, newest first.
func MudaeEvents() ([]MudaeEvent, error) {
	rows, err := db.Query(`SELECT ID, NAME, STARTS_AT, ENDS_AT, WEIGHT_MULTIPLIERS, REWARD
		FROM MUDAE_EVENTS ORDER BY ID DESC LIMIT 50`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeEvent
	for rows.Next() {
		var e MudaeEvent
		if err := rows.Scan(&e.ID, &e.Name, &e.StartsAt, &e.EndsAt, &e.WeightMultipliers, &e.Reward); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// MudaeStopEvent ends an event immediately.
func MudaeStopEvent(id, now int64) error {
	res, err := db.Exec(`UPDATE MUDAE_EVENTS SET ENDS_AT = ? WHERE ID = ? AND ENDS_AT > ?`, now, id, now)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}
