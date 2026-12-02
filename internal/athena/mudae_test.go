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
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MangosArentLiterature/Athena/internal/area"
	"github.com/MangosArentLiterature/Athena/internal/db"
	"github.com/MangosArentLiterature/Athena/internal/settings"
)

func withMudaeConfig(t *testing.T, mutate func(*settings.MudaeConfig)) {
	t.Helper()
	old := config
	cfg := settings.DefaultConfig()
	cfg.MudaeConfig.Enabled = true
	if mutate != nil {
		mutate(&cfg.MudaeConfig)
	}
	config = cfg
	refreshMudaeDistribution()
	t.Cleanup(func() {
		config = old
		refreshMudaeDistribution()
	})
}

func TestMudaeDistributionNormalisesWeights(t *testing.T) {
	withMudaeConfig(t, nil)
	d := mudaeDistributionSnapshot()
	var sum float64
	for _, p := range d.probability {
		sum += p
	}
	if math.Abs(sum-1) > 1e-9 {
		t.Fatalf("probabilities sum to %v, want 1", sum)
	}
	// 40 / 100.055 = 0.399780...
	if got := d.probability[0] * 100; math.Abs(got-39.978) > 0.01 {
		t.Fatalf("common probability %.4f, want ~39.978", got)
	}
	// Ultra Rare is the first sub-1%% tier with the default weights.
	if d.probability[7]*100 >= 1 {
		t.Fatalf("ultra rare probability %.6f should be below 1%%", d.probability[7]*100)
	}
	if d.probability[6]*100 <= 1 {
		t.Fatalf("silver probability %.6f should be above 1%%", d.probability[6]*100)
	}
}

func TestMudaeWhoArgsRarityFilters(t *testing.T) {
	tests := []struct {
		args   []string
		name   string
		rarity int
		ok     bool
	}{
		{[]string{"Rena"}, "Rena", -1, true},
		{[]string{"Rena", "gold"}, "Rena", 8, true},
		{[]string{"gold", "Rena"}, "Rena", 8, true},
		{[]string{"Rena", "Ryugu", "gold"}, "Rena Ryugu", 8, true},
		{[]string{}, "", -1, false},
	}
	for _, tc := range tests {
		name, rarity, ok := parseMudaeWhoArgs(tc.args)
		if name != tc.name || rarity != tc.rarity || ok != tc.ok {
			t.Fatalf("parseMudaeWhoArgs(%q) = (%q, %d, %v), want (%q, %d, %v)",
				tc.args, name, rarity, ok, tc.name, tc.rarity, tc.ok)
		}
	}
}

func TestMudaeRarityPageArgs(t *testing.T) {
	tests := []struct {
		args   []string
		rarity int
		page   int
		ok     bool
	}{
		{[]string{"gold"}, 8, 1, true},
		{[]string{"Gold", "2"}, 8, 2, true},
		{[]string{"gold", "0"}, -1, 0, false},
		{[]string{"gold", "Rena"}, -1, 0, false},
		{[]string{"Rena", "gold"}, -1, 0, false},
		{[]string{}, -1, 0, false},
	}
	for _, tc := range tests {
		rarity, page, ok := parseMudaeRarityPage(tc.args)
		if rarity != tc.rarity || page != tc.page || ok != tc.ok {
			t.Fatalf("parseMudaeRarityPage(%q) = (%d, %d, %v), want (%d, %d, %v)",
				tc.args, rarity, page, ok, tc.rarity, tc.page, tc.ok)
		}
	}
}

func TestMudaeCollectibleLineSeparatesTags(t *testing.T) {
	at := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC).Unix()
	got := mudaeCollectibleLine(db.MudaeCollectible{
		ID: 9, RarityID: 2, CharacterName: "one", FirstEdition: true,
		State: "owned", AcquiredAt: at,
	})
	want := `#9 "one" — RARE · ✦FE · 2026-12-02`
	if got != want {
		t.Fatalf("collectible line = %q, want %q", got, want)
	}
	got = mudaeCollectibleLine(db.MudaeCollectible{
		ID: 10, RarityID: 2, CharacterName: "one", CharacterStatus: db.MudaeStatusUnobtainable,
		FirstEdition: true, Locked: true, State: "owned", AcquiredAt: at,
	})
	want = `#10 "one" — RARE · [UNOBTAINABLE] · ✦FE · 🔒 · 2026-12-02`
	if got != want {
		t.Fatalf("tagged collectible line = %q, want %q", got, want)
	}
}

func TestMudaeGlobalAnnouncementThreshold(t *testing.T) {
	withMudaeConfig(t, func(c *settings.MudaeConfig) {
		c.GlobalAnnounceBelowPercent = 1.0
		c.GlobalAnnounceBasis = "probability"
	})
	if mudaeRollQualifiesGlobal(6) {
		t.Fatal("silver should not qualify globally")
	}
	for _, id := range []int{7, 8, 9, 12, 17} {
		if !mudaeRollQualifiesGlobal(id) {
			t.Fatalf("rarity %d should qualify globally", id)
		}
	}
	if mudaeGlobalRepeat() != 2 {
		t.Fatalf("expected 2 global repeats, got %d", mudaeGlobalRepeat())
	}
}

func TestMudaeGlobalAnnouncementWeightBasis(t *testing.T) {
	withMudaeConfig(t, func(c *settings.MudaeConfig) {
		c.GlobalAnnounceBelowPercent = 1.0
		c.GlobalAnnounceBasis = "weight"
	})
	// Ultra Rare's raw weight is exactly 1, so "< 1" is false.
	if mudaeRollQualifiesGlobal(7) {
		t.Fatal("ultra rare weight 1 should not qualify under a strict weight threshold")
	}
	if !mudaeRollQualifiesGlobal(8) {
		t.Fatal("gold weight 0.7 should qualify under a weight threshold")
	}
}

func TestMudaeAnnouncementTemplatesEscalate(t *testing.T) {
	if len(mudaeRollTemplates) != mudaeRarityCount {
		t.Fatalf("expected %d template groups, got %d", mudaeRarityCount, len(mudaeRollTemplates))
	}
	for id, group := range mudaeRollTemplates {
		if len(group) < 2 {
			t.Fatalf("rarity %d has only %d announcement variant(s)", id, len(group))
		}
	}
	common := mudaeFormatAnnouncement(mudaeRollTemplates[0][0], "Häschen", "Phoenix", "Common")
	if !strings.Contains(common, "Häschen") || !strings.Contains(common, "Phoenix") {
		t.Fatalf("template placeholders not replaced: %q", common)
	}
	omni := strings.Join(mudaeRollTemplates[17], " ")
	if !strings.Contains(omni, "OMNIVERSAL") || !strings.Contains(omni, "ONLY") {
		t.Fatalf("omniversal templates should be unmistakable: %q", omni)
	}
}

func TestMudaeStrictSourceRejectsBadFiles(t *testing.T) {
	oldPath := settings.ConfigPath
	settings.ConfigPath = t.TempDir()
	t.Cleanup(func() { settings.ConfigPath = oldPath })

	write := func(t *testing.T, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(settings.ConfigPath, "characters.txt"), []byte(body), 0o600); err != nil {
			t.Fatalf("write: %v", err)
		}
	}

	write(t, "Rena\nPhoenix\n")
	names, err := mudaeStrictSource()
	if err != nil {
		t.Fatalf("valid source: %v", err)
	}
	if len(names) != 2 || names[0] != "Rena" {
		t.Fatalf("unexpected source: %+v", names)
	}

	write(t, "Rena\nrena\n")
	if _, err := mudaeStrictSource(); err == nil {
		t.Fatal("expected duplicate rejection")
	}
	write(t, "Rena#Broken\n")
	if _, err := mudaeStrictSource(); err == nil {
		t.Fatal("expected forbidden-character rejection")
	}
	write(t, "")
	if _, err := mudaeStrictSource(); err == nil {
		t.Fatal("expected empty-file rejection")
	}
}

func TestMudaeRateLimitIsBounded(t *testing.T) {
	oldMax := mudaeRateMaxEntries
	mudaeRateMaxEntries = 2
	t.Cleanup(func() { mudaeRateMaxEntries = oldMax })
	if mudaeRateLimited("alice", "info", 60) {
		t.Fatal("first call should pass")
	}
	if !mudaeRateLimited("alice", "info", 60) {
		t.Fatal("second immediate call should be limited")
	}
	// Filling beyond the cap resets the map rather than growing forever.
	_ = mudaeRateLimited("bob", "info", 60)
	_ = mudaeRateLimited("carol", "info", 60)
	if mudaeRateLimited("alice", "info", 60) {
		t.Fatal("map reset should have cleared alice's entry")
	}
}
func TestMudaeRequiresLoginForActionsButNotHelp(t *testing.T) {
	withMudaeConfig(t, nil)

	conn := &captureConn{}
	client := &Client{conn: conn, uid: 1, ipid: "ip-logged-out", char: -1, jailAreaID: -1}
	cmdMudae(client, []string{"bid", "1", "10"}, "usage")
	if out := conn.String(); !strings.Contains(out, "logged into an AO account") {
		t.Fatalf("bidding should require login, got:\n%s", out)
	}

	conn2 := &captureConn{}
	client2 := &Client{conn: conn2, uid: 2, ipid: "ip-logged-out-2", char: -1, jailAreaID: -1}
	cmdMudae(client2, []string{"help"}, "usage")
	out := conn2.String()
	if !strings.Contains(out, "MUDAE Commands") {
		t.Fatalf("help should remain available while logged out, got:\n%s", out)
	}
	if strings.Contains(out, "logged into an AO account to use MUDAE") {
		t.Fatalf("help was incorrectly gated:\n%s", out)
	}

	conn3 := &captureConn{}
	client3 := &Client{conn: conn3, uid: 3, ipid: "ip-logged-out-3", char: -1, jailAreaID: -1}
	cmdMudae(client3, []string{"roll"}, "usage")
	if out := conn3.String(); !strings.Contains(out, "logged into an AO account") {
		t.Fatalf("rolling should require login, got:\n%s", out)
	}
}

func TestMudaeSubOnePercentAnnouncementIsGlobalTwice(t *testing.T) {
	withMudaeConfig(t, func(c *settings.MudaeConfig) {
		c.AnnounceArea = true
		c.GlobalAnnounceBelowPercent = 1.0
		c.GlobalAnnounceBasis = "probability"
		c.GlobalAnnounceRepeat = 2
	})
	newTestClients(t)
	a := area.NewArea(area.AreaData{Name: "Courtroom"}, 5, 10, area.EviAny)
	conn := &captureConn{}
	client := &Client{conn: conn, uid: 1, ipid: "ip-mudae", area: a, char: -1, jailAreaID: -1}
	clients.AddClient(client)

	// Ultra Rare is below 1% with the default weights: one area line plus two
	// global lines.
	mudaeAnnounceRoll(client, db.MudaeRollResult{CharacterName: "UltraRena", RarityID: 7})
	out := conn.String()
	if got := strings.Count(out, "UltraRena"); got != 3 {
		t.Fatalf("expected 3 UltraRena announcements (area + 2 global), got %d:\n%s", got, out)
	}

	// Silver is above 1%: area only.
	conn2 := &captureConn{}
	client2 := &Client{conn: conn2, uid: 2, ipid: "ip-mudae-2", area: a, char: -1, jailAreaID: -1}
	clients.AddClient(client2)
	mudaeAnnounceRoll(client2, db.MudaeRollResult{CharacterName: "SilverRena", RarityID: 6})
	if got := strings.Count(conn2.String(), "SilverRena"); got != 1 {
		t.Fatalf("expected area-only announcement for silver, got %d:\n%s", got, conn2.String())
	}
}
