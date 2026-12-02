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

// mudaeShowcaseCapacity returns the account's permanent showcase capacity.
func mudaeShowcaseCapacity(username string) (int, error) {
	account, err := db.MudaeEnsureAccount(username, mudaeBaseShowcaseSlots(), time.Now().Unix())
	if err != nil {
		return 0, err
	}
	if account.ShowcaseSlots < 1 {
		return mudaeBaseShowcaseSlots(), nil
	}
	return account.ShowcaseSlots, nil
}

// mudaeShowcaseRender renders a set of collectibles as a showcase.
func mudaeShowcaseRender(account, mode string, entries []db.MudaeCollectible) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE] %s's showcase (%s)\n", account, mode))
	if len(entries) == 0 {
		sb.WriteString("  (empty)")
		return sb.String()
	}
	for _, c := range entries {
		line := mudaeCollectibleLine(c)
		prefix := fmt.Sprintf("#%d ", c.ID)
		line = strings.TrimPrefix(line, prefix)
		sb.WriteString(fmt.Sprintf("  %d. %s\n", c.ID, line))
	}
	return strings.TrimRight(sb.String(), "\n")
}

// mudaeShowcaseView loads and renders a showcase for an account.
func mudaeShowcaseView(client *Client, account string) {
	user, err := db.MudaeEnsureAccount(account, mudaeBaseShowcaseSlots(), time.Now().Unix())
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read that showcase.")
		return
	}
	mode := user.ShowcaseMode
	if mode != "auto" {
		mode = "manual"
	}
	if mode == "auto" {
		entries, err := db.MudaeRarestCollectibles(account, user.ShowcaseSlots)
		if err != nil {
			client.SendServerMessage("[MUDAE] Could not read that showcase.")
			return
		}
		client.SendServerMessage(mudaeShowcaseRender(account, "automatic — rarest", entries))
		return
	}
	ids, err := db.MudaeShowcase(account)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read that showcase.")
		return
	}
	entries := make([]db.MudaeCollectible, 0, len(ids))
	for _, id := range ids {
		c, ok, err := db.MudaeCollectibleByID(id)
		if err != nil || !ok || c.Owner != account || c.Removed {
			continue
		}
		entries = append(entries, c)
	}
	client.SendServerMessage(mudaeShowcaseRender(account, "manual", entries))
}

// cmdMudaeShowcase handles /mudae showcase and all editing subcommands.
func cmdMudaeShowcase(client *Client, args []string) {
	if !mudaeOn() {
		client.SendServerMessage("MUDAE is not enabled on this server.")
		return
	}
	if len(args) == 0 {
		account := mudaeAccountName(client)
		if account == "" {
			client.SendServerMessage("Usage: /mudae showcase <account>")
			return
		}
		mudaeShowcaseView(client, account)
		return
	}
	sub := strings.ToLower(args[0])
	rest := args[1:]
	switch sub {
	case "build":
		cmdMudaeShowcaseBuild(client)
	case "add":
		cmdMudaeShowcaseAdd(client, rest)
	case "remove":
		cmdMudaeShowcaseRemove(client, rest)
	case "clear":
		cmdMudaeShowcaseClear(client)
	case "move":
		cmdMudaeShowcaseMove(client, rest)
	case "preview":
		cmdMudaeShowcasePreview(client)
	case "save":
		cmdMudaeShowcaseSave(client)
	case "auto":
		cmdMudaeShowcaseMode(client, "auto")
	case "manual":
		cmdMudaeShowcaseMode(client, "manual")
	case "slots":
		cmdMudaeShowcaseSlots(client)
	default:
		account := strings.TrimSpace(args[0])
		if resolved, err := mudaeResolveAccount(account); err == nil {
			account = resolved
		} else {
			client.SendServerMessage("No such account. Usage: /mudae showcase [account]")
			return
		}
		mudaeShowcaseView(client, account)
	}
}

func mudaeParseCollectibleID(raw string) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func mudaeDraftIDs(username string) ([]int64, error) {
	return db.MudaeShowcaseDraft(username)
}

// cmdMudaeShowcaseBuild enters build mode by copying the saved showcase into
// the draft. The saved showcase is untouched until /showcase save.
func cmdMudaeShowcaseBuild(client *Client) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	ids, err := db.MudaeShowcase(username)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not start build mode.")
		return
	}
	capacity, err := mudaeShowcaseCapacity(username)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read your showcase capacity.")
		return
	}
	if err := db.MudaeShowcaseDraftSet(username, ids, capacity); err != nil {
		client.SendServerMessage("[MUDAE] Could not start build mode.")
		return
	}
	client.SendServerMessage(fmt.Sprintf(
		"[MUDAE] Showcase build mode started with %d entr(y/ies). Use /mudae showcase add <id>, remove <id>, move <id> <position>, preview, then save.",
		len(ids)))
}

// cmdMudaeShowcaseAdd adds an owned collectible to the draft.
func cmdMudaeShowcaseAdd(client *Client, args []string) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if len(args) != 1 {
		client.SendServerMessage("Usage: /mudae showcase add <collectible_id>")
		return
	}
	id, ok := mudaeParseCollectibleID(args[0])
	if !ok {
		client.SendServerMessage("Invalid collectible ID.")
		return
	}
	capacity, err := mudaeShowcaseCapacity(username)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read your showcase capacity.")
		return
	}
	ids, err := mudaeDraftIDs(username)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read the showcase draft.")
		return
	}
	if len(ids) >= capacity {
		client.SendServerMessage(fmt.Sprintf("[MUDAE] Your showcase is full (%d slots). Use /mudae buy showcase to expand it.", capacity))
		return
	}
	for _, existing := range ids {
		if existing == id {
			client.SendServerMessage("[MUDAE] That collectible is already in the showcase.")
			return
		}
	}
	ids = append(ids, id)
	if err := db.MudaeShowcaseDraftSet(username, ids, capacity); err != nil {
		client.SendServerMessage("[MUDAE] Could not add that collectible: " + err.Error())
		return
	}
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Added #%d to the showcase draft (%d/%d).", id, len(ids), capacity))
}

// cmdMudaeShowcaseRemove removes a collectible from the draft.
func cmdMudaeShowcaseRemove(client *Client, args []string) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if len(args) != 1 {
		client.SendServerMessage("Usage: /mudae showcase remove <collectible_id>")
		return
	}
	id, ok := mudaeParseCollectibleID(args[0])
	if !ok {
		client.SendServerMessage("Invalid collectible ID.")
		return
	}
	capacity, err := mudaeShowcaseCapacity(username)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read your showcase capacity.")
		return
	}
	ids, err := mudaeDraftIDs(username)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read the showcase draft.")
		return
	}
	filtered := make([]int64, 0, len(ids))
	found := false
	for _, existing := range ids {
		if existing == id {
			found = true
			continue
		}
		filtered = append(filtered, existing)
	}
	if !found {
		client.SendServerMessage("[MUDAE] That collectible is not in the showcase draft.")
		return
	}
	if err := db.MudaeShowcaseDraftSet(username, filtered, capacity); err != nil {
		client.SendServerMessage("[MUDAE] Could not remove that collectible.")
		return
	}
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Removed #%d from the showcase draft.", id))
}

// cmdMudaeShowcaseClear empties the draft.
func cmdMudaeShowcaseClear(client *Client) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	capacity, err := mudaeShowcaseCapacity(username)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read your showcase capacity.")
		return
	}
	if err := db.MudaeShowcaseDraftSet(username, nil, capacity); err != nil {
		client.SendServerMessage("[MUDAE] Could not clear the showcase draft.")
		return
	}
	client.SendServerMessage("[MUDAE] Showcase draft cleared. Use /mudae showcase save to apply it.")
}

// cmdMudaeShowcaseMove reorders an entry in the draft.
func cmdMudaeShowcaseMove(client *Client, args []string) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if len(args) != 2 {
		client.SendServerMessage("Usage: /mudae showcase move <collectible_id> <position>")
		return
	}
	id, ok := mudaeParseCollectibleID(args[0])
	if !ok {
		client.SendServerMessage("Invalid collectible ID.")
		return
	}
	position, err := strconv.Atoi(args[1])
	if err != nil || position < 1 {
		client.SendServerMessage("Invalid position.")
		return
	}
	capacity, err := mudaeShowcaseCapacity(username)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read your showcase capacity.")
		return
	}
	ids, err := mudaeDraftIDs(username)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read the showcase draft.")
		return
	}
	from := -1
	for i, existing := range ids {
		if existing == id {
			from = i
			break
		}
	}
	if from < 0 {
		client.SendServerMessage("[MUDAE] That collectible is not in the showcase draft.")
		return
	}
	if position > len(ids) {
		position = len(ids)
	}
	remaining := make([]int64, 0, len(ids))
	remaining = append(remaining, ids[:from]...)
	remaining = append(remaining, ids[from+1:]...)
	insert := position - 1
	if insert > len(remaining) {
		insert = len(remaining)
	}
	remaining = append(remaining, 0)
	copy(remaining[insert+1:], remaining[insert:])
	remaining[insert] = id
	if err := db.MudaeShowcaseDraftSet(username, remaining, capacity); err != nil {
		client.SendServerMessage("[MUDAE] Could not reorder the showcase draft.")
		return
	}
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Moved #%d to position %d.", id, position))
}

// cmdMudaeShowcasePreview renders the draft without saving it.
func cmdMudaeShowcasePreview(client *Client) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	ids, err := mudaeDraftIDs(username)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read the showcase draft.")
		return
	}
	entries := make([]db.MudaeCollectible, 0, len(ids))
	for _, id := range ids {
		c, ok, err := db.MudaeCollectibleByID(id)
		if err != nil || !ok || c.Owner != username || c.Removed {
			continue
		}
		entries = append(entries, c)
	}
	client.SendServerMessage(mudaeShowcaseRender(username, "draft preview", entries))
}

// cmdMudaeShowcaseSave copies the draft into the live showcase.
func cmdMudaeShowcaseSave(client *Client) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	capacity, err := mudaeShowcaseCapacity(username)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read your showcase capacity.")
		return
	}
	if err := db.MudaeShowcaseSave(username, capacity); err != nil {
		client.SendServerMessage("[MUDAE] Could not save the showcase: " + err.Error())
		return
	}
	if err := db.MudaeSetShowcaseMode(username, "manual"); err != nil {
		client.SendServerMessage("[MUDAE] Showcase saved, but the display mode could not be set.")
		return
	}
	client.SendServerMessage("[MUDAE] Showcase saved.")
}

// cmdMudaeShowcaseMode switches between automatic and manual display.
func cmdMudaeShowcaseMode(client *Client, mode string) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if _, err := db.MudaeEnsureAccount(username, mudaeBaseShowcaseSlots(), time.Now().Unix()); err != nil {
		client.SendServerMessage("[MUDAE] Could not update your showcase.")
		return
	}
	if err := db.MudaeSetShowcaseMode(username, mode); err != nil {
		client.SendServerMessage("[MUDAE] Could not update your showcase.")
		return
	}
	if mode == "auto" {
		client.SendServerMessage("[MUDAE] Showcase switched to automatic — your rarest collectibles are displayed.")
	} else {
		client.SendServerMessage("[MUDAE] Showcase switched to manual — use /mudae showcase build to edit it.")
	}
}

// cmdMudaeShowcaseSlots shows current capacity and the next upgrade.
func cmdMudaeShowcaseSlots(client *Client) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	capacity, err := mudaeShowcaseCapacity(username)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read your showcase capacity.")
		return
	}
	if next, cost, ok := mudaeNextShowcaseUpgrade(capacity); ok {
		client.SendServerMessage(fmt.Sprintf(
			"[MUDAE] Showcase capacity: %d slots. Next: %d slots for %d Pebbles. Use /mudae buy showcase.",
			capacity, next, cost))
		return
	}
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Showcase capacity: %d slots — maximum reached.", capacity))
}

// mudaeNextShowcaseUpgrade returns the next capacity and cost after current.
func mudaeNextShowcaseUpgrade(current int) (int, int64, bool) {
	cfg := mudaeCfg()
	if cfg == nil {
		return 0, 0, false
	}
	caps := cfg.ShowcaseCapacities
	costs := cfg.ShowcaseUpgradeCosts
	if len(caps) != len(costs)+1 {
		return 0, 0, false
	}
	for i := 0; i < len(costs); i++ {
		if current < caps[i+1] {
			return caps[i+1], costs[i], true
		}
	}
	return 0, 0, false
}

// cmdMudaeShopShowcase lists the permanent showcase upgrades.
func cmdMudaeShopShowcase(client *Client) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	capacity, err := mudaeShowcaseCapacity(username)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read your showcase capacity.")
		return
	}
	cfg := mudaeCfg()
	if cfg == nil || len(cfg.ShowcaseCapacities) != len(cfg.ShowcaseUpgradeCosts)+1 {
		client.SendServerMessage("[MUDAE] Showcase upgrades are not configured.")
		return
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE] Showcase upgrades — you have %d slots\n", capacity))
	for i := 0; i < len(cfg.ShowcaseUpgradeCosts); i++ {
		sb.WriteString(fmt.Sprintf("  %d slots — %d Pebbles\n", cfg.ShowcaseCapacities[i+1], cfg.ShowcaseUpgradeCosts[i]))
	}
	sb.WriteString("Use /mudae buy showcase to purchase the next upgrade.")
	client.SendServerMessage(sb.String())
}

// cmdMudaeBuyShowcase purchases the next permanent showcase expansion.
func cmdMudaeBuyShowcase(client *Client) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if _, ok := mudaeRequireEligible(client); !ok {
		return
	}
	capacity, err := mudaeShowcaseCapacity(username)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read your showcase capacity.")
		return
	}
	next, cost, ok := mudaeNextShowcaseUpgrade(capacity)
	if !ok {
		client.SendServerMessage("[MUDAE] Your showcase is already at maximum capacity.")
		return
	}
	err = db.MudaePurchaseShowcaseUpgrade(username, client.Ipid(), capacity, next, cost, time.Now().Unix())
	if err != nil {
		if err == db.ErrMudaeInsufficientPebbles {
			client.SendServerMessage(fmt.Sprintf("[MUDAE] You need %d Pebbles for that upgrade.", cost))
			return
		}
		client.SendServerMessage("[MUDAE] Could not purchase that upgrade. Please try again.")
		return
	}
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Showcase expanded to %d slots for %d Pebbles.", next, cost))
}
