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
const mudaeHelpPageCount = 6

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
	sb.WriteString("Logged-out players can browse pools, market and auction boards; bidding, rolling, buying and other actions require a signed-in account.\n")
	sb.WriteString(fmt.Sprintf("Page %d/%d\n", page, mudaeHelpPageCount))
	switch page {
	case 1:
		sb.WriteString("\nGetting started:\n")
		sb.WriteString("  /mudae — introduction and eligibility status\n")
		sb.WriteString("  /mudae roll — roll a random character (12-hour cooldown)\n")
		if cost := mudaePaidRollCost(); cost > 0 {
			sb.WriteString(fmt.Sprintf("  /mudae roll paid — extra pull for %d Pebbles (free cooldown keeps ticking)\n", cost))
		}
		sb.WriteString("  /mudae balance — view your Pebbles\n")
		sb.WriteString("  /mudae pity — view pity progress (if enabled)\n")
		sb.WriteString("  /mudae pool <character> [rarity] — how many copies are left\n")
		sb.WriteString("  /mudae supply <character> [rarity] — alias of pool\n")
	case 2:
		sb.WriteString("\nCollection commands:\n")
		sb.WriteString("  /mudae collection [account] [page] — view a collection\n")
		sb.WriteString("  /mudae rarest [account] — view a player's 10 rarest collectibles\n")
		sb.WriteString("  /mudae inventory [account] [page] — view any player's collectibles\n")
		sb.WriteString("  /mudae count [account] — collectible count and points\n")
		sb.WriteString("  /mudae search <name> — search characters and collectibles\n")
		sb.WriteString("  /mudae favorites — view favourite characters\n")
		sb.WriteString("  /mudae favorite <character> — add a favourite\n")
		sb.WriteString("  /mudae unfavorite <character> — remove a favourite\n")
		sb.WriteString("  /mudae wishlist — view your wishlist\n")
		sb.WriteString("  /mudae wish <character> — add a wishlist character\n")
		sb.WriteString("  /mudae unwish <character> — remove a wishlist character\n")
		sb.WriteString("  /mudae lock <id> · /mudae unlock <id> — protect a collectible\n")
		sb.WriteString("  /mudae cashout <id> — exchange a duplicate for its Pebble compensation\n")
	case 3:
		sb.WriteString("\nShowcase and profile:\n")
		sb.WriteString("  /mudae showcase [account] — view a showcase\n")
		sb.WriteString("  /mudae showcase build|add|remove|clear|move|preview|save\n")
		sb.WriteString("  /mudae showcase auto|manual|slots\n")
		sb.WriteString("  /mudae shop [category] · /mudae shop showcase · /mudae shop pulls\n")
		sb.WriteString("  /mudae buy <item|showcase> — buy cosmetics or showcase capacity\n")
		sb.WriteString("  /mudae give <account> <collectible_id> — transfer a collectible\n")
		sb.WriteString("  /mudae titles · /mudae title <title_id> — equip a title\n")
		sb.WriteString("  /mudae privacy pebbles <on|off> — profile privacy\n")
	case 4:
		sb.WriteString("\nMarketplace and direct trading:\n")
		sb.WriteString("  /mudae sell <id> <price> — list a collectible on the auction house\n")
		sb.WriteString("  /mudae market [character] [page] — browse fixed-price listings\n")
		sb.WriteString("  /mudae buy <listing_id> — buy a fixed-price listing\n")
		sb.WriteString("  /mudae listings · /mudae unlist <id> · /mudae sales · /mudae purchases\n")
		sb.WriteString("  /mudae trade <account> — start a direct trade\n")
		sb.WriteString("  /mudae offer [trade_id] <id> · /mudae request <id>\n")
		sb.WriteString("  /mudae accept [trade_id] · /mudae decline [trade_id] · /mudae cancel [trade_id]\n")
		sb.WriteString("  /mudae trades · /mudae tradehistory\n")
	case 5:
		sb.WriteString("\nAuction house:\n")
		sb.WriteString("  /mudae ah · /mudae auctionhouse [page] — publish the auction-house board in OOC\n")
		sb.WriteString("  /mudae ah view <id> · mine · search <character> · cancel <id> · refresh\n")
		sb.WriteString("  /mudae auction <id> <price> · /mudae bid <id> <amount> · /mudae auctions\n")
		sb.WriteString("  /mudae auctioninfo <id> · /mudae cancelauction <id>\n")
		sb.WriteString("  /mudae auctionhouse trade [page] — browse character-for-character listings\n")
		sb.WriteString("  /mudae auctionhouse trade <id> [wanted character|rarity] — create a listing\n")
		sb.WriteString("  /mudae auctionhouse trade view <id> · offer <listing> <collectible>\n")
		sb.WriteString("  /mudae auctionhouse trade accept <offer> · decline <offer> · cancel <listing>\n")
		sb.WriteString("  /mudae auctionhouse trade mine\n")
	case 6:
		sb.WriteString("\nInformation, competition and social:\n")
		sb.WriteString("  /mudae info <character> · waifu <character> · owner <character> [rarity]\n")
		sb.WriteString("  /mudae who <character> [rarity] — owners of each variation (e.g. Gold)\n")
		sb.WriteString("  /mudae who <rarity> [page] — all owners of a rarity (e.g. /mudae who gold)\n")
		sb.WriteString("  /mudae rarity [character] [rarity] · history <character> [page]\n")
		sb.WriteString("  /mudae value <id> · serial <id> · active [page] · archived [page]\n")
		sb.WriteString("  /mudae leaderboard [rarity|rarest|collection|unique|jackpot|completion|trades|pebbles|value|luck] [page]\n")
		sb.WriteString("  /mudae achievements [account] — achievement progress\n")
		sb.WriteString("  /mudae franchises [account] — franchise completion\n")
		sb.WriteString("  /mudae battle <account> · compare <account>\n")
		sb.WriteString("  /mudae vote <character> · popularity · level <id> [upgrade]\n")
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
