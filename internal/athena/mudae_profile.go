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

// mudaeFindOnlineByAccount returns an online client logged into username.
func mudaeFindOnlineByAccount(username string) *Client {
	var found *Client
	clients.ForEach(func(c *Client) {
		if found != nil || !c.Authenticated() {
			return
		}
		if strings.EqualFold(strings.TrimSpace(c.ModName()), username) {
			found = c
		}
	})
	return found
}

// mudaeProfileLines builds the MUDAE block for /profile. showPrivate controls
// Pebbles; collection totals are public profile data.
func mudaeProfileLines(username string, showPrivate bool) []string {
	if !mudaeOn() || username == "" || username == "(guest)" || !db.UserExists(username) {
		return nil
	}
	total, _ := db.MudaeCollectionCount(username)
	unique, _ := db.MudaeCollectionUniqueCount(username)
	points, _ := db.MudaeCollectionPoints(username)
	highest, _ := db.MudaeHighestRarity(username)
	highestLabel := "none"
	if highest >= 0 {
		highestLabel = mudaeRarity(highest).Name
	}
	lines := []string{
		fmt.Sprintf("  MUDAE:       %d collectible(s) · %d unique · highest %s", total, unique, highestLabel),
		fmt.Sprintf("  MUDAE points: %d", points),
	}
	if achievements, err := db.MudaeAchievementCount(username); err == nil {
		lines = append(lines, fmt.Sprintf("  Achievements: %d/%d", achievements, len(mudaeAchievements)))
	}
	if franchises, err := db.MudaeCompletedFranchises(username); err == nil && len(franchises) > 0 {
		lines = append(lines, "  Completed:   "+strings.Join(franchises, ", "))
	}
	if title, err := db.MudaeEquippedTitle(username); err == nil && title != "" {
		lines = append(lines, "  MUDAE title: "+title)
	}
	if items, err := db.MudaeShopPurchases(username); err == nil && len(items) > 0 {
		var names []string
		for _, id := range items {
			if it, ok := mudaeShopIndex[id]; ok {
				names = append(names, it.Name)
			} else {
				names = append(names, id)
			}
			if len(names) >= 5 {
				break
			}
		}
		lines = append(lines, "  MUDAE profile: "+strings.Join(names, ", "))
	}
	if showPrivate {
		if ipid := mudaeAccountIPID(username); ipid != "" {
			if bal, err := db.GetPebbleBalance(ipid); err == nil {
				lines = append(lines, fmt.Sprintf("  MUDAE Pebbles: %d", bal))
			}
		}
	}
	if account, err := db.MudaeGetAccount(username); err == nil {
		var entries []db.MudaeCollectible
		if account.ShowcaseMode == "auto" {
			entries, _ = db.MudaeRarestCollectibles(username, account.ShowcaseSlots)
		} else if ids, err := db.MudaeShowcase(username); err == nil {
			for _, id := range ids {
				c, ok, err := db.MudaeCollectibleByID(id)
				if err == nil && ok && c.Owner == username && !c.Removed {
					entries = append(entries, c)
				}
			}
		}
		if len(entries) > 3 {
			entries = entries[:3]
		}
		if len(entries) > 0 {
			parts := make([]string, 0, len(entries))
			for _, c := range entries {
				parts = append(parts, fmt.Sprintf("%s %s", mudaeRarity(c.RarityID).Name, mudaeCharLabel(c.CharacterName, c.CharacterStatus)))
			}
			lines = append(lines, "  Showcase:    "+strings.Join(parts, " · "))
		}
	}
	return lines
}

// mudaePrintOfflineProfile renders a lightweight account profile for a player
// who is not connected. It deliberately omits playtime, tags and punishments.
func mudaePrintOfflineProfile(client *Client, username string) {
	var sb strings.Builder
	sb.WriteString("\n👤 Profile\n")
	sb.WriteString(fmt.Sprintf("  Account:     %s (offline)\n", username))
	lines := mudaeProfileLines(username, false)
	if len(lines) == 0 {
		sb.WriteString("  MUDAE:       no collection data")
	} else {
		sb.WriteString(strings.Join(lines, "\n"))
	}
	client.SendServerMessage(sb.String())
}

// cmdMudaePrivacy controls whether MUDAE shows the Pebble balance on profiles.
func cmdMudaePrivacy(client *Client, args []string) {
	username, ok := mudaeRequireAccount(client)
	if !ok {
		return
	}
	if len(args) != 2 || !strings.EqualFold(args[0], "pebbles") {
		client.SendServerMessage("Usage: /mudae privacy pebbles <on|off>")
		return
	}
	show := false
	switch strings.ToLower(args[1]) {
	case "on", "true", "yes":
		show = true
	case "off", "false", "no":
		show = false
	default:
		client.SendServerMessage("Usage: /mudae privacy pebbles <on|off>")
		return
	}
	if _, err := db.MudaeEnsureAccount(username, mudaeBaseShowcaseSlots(), time.Now().Unix()); err != nil {
		client.SendServerMessage("[MUDAE] Could not update your privacy setting.")
		return
	}
	if err := db.MudaeSetShowPebbles(username, show); err != nil {
		client.SendServerMessage("[MUDAE] Could not update your privacy setting.")
		return
	}
	if show {
		client.SendServerMessage("[MUDAE] Your Pebble balance is now visible on your profile.")
	} else {
		client.SendServerMessage("[MUDAE] Your Pebble balance is now hidden from your profile.")
	}
}
