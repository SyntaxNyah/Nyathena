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

// cmdMudaeFavorites handles /mudae favorites.
func cmdMudaeFavorites(client *Client, args []string) {
	account := mudaeAccountName(client)
	if account == "" {
		client.SendServerMessage("You must be logged into an AO account to view favourites.")
		return
	}
	favs, err := db.GetFavourites(account)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read your favourites.")
		return
	}
	if len(favs) == 0 {
		client.SendServerMessage("[MUDAE] You have no favourite characters. Use /mudae favorite <character>.")
		return
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE] %s's favourite characters (%d):\n", account, len(favs)))
	for _, name := range favs {
		if c, ok, err := db.MudaeCharacterByName(name); err == nil && ok {
			sb.WriteString("  " + mudaeCharLabel(c.Name, c.Status) + "\n")
		} else {
			sb.WriteString("  " + name + "\n")
		}
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}

// cmdMudaeFavorite handles /mudae favorite <character>.
func cmdMudaeFavorite(client *Client, args []string) {
	account := mudaeAccountName(client)
	if account == "" {
		client.SendServerMessage("You must be logged into an AO account to save favourites.")
		return
	}
	if len(args) == 0 {
		client.SendServerMessage("Usage: /mudae favorite <character>")
		return
	}
	name := strings.TrimSpace(strings.Join(args, " "))
	char, ok := mudaeFindCharacter(name)
	if !ok {
		client.SendServerMessage(fmt.Sprintf("[MUDAE] No single character matched %q.", name))
		return
	}
	if err := db.AddFavourite(account, char.Name); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			client.SendServerMessage("[MUDAE] That character is already in your favourites.")
			return
		}
		client.SendServerMessage("[MUDAE] Could not add that favourite. Your wardrobe may be full.")
		return
	}
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Favourited %s.", mudaeCharLabel(char.Name, char.Status)))
}

// cmdMudaeUnfavorite handles /mudae unfavorite <character>.
func cmdMudaeUnfavorite(client *Client, args []string) {
	account := mudaeAccountName(client)
	if account == "" {
		client.SendServerMessage("You must be logged into an AO account to edit favourites.")
		return
	}
	if len(args) == 0 {
		client.SendServerMessage("Usage: /mudae unfavorite <character>")
		return
	}
	name := strings.TrimSpace(strings.Join(args, " "))
	if c, ok, err := db.MudaeCharacterByName(name); err == nil && ok {
		name = c.Name
	}
	if err := db.RemoveFavourite(account, name); err != nil {
		client.SendServerMessage("[MUDAE] Could not remove that favourite.")
		return
	}
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Removed %s from your favourites.", name))
}

// cmdMudaeWishlist handles /mudae wishlist.
func cmdMudaeWishlist(client *Client) {
	account := mudaeAccountName(client)
	if account == "" {
		client.SendServerMessage("You must be logged into an AO account to view a wishlist.")
		return
	}
	wishes, err := db.MudaeWishlist(account)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read your wishlist.")
		return
	}
	if len(wishes) == 0 {
		client.SendServerMessage("[MUDAE] Your wishlist is empty. Use /mudae wish <character>.")
		return
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE] %s's wishlist (%d):\n", account, len(wishes)))
	for _, c := range wishes {
		sb.WriteString("  " + mudaeCharLabel(c.Name, c.Status) + "\n")
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}

// cmdMudaeWish handles /mudae wish <character>.
func cmdMudaeWish(client *Client, args []string) {
	account := mudaeAccountName(client)
	if account == "" {
		client.SendServerMessage("You must be logged into an AO account to use a wishlist.")
		return
	}
	if len(args) == 0 {
		client.SendServerMessage("Usage: /mudae wish <character>")
		return
	}
	name := strings.TrimSpace(strings.Join(args, " "))
	char, ok := mudaeFindCharacter(name)
	if !ok {
		client.SendServerMessage(fmt.Sprintf("[MUDAE] No single character matched %q.", name))
		return
	}
	cfg := mudaeCfg()
	max := 50
	if cfg != nil && cfg.MaxWishlist > 0 {
		max = cfg.MaxWishlist
	}
	added, err := db.MudaeWishlistAdd(account, char.ID, max, time.Now().Unix())
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not add that wish.")
		return
	}
	if !added {
		client.SendServerMessage(fmt.Sprintf("[MUDAE] Could not add %s — it is already wished or your wishlist is full (%d).", char.Name, max))
		return
	}
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Added %s to your wishlist.", mudaeCharLabel(char.Name, char.Status)))
}

// cmdMudaeUnwish handles /mudae unwish <character>.
func cmdMudaeUnwish(client *Client, args []string) {
	account := mudaeAccountName(client)
	if account == "" {
		client.SendServerMessage("You must be logged into an AO account to edit a wishlist.")
		return
	}
	if len(args) == 0 {
		client.SendServerMessage("Usage: /mudae unwish <character>")
		return
	}
	name := strings.TrimSpace(strings.Join(args, " "))
	char, ok := mudaeFindCharacter(name)
	if !ok {
		client.SendServerMessage(fmt.Sprintf("[MUDAE] No single character matched %q.", name))
		return
	}
	if err := db.MudaeWishlistRemove(account, char.ID); err != nil {
		client.SendServerMessage("[MUDAE] Could not remove that wish.")
		return
	}
	client.SendServerMessage(fmt.Sprintf("[MUDAE] Removed %s from your wishlist.", char.Name))
}
