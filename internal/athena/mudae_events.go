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
	"sync"
	"time"

	"github.com/MangosArentLiterature/Athena/internal/db"
)

var (
	mudaeEventMu      sync.Mutex
	mudaeEventWeights [mudaeRarityCount]float64
	mudaeEventExpiry  time.Time
)

// mudaeEventWeightsSnapshot returns the current weights after active event
// multipliers. Results are cached for 30 seconds, so rolls never touch the
// database for event data on the hot path.
func mudaeEventWeightsSnapshot() [mudaeRarityCount]float64 {
	mudaeEventMu.Lock()
	defer mudaeEventMu.Unlock()
	now := time.Now()
	if now.Before(mudaeEventExpiry) {
		return mudaeEventWeights
	}
	base := mudaeWeights()
	for i, w := range base {
		mudaeEventWeights[i] = w
	}
	events, err := db.MudaeActiveEvents(now.Unix())
	if err == nil {
		for _, e := range events {
			mults := mudaeParseEventMultipliers(e.WeightMultipliers)
			for i := 0; i < mudaeRarityCount; i++ {
				mudaeEventWeights[i] *= mults[i]
				if mudaeEventWeights[i] < 0 {
					mudaeEventWeights[i] = 0
				}
			}
		}
	}
	mudaeEventExpiry = now.Add(30 * time.Second)
	return mudaeEventWeights
}

func mudaeParseEventMultipliers(raw string) [mudaeRarityCount]float64 {
	var out [mudaeRarityCount]float64
	for i := range out {
		out[i] = 1
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return out
	}
	parts := strings.Split(raw, ",")
	values := make([]float64, 0, len(parts))
	for _, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || v < 0 {
			continue
		}
		values = append(values, v)
	}
	if len(values) == 1 {
		for i := range out {
			out[i] = values[0]
		}
		return out
	}
	for i := 0; i < len(values) && i < mudaeRarityCount; i++ {
		out[i] = values[i]
	}
	return out
}

// mudaeValidateEventMultipliers accepts one multiplier for every tier or
// exactly 18 comma-separated non-negative numbers.
func mudaeValidateEventMultipliers(raw string) bool {
	parts := strings.Split(raw, ",")
	if len(parts) != 1 && len(parts) != mudaeRarityCount {
		return false
	}
	for _, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || v < 0 {
			return false
		}
	}
	return true
}

// mudaePickRarityWithWeights selects a rarity from an arbitrary weight set.
func mudaePickRarityWithWeights(weights [mudaeRarityCount]float64, sample float64) int {
	total := 0.0
	for _, w := range weights {
		total += w
	}
	if total <= 0 {
		return 0
	}
	target := sample * total
	cum := 0.0
	for i, w := range weights {
		cum += w
		if target < cum {
			return i
		}
	}
	return mudaeRarityCount - 1
}

// cmdMudaeAdminEvent manages seasonal events.
func cmdMudaeAdminEvent(client *Client, actor string, args []string, now int64) {
	if len(args) == 0 || strings.EqualFold(args[0], "list") {
		events, err := db.MudaeEvents()
		if err != nil {
			client.SendServerMessage("[MUDAE] Could not read events.")
			return
		}
		if len(events) == 0 {
			client.SendServerMessage("[MUDAE] No events configured.")
			return
		}
		var sb strings.Builder
		sb.WriteString("[MUDAE] Events:\n")
		for _, e := range events {
			state := "ended"
			if now >= e.StartsAt && now < e.EndsAt {
				state = "ACTIVE"
			} else if now < e.StartsAt {
				state = "upcoming"
			}
			sb.WriteString(fmt.Sprintf("  #%d %s — %s — multipliers %s — until %s\n",
				e.ID, e.Name, state, e.WeightMultipliers, mudaeDate(e.EndsAt)))
		}
		client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
		return
	}
	switch strings.ToLower(args[0]) {
	case "add":
		if len(args) < 3 {
			client.SendServerMessage("Usage: /mudae admin event add <name> <hours> [multiplier|18 comma-separated multipliers]")
			return
		}
		hours, err := strconv.Atoi(args[2])
		if err != nil || hours <= 0 || hours > 24*365 {
			client.SendServerMessage("Invalid event duration in hours.")
			return
		}
		multipliers := ""
		if len(args) > 3 {
			multipliers = strings.Join(args[3:], ",")
			if !mudaeValidateEventMultipliers(multipliers) {
				client.SendServerMessage("Invalid multipliers.")
				return
			}
		}
		id, err := db.MudaeCreateEvent(args[1], now, now+int64(hours)*3600, multipliers, "")
		if err != nil {
			client.SendServerMessage("[MUDAE] Could not create event: " + err.Error())
			return
		}
		db.MudaeLogAdmin(actor, "event_add", args[1], fmt.Sprintf("id=%d hours=%d multipliers=%s", id, hours, multipliers), now) //nolint:errcheck
		sendGlobalServerMessage(fmt.Sprintf("[MUDAE] Event started: %s!", args[1]))
		client.SendServerMessage(fmt.Sprintf("[MUDAE] Event #%d started for %dh.", id, hours))
	case "stop":
		if len(args) != 2 {
			client.SendServerMessage("Usage: /mudae admin event stop <event_id>")
			return
		}
		id, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil || id <= 0 {
			client.SendServerMessage("Invalid event ID.")
			return
		}
		if err := db.MudaeStopEvent(id, now); err != nil {
			client.SendServerMessage("[MUDAE] Could not stop that event.")
			return
		}
		db.MudaeLogAdmin(actor, "event_stop", strconv.FormatInt(id, 10), "", now) //nolint:errcheck
		client.SendServerMessage(fmt.Sprintf("[MUDAE] Event #%d stopped.", id))
	default:
		client.SendServerMessage("Usage: /mudae admin event <list|add|stop>")
	}
}
