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
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/MangosArentLiterature/Athena/internal/db"
	"github.com/MangosArentLiterature/Athena/internal/logger"
	"github.com/MangosArentLiterature/Athena/internal/settings"
)

// ── MUDAE core state ─────────────────────────────────────────────────────────
//
// Everything expensive or shared is published atomically. Command handlers
// read immutable snapshots; the only lock is held by a synchronisation, which
// runs in the background at startup and on explicit admin/reload requests.

type mudaeRarityDef struct {
	ID            int
	Key           string
	Name          string
	DefaultWeight float64
	DefaultSupply int64
	Compensation  int64
	Points        int64
}

// mudaeRarities is ordered from Common (0) to Omniversal (17). The order is
// part of the persisted contract: MUDAE_SUPPLY.RARITY_ID stores these IDs.
var mudaeRarities = []mudaeRarityDef{
	{0, "common", "Common", 40, 0, 0, 1},
	{1, "uncommon", "Uncommon", 25, 0, 0, 2},
	{2, "rare", "Rare", 15, 15, 100, 5},
	{3, "superrare", "Super Rare", 8, 12, 150, 10},
	{4, "bronze", "Bronze", 5, 10, 200, 20},
	{5, "epic", "Epic", 3, 8, 300, 30},
	{6, "silver", "Silver", 1.5, 6, 400, 50},
	{7, "ultrarare", "Ultra Rare", 1, 5, 500, 75},
	{8, "gold", "Gold", 0.7, 4, 750, 100},
	{9, "legendary", "Legendary", 0.4, 3, 1000, 250},
	{10, "platinum", "Platinum", 0.25, 3, 1500, 500},
	{11, "mythical", "Mythical", 0.1, 3, 2000, 1000},
	{12, "diamond", "Diamond", 0.05, 2, 3000, 2500},
	{13, "celestial", "Celestial", 0.025, 2, 4000, 5000},
	{14, "divine", "Divine", 0.015, 2, 5000, 10000},
	{15, "transcendent", "Transcendent", 0.007, 2, 7500, 25000},
	{16, "eternal", "Eternal", 0.002, 2, 10000, 50000},
	{17, "omniversal", "Omniversal", 0.001, 1, 15000, 100000},
}

const mudaeRarityCount = 18

type mudaeDistribution struct {
	total       float64
	cumulative  [mudaeRarityCount]float64
	probability [mudaeRarityCount]float64
	weights     [mudaeRarityCount]float64
}

type mudaePool struct {
	chars []db.MudaeCharacter
}

type mudaeSyncStatus struct {
	At          time.Time
	OK          bool
	SourceCount int
	Added       int
	Reactivated int
	Archived    int
	Message     string
}

var (
	mudaePoolPtr        atomic.Pointer[mudaePool]
	mudaeDistPtr        atomic.Pointer[mudaeDistribution]
	mudaeReady          atomic.Bool
	mudaeSyncMu         sync.Mutex
	mudaeLastSyncPtr    atomic.Pointer[mudaeSyncStatus]
	mudaeRateMu         sync.Mutex
	mudaeRateLast       = make(map[string]time.Time)
	mudaeRateMaxEntries = 4096
)

// mudaeCfg returns the active MUDAE config block, or nil when unavailable.
func mudaeCfg() *settings.MudaeConfig {
	if config == nil {
		return nil
	}
	return &config.MudaeConfig
}

// mudaeOn reports whether MUDAE is enabled. Safe with a nil config.
func mudaeOn() bool {
	return config != nil && config.MudaeOn()
}

// mudaeRarity returns the definition for id, falling back to Common.
func mudaeRarity(id int) mudaeRarityDef {
	if id < 0 || id >= len(mudaeRarities) {
		return mudaeRarities[0]
	}
	return mudaeRarities[id]
}

// mudaeRarityByKey resolves a lower-case rarity key ("superrare").
func mudaeRarityByKey(key string) (mudaeRarityDef, bool) {
	key = strings.ToLower(strings.TrimSpace(key))
	key = strings.ReplaceAll(key, " ", "")
	for _, r := range mudaeRarities {
		if r.Key == key {
			return r, true
		}
	}
	return mudaeRarityDef{}, false
}

// mudaeRarityByName resolves a display name case-insensitively.
func mudaeRarityByName(name string) (mudaeRarityDef, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, r := range mudaeRarities {
		if strings.ToLower(r.Name) == name || r.Key == strings.ReplaceAll(name, " ", "") {
			return r, true
		}
	}
	return mudaeRarityDef{}, false
}

// mudaeWeights returns the configured weights with a safe fallback.
func mudaeWeights() []float64 {
	cfg := mudaeCfg()
	if cfg != nil && len(cfg.RarityWeights) == mudaeRarityCount {
		valid := true
		for _, w := range cfg.RarityWeights {
			if w <= 0 || math.IsNaN(w) || math.IsInf(w, 0) {
				valid = false
				break
			}
		}
		if valid {
			out := make([]float64, mudaeRarityCount)
			copy(out, cfg.RarityWeights)
			return out
		}
		logger.LogWarningf("mudae: rarity_weights must contain 18 positive finite numbers; using defaults")
	}
	return append([]float64(nil), settings.DefaultMudaeRarityWeights...)
}

// mudaeSupplies returns the configured lifetime supplies with a safe fallback.
func mudaeSupplies() []int64 {
	cfg := mudaeCfg()
	if cfg != nil && len(cfg.LifetimeSupply) == mudaeRarityCount {
		valid := true
		for _, v := range cfg.LifetimeSupply {
			if v < 0 {
				valid = false
				break
			}
		}
		if valid {
			out := make([]int64, mudaeRarityCount)
			copy(out, cfg.LifetimeSupply)
			return out
		}
		logger.LogWarningf("mudae: lifetime_supply must contain 18 non-negative numbers; using defaults")
	}
	return append([]int64(nil), settings.DefaultMudaeLifetimeSupply...)
}

// mudaeCompensations returns configured sold-out compensation.
func mudaeCompensations() []int64 {
	cfg := mudaeCfg()
	if cfg != nil && len(cfg.Compensation) == mudaeRarityCount {
		out := make([]int64, mudaeRarityCount)
		copy(out, cfg.Compensation)
		return out
	}
	return append([]int64(nil), settings.DefaultMudaeCompensation...)
}

// mudaePoints returns configured rarity points.
func mudaePoints() []int64 {
	cfg := mudaeCfg()
	if cfg != nil && len(cfg.RarityPoints) == mudaeRarityCount {
		out := make([]int64, mudaeRarityCount)
		copy(out, cfg.RarityPoints)
		return out
	}
	return append([]int64(nil), settings.DefaultMudaeRarityPoints...)
}

// mudaeSupplyForRarity returns the configured default maximum for a rarity.
func mudaeSupplyForRarity(id int) int64 {
	s := mudaeSupplies()
	if id < 0 || id >= len(s) {
		return 0
	}
	return s[id]
}

func mudaeCompensationForRarity(id int) int64 {
	c := mudaeCompensations()
	if id < 0 || id >= len(c) {
		return 0
	}
	return c[id]
}

func mudaePointsForRarity(id int) int64 {
	p := mudaePoints()
	if id < 0 || id >= len(p) {
		return 0
	}
	return p[id]
}

// refreshMudaeDistribution precomputes the cumulative probability table. It
// runs at startup and after any config reload; rolls only read the snapshot.
func refreshMudaeDistribution() {
	weights := mudaeWeights()
	var dist mudaeDistribution
	for i, w := range weights {
		dist.weights[i] = w
		dist.total += w
	}
	cum := 0.0
	for i := 0; i < mudaeRarityCount; i++ {
		cum += dist.weights[i]
		dist.cumulative[i] = cum
		if dist.total > 0 {
			dist.probability[i] = dist.weights[i] / dist.total
		}
	}
	mudaeDistPtr.Store(&dist)
}

// mudaeDistributionSnapshot returns the current table, rebuilding it if a
// command somehow runs before initMudae.
func mudaeDistributionSnapshot() *mudaeDistribution {
	if d := mudaeDistPtr.Load(); d != nil {
		return d
	}
	refreshMudaeDistribution()
	return mudaeDistPtr.Load()
}

// mudaePickRarity selects a rarity from a uniform [0,1) sample. The table has
// 18 entries, so a linear scan is faster than binary search and allocation
// free on the command path.
func mudaePickRarity(sample float64) int {
	d := mudaeDistributionSnapshot()
	if d == nil || d.total <= 0 {
		return 0
	}
	target := sample * d.total
	for i, c := range d.cumulative {
		if target < c {
			return i
		}
	}
	return mudaeRarityCount - 1
}

// mudaeSetPool publishes a new active character snapshot.
func mudaeSetPool(chars []db.MudaeCharacter) {
	mudaePoolPtr.Store(&mudaePool{chars: chars})
}

func mudaePoolSnapshot() *mudaePool {
	if p := mudaePoolPtr.Load(); p != nil {
		return p
	}
	return &mudaePool{}
}

// mudaeRandomCharacter returns a uniformly selected active character.
func mudaeRandomCharacter() (db.MudaeCharacter, bool) {
	p := mudaePoolSnapshot()
	if len(p.chars) == 0 {
		return db.MudaeCharacter{}, false
	}
	return p.chars[rand.Intn(len(p.chars))], true
}

// mudaeCharLabel renders a character with the unobtainable tag where needed.
func mudaeCharLabel(name, status string) string {
	if status == db.MudaeStatusUnobtainable {
		return name + " [UNOBTAINABLE]"
	}
	return name
}

// mudaeDisplayName resolves the name used in announcements and records.
func mudaeDisplayName(client *Client) string {
	if client == nil {
		return "Someone"
	}
	if name := strings.TrimSpace(client.OOCName()); name != "" {
		return name
	}
	if client.Authenticated() && client.ModName() != "" {
		return client.ModName()
	}
	return "Someone"
}

// mudaeAccountName returns the authenticated account name or "".
func mudaeAccountName(client *Client) string {
	if client == nil || !client.Authenticated() {
		return ""
	}
	return strings.TrimSpace(client.ModName())
}

// mudaeRateLimited applies a tiny bounded in-memory rate limit to read-only
// commands. It never touches the database. The map is capped and simply
// cleared if it grows beyond the cap; this is a flood guard, not accounting.
func mudaeRateLimited(username, class string, seconds int) bool {
	if seconds <= 0 || username == "" {
		return false
	}
	key := username + "|" + class
	now := time.Now()
	mudaeRateMu.Lock()
	defer mudaeRateMu.Unlock()
	if len(mudaeRateLast) >= mudaeRateMaxEntries {
		mudaeRateLast = make(map[string]time.Time)
	}
	if last, ok := mudaeRateLast[key]; ok && now.Sub(last) < time.Duration(seconds)*time.Second {
		return true
	}
	mudaeRateLast[key] = now
	return false
}

// mudaeHoursToSeconds converts a configured hour count to seconds.
func mudaeHoursToSeconds(hours int) int64 {
	if hours <= 0 {
		return 0
	}
	return int64(hours) * 3600
}

// mudaeStrictSource reads characters.txt directly and rejects the whole file
// if any line is invalid. This is deliberately stricter than settings.LoadFile
// (which skips bad lines): a partially-read source must never cause MUDAE to
// archive characters it simply could not parse.
func mudaeStrictSource() ([]string, error) {
	path := filepath.Join(settings.ConfigPath, "characters.txt")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read characters.txt: %w", err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("characters.txt is empty")
	}
	cfg := mudaeCfg()
	maxNames := 200000
	maxLen := 64
	if cfg != nil {
		if cfg.MaxSourceCharacterCount > 0 {
			maxNames = cfg.MaxSourceCharacterCount
		}
		if cfg.MaxCharacterNameLength > 0 {
			maxLen = cfg.MaxCharacterNameLength
		}
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	seen := make(map[string]struct{}, len(lines))
	for i, line := range lines {
		name := strings.TrimSpace(line)
		if name == "" {
			continue
		}
		if !utf8.ValidString(name) {
			return nil, fmt.Errorf("characters.txt line %d is not valid UTF-8", i+1)
		}
		if len(name) > maxLen {
			return nil, fmt.Errorf("characters.txt line %d exceeds %d characters", i+1, maxLen)
		}
		for _, r := range name {
			if unicode.IsControl(r) || r == '#' || r == '%' || r == '|' {
				return nil, fmt.Errorf("characters.txt line %d contains a forbidden character", i+1)
			}
		}
		lower := strings.ToLower(name)
		if _, dup := seen[lower]; dup {
			return nil, fmt.Errorf("characters.txt contains duplicate character %q", name)
		}
		seen[lower] = struct{}{}
		out = append(out, name)
		if len(out) > maxNames {
			return nil, fmt.Errorf("characters.txt exceeds the %d character limit", maxNames)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("characters.txt contains no valid characters")
	}
	return out, nil
}
