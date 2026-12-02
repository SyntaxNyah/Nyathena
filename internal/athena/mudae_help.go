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

	"github.com/MangosArentLiterature/Athena/internal/permissions"
)

// mudaeHelpPageCount is bumped whenever a section is added.
const mudaeHelpPageCount = 4

// renderMudaeHelp builds the /help mudae category. Admin commands are only
// included for accounts with ADMIN permission. Pagination is one-based.
func renderMudaeHelp(client *Client, page int) string {
	if !mudaeOn() {
		return "MUDAE is not enabled on this server."
	}
	if page < 1 {
		page = 1
	}
	if page > mudaeHelpPageCount {
		page = mudaeHelpPageCount
	}
	var sb strings.Builder
	sb.WriteString("\n🎴 MUDAE Commands\n")
	sb.WriteString("You need an AO account with at least 72 hours of accumulated playtime to start playing MUDAE.\n")
	sb.WriteString("Once eligible, you can roll once every 12 hours. MUDAE never affects normal AO gameplay.\n")
	sb.WriteString(fmt.Sprintf("Page %d/%d\n", page, mudaeHelpPageCount))
	switch page {
	case 1:
		sb.WriteString("\nGetting started:\n")
		sb.WriteString("  /mudae — introduction and eligibility status\n")
		sb.WriteString("  /mudae roll — roll a random character\n")
		sb.WriteString("  /mudae balance — view your Pebbles\n")
		sb.WriteString("  /mudae daily — claim your daily Pebbles\n")
		sb.WriteString("  /mudae weekly — claim your weekly Pebbles\n")
		sb.WriteString("  /mudae pool <character> [rarity] — how many copies are left\n")
		sb.WriteString("  /mudae supply <character> [rarity] — alias of pool\n")
	case 2:
		sb.WriteString("\nCollection commands:\n")
		sb.WriteString("  /mudae collection [account] [page] — view a collection\n")
		sb.WriteString("  /mudae inventory [page] — view your collectibles\n")
		sb.WriteString("  /mudae count [account] — collectible count\n")
		sb.WriteString("  /mudae search <name> — search characters and collectibles\n")
		sb.WriteString("  /mudae favorites — view favourite characters\n")
		sb.WriteString("  /mudae favorite <character> — add a favourite\n")
		sb.WriteString("  /mudae unfavorite <character> — remove a favourite\n")
		sb.WriteString("  /mudae wishlist — view your wishlist\n")
		sb.WriteString("  /mudae wish <character> — add a wishlist character\n")
		sb.WriteString("  /mudae unwish <character> — remove a wishlist character\n")
		sb.WriteString("  /mudae lock <id> · /mudae unlock <id> — protect a collectible\n")
	case 3:
		sb.WriteString("\nShowcase and transfers:\n")
		sb.WriteString("  /mudae showcase [account] — view a showcase\n")
		sb.WriteString("  /mudae showcase build|add|remove|clear|move|preview|save\n")
		sb.WriteString("  /mudae showcase auto|manual|slots\n")
		sb.WriteString("  /mudae shop · /mudae shop showcase · /mudae buy showcase\n")
		sb.WriteString("  /mudae gift <account> <amount> — transfer Pebbles\n")
		sb.WriteString("  /mudae give <account> <collectible_id> — transfer a collectible\n")
		sb.WriteString("  /mudae trade <account> — start a direct trade\n")
		sb.WriteString("  /mudae offer <id> · /mudae request <id> · /mudae accept · /mudae decline · /mudae cancel\n")
		sb.WriteString("  /mudae trades · /mudae tradehistory\n")
	case 4:
		sb.WriteString("\nAuction house and sales:\n")
		sb.WriteString("  /mudae sell <id> <price> — list a collectible on the auction house\n")
		sb.WriteString("  /mudae market [character] [page] — browse fixed-price listings\n")
		sb.WriteString("  /mudae buy <listing_id> — buy a fixed-price listing\n")
		sb.WriteString("  /mudae listings · /mudae unlist <id> · /mudae sales · /mudae purchases\n")
		sb.WriteString("  /mudae ah · /mudae auctionhouse [page] — publish the auction-house board in OOC\n")
		sb.WriteString("  /mudae ah view|mine|search|cancel|refresh <id>\n")
		sb.WriteString("  /mudae auction <id> <price> · /mudae bid <id> <amount> · /mudae auctions\n")
		sb.WriteString("  /mudae auctioninfo <id> · /mudae cancelauction <id>\n")
		sb.WriteString("  /mudae auctionhouse trade ... — character-for-character listings\n")
		sb.WriteString("  /mudae info|waifu|owner|rarity|history|value|serial|active|archived\n")
	}
	if permissions.HasPermission(client.Perms(), permissions.PermissionField["ADMIN"]) && page == mudaeHelpPageCount {
		sb.WriteString("\nAdmin (ADMIN only):\n")
		sb.WriteString("  /mudae sync [status|force] — synchronise characters.txt\n")
		sb.WriteString("  /mudae admin ... — see /mudae admin help\n")
	}
	if page < mudaeHelpPageCount {
		sb.WriteString(fmt.Sprintf("\nNext page: /help mudae %d", page+1))
	} else if page > 1 {
		sb.WriteString(fmt.Sprintf("\nPrevious page: /help mudae %d", page-1))
	}
	return sb.String()
}

// cmdMudaeHelpCommand handles /mudae help [page].
func cmdMudaeHelpCommand(client *Client, args []string) {
	page := 1
	if len(args) > 0 {
		if n, err := strconv.Atoi(args[0]); err == nil {
			page = n
		}
	}
	client.SendServerMessage(renderMudaeHelp(client, page))
}
