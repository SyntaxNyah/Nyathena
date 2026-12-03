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

import "testing"

func TestMudaePaidPullUsesConfiguredPrice(t *testing.T) {
	withMudaeConfig(t, nil)
	if got := mudaePaidRollCost(); got != 200 {
		t.Fatalf("default paid roll cost = %d, want 200", got)
	}
	item, ok := mudaePaidPullShopItem()
	if !ok || item.Price != 200 || item.ID != "waifu_pull" {
		t.Fatalf("unexpected paid pull shop item: %+v ok=%v", item, ok)
	}
	config.MudaeConfig.PaidRollCost = 0
	if got := mudaePaidRollCost(); got != 0 {
		t.Fatalf("disabled paid roll cost = %d, want 0", got)
	}
	if _, ok := mudaePaidPullShopItem(); ok {
		t.Fatal("paid pull shop item should disappear when disabled")
	}
}

func TestPebbleDisplayNameNeverShowsIPID(t *testing.T) {
	if got := pebbleDisplayName(""); got != "Anonymous" {
		t.Fatalf("anonymous leaderboard name = %q, want %q", got, "Anonymous")
	}
	if got := pebbleDisplayName("TwilightSky"); got != "TwilightSky" {
		t.Fatalf("registered leaderboard name = %q, want %q", got, "TwilightSky")
	}
}
