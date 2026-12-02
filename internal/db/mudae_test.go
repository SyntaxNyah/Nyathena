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

package db

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func setupMudaeTestDB(t *testing.T) func() {
	t.Helper()
	dir := t.TempDir()
	DBPath = filepath.Join(dir, "mudae-test.db")
	if err := Open(); err != nil {
		t.Fatalf("Open: %v", err)
	}
	return func() {
		Close()
		_ = os.Remove(DBPath)
	}
}

func TestMudaeSyncArchivesAndReactivatesWithoutDeletingSupply(t *testing.T) {
	defer setupMudaeTestDB(t)()
	now := int64(1_700_000_000)

	res, err := MudaeSyncCharacters([]string{"Alpha", "Beta", "Gamma"}, true, now)
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	if res.Added != 3 {
		t.Fatalf("expected 3 added, got %d", res.Added)
	}
	active, err := MudaeActiveCharacters()
	if err != nil {
		t.Fatalf("active: %v", err)
	}
	if len(active) != 3 {
		t.Fatalf("expected 3 active, got %d", len(active))
	}
	beta, ok, err := MudaeCharacterByName("Beta")
	if err != nil || !ok {
		t.Fatalf("Beta lookup: ok=%v err=%v", ok, err)
	}

	// Create a supply row for Beta, then archive it and re-add it. Supply must
	// survive both transitions unchanged.
	if _, err := MudaeRoll("alice", "ip-alice", beta.ID, 2, 5, 15, 100, 0, true, false, 3, now); err != nil {
		t.Fatalf("roll beta: %v", err)
	}
	before, err := MudaeSupplyFor(beta.ID, 2, 15)
	if err != nil {
		t.Fatalf("supply before: %v", err)
	}

	res, err = MudaeSyncCharacters([]string{"Alpha", "Gamma"}, true, now+1)
	if err != nil {
		t.Fatalf("archive sync: %v", err)
	}
	if res.Archived != 1 {
		t.Fatalf("expected 1 archived, got %d", res.Archived)
	}
	beta, ok, err = MudaeCharacterByName("Beta")
	if err != nil || !ok {
		t.Fatalf("Beta after archive: ok=%v err=%v", ok, err)
	}
	if beta.Status != MudaeStatusUnobtainable {
		t.Fatalf("expected Beta unobtainable, got %q", beta.Status)
	}
	if beta.ID == 0 {
		t.Fatal("character ID was not stable")
	}
	after, err := MudaeSupplyFor(beta.ID, 2, 15)
	if err != nil {
		t.Fatalf("supply after: %v", err)
	}
	if after.TotalIssued != before.TotalIssued || after.MaxSupply != before.MaxSupply {
		t.Fatalf("supply changed across archive: before=%+v after=%+v", before, after)
	}

	res, err = MudaeSyncCharacters([]string{"Alpha", "Beta", "Gamma"}, true, now+2)
	if err != nil {
		t.Fatalf("reactivate sync: %v", err)
	}
	if res.Reactivated != 1 {
		t.Fatalf("expected 1 reactivated, got %d", res.Reactivated)
	}
	beta, ok, err = MudaeCharacterByName("Beta")
	if err != nil || !ok {
		t.Fatalf("Beta after reactivate: ok=%v err=%v", ok, err)
	}
	if beta.Status != MudaeStatusActive {
		t.Fatalf("expected Beta active, got %q", beta.Status)
	}
}

func TestMudaeRollSupplyIsAtomicAndCompensates(t *testing.T) {
	defer setupMudaeTestDB(t)()
	now := int64(1_700_000_000)
	if _, err := MudaeSyncCharacters([]string{"Rena"}, true, now); err != nil {
		t.Fatalf("sync: %v", err)
	}
	char, ok, err := MudaeCharacterByName("Rena")
	if err != nil || !ok {
		t.Fatalf("Rena lookup: ok=%v err=%v", ok, err)
	}

	res, err := MudaeRoll("alice", "ip-alice", char.ID, 17, 100000, 1, 15000, 43200, true, true, 3, now)
	if err != nil {
		t.Fatalf("first roll: %v", err)
	}
	if res.SoldOut || res.CollectibleID == 0 {
		t.Fatalf("expected issued collectible, got %+v", res)
	}
	if !res.FirstEdition {
		t.Fatal("expected first edition")
	}

	// Same account, same instant: the cooldown must reject the duplicate.
	if _, err := MudaeRoll("alice", "ip-alice", char.ID, 17, 100000, 1, 15000, 43200, true, true, 3, now); err == nil {
		t.Fatal("expected duplicate roll to fail on cooldown")
	} else {
		var cd *MudaeCooldownError
		if !errors.As(err, &cd) || cd.Remaining <= 0 {
			t.Fatalf("expected MudaeCooldownError, got %v", err)
		}
	}

	// A different account gets sold-out compensation instead of a second copy.
	res2, err := MudaeRoll("bob", "ip-bob", char.ID, 17, 100000, 1, 15000, 43200, true, true, 3, now)
	if err != nil {
		t.Fatalf("second roll: %v", err)
	}
	if !res2.SoldOut || !res2.Compensated {
		t.Fatalf("expected sold-out compensation, got %+v", res2)
	}
	if res2.Compensation != 15000 || res2.PebbleBalance != 15000 {
		t.Fatalf("unexpected compensation: %+v", res2)
	}

	supply, err := MudaeSupplyFor(char.ID, 17, 1)
	if err != nil {
		t.Fatalf("supply: %v", err)
	}
	if supply.TotalIssued != 1 || supply.CurrentExisting != 1 || !supply.Retired {
		t.Fatalf("unexpected supply after rolls: %+v", supply)
	}
	if supply.Remaining() != 0 {
		t.Fatalf("expected zero remaining, got %d", supply.Remaining())
	}
}

func TestMudaeSearchEscapesWildcards(t *testing.T) {
	defer setupMudaeTestDB(t)()
	if _, err := MudaeSyncCharacters([]string{"Rena", "Ryuuguu", "100% Angel"}, true, 1); err != nil {
		t.Fatalf("sync: %v", err)
	}
	matches, err := MudaeSearchCharacters("100%", 10)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(matches) != 1 || matches[0].Name != "100% Angel" {
		t.Fatalf("wildcard escaping failed: %+v", matches)
	}
	matches, err = MudaeSearchCharacters("%", 10)
	if err != nil {
		t.Fatalf("search percent: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected only the literal %% match, got %d", len(matches))
	}
}
