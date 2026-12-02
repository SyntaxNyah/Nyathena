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

// mudaeActiveTradeFor returns the caller's single pending trade. If multiple
// exist, it reports them and returns 0 so the caller can retry with an ID.
func mudaeActiveTradeFor(client *Client, username string) int64 {
	_, _ = db.MudaeExpireTrades(time.Now().Unix(), 10)
	trades, err := db.MudaeActiveTradesFor(username)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read your trades.")
		return 0
	}
	if len(trades) == 0 {
		client.SendServerMessage("[MUDAE] You have no pending trades.")
		return 0
	}
	if len(trades) == 1 {
		return trades[0].ID
	}
	var sb strings.Builder
	sb.WriteString("[MUDAE] You have multiple pending trades; specify the trade ID:\n")
	for _, t := range trades {
		sb.WriteString(fmt.Sprintf("  #%d with %s — /mudae accept %d\n", t.ID, mudaeTradeCounterpart(t, username), t.ID))
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
	return 0
}

func mudaeTradeCounterpart(t db.MudaeTrade, username string) string {
	if strings.EqualFold(t.Initiator, username) {
		return t.Target
	}
	return t.Initiator
}

// cmdMudaeTrade handles /mudae trade <account>.
func cmdMudaeTrade(client *Client, args []string) {
	if len(args) != 1 {
		client.SendServerMessage("Usage: /mudae trade <account>")
		return
	}
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if _, ok := mudaeRequireEligible(client); !ok {
		return
	}
	target, err := mudaeResolveAccount(args[0])
	if err != nil {
		client.SendServerMessage("[MUDAE] No such account.")
		return
	}
	if strings.EqualFold(target, username) {
		client.SendServerMessage("[MUDAE] You cannot trade with yourself.")
		return
	}
	cfg := mudaeCfg()
	expiryHours := 24
	if cfg != nil && cfg.TradeExpiryHours > 0 {
		expiryHours = cfg.TradeExpiryHours
	}
	now := time.Now().Unix()
	id, err := db.MudaeCreateTrade(username, target, now+int64(expiryHours)*3600, now)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not start that trade: " + err.Error())
		return
	}
	client.SendServerMessage(fmt.Sprintf(
		"[MUDAE] Trade #%d opened with %s. Offer with /mudae offer <collectible_id>, then both use /mudae accept %d.",
		id, target, id))
	mudaeNotifyAccount(target, fmt.Sprintf(
		"[MUDAE] %s opened trade #%d with you. Use /mudae trades to inspect it.", username, id))
}

// cmdMudaeOffer handles /mudae offer [trade_id] <collectible_id>.
func cmdMudaeOffer(client *Client, args []string) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if len(args) == 0 || len(args) > 2 {
		client.SendServerMessage("Usage: /mudae offer [trade_id] <collectible_id>")
		return
	}
	var tradeID int64
	var idArg string
	if len(args) == 2 {
		n, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil || n <= 0 {
			client.SendServerMessage("Invalid trade ID.")
			return
		}
		tradeID = n
		idArg = args[1]
	} else {
		tradeID = mudaeActiveTradeFor(client, username)
		idArg = args[0]
	}
	if tradeID == 0 {
		return
	}
	id, ok := mudaeParseCollectibleID(idArg)
	if !ok {
		client.SendServerMessage("Invalid collectible ID.")
		return
	}
	if err := db.MudaeTradeOffer(tradeID, username, id); err != nil {
		client.SendServerMessage("[MUDAE] Could not offer that collectible: " + err.Error())
		return
	}
	t, found, _ := db.MudaeTradeByID(tradeID)
	if found {
		mudaeNotifyAccount(mudaeTradeCounterpart(t, username), fmt.Sprintf(
			"[MUDAE] %s offered collectible #%d in trade #%d.", username, id, tradeID))
	}
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Offered collectible #%d in trade #%d.", id, tradeID))
}

// cmdMudaeRequest notifies the other side of a collectible the caller wants.
// Requests do not lock anything and are not binding.
func cmdMudaeRequest(client *Client, args []string) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if len(args) != 1 {
		client.SendServerMessage("Usage: /mudae request <collectible_id>")
		return
	}
	id, ok := mudaeParseCollectibleID(args[0])
	if !ok {
		client.SendServerMessage("Invalid collectible ID.")
		return
	}
	tradeID := mudaeActiveTradeFor(client, username)
	if tradeID == 0 {
		return
	}
	t, found, _ := db.MudaeTradeByID(tradeID)
	if !found {
		client.SendServerMessage("[MUDAE] Trade not found.")
		return
	}
	counterpart := mudaeTradeCounterpart(t, username)
	c, found, _ := db.MudaeCollectibleByID(id)
	if !found || !strings.EqualFold(c.Owner, counterpart) {
		client.SendServerMessage("[MUDAE] That collectible is not owned by the other trader.")
		return
	}
	mudaeNotifyAccount(counterpart, fmt.Sprintf(
		"[MUDAE] %s requested your %s %s (#%d) in trade #%d.",
		username, mudaeRarity(c.RarityID).Name, c.CharacterName, id, tradeID))
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Requested #%d from %s.", id, counterpart))
}

// cmdMudaeAccept handles /mudae accept [trade_id].
func cmdMudaeAccept(client *Client, args []string) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	var tradeID int64
	if len(args) > 0 {
		n, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil || n <= 0 {
			client.SendServerMessage("Invalid trade ID.")
			return
		}
		tradeID = n
	} else {
		tradeID = mudaeActiveTradeFor(client, username)
	}
	if tradeID == 0 {
		return
	}
	itemsBefore, _ := db.MudaeTradeItems(tradeID)
	completed, err := db.MudaeTradeAccept(tradeID, username, time.Now().Unix())
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not accept that trade: " + err.Error())
		return
	}
	t, _, _ := db.MudaeTradeByID(tradeID)
	counterpart := mudaeTradeCounterpart(t, username)
	if !completed {
		client.SendServerMessage(fmt.Sprintf("[MUDAE] Trade #%d confirmed. Waiting for %s to accept.", tradeID, counterpart))
		mudaeNotifyAccount(counterpart, fmt.Sprintf(
			"[MUDAE] %s confirmed trade #%d. Use /mudae accept %d to finish it.", username, tradeID, tradeID))
		return
	}
	var names []string
	for _, it := range itemsBefore {
		if c, ok, _ := db.MudaeCollectibleByID(it.CollectibleID); ok {
			names = append(names, fmt.Sprintf("%s %s",
				mudaeRarity(c.RarityID).Name, mudaeCharLabel(c.CharacterName, c.CharacterStatus)))
		}
	}
	msg := fmt.Sprintf("[MUDAE] Trade #%d completed between %s and %s: %s.",
		tradeID, t.Initiator, t.Target, strings.Join(names, " ↔ "))
	mudaeEvaluateAchievementsAccount(t.Initiator, -1, 0, "trade")
	mudaeEvaluateAchievementsAccount(t.Target, -1, 0, "trade")
	if client.Area() != nil {
		sendAreaServerMessage(client.Area(), msg)
	}
	mudaeNotifyAccount(counterpart, msg)
	client.SendServerMessage(msg)
}

// cmdMudaeDecline handles /mudae decline [trade_id].
func cmdMudaeDecline(client *Client, args []string) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	tradeID := int64(0)
	if len(args) > 0 {
		n, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil || n <= 0 {
			client.SendServerMessage("Invalid trade ID.")
			return
		}
		tradeID = n
	} else {
		tradeID = mudaeActiveTradeFor(client, username)
	}
	if tradeID == 0 {
		return
	}
	t, _, _ := db.MudaeTradeByID(tradeID)
	if err := db.MudaeTradeClose(tradeID, username, "declined", false); err != nil {
		client.SendServerMessage("[MUDAE] Could not decline that trade: " + err.Error())
		return
	}
	counterpart := mudaeTradeCounterpart(t, username)
	mudaeNotifyAccount(counterpart, fmt.Sprintf("[MUDAE] %s declined trade #%d.", username, tradeID))
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Trade #%d declined.", tradeID))
}

// cmdMudaeCancel handles /mudae cancel [trade_id].
func cmdMudaeCancel(client *Client, args []string) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	tradeID := int64(0)
	if len(args) > 0 {
		n, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil || n <= 0 {
			client.SendServerMessage("Invalid trade ID.")
			return
		}
		tradeID = n
	} else {
		tradeID = mudaeActiveTradeFor(client, username)
	}
	if tradeID == 0 {
		return
	}
	t, _, _ := db.MudaeTradeByID(tradeID)
	if err := db.MudaeTradeClose(tradeID, username, "cancelled", true); err != nil {
		client.SendServerMessage("[MUDAE] Could not cancel that trade: " + err.Error())
		return
	}
	counterpart := mudaeTradeCounterpart(t, username)
	mudaeNotifyAccount(counterpart, fmt.Sprintf("[MUDAE] %s cancelled trade #%d.", username, tradeID))
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Trade #%d cancelled.", tradeID))
}

// mudaeTradeItemNames returns "Rarity Character (#id)" for offered items.
func mudaeTradeItemNames(tradeID int64) []string {
	items, err := db.MudaeTradeItems(tradeID)
	if err != nil {
		return nil
	}
	var out []string
	for _, it := range items {
		if c, ok, _ := db.MudaeCollectibleByID(it.CollectibleID); ok {
			out = append(out, fmt.Sprintf("%s %s (#%d)",
				mudaeRarity(c.RarityID).Name, mudaeCharLabel(c.CharacterName, c.CharacterStatus), c.ID))
		}
	}
	return out
}

// cmdMudaeTrades lists the caller's pending trades.
func cmdMudaeTrades(client *Client) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	_, _ = db.MudaeExpireTrades(time.Now().Unix(), 25)
	trades, err := db.MudaeActiveTradesFor(username)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read your trades.")
		return
	}
	if len(trades) == 0 {
		client.SendServerMessage("[MUDAE] You have no pending trades.")
		return
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE] Pending trades (%d):\n", len(trades)))
	for _, t := range trades {
		state := ""
		if t.InitiatorAccepted {
			state += " initiator-confirmed"
		}
		if t.TargetAccepted {
			state += " target-confirmed"
		}
		sb.WriteString(fmt.Sprintf("  #%d %s ↔ %s%s\n", t.ID, t.Initiator, t.Target, state))
		for _, item := range mudaeTradeItemNames(t.ID) {
			sb.WriteString("      " + item + "\n")
		}
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}

// cmdMudaeTradeHistory lists closed trades.
func cmdMudaeTradeHistory(client *Client) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	trades, err := db.MudaeTradeHistory(username)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read your trade history.")
		return
	}
	if len(trades) == 0 {
		client.SendServerMessage("[MUDAE] No completed trades yet.")
		return
	}
	var sb strings.Builder
	sb.WriteString("[MUDAE] Trade history:\n")
	for _, t := range trades {
		sb.WriteString(fmt.Sprintf("  #%d %s ↔ %s — %s\n", t.ID, t.Initiator, t.Target, t.Status))
		items, _ := db.MudaeAllTradeItems(t.ID)
		for _, it := range items {
			if c, ok, _ := db.MudaeCollectibleByID(it.CollectibleID); ok {
				sb.WriteString(fmt.Sprintf("      %s %s (#%d) — %s\n",
					mudaeRarity(c.RarityID).Name, mudaeCharLabel(c.CharacterName, c.CharacterStatus),
					c.ID, it.Status))
			}
		}
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}
