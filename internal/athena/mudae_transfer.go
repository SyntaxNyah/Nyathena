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

// mudaeNotifyAccount sends a direct server message to every online connection
// logged into target. It never reveals anything to other players.
func mudaeNotifyAccount(target, message string) {
	target = strings.TrimSpace(target)
	if target == "" {
		return
	}
	clients.ForEach(func(c *Client) {
		if c.Authenticated() && strings.EqualFold(strings.TrimSpace(c.ModName()), target) {
			c.SendServerMessage(message)
		}
	})
}

// cmdMudaeGive handles /mudae give <account> <collectible_id>. This is the
// direct collectible transfer path; it honours locks and active listings.
func cmdMudaeGive(client *Client, args []string) {
	if len(args) < 2 {
		client.SendServerMessage("Usage: /mudae give <account> <collectible_id>")
		return
	}
	elig, ok := mudaeRequireEligible(client)
	if !ok {
		return
	}
	target, err := mudaeResolveAccount(args[0])
	if err != nil {
		client.SendServerMessage("[MUDAE] No such account.")
		return
	}
	if strings.EqualFold(target, elig.Username) {
		client.SendServerMessage("[MUDAE] You cannot transfer a collectible to yourself.")
		return
	}
	id, ok := mudaeParseCollectibleID(args[1])
	if !ok {
		client.SendServerMessage("Invalid collectible ID.")
		return
	}
	collectible, found, err := db.MudaeCollectibleByID(id)
	if err != nil || !found {
		client.SendServerMessage("[MUDAE] Collectible not found.")
		return
	}
	if !strings.EqualFold(collectible.Owner, elig.Username) {
		client.SendServerMessage("[MUDAE] You do not own that collectible.")
		return
	}
	if err := db.MudaeTransferCollectible(id, elig.Username, target, "transfer", "direct transfer", time.Now().Unix()); err != nil {
		client.SendServerMessage("[MUDAE] Could not transfer that collectible: " + err.Error())
		return
	}
	rarity := mudaeRarity(collectible.RarityID)
	msg := fmt.Sprintf("[MUDAE] %s transferred %s %s (#%d) to %s.",
		mudaeDisplayName(client), strings.ToUpper(rarity.Name), collectible.CharacterName, id, target)
	if client.Area() != nil {
		sendAreaServerMessage(client.Area(), msg)
	}
	mudaeNotifyAccount(target, fmt.Sprintf("[MUDAE] %s transferred %s %s (#%d) to you.",
		mudaeDisplayName(client), strings.ToUpper(rarity.Name), collectible.CharacterName, id))
}

// cmdMudaeGift handles /mudae gift <account> <amount>. Currency and ownership
// updates are one transaction.
func cmdMudaeGift(client *Client, args []string) {
	if len(args) != 2 {
		client.SendServerMessage("Usage: /mudae gift <account> <amount>")
		return
	}
	elig, ok := mudaeRequireEligible(client)
	if !ok {
		return
	}
	target, err := mudaeResolveAccount(args[0])
	if err != nil {
		client.SendServerMessage("[MUDAE] No such account.")
		return
	}
	if strings.EqualFold(target, elig.Username) {
		client.SendServerMessage("[MUDAE] You cannot gift Pebbles to yourself.")
		return
	}
	amount, err := strconv.ParseInt(args[1], 10, 64)
	if err != nil || amount <= 0 {
		client.SendServerMessage("Invalid amount.")
		return
	}
	if amount > 10_000_000 {
		client.SendServerMessage("Amount is too large.")
		return
	}
	targetIPID := mudaeAccountIPID(target)
	if targetIPID == "" {
		client.SendServerMessage("[MUDAE] That account has never linked a game connection, so it cannot receive Pebbles yet.")
		return
	}
	newBalance, err := db.MudaeTransferPebbles(client.Ipid(), targetIPID, amount)
	if err != nil {
		if err == db.ErrMudaeInsufficientPebbles {
			client.SendServerMessage(fmt.Sprintf("[MUDAE] You do not have %d Pebbles.", amount))
			return
		}
		client.SendServerMessage("[MUDAE] Could not transfer Pebbles: " + err.Error())
		return
	}
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Sent %d Pebbles to %s. Your balance: %d.", amount, target, newBalance))
	mudaeNotifyAccount(target, fmt.Sprintf("[MUDAE] %s sent you %d Pebbles.", elig.Username, amount))
}
