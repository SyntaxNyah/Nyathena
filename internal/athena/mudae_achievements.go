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

type mudaeAchievementDef struct {
	ID      string
	Name    string
	Desc    string
	Reward  int64
	TitleID string
}

var mudaeAchievements = []mudaeAchievementDef{
	{"first_love", "First Love", "Obtain your first character.", 50, "First Love"},
	{"collector", "Collector", "Own 10 collectibles.", 100, ""},
	{"hoarder", "Hoarder", "Own 50 collectibles.", 250, ""},
	{"archivist", "Archivist", "Own 100 collectibles.", 500, "Archivist"},
	{"obsessive", "Obsessive Collector", "Own 250 collectibles.", 1000, ""},
	{"walking_database", "Walking Database", "Own 500 collectibles.", 2000, ""},
	{"living_encyclopedia", "Living Encyclopedia", "Own 1,000 collectibles.", 4000, ""},
	{"rarity_hunter", "Rarity Hunter", "Obtain an Epic.", 150, ""},
	{"golden_touch", "Golden Touch", "Obtain a Gold.", 300, "Golden Touch"},
	{"diamond_hands", "Diamond Hands", "Obtain a Diamond.", 1000, "Diamond Hands"},
	{"blessed", "Blessed", "Obtain a Divine.", 2500, "Blessed"},
	{"beyond_reality", "Beyond Reality", "Obtain an Omniversal.", 10000, "Beyond Reality"},
	{"trader", "Trader", "Complete 10 trades.", 200, "Trader"},
	{"merchant", "Merchant", "Complete 100 trades.", 2000, "Merchant"},
	{"completionist", "Completionist", "Complete a franchise collection.", 1500, "Completionist"},
	{"jackpot", "Jackpot", "Obtain a Legendary.", 500, ""},
	{"unbelievable", "Unbelievable", "Obtain a Transcendent.", 5000, "Unbelievable"},
	{"last_of_kind", "Last of Its Kind", "Obtain a variation with only one lifetime copy.", 750, "Last of Its Kind"},
}

var mudaeAchievementIndex map[string]mudaeAchievementDef

func init() {
	mudaeAchievementIndex = make(map[string]mudaeAchievementDef, len(mudaeAchievements))
	for _, a := range mudaeAchievements {
		mudaeAchievementIndex[a.ID] = a
	}
}

// mudaeGrantAchievement unlocks an achievement once. Duplicate calls do nothing
// and never pay a second reward.
func mudaeGrantAchievement(username, achievementID string) {
	def, ok := mudaeAchievementIndex[achievementID]
	if !ok || username == "" {
		return
	}
	reward := int64(0)
	if cfg := mudaeCfg(); cfg != nil && cfg.AchievementRewardsEnabled {
		reward = def.Reward
	}
	unlocked, balance, err := db.MudaeUnlockAchievementReward(
		username, achievementID, mudaeAccountIPID(username), reward, time.Now().Unix())
	if err != nil || !unlocked {
		return
	}
	if def.TitleID != "" {
		db.MudaeGrantTitle(username, def.TitleID, time.Now().Unix()) //nolint:errcheck
	}
	msg := fmt.Sprintf("[MUDAE] Achievement unlocked: %s — %s", def.Name, def.Desc)
	if reward > 0 {
		msg += fmt.Sprintf(" (+%d Pebbles, balance %d)", reward, balance)
	}
	mudaeNotifyAccount(username, msg)
}

// mudaeEvaluateAchievementsAccount re-checks the account's current collection.
// It runs only after a successful state-changing action, using a handful of
// indexed aggregate queries.
func mudaeEvaluateAchievementsAccount(username string, rarityID int, maxSupply int64, reason string) {
	if username == "" || !mudaeOn() {
		return
	}
	total, err := db.MudaeCollectionCount(username)
	if err == nil {
		if total >= 1 {
			mudaeGrantAchievement(username, "first_love")
		}
		switch {
		case total >= 1000:
			mudaeGrantAchievement(username, "living_encyclopedia")
			fallthrough
		case total >= 500:
			mudaeGrantAchievement(username, "walking_database")
			fallthrough
		case total >= 250:
			mudaeGrantAchievement(username, "obsessive")
			fallthrough
		case total >= 100:
			mudaeGrantAchievement(username, "archivist")
			fallthrough
		case total >= 50:
			mudaeGrantAchievement(username, "hoarder")
			fallthrough
		case total >= 10:
			mudaeGrantAchievement(username, "collector")
		}
	}
	switch {
	case rarityID >= 17:
		mudaeGrantAchievement(username, "beyond_reality")
	case rarityID >= 15:
		mudaeGrantAchievement(username, "unbelievable")
	case rarityID >= 14:
		mudaeGrantAchievement(username, "blessed")
	case rarityID >= 12:
		mudaeGrantAchievement(username, "diamond_hands")
	case rarityID >= 9:
		mudaeGrantAchievement(username, "jackpot")
	case rarityID >= 8:
		mudaeGrantAchievement(username, "golden_touch")
	case rarityID >= 5:
		mudaeGrantAchievement(username, "rarity_hunter")
	}
	if maxSupply == 1 && rarityID >= 0 {
		mudaeGrantAchievement(username, "last_of_kind")
	}
	if reason == "trade" {
		if n, err := db.MudaeCompletedTradeCount(username); err == nil {
			if n >= 100 {
				mudaeGrantAchievement(username, "merchant")
			}
			if n >= 10 {
				mudaeGrantAchievement(username, "trader")
			}
		}
	}
	if reason == "roll" || reason == "trade" || reason == "completion" {
		if franchises, err := db.MudaeCompletedFranchises(username); err == nil && len(franchises) > 0 {
			mudaeGrantAchievement(username, "completionist")
		}
	}
}

// cmdMudaeAchievements shows a player's achievement progress.
func cmdMudaeAchievements(client *Client, args []string) {
	account := ""
	if len(args) > 0 {
		account = strings.TrimSpace(args[0])
	}
	if account == "" {
		account = mudaeAccountName(client)
		if account == "" {
			client.SendServerMessage("Usage: /mudae achievements <account>")
			return
		}
	} else if resolved, err := mudaeResolveAccount(account); err == nil {
		account = resolved
	} else {
		client.SendServerMessage("No such account.")
		return
	}
	unlocked, err := db.MudaeAchievements(account)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read achievements.")
		return
	}
	unlockedSet := make(map[string]struct{}, len(unlocked))
	for _, id := range unlocked {
		unlockedSet[id] = struct{}{}
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE] %s's achievements — %d/%d\n", account, len(unlocked), len(mudaeAchievements)))
	for _, a := range mudaeAchievements {
		mark := "☐"
		if _, ok := unlockedSet[a.ID]; ok {
			mark = "☑"
		}
		sb.WriteString(fmt.Sprintf("  %s %s — %s\n", mark, a.Name, a.Desc))
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}
