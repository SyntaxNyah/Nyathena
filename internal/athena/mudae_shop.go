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
	"time"

	"github.com/MangosArentLiterature/Athena/internal/db"
)

type mudaeShopItem struct {
	ID       string
	Name     string
	Category string
	Price    int64
	Desc     string
	TitleID  string // non-empty for title unlocks
}

var mudaeShopItems = []mudaeShopItem{
	{"title_collector", "Collector", "titles", 500, "A modest title for a growing collection.", "Collector"},
	{"title_archivist", "Archivist", "titles", 1500, "For players who catalogue everything.", "Archivist"},
	{"title_legend", "Living Legend", "titles", 5000, "A title that says you have been here.", "Living Legend"},
	{"badge_star", "Star Badge", "badges", 750, "A star badge shown on your MUDAE profile.", ""},
	{"badge_crown", "Crown Badge", "badges", 2500, "A crown badge for the serious collector.", ""},
	{"banner_courtroom", "Courtroom Banner", "banners", 1000, "A courtroom-themed profile banner.", ""},
	{"banner_midnight", "Midnight Banner", "banners", 2000, "A dark, quiet banner for your profile.", ""},
	{"theme_noir", "Noir Theme", "themes", 1500, "A monochrome profile theme.", ""},
	{"theme_gold", "Gold Theme", "themes", 3000, "A gold-trimmed profile theme.", ""},
	{"effect_sparkle", "Sparkle Effect", "effects", 1250, "A cosmetic sparkle shown beside your showcase.", ""},
	{"animation_trade", "Trade Animation", "effects", 800, "A cosmetic flourish on trade announcements.", ""},
	{"title_omniversal", "Omniversal", "titles", 10000, "The loudest title in the collection game.", "Omniversal"},
}

var mudaeShopIndex map[string]mudaeShopItem

func init() {
	mudaeShopIndex = make(map[string]mudaeShopItem, len(mudaeShopItems))
	for _, it := range mudaeShopItems {
		mudaeShopIndex[it.ID] = it
	}
}

func mudaeShopItemByQuery(query string) (mudaeShopItem, bool) {
	q := strings.ToLower(strings.TrimSpace(query))
	if it, ok := mudaeShopIndex[q]; ok {
		return it, true
	}
	q = strings.ReplaceAll(q, " ", "_")
	if it, ok := mudaeShopIndex[q]; ok {
		return it, true
	}
	for _, it := range mudaeShopItems {
		if strings.EqualFold(it.Name, strings.TrimSpace(query)) {
			return it, true
		}
	}
	return mudaeShopItem{}, false
}

// mudaePaidPullShopItem returns the configurable paid-pull item when paid
// pulls are enabled. It is a consumable action, not a permanent unlock, so it
// is deliberately kept out of the static cosmetic index.
func mudaePaidPullShopItem() (mudaeShopItem, bool) {
	cost := mudaePaidRollCost()
	if cost <= 0 {
		return mudaeShopItem{}, false
	}
	return mudaeShopItem{
		ID:       "waifu_pull",
		Name:     "Waifu Pull",
		Category: "pulls",
		Price:    cost,
		Desc:     "One immediate pull. Bypasses, but does not reset, the free roll cooldown.",
	}, true
}

func mudaeIsPaidPullQuery(query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	q = strings.ReplaceAll(q, " ", "_")
	switch q {
	case "waifu_pull", "mudae_pull", "paid_pull", "extra_pull", "pull":
		return true
	}
	return false
}

// cmdMudaeShop handles /mudae shop [category|showcase].
func cmdMudaeShop(client *Client, args []string) {
	if len(args) > 0 && strings.EqualFold(args[0], "showcase") {
		cmdMudaeShopShowcase(client)
		return
	}
	category := ""
	if len(args) > 0 {
		category = strings.ToLower(args[0])
	}
	if category == "pull" || category == "waifu" || category == "rolls" {
		category = "pulls"
	}
	items := append([]mudaeShopItem(nil), mudaeShopItems...)
	if pull, ok := mudaePaidPullShopItem(); ok {
		items = append(items, pull)
	}
	var sb strings.Builder
	sb.WriteString("[MUDAE] Shop — cosmetic items, permanent unlocks and paid pulls\n")
	count := 0
	for _, it := range items {
		if category != "" && it.Category != category {
			continue
		}
		count++
		sb.WriteString(fmt.Sprintf("  %-22s %-8s %6d Pebbles — %s\n", it.ID, it.Category, it.Price, it.Desc))
	}
	if count == 0 {
		sb.WriteString("  (no items in that category)")
	}
	sb.WriteString("Showcase upgrades: /mudae shop showcase\nPurchase: /mudae buy <item_id>")
	client.SendServerMessage(sb.String())
}

// cmdMudaeBuy handles /mudae buy <item_id|showcase>.
func cmdMudaeBuy(client *Client, args []string) {
	if len(args) == 0 {
		client.SendServerMessage("Usage: /mudae buy <item_id|showcase>")
		return
	}
	if strings.EqualFold(args[0], "showcase") {
		cmdMudaeBuyShowcase(client)
		return
	}
	// A numeric argument is an auction-house listing ID; cosmetic items use
	// their textual IDs. This keeps /mudae buy usable for both surfaces.
	if len(args) == 1 {
		if id, err := strconv.ParseInt(args[0], 10, 64); err == nil && id > 0 {
			cmdMudaeBuyListing(client, id)
			return
		}
	}
	if mudaeIsPaidPullQuery(strings.Join(args, " ")) {
		cmdMudaeRoll(client, []string{"paid"})
		return
	}
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if _, ok := mudaeRequireEligible(client); !ok {
		return
	}
	query := strings.Join(args, " ")
	item, found := mudaeShopItemByQuery(query)
	if !found {
		client.SendServerMessage(fmt.Sprintf("[MUDAE] No shop item matched %q. Use /mudae shop.", query))
		return
	}
	if db.MudaeHasCosmetic(username, item.ID) {
		client.SendServerMessage("[MUDAE] You already own that item.")
		return
	}
	err := db.MudaePurchaseCosmetic(username, client.Ipid(), item.ID, item.Price, time.Now().Unix())
	if err != nil {
		if err == db.ErrMudaeInsufficientPebbles {
			client.SendServerMessage(fmt.Sprintf("[MUDAE] You need %d Pebbles for %s.", item.Price, item.Name))
			return
		}
		if err == db.ErrMudaeAlreadyOwned {
			client.SendServerMessage("[MUDAE] You already own that item.")
			return
		}
		client.SendServerMessage("[MUDAE] Could not complete that purchase.")
		return
	}
	if item.TitleID != "" {
		if err := db.MudaeGrantTitle(username, item.TitleID, time.Now().Unix()); err == nil {
			client.SendServerMessage(fmt.Sprintf("[MUDAE] Purchased %s for %d Pebbles. Use /mudae title %s to equip it.",
				item.Name, item.Price, item.TitleID))
			return
		}
	}
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Purchased %s for %d Pebbles.", item.Name, item.Price))
}

// cmdMudaeTitles lists the player's unlocked titles and their equipped one.
func cmdMudaeTitles(client *Client) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	titles, err := db.MudaeTitles(username)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read your titles.")
		return
	}
	if len(titles) == 0 {
		client.SendServerMessage("[MUDAE] You have no titles. Titles are sold in /mudae shop titles and awarded by achievements.")
		return
	}
	var lines []string
	for _, t := range titles {
		mark := ""
		if t.Equipped {
			mark = " (equipped)"
		}
		lines = append(lines, fmt.Sprintf("  %s%s", t.ID, mark))
	}
	client.SendServerMessage("[MUDAE] Titles:\n" + strings.Join(lines, "\n") + "\nEquip: /mudae title <title_id>")
}

// cmdMudaeTitle equips an unlocked title.
func cmdMudaeTitle(client *Client, args []string) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if len(args) != 1 {
		client.SendServerMessage("Usage: /mudae title <title_id>")
		return
	}
	titleID := strings.TrimSpace(args[0])
	if err := db.MudaeEquipTitle(username, titleID); err != nil {
		client.SendServerMessage("[MUDAE] Could not equip that title.")
		return
	}
	equipped, _ := db.MudaeEquippedTitle(username)
	if !strings.EqualFold(equipped, titleID) {
		client.SendServerMessage("[MUDAE] You have not unlocked that title.")
		return
	}
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Equipped title: %s.", titleID))
}
