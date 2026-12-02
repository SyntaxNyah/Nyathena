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
	"github.com/MangosArentLiterature/Athena/internal/permissions"
)

// registerMudaeCommands installs the single /mudae entry point. It must run
// after the registry map exists (initCommands), matching registerPebbleCommands.
func registerMudaeCommands() {
	RegisterCommand("mudae", Command{
		handler:    cmdMudae,
		minArgs:    0,
		usage:      "Usage: /mudae [roll|balance|daily|weekly|pool|supply|help|sync|...]",
		desc:       "MUDAE character collection: roll, collect, showcase, trade, auction and sell characters.",
		reqPerms:   permissions.PermissionField["NONE"],
		mudaeCmd:   true,
		category:   "mudae",
		publicHelp: true,
	})
}

// cmdMudae is the single slash-command entry point. It keeps the command
// surface small and performs a strict sub-command dispatch, so malformed input
// returns a short usage line rather than reaching a handler.
func cmdMudae(client *Client, args []string, usage string) {
	if !mudaeOn() {
		client.SendServerMessage("MUDAE is not enabled on this server.")
		return
	}
	if len(args) == 0 {
		mudaePrintIntro(client)
		return
	}
	if len(args) > 12 {
		client.SendServerMessage("Too many arguments.\n" + usage)
		return
	}
	for _, arg := range args {
		if len(arg) > 256 {
			client.SendServerMessage("Argument is too long.\n" + usage)
			return
		}
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	rest := args[1:]
	// Viewing is public. Actions (roll, bid, buy, trade, sell, gift, showcase
	// edits, shop purchases, etc.) enforce mudaeRequireAccount /
	// mudaeRequireEligible in their own handlers, so a logged-out player can
	// inspect the board and pools but cannot interact.
	switch sub {
	case "info", "waifu", "owner", "rarity", "history", "value", "serial",
		"active", "archived", "leaderboard", "leaderboards", "lb",
		"achievements", "achievement", "franchises", "franchise",
		"popularity", "popular", "trades", "tradehistory", "battle", "compare", "count":
		if mudaeRateLimited(mudaeAccountName(client), "info", mudaeInfoRateLimit()) {
			client.SendServerMessage("[MUDAE] Please wait a moment before using that command again.")
			return
		}
	}
	switch sub {
	case "roll":
		cmdMudaeRoll(client)
	case "pool", "supply":
		cmdMudaePool(client, rest)
	case "balance", "pebbles":
		cmdMudaeBalance(client)
	case "richest":
		cmdMudaeRichest(client)
	case "daily":
		cmdMudaeClaim(client, "daily")
	case "weekly":
		cmdMudaeClaim(client, "weekly")
	case "collection":
		cmdMudaeCollection(client, rest)
	case "inventory":
		cmdMudaeInventory(client, rest)
	case "count":
		cmdMudaeCount(client, rest)
	case "search":
		cmdMudaeSearch(client, rest)
	case "favorites", "favourites":
		cmdMudaeFavorites(client, rest)
	case "favorite", "favourite":
		cmdMudaeFavorite(client, rest)
	case "unfavorite", "unfavourite":
		cmdMudaeUnfavorite(client, rest)
	case "wishlist":
		cmdMudaeWishlist(client)
	case "wish":
		cmdMudaeWish(client, rest)
	case "unwish":
		cmdMudaeUnwish(client, rest)
	case "lock":
		cmdMudaeLock(client, rest, true)
	case "unlock":
		cmdMudaeLock(client, rest, false)
	case "showcase":
		cmdMudaeShowcase(client, rest)
	case "give", "transfer":
		cmdMudaeGive(client, rest)
	case "gift":
		cmdMudaeGift(client, rest)
	case "shop":
		cmdMudaeShop(client, rest)
	case "buy":
		cmdMudaeBuy(client, rest)
	case "sell":
		cmdMudaeSell(client, rest)
	case "market":
		cmdMudaeMarket(client, rest)
	case "listings":
		cmdMudaeListings(client)
	case "unlist":
		cmdMudaeUnlist(client, rest)
	case "ah", "auctionhouse":
		cmdMudaeAH(client, rest)
	case "auction":
		cmdMudaeAuction(client, rest)
	case "bid":
		cmdMudaeBid(client, rest)
	case "auctions":
		cmdMudaeAuctions(client, rest)
	case "auctioninfo":
		cmdMudaeAuctionInfo(client, rest)
	case "cancelauction":
		cmdMudaeCancelAuction(client, rest)
	case "sales":
		cmdMudaeTransactionsHistory(client, "from", "sales")
	case "purchases":
		cmdMudaeTransactionsHistory(client, "to", "purchases")
	case "trade":
		cmdMudaeTrade(client, rest)
	case "offer":
		cmdMudaeOffer(client, rest)
	case "request":
		cmdMudaeRequest(client, rest)
	case "accept":
		cmdMudaeAccept(client, rest)
	case "decline":
		cmdMudaeDecline(client, rest)
	case "cancel":
		cmdMudaeCancel(client, rest)
	case "trades":
		cmdMudaeTrades(client)
	case "tradehistory":
		cmdMudaeTradeHistory(client)
	case "leaderboard", "leaderboards", "lb":
		cmdMudaeLeaderboard(client, rest)
	case "achievements", "achievement":
		cmdMudaeAchievements(client, rest)
	case "pity":
		cmdMudaePity(client)
	case "info":
		cmdMudaeInfo(client, rest)
	case "waifu":
		cmdMudaeWaifu(client, rest)
	case "owner":
		cmdMudaeOwner(client, rest)
	case "rarity":
		cmdMudaeRarity(client, rest)
	case "history":
		cmdMudaeHistory(client, rest)
	case "value":
		cmdMudaeValue(client, rest)
	case "serial":
		cmdMudaeSerial(client, rest)
	case "active":
		cmdMudaeActive(client, rest)
	case "archived":
		cmdMudaeArchived(client, rest)
	case "franchises", "franchise":
		cmdMudaeFranchises(client, rest)
	case "battle":
		cmdMudaeBattle(client, rest)
	case "compare":
		cmdMudaeCompare(client, rest)
	case "vote":
		cmdMudaeVote(client, rest)
	case "popularity", "popular":
		cmdMudaePopularity(client)
	case "level":
		cmdMudaeLevel(client, rest)
	case "privacy":
		cmdMudaePrivacy(client, rest)
	case "titles":
		cmdMudaeTitles(client)
	case "title":
		cmdMudaeTitle(client, rest)
	case "help":
		cmdMudaeHelpCommand(client, rest)
	case "admin":
		cmdMudaeAdmin(client, rest)
	case "sync":
		cmdMudaeAdminSync(client, rest)
	default:
		client.SendServerMessage("Unknown MUDAE subcommand.\n" + usage)
	}
}

// mudaePrintIntro is /mudae with no arguments.
func mudaePrintIntro(client *Client) {
	var sb strings.Builder
	sb.WriteString("\n🎴 MUDAE — character collection, trading and auctions\n")
	if !mudaeReady.Load() {
		sb.WriteString("  Status: starting up (character sync in progress)\n")
	} else {
		sb.WriteString(fmt.Sprintf("  Active pool: %d characters\n", len(mudaePoolSnapshot().chars)))
	}
	if e := mudaeCheckEligibility(client); e.OK {
		sb.WriteString(fmt.Sprintf("  Account: %s — eligible (%dh accumulated)\n", e.Username, e.Playtime/3600))
		remaining, _ := db.MudaeCooldownRemaining(e.Username, mudaeRollCooldownSeconds(), time.Now().Unix())
		if remaining > 0 {
			sb.WriteString(fmt.Sprintf("  Next roll: in %s\n", formatCooldownRemaining(remaining)))
		} else {
			sb.WriteString("  Next roll: ready\n")
		}
	} else {
		sb.WriteString("  " + e.Reason + "\n")
	}
	sb.WriteString("\n  /mudae roll — roll a character\n")
	sb.WriteString("  /mudae pool <character> [rarity] — check remaining lifetime supply\n")
	sb.WriteString("  /mudae balance — Pebbles balance\n")
	sb.WriteString("  /mudae daily · /mudae weekly — claim rewards\n")
	sb.WriteString("  /mudae help — full command list\n")
	sb.WriteString("\n  You need 72 hours of accumulated AO playtime to play. MUDAE does not affect normal AO gameplay.")
	client.SendServerMessage(sb.String())
}

// cmdMudaeBalance handles /mudae balance.
func cmdMudaeBalance(client *Client) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	bal, err := db.GetPebbleBalance(client.Ipid())
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read your Pebbles balance.")
		return
	}
	client.SendServerMessage(fmt.Sprintf("[MUDAE] %s — %d Pebbles.", username, bal))
}

// cmdMudaeClaim handles /mudae daily and /mudae weekly. The reservation and
// the Pebble credit happen in one transaction.
func cmdMudaeClaim(client *Client, kind string) {
	if _, ok := mudaeRequireEligible(client); !ok {
		return
	}
	username := mudaeAccountName(client)
	cfg := mudaeCfg()
	if cfg == nil {
		return
	}
	var amount, cooldown int64
	var label string
	switch kind {
	case "daily":
		amount = cfg.DailyReward
		cooldown = mudaeHoursToSeconds(cfg.DailyCooldownHours)
		label = "Daily"
	case "weekly":
		amount = cfg.WeeklyReward
		cooldown = mudaeHoursToSeconds(cfg.WeeklyCooldownHours)
		label = "Weekly"
	default:
		client.SendServerMessage("Unknown reward.")
		return
	}
	if amount <= 0 {
		client.SendServerMessage("[MUDAE] That reward is disabled.")
		return
	}
	claimed, remaining, balance, err := db.MudaeClaimReward(username, kind, cooldown, time.Now().Unix(), client.Ipid(), amount)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not claim that reward. Please try again later.")
		return
	}
	if !claimed {
		client.SendServerMessage(fmt.Sprintf("[MUDAE] %s reward already claimed. Try again in %s.",
			label, formatCooldownRemaining(remaining)))
		return
	}
	client.SendServerMessage(fmt.Sprintf("[MUDAE] %s reward: +%d Pebbles. Balance: %d.",
		label, amount, balance))
}

// cmdMudaeAdminSync is the admin-facing sync command. Full admin commands live
// in mudae_admin.go; this early entry point keeps startup diagnostics usable.
func cmdMudaeAdminSync(client *Client, args []string) {
	if mudaeAccountName(client) == "" {
		client.SendServerMessage(mudaeLoginRequiredMessage())
		return
	}
	if !permissions.HasPermission(client.Perms(), permissions.PermissionField["ADMIN"]) {
		client.SendServerMessage("You do not have permission to use that command.")
		return
	}
	if len(args) > 0 && strings.EqualFold(args[0], "status") {
		client.SendServerMessage(mudaeSyncStatusText())
		return
	}
	force := len(args) > 0 && strings.EqualFold(args[0], "force")
	status := mudaeSyncNow(true, force)
	client.SendServerMessage(mudaeSyncStatusText())
	if status.OK {
		db.MudaeLogAdmin(client.ModName(), "sync", "-", status.Message, time.Now().Unix()) //nolint:errcheck
	}
}
