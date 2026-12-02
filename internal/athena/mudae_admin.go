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
	"github.com/MangosArentLiterature/Athena/internal/permissions"
)

// cmdMudaeAdmin is the permission-gated administrative surface. Every
// successful action is written to MUDAE_ADMIN_LOG with the actor and timestamp.
func cmdMudaeAdmin(client *Client, args []string) {
	if mudaeAccountName(client) == "" {
		client.SendServerMessage(mudaeLoginRequiredMessage())
		return
	}
	if !permissions.HasPermission(client.Perms(), permissions.PermissionField["ADMIN"]) {
		client.SendServerMessage("You do not have permission to use MUDAE admin commands.")
		return
	}
	if len(args) == 0 {
		client.SendServerMessage("Usage: /mudae admin <give|remove|currency|cooldown|inspect|supply|archive|reactivate|rarity|history|event|sync> ...")
		return
	}
	sub := strings.ToLower(args[0])
	rest := args[1:]
	actor := client.ModName()
	now := time.Now().Unix()
	switch sub {
	case "give":
		mudaeAdminGive(client, actor, rest, now)
	case "remove":
		mudaeAdminRemove(client, actor, rest, now)
	case "currency":
		mudaeAdminCurrency(client, actor, rest, now)
	case "cooldown":
		mudaeAdminCooldown(client, rest)
	case "inspect":
		mudaeAdminInspect(client, rest)
	case "supply":
		mudaeAdminSupply(client, actor, rest, now)
	case "archive":
		mudaeAdminStatus(client, actor, rest, db.MudaeStatusUnobtainable, now)
	case "reactivate":
		mudaeAdminStatus(client, actor, rest, db.MudaeStatusActive, now)
	case "rarity":
		cmdMudaeRarity(client, rest)
	case "history":
		mudaeAdminHistory(client, rest)
	case "event":
		cmdMudaeAdminEvent(client, actor, rest, now)
	case "franchises":
		cmdMudaeAdminFranchises(client, rest)
	case "sync":
		cmdMudaeAdminSync(client, rest)
	case "help":
		client.SendServerMessage("MUDAE admin commands:\n" +
			"  give <account> <character> <rarity> [--exception]\n" +
			"  remove <account> <collectible_id>\n" +
			"  currency <account> <amount>\n" +
			"  cooldown <account> [reset]\n" +
			"  inspect <account>\n" +
			"  supply <character> <rarity> <amount> [--reopen]\n" +
			"  archive <character> · reactivate <character>\n" +
			"  rarity [character] [rarity]\n" +
			"  history <account> [page]\n" +
			"  event <list|add|stop>\n" +
			"  sync [status|force]")
	default:
		client.SendServerMessage("Unknown MUDAE admin subcommand. Use /mudae admin help.")
	}
}

func mudaeAdminGive(client *Client, actor string, args []string, now int64) {
	if len(args) < 3 {
		client.SendServerMessage("Usage: /mudae admin give <account> <character> <rarity> [--exception]")
		return
	}
	exception := false
	filtered := make([]string, 0, len(args))
	for _, a := range args {
		if strings.EqualFold(a, "--exception") {
			exception = true
			continue
		}
		filtered = append(filtered, a)
	}
	if len(filtered) < 3 {
		client.SendServerMessage("Usage: /mudae admin give <account> <character> <rarity> [--exception]")
		return
	}
	account, err := mudaeResolveAccount(filtered[0])
	if err != nil {
		client.SendServerMessage("No such account.")
		return
	}
	rarity, ok := mudaeRarityByKey(filtered[len(filtered)-1])
	if !ok {
		client.SendServerMessage("Unknown rarity.")
		return
	}
	name := strings.Join(filtered[1:len(filtered)-1], " ")
	char, found := mudaeFindCharacter(name)
	if !found {
		client.SendServerMessage(fmt.Sprintf("No single character matched %q.", name))
		return
	}
	consumed := !exception
	issuance := "admin"
	if exception {
		issuance = "admin_exception"
	}
	cfg := mudaeCfg()
	firstEdition := cfg == nil || cfg.FirstEditionEnabled
	id, err := db.MudaeAdminGrant(account, char.ID, rarity.ID,
		mudaeSupplyForRarity(rarity.ID), mudaePointsForRarity(rarity.ID),
		firstEdition, issuance, consumed, now)
	if err != nil {
		client.SendServerMessage("[MUDAE] Grant failed: " + err.Error())
		return
	}
	db.MudaeLogAdmin(actor, "give", account,
		fmt.Sprintf("char=%d rarity=%d collectible=%d exception=%t", char.ID, rarity.ID, id, exception), now) //nolint:errcheck
	mudaeNotifyAccount(account, fmt.Sprintf("[MUDAE] An administrator granted you %s %s (#%d).",
		rarity.Name, char.Name, id))
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Granted %s %s (#%d) to %s (supply consumed: %t).",
		rarity.Name, char.Name, id, account, consumed))
}

func mudaeAdminRemove(client *Client, actor string, args []string, now int64) {
	if len(args) != 2 {
		client.SendServerMessage("Usage: /mudae admin remove <account> <collectible_id>")
		return
	}
	account, err := mudaeResolveAccount(args[0])
	if err != nil {
		client.SendServerMessage("No such account.")
		return
	}
	id, ok := mudaeParseCollectibleID(args[1])
	if !ok {
		client.SendServerMessage("Invalid collectible ID.")
		return
	}
	c, found, err := db.MudaeCollectibleByID(id)
	if err != nil || !found {
		client.SendServerMessage("Collectible not found.")
		return
	}
	if !strings.EqualFold(c.Owner, account) {
		client.SendServerMessage("That collectible is not owned by that account.")
		return
	}
	info, err := db.MudaeAdminRemove(id, actor, now)
	if err != nil {
		client.SendServerMessage("[MUDAE] Remove failed: " + err.Error())
		return
	}
	db.MudaeLogAdmin(actor, "remove", account, fmt.Sprintf("collectible=%d %s", id, info), now) //nolint:errcheck
	mudaeNotifyAccount(account, fmt.Sprintf("[MUDAE] An administrator removed collectible #%d from your collection.", id))
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Removed collectible #%d (%s). Lifetime issuance was not restored.", id, info))
}

func mudaeAdminCurrency(client *Client, actor string, args []string, now int64) {
	if len(args) != 2 {
		client.SendServerMessage("Usage: /mudae admin currency <account> <amount>")
		return
	}
	account, err := mudaeResolveAccount(args[0])
	if err != nil {
		client.SendServerMessage("No such account.")
		return
	}
	amount, err := strconv.ParseInt(args[1], 10, 64)
	if err != nil || amount == 0 || amount > 10_000_000 || amount < -10_000_000 {
		client.SendServerMessage("Invalid amount.")
		return
	}
	ipid := mudaeAccountIPID(account)
	if ipid == "" {
		client.SendServerMessage("That account has no linked game connection for a balance change.")
		return
	}
	balance, err := db.MudaeAdminCurrency(ipid, amount)
	if err != nil {
		client.SendServerMessage("[MUDAE] Currency change failed: " + err.Error())
		return
	}
	db.MudaeLogAdmin(actor, "currency", account, fmt.Sprintf("delta=%d balance=%d", amount, balance), now) //nolint:errcheck
	mudaeNotifyAccount(account, fmt.Sprintf("[MUDAE] An administrator adjusted your balance by %d. New balance: %d.", amount, balance))
	client.SendServerMessage(fmt.Sprintf("[MUDAE] %s now has %d Pebbles.", account, balance))
}

func mudaeAdminCooldown(client *Client, args []string) {
	if len(args) < 1 || len(args) > 2 {
		client.SendServerMessage("Usage: /mudae admin cooldown <account> [reset]")
		return
	}
	account, err := mudaeResolveAccount(args[0])
	if err != nil {
		client.SendServerMessage("No such account.")
		return
	}
	if len(args) == 2 && strings.EqualFold(args[1], "reset") {
		if err := db.MudaeResetCooldown(account); err != nil {
			client.SendServerMessage("Could not reset the cooldown.")
			return
		}
		db.MudaeLogAdmin(client.ModName(), "cooldown_reset", account, "", time.Now().Unix()) //nolint:errcheck
		client.SendServerMessage(fmt.Sprintf("[MUDAE] Roll cooldown reset for %s.", account))
		return
	}
	remaining, err := db.MudaeCooldownRemaining(account, mudaeRollCooldownSeconds(), time.Now().Unix())
	if err != nil {
		client.SendServerMessage("Could not read the cooldown.")
		return
	}
	if remaining <= 0 {
		client.SendServerMessage(fmt.Sprintf("[MUDAE] %s is ready to roll.", account))
		return
	}
	client.SendServerMessage(fmt.Sprintf("[MUDAE] %s can roll again in %s.", account, formatCooldownRemaining(remaining)))
}

func mudaeAdminInspect(client *Client, args []string) {
	if len(args) != 1 {
		client.SendServerMessage("Usage: /mudae admin inspect <account>")
		return
	}
	account, err := mudaeResolveAccount(args[0])
	if err != nil {
		client.SendServerMessage("No such account.")
		return
	}
	acct, _ := db.MudaeGetAccount(account)
	total, _ := db.MudaeCollectionCount(account)
	unique, _ := db.MudaeCollectionUniqueCount(account)
	points, _ := db.MudaeCollectionPoints(account)
	highest, _ := db.MudaeHighestRarity(account)
	achievements, _ := db.MudaeAchievementCount(account)
	trades, _ := db.MudaeCompletedTradeCount(account)
	ipid := mudaeAccountIPID(account)
	balance, _ := db.GetPebbleBalance(ipid)
	remaining, _ := db.MudaeCooldownRemaining(account, mudaeRollCooldownSeconds(), time.Now().Unix())
	highestLabel := "none"
	if highest >= 0 {
		highestLabel = mudaeRarity(highest).Name
	}
	cooldown := "ready"
	if remaining > 0 {
		cooldown = formatCooldownRemaining(remaining)
	}
	client.SendServerMessage(fmt.Sprintf(
		"[MUDAE] %s\n  IPID linked: %t · Pebbles: %d · cooldown: %s\n  collectibles: %d · unique: %d · points: %d · highest: %s\n  achievements: %d · completed trades: %d · rolls: %d · jackpot rolls: %d",
		account, ipid != "", balance, cooldown, total, unique, points, highestLabel,
		achievements, trades, acct.TotalRolls, acct.JackpotRolls))
}

func mudaeAdminSupply(client *Client, actor string, args []string, now int64) {
	reopen := false
	filtered := make([]string, 0, len(args))
	for _, a := range args {
		if strings.EqualFold(a, "--reopen") {
			reopen = true
			continue
		}
		filtered = append(filtered, a)
	}
	if len(filtered) < 3 {
		client.SendServerMessage("Usage: /mudae admin supply <character> <rarity> <amount> [--reopen]")
		return
	}
	rarity, ok := mudaeRarityByKey(filtered[len(filtered)-2])
	if !ok {
		client.SendServerMessage("Unknown rarity.")
		return
	}
	amount, err := strconv.ParseInt(filtered[len(filtered)-1], 10, 64)
	if err != nil || amount < 0 || amount > 1_000_000 {
		client.SendServerMessage("Invalid amount.")
		return
	}
	name := strings.Join(filtered[:len(filtered)-2], " ")
	char, found := mudaeFindCharacter(name)
	if !found {
		client.SendServerMessage(fmt.Sprintf("No single character matched %q.", name))
		return
	}
	if err := db.MudaeAdminSetSupply(char.ID, rarity.ID, amount, reopen); err != nil {
		client.SendServerMessage("[MUDAE] Supply change failed: " + err.Error())
		return
	}
	db.MudaeLogAdmin(actor, "supply", char.Name,
		fmt.Sprintf("rarity=%d max=%d reopen=%t", rarity.ID, amount, reopen), now) //nolint:errcheck
	client.SendServerMessage(fmt.Sprintf("[MUDAE] %s %s lifetime supply set to %d (reopen=%t).",
		rarity.Name, char.Name, amount, reopen))
}

func mudaeAdminStatus(client *Client, actor string, args []string, status string, now int64) {
	if len(args) == 0 {
		client.SendServerMessage("Usage: /mudae admin " + status + " <character>")
		return
	}
	name := strings.TrimSpace(strings.Join(args, " "))
	char, found := mudaeFindCharacter(name)
	if !found {
		client.SendServerMessage(fmt.Sprintf("No single character matched %q.", name))
		return
	}
	if status == db.MudaeStatusActive {
		if idx := getCharacterIndex(); idx != nil {
			if _, present := idx[strings.ToLower(char.Name)]; !present {
				client.SendServerMessage("[MUDAE] That character is not currently in characters.txt; reactivation requires the source entry to be present.")
				return
			}
		}
	}
	if err := db.MudaeAdminSetStatus(char.ID, status, now); err != nil {
		client.SendServerMessage("[MUDAE] Status change failed: " + err.Error())
		return
	}
	if active, err := db.MudaeActiveCharacters(); err == nil {
		mudaeSetPool(active)
		mudaeReady.Store(len(active) > 0)
	}
	db.MudaeLogAdmin(actor, "status", char.Name, status, now) //nolint:errcheck
	client.SendServerMessage(fmt.Sprintf("[MUDAE] %s is now %s.", char.Name, status))
}

func mudaeAdminHistory(client *Client, args []string) {
	if len(args) < 1 || len(args) > 2 {
		client.SendServerMessage("Usage: /mudae admin history <account> [page]")
		return
	}
	account, err := mudaeResolveAccount(args[0])
	if err != nil {
		client.SendServerMessage("No such account.")
		return
	}
	page := 1
	if len(args) == 2 {
		if n, err := strconv.Atoi(args[1]); err == nil && n > 0 {
			page = n
		}
	}
	size := mudaeCollectionPageSize()
	rows, err := db.MudaeTransactions(account, "", "", (page-1)*size, size)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read history.")
		return
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE] %s — transaction history page %d\n", account, page))
	if len(rows) == 0 {
		sb.WriteString("  (no transactions)")
	} else {
		for _, t := range rows {
			from := t.FromOwner
			if from == "" {
				from = "system"
			}
			to := t.ToOwner
			if to == "" {
				to = "removed"
			}
			sb.WriteString(fmt.Sprintf("  %s %s (#%d) — %s → %s — %d Pebbles — %s\n",
				strings.ToUpper(mudaeRarity(t.RarityID).Name), t.Type, t.CollectibleID,
				from, to, t.Pebbles, mudaeDate(t.CreatedAt)))
		}
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}
