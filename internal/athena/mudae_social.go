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
	"strings"
	"time"

	"github.com/MangosArentLiterature/Athena/internal/db"
)

type mudaeBattleStats struct {
	Count        int64
	Unique       int64
	Points       int64
	Highest      int
	Achievements int
}

func mudaeStatsFor(account string) mudaeBattleStats {
	var s mudaeBattleStats
	s.Count, _ = db.MudaeCollectionCount(account)
	s.Unique, _ = db.MudaeCollectionUniqueCount(account)
	s.Points, _ = db.MudaeCollectionPoints(account)
	s.Highest, _ = db.MudaeHighestRarity(account)
	s.Achievements, _ = db.MudaeAchievementCount(account)
	return s
}

func (s mudaeBattleStats) highestLabel() string {
	if s.Highest < 0 {
		return "none"
	}
	return mudaeRarity(s.Highest).Name
}

// cmdMudaeBattle compares two collections.
func cmdMudaeBattle(client *Client, args []string) {
	if len(args) != 1 {
		client.SendServerMessage("Usage: /mudae battle <account>")
		return
	}
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	target, err := mudaeResolveAccount(args[0])
	if err != nil {
		client.SendServerMessage("No such account.")
		return
	}
	if strings.EqualFold(username, target) {
		client.SendServerMessage("[MUDAE] You cannot battle yourself.")
		return
	}
	a := mudaeStatsFor(username)
	b := mudaeStatsFor(target)
	winner := username
	if b.Points > a.Points || (b.Points == a.Points && b.Highest > a.Highest) {
		winner = target
	}
	client.SendServerMessage(fmt.Sprintf(
		"[MUDAE] Battle: %s vs %s\n  %s — %d points · %d unique · highest %s · %d achievements\n  %s — %d points · %d unique · highest %s · %d achievements\nWinner: %s",
		username, target,
		username, a.Points, a.Unique, a.highestLabel(), a.Achievements,
		target, b.Points, b.Unique, b.highestLabel(), b.Achievements,
		winner))
}

// mudaeShowcaseEntriesFor returns up to limit displayed showcase entries.
func mudaeShowcaseEntriesFor(account string, limit int) []db.MudaeCollectible {
	acct, err := db.MudaeGetAccount(account)
	if err != nil {
		return nil
	}
	var entries []db.MudaeCollectible
	if acct.ShowcaseMode == "auto" {
		entries, _ = db.MudaeRarestCollectibles(account, limit)
	} else if ids, err := db.MudaeShowcase(account); err == nil {
		for _, id := range ids {
			c, ok, err := db.MudaeCollectibleByID(id)
			if err == nil && ok && c.Owner == account && !c.Removed {
				entries = append(entries, c)
			}
			if len(entries) >= limit {
				break
			}
		}
	}
	if len(entries) > limit {
		entries = entries[:limit]
	}
	return entries
}

// cmdMudaeCompare compares two showcases.
func cmdMudaeCompare(client *Client, args []string) {
	if len(args) != 1 {
		client.SendServerMessage("Usage: /mudae compare <account>")
		return
	}
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	target, err := mudaeResolveAccount(args[0])
	if err != nil {
		client.SendServerMessage("No such account.")
		return
	}
	a := mudaeShowcaseEntriesFor(username, 3)
	b := mudaeShowcaseEntriesFor(target, 3)
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE] Showcase comparison: %s vs %s\n", username, target))
	sb.WriteString("  " + username + ":\n")
	if len(a) == 0 {
		sb.WriteString("    (empty)\n")
	} else {
		for i, c := range a {
			sb.WriteString(fmt.Sprintf("    %d. %s %s\n", i+1, mudaeRarity(c.RarityID).Name, c.CharacterName))
		}
	}
	sb.WriteString("  " + target + ":\n")
	if len(b) == 0 {
		sb.WriteString("    (empty)")
	} else {
		for i, c := range b {
			sb.WriteString(fmt.Sprintf("    %d. %s %s\n", i+1, mudaeRarity(c.RarityID).Name, c.CharacterName))
		}
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}

// cmdMudaeVote votes for a character.
func cmdMudaeVote(client *Client, args []string) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if len(args) == 0 {
		client.SendServerMessage("Usage: /mudae vote <character>")
		return
	}
	name := strings.Join(args, " ")
	char, found := mudaeFindCharacter(name)
	if !found {
		client.SendServerMessage(fmt.Sprintf("[MUDAE] No single character matched %q.", name))
		return
	}
	if err := db.MudaeVote(username, char.ID, time.Now().Unix()); err != nil {
		client.SendServerMessage("[MUDAE] Could not record that vote.")
		return
	}
	total, _ := db.MudaeVotesFor(char.ID)
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Voted for %s — %d vote(s).", char.Name, total))
}

// cmdMudaePopularity shows the most-voted characters.
func cmdMudaePopularity(client *Client) {
	entries, err := db.MudaePopularity(10)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read popularity.")
		return
	}
	if len(entries) == 0 {
		client.SendServerMessage("[MUDAE] No votes yet. Use /mudae vote <character>.")
		return
	}
	var sb strings.Builder
	sb.WriteString("[MUDAE] Character popularity:\n")
	for i, e := range entries {
		sb.WriteString(fmt.Sprintf("  %d. %s — %d vote(s)\n", i+1,
			mudaeCharLabel(e.CharacterName, e.CharacterStatus), e.Votes))
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}

// cmdMudaeLevel views or upgrades a collectible's cosmetic level.
func cmdMudaeLevel(client *Client, args []string) {
	if len(args) == 0 || len(args) > 2 {
		client.SendServerMessage("Usage: /mudae level <collectible_id> [upgrade]")
		return
	}
	id, ok := mudaeParseCollectibleID(args[0])
	if !ok {
		client.SendServerMessage("Invalid collectible ID.")
		return
	}
	c, found, err := db.MudaeCollectibleByID(id)
	if err != nil || !found {
		client.SendServerMessage("[MUDAE] Collectible not found.")
		return
	}
	level, xp, err := db.MudaeLevel(id)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read that level.")
		return
	}
	if len(args) == 1 {
		client.SendServerMessage(fmt.Sprintf("[MUDAE] #%d %s %s — level %d (%d XP), owned by %s.",
			id, mudaeRarity(c.RarityID).Name, c.CharacterName, level, xp, c.Owner))
		return
	}
	if !strings.EqualFold(args[1], "upgrade") {
		client.SendServerMessage("Usage: /mudae level <collectible_id> [upgrade]")
		return
	}
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if !strings.EqualFold(c.Owner, username) {
		client.SendServerMessage("[MUDAE] You do not own that collectible.")
		return
	}
	base := int64(500)
	if cfg := mudaeCfg(); cfg != nil && cfg.LevelUpgradeBaseCost > 0 {
		base = cfg.LevelUpgradeBaseCost
	}
	cost := base * int64(level)
	if cost <= 0 || cost > 10_000_000 {
		client.SendServerMessage("[MUDAE] That level cost is out of range.")
		return
	}
	newLevel, err := db.MudaeUpgradeLevel(username, client.Ipid(), id, cost, time.Now().Unix())
	if err != nil {
		if err == db.ErrMudaeInsufficientPebbles {
			client.SendServerMessage(fmt.Sprintf("[MUDAE] You need %d Pebbles for that level.", cost))
			return
		}
		client.SendServerMessage("[MUDAE] Could not upgrade that level: " + err.Error())
		return
	}
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Collectible #%d is now level %d for %d Pebbles.", id, newLevel, cost))
}
