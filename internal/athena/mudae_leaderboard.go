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

package athena

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/MangosArentLiterature/Athena/internal/db"
)

// cmdMudaeRichest shows the top Pebble balances.
func cmdMudaeRichest(client *Client) {
	rows, err := db.MudaeTopPebbles(10, 0)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read the Pebble leaderboard.")
		return
	}
	if len(rows) == 0 {
		client.SendServerMessage("[MUDAE] No Pebble balances yet.")
		return
	}
	var sb strings.Builder
	sb.WriteString("[MUDAE] Richest players:\n")
	for i, e := range rows {
		sb.WriteString(fmt.Sprintf("  %d. %s — %d Pebbles\n", i+1, e.Username, e.Score))
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}

func cmdMudaeLeaderboard(client *Client, args []string) {
	board := "points"
	page := 1
	for _, arg := range args {
		arg = strings.TrimSpace(arg)
		if arg == "" {
			continue
		}
		if n, err := strconv.Atoi(arg); err == nil {
			page = n
			continue
		}
		board = strings.ToLower(arg)
	}
	if page < 1 {
		page = 1
	}
	if page > 1000 {
		page = 1000
	}
	size := mudaeCollectionPageSize()
	offset := (page - 1) * size
	cfg := mudaeCfg()
	if cfg != nil && cfg.LeaderboardPageSize > 0 {
		size = cfg.LeaderboardPageSize
		if size > 25 {
			size = 25
		}
		offset = (page - 1) * size
	}

	title := ""
	var rows []db.MudaeBoardEntry
	var err error
	switch board {
	case "points", "overall", "value":
		title = "Overall rarity points"
		rows, err = db.MudaeTopPoints(size, offset)
	case "collection", "count":
		title = "Collection size"
		rows, err = db.MudaeTopCollection(size, offset)
	case "unique":
		title = "Unique characters"
		rows, err = db.MudaeTopUnique(size, offset)
	case "rarest":
		title = "Rarest collections"
		rows, err = db.MudaeTopRarest(size, offset)
	case "jackpot", "luck":
		if board == "luck" {
			title = "Roll luck (Legendary+ per 1,000 rolls)"
			rows, err = db.MudaeTopLuck(10, size, offset)
		} else {
			title = "Exceptional rolls"
			rows, err = db.MudaeTopJackpot(size, offset)
		}
	case "completion", "franchise":
		title = "Franchise completion"
		rows, err = db.MudaeTopCompletion(size, offset)
	case "trades":
		title = "Completed trades"
		rows, err = db.MudaeTopTrades(size, offset)
	case "pebbles":
		title = "Pebble balances"
		rows, err = db.MudaeTopPebbles(size, offset)
	default:
		r, ok := mudaeRarityByName(board)
		if !ok {
			client.SendServerMessage("Unknown leaderboard. Try /mudae leaderboard [rarity|rarest|collection|unique|jackpot|completion|trades|pebbles|value|luck].")
			return
		}
		title = r.Name + " copies"
		rows, err = db.MudaeTopRarity(r.ID, size, offset)
	}
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read that leaderboard.")
		return
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE] %s — page %d\n", title, page))
	if len(rows) == 0 {
		sb.WriteString("  (no entries yet)")
	} else {
		for i, e := range rows {
			rank := offset + i + 1
			score := e.Score
			if board == "luck" {
				sb.WriteString(fmt.Sprintf("  %d. %s — %.1f%% (%d rolls)\n", rank, e.Username, float64(score)/10, e.Detail))
				continue
			}
			switch board {
			case "points", "overall", "value":
				sb.WriteString(fmt.Sprintf("  %d. %s — %d points (%d collectibles)\n", rank, e.Username, score, e.Detail))
			case "rarest":
				label := "none"
				if score >= 0 && int(score) < mudaeRarityCount {
					label = mudaeRarity(int(score)).Name
				}
				sb.WriteString(fmt.Sprintf("  %d. %s — %s (%d points)\n", rank, e.Username, label, e.Detail))
			case "jackpot":
				sb.WriteString(fmt.Sprintf("  %d. %s — %d exceptional roll(s) of %d\n", rank, e.Username, score, e.Detail))
			case "pebbles":
				sb.WriteString(fmt.Sprintf("  %d. %s — %d Pebbles\n", rank, e.Username, score))
			case "trades":
				sb.WriteString(fmt.Sprintf("  %d. %s — %d trade(s)\n", rank, e.Username, score))
			case "completion", "franchise":
				sb.WriteString(fmt.Sprintf("  %d. %s — %d completed franchise(s)\n", rank, e.Username, score))
			default:
				sb.WriteString(fmt.Sprintf("  %d. %s — %d (%d points)\n", rank, e.Username, score, e.Detail))
			}
		}
	}
	if account := mudaeAccountName(client); account != "" && (board == "points" || board == "overall") {
		if rank, score, err := db.MudaePlayerRankByPoints(account); err == nil {
			sb.WriteString(fmt.Sprintf("You: rank %d with %d points.", rank, score))
		}
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}
