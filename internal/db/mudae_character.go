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

// MudaeCharactersByStatus returns a page of characters in the given status.
func MudaeCharactersByStatus(status string, offset, limit int) ([]MudaeCharacter, error) {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	rows, err := db.Query(`SELECT ID, NAME, NAME_LOWER, SPRITE, SOURCE_INDEX, STATUS,
		FIRST_IMPORTED_AT, LAST_SYNCED_AT, UNOBTAINABLE_AT, REACTIVATED_AT, FRANCHISE
		FROM MUDAE_CHARACTERS WHERE STATUS = ? ORDER BY NAME ASC LIMIT ? OFFSET ?`,
		status, limit, offset)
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

// MudaeCharacterStatusCount returns how many characters have a status.
func MudaeCharacterStatusCount(status string) (int64, error) {
	var n int64
	err := db.QueryRow(`SELECT COUNT(*) FROM MUDAE_CHARACTERS WHERE STATUS = ?`, status).Scan(&n)
	return n, err
}

// MudaeCharacterOwners returns every live collectible of one character.
func MudaeCharacterOwners(charID int) ([]MudaeCollectible, error) {
	rows, err := db.Query(mudaeCollectibleSelect+`
		WHERE c.CHAR_ID = ? AND c.REMOVED = 0 AND c.OWNER != ''
		ORDER BY c.RARITY_ID DESC, c.ID ASC`, charID)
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

// MudaeCharacterTransactions returns ownership history for one character.
func MudaeCharacterTransactions(charID, offset, limit int) ([]MudaeTransaction, error) {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	rows, err := db.Query(`SELECT t.ID, t.COLLECTIBLE_ID, t.FROM_OWNER, t.TO_OWNER, t.TX_TYPE,
		t.PEBBLES, t.CREATED_AT, t.DETAILS, ch.NAME, ch.STATUS, c.RARITY_ID
		FROM MUDAE_TRANSACTIONS t
		JOIN MUDAE_COLLECTIBLES c ON c.ID = t.COLLECTIBLE_ID
		JOIN MUDAE_CHARACTERS ch ON ch.ID = c.CHAR_ID
		WHERE c.CHAR_ID = ? ORDER BY t.ID DESC LIMIT ? OFFSET ?`, charID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeTransaction
	for rows.Next() {
		var t MudaeTransaction
		if err := rows.Scan(&t.ID, &t.CollectibleID, &t.FromOwner, &t.ToOwner, &t.Type,
			&t.Pebbles, &t.CreatedAt, &t.Details, &t.CharacterName, &t.CharacterStatus, &t.RarityID); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
