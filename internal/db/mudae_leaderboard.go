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

// MudaeBoardEntry is one leaderboard row. Detail is board-specific context.
type MudaeBoardEntry struct {
	Username string
	Score    int64
	Detail   int64
}

func mudaeBoardQuery(query string, args ...any) ([]MudaeBoardEntry, error) {
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeBoardEntry
	for rows.Next() {
		var e MudaeBoardEntry
		if err := rows.Scan(&e.Username, &e.Score, &e.Detail); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// MudaeTopPoints ranks current collections by total stored rarity points.
func MudaeTopPoints(limit, offset int) ([]MudaeBoardEntry, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	return mudaeBoardQuery(`SELECT OWNER, SUM(POINTS), COUNT(*)
		FROM MUDAE_COLLECTIBLES WHERE REMOVED = 0 AND OWNER != ''
		GROUP BY OWNER ORDER BY SUM(POINTS) DESC, OWNER ASC LIMIT ? OFFSET ?`, limit, offset)
}

// MudaeTopRarity ranks owners by how many copies of one rarity they hold.
func MudaeTopRarity(rarityID, limit, offset int) ([]MudaeBoardEntry, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	return mudaeBoardQuery(`SELECT OWNER, COUNT(*), COALESCE(SUM(POINTS), 0)
		FROM MUDAE_COLLECTIBLES WHERE REMOVED = 0 AND OWNER != '' AND RARITY_ID = ?
		GROUP BY OWNER ORDER BY COUNT(*) DESC, OWNER ASC LIMIT ? OFFSET ?`, rarityID, limit, offset)
}

// MudaeTopCollection ranks by collectible count.
func MudaeTopCollection(limit, offset int) ([]MudaeBoardEntry, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	return mudaeBoardQuery(`SELECT OWNER, COUNT(*), COALESCE(SUM(POINTS), 0)
		FROM MUDAE_COLLECTIBLES WHERE REMOVED = 0 AND OWNER != ''
		GROUP BY OWNER ORDER BY COUNT(*) DESC, OWNER ASC LIMIT ? OFFSET ?`, limit, offset)
}

// MudaeTopUnique ranks by distinct characters owned.
func MudaeTopUnique(limit, offset int) ([]MudaeBoardEntry, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	return mudaeBoardQuery(`SELECT OWNER, COUNT(DISTINCT CHAR_ID), COUNT(*)
		FROM MUDAE_COLLECTIBLES WHERE REMOVED = 0 AND OWNER != ''
		GROUP BY OWNER ORDER BY COUNT(DISTINCT CHAR_ID) DESC, OWNER ASC LIMIT ? OFFSET ?`, limit, offset)
}

// MudaeTopRarest ranks by highest rarity owned, then points.
func MudaeTopRarest(limit, offset int) ([]MudaeBoardEntry, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	return mudaeBoardQuery(`SELECT OWNER, MAX(RARITY_ID), COALESCE(SUM(POINTS), 0)
		FROM MUDAE_COLLECTIBLES WHERE REMOVED = 0 AND OWNER != ''
		GROUP BY OWNER ORDER BY MAX(RARITY_ID) DESC, SUM(POINTS) DESC, OWNER ASC LIMIT ? OFFSET ?`, limit, offset)
}

// MudaeTopJackpot ranks by exceptional rolls recorded on the account.
func MudaeTopJackpot(limit, offset int) ([]MudaeBoardEntry, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	return mudaeBoardQuery(`SELECT USERNAME, JACKPOT_ROLLS, TOTAL_ROLLS
		FROM MUDAE_ACCOUNTS WHERE JACKPOT_ROLLS > 0
		ORDER BY JACKPOT_ROLLS DESC, USERNAME ASC LIMIT ? OFFSET ?`, limit, offset)
}

// MudaeTopPebbles ranks registered accounts by shared Pebble balance.
func MudaeTopPebbles(limit, offset int) ([]MudaeBoardEntry, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	return mudaeBoardQuery(`SELECT u.USERNAME, p.BALANCE, 0
		FROM PEBBLES p JOIN USERS u ON u.IPID = p.IPID
		WHERE u.USERNAME != '' AND p.BALANCE > 0
		ORDER BY p.BALANCE DESC, u.USERNAME ASC LIMIT ? OFFSET ?`, limit, offset)
}

// MudaeTopTrades ranks by completed trades involving the account.
func MudaeTopTrades(limit, offset int) ([]MudaeBoardEntry, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	return mudaeBoardQuery(`SELECT USERNAME, COUNT(*), 0 FROM (
			SELECT INITIATOR AS USERNAME FROM MUDAE_TRADES WHERE STATUS = 'completed'
			UNION ALL
			SELECT TARGET AS USERNAME FROM MUDAE_TRADES WHERE STATUS = 'completed'
		) GROUP BY USERNAME ORDER BY COUNT(*) DESC, USERNAME ASC LIMIT ? OFFSET ?`, limit, offset)
}

// MudaeTopLuck ranks high-rarity roll percentage, requiring at least minRolls.
func MudaeTopLuck(minRolls, limit, offset int) ([]MudaeBoardEntry, error) {
	if minRolls < 1 {
		minRolls = 10
	}
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	return mudaeBoardQuery(`SELECT USERNAME,
		CAST(SUM(CASE WHEN RARITY_ID >= 9 THEN 1 ELSE 0 END) * 1000 / COUNT(*) AS INTEGER),
		COUNT(*)
		FROM MUDAE_ROLL_LOG GROUP BY USERNAME HAVING COUNT(*) >= ?
		ORDER BY 2 DESC, USERNAME ASC LIMIT ? OFFSET ?`, minRolls, limit, offset)
}

// MudaeTopCompletion ranks by the number of fully completed franchises.
func MudaeTopCompletion(limit, offset int) ([]MudaeBoardEntry, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	return mudaeBoardQuery(`SELECT owner, COUNT(*), 0 FROM (
			SELECT c.OWNER AS owner, f.FRANCHISE AS franchise,
				COUNT(DISTINCT c.CHAR_ID) AS owned,
				(SELECT COUNT(*) FROM MUDAE_FRANCHISE_CHARACTERS f2 WHERE f2.FRANCHISE = f.FRANCHISE) AS total
			FROM MUDAE_COLLECTIBLES c
			JOIN MUDAE_FRANCHISE_CHARACTERS f ON f.CHAR_ID = c.CHAR_ID
			WHERE c.REMOVED = 0 AND c.OWNER != ''
			GROUP BY c.OWNER, f.FRANCHISE
			HAVING owned >= total
		) GROUP BY owner ORDER BY COUNT(*) DESC, owner ASC LIMIT ? OFFSET ?`, limit, offset)
}

// MudaePlayerRankByPoints returns the 1-based rank and score for one account.
func MudaePlayerRankByPoints(username string) (int, int64, error) {
	var score int64
	if err := db.QueryRow(`SELECT COALESCE(SUM(POINTS), 0) FROM MUDAE_COLLECTIBLES
		WHERE OWNER = ? AND REMOVED = 0`, username).Scan(&score); err != nil {
		return 0, 0, err
	}
	var rank int
	if err := db.QueryRow(`SELECT COUNT(*) + 1 FROM (
			SELECT OWNER, SUM(POINTS) AS total FROM MUDAE_COLLECTIBLES
			WHERE REMOVED = 0 AND OWNER != '' GROUP BY OWNER
		) WHERE total > ?`, score).Scan(&rank); err != nil {
		return 0, 0, err
	}
	return rank, score, nil
}
