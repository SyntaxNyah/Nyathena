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
	"github.com/MangosArentLiterature/Athena/internal/logger"
	"github.com/MangosArentLiterature/Athena/internal/settings"
)

// initMudae is called once NewServer has published the character list. The
// first synchronisation runs on a background goroutine: server boot, login,
// chat and normal AO character selection never wait for MUDAE. Rolling is
// disabled until the first sync completes successfully.
func initMudae(conf *settings.Config) {
	if conf == nil || !conf.MudaeOn() {
		mudaeReady.Store(false)
		return
	}
	refreshMudaeDistribution()
	mudaeReady.Store(false)
	startupCutoff := time.Now().Unix()
	go func() {
		if cleanup, err := db.MudaeCancelActiveListingsOnStartup(startupCutoff, time.Now().Unix()); err != nil {
			logger.LogErrorf("MUDAE: startup auction cleanup failed: %v", err)
		} else {
			logger.LogInfof("MUDAE: startup cleanup cancelled %d auction(s) and %d exchange listing(s), refunded %d bid(s) (%d Pebbles)",
				cleanup.AuctionsCancelled, cleanup.AHTradesCancelled, cleanup.BidsRefunded, cleanup.PebblesRefunded)
			if len(cleanup.SkippedListings) > 0 {
				logger.LogWarningf("MUDAE: could not cancel listing(s) %v at startup; left active for admin review", cleanup.SkippedListings)
			}
		}
		status := mudaeSyncNow(true, false)
		if status.OK {
			logger.LogInfof("MUDAE: startup sync complete (%d source, %d added, %d reactivated, %d archived) in %s",
				status.SourceCount, status.Added, status.Reactivated, status.Archived,
				time.Since(status.At).Round(time.Millisecond))
		} else {
			logger.LogErrorf("MUDAE: startup sync failed, rolling disabled: %s", status.Message)
		}
	}()
	if conf.AuctionSweepSeconds > 0 {
		go mudaeAuctionSweepLoop(time.Duration(conf.AuctionSweepSeconds) * time.Second)
	}
}

// mudaeStartupSync is separated for tests and admin commands.
func mudaeStartupSync() mudaeSyncStatus {
	return mudaeSyncNow(true, false)
}

// mudaeSyncNow performs a strict, guarded synchronisation against the current
// characters.txt. A failed source read or a suspicious mass removal leaves the
// existing pool untouched and disables rolling until an admin forces a sync.
func mudaeSyncNow(archiveMissing, force bool) mudaeSyncStatus {
	source, err := mudaeStrictSource()
	if err != nil {
		status := mudaeSyncStatus{At: time.Now(), OK: false, Message: err.Error()}
		mudaeLastSyncPtr.Store(&status)
		mudaeReady.Store(false)
		db.MudaeLogSync(time.Now().Unix(), 0, 0, 0, 0, "failed", err.Error()) //nolint:errcheck
		logger.LogErrorf("MUDAE: refusing to sync characters: %v", err)
		return status
	}
	return mudaeSyncWithSource(source, archiveMissing, force)
}

// mudaeSyncWithSource applies an already-validated source list. It is used by
// /reload, which has already parsed the file, and by the startup path.
func mudaeSyncWithSource(source []string, archiveMissing, force bool) mudaeSyncStatus {
	mudaeSyncMu.Lock()
	defer mudaeSyncMu.Unlock()

	status := mudaeSyncStatus{At: time.Now(), SourceCount: len(source)}
	activeBefore, err := db.MudaeActiveCount()
	if err != nil {
		status.Message = fmt.Sprintf("read active character count: %v", err)
		mudaeLastSyncPtr.Store(&status)
		mudaeReady.Store(false)
		return status
	}
	cfg := mudaeCfg()
	ratio := 0.5
	if cfg != nil {
		ratio = cfg.SyncMassArchiveRatio
	}
	if !force && archiveMissing && activeBefore > 0 && ratio > 0 {
		minimum := int(float64(activeBefore) * ratio)
		if len(source) < minimum {
			status.Message = fmt.Sprintf(
				"refusing mass archive: source has %d characters, known active pool is %d (minimum %d). Use /mudae admin sync force to override.",
				len(source), activeBefore, minimum)
			mudaeLastSyncPtr.Store(&status)
			mudaeReady.Store(false)
			db.MudaeLogSync(time.Now().Unix(), len(source), 0, 0, 0, "failed", status.Message) //nolint:errcheck
			logger.LogErrorf("MUDAE: %s", status.Message)
			return status
		}
	}

	res, err := db.MudaeSyncCharacters(source, archiveMissing, time.Now().Unix())
	if err != nil {
		status.Message = fmt.Sprintf("database sync: %v", err)
		mudaeLastSyncPtr.Store(&status)
		mudaeReady.Store(false)
		db.MudaeLogSync(time.Now().Unix(), len(source), 0, 0, 0, "failed", status.Message) //nolint:errcheck
		logger.LogErrorf("MUDAE: %s", status.Message)
		return status
	}
	active, err := db.MudaeActiveCharacters()
	if err != nil {
		status.Message = fmt.Sprintf("load active pool: %v", err)
		mudaeLastSyncPtr.Store(&status)
		mudaeReady.Store(false)
		db.MudaeLogSync(time.Now().Unix(), res.SourceCount, res.Added, res.Reactivated, res.Archived, "failed", status.Message) //nolint:errcheck
		return status
	}
	mudaeSetPool(active)
	status.OK = len(active) > 0
	status.Added = res.Added
	status.Reactivated = res.Reactivated
	status.Archived = res.Archived
	status.SourceCount = res.SourceCount
	if status.OK {
		if err := mudaeLoadFranchises(); err != nil {
			logger.LogWarningf("MUDAE: franchise metadata not loaded: %v", err)
		}
	}
	status.Message = fmt.Sprintf("active=%d added=%d reactivated=%d archived=%d skipped=%t",
		len(active), res.Added, res.Reactivated, res.Archived, res.Skipped)
	mudaeReady.Store(status.OK)
	mudaeLastSyncPtr.Store(&status)
	db.MudaeLogSync(time.Now().Unix(), res.SourceCount, res.Added, res.Reactivated, res.Archived,
		map[bool]string{true: "ok", false: "empty"}[status.OK], mudaeSyncLogDetails(res)) //nolint:errcheck
	if status.OK {
		mudaePruneOptionalLogs()
	}
	return status
}

// mudaePruneOptionalLogs applies configured retention to optional logs only.
func mudaePruneOptionalLogs() {
	cfg := mudaeCfg()
	if cfg == nil || (cfg.RollLogRetentionDays <= 0 && cfg.SyncLogRetentionDays <= 0) {
		return
	}
	n, err := db.MudaePruneLogs(cfg.RollLogRetentionDays, cfg.SyncLogRetentionDays, time.Now().Unix())
	if err != nil {
		logger.LogWarningf("MUDAE: log pruning failed: %v", err)
		return
	}
	if n > 0 {
		logger.LogInfof("MUDAE: pruned %d optional log row(s)", n)
	}
}

// mudaeSyncLogDetails records the character names whose status changed, capped
// so a large first import cannot balloon the log row.
func mudaeSyncLogDetails(res db.MudaeSyncResult) string {
	return fmt.Sprintf("added=[%s] reactivated=[%s] archived=[%s] %s",
		strings.Join(res.AddedNames, ", "),
		strings.Join(res.ReactivatedNames, ", "),
		strings.Join(res.ArchivedNames, ", "),
		res.Reason)
}

// mudaeReloadSync is called by ReloadConfig after characters.txt has been
// validated and published. Hot reloads are append-only in Nyathena, so this
// never archives; it only adds newly appended characters.
func mudaeReloadSync(chars []string) {
	if !mudaeOn() || len(chars) == 0 {
		return
	}
	status := mudaeSyncWithSource(chars, false, false)
	if status.OK {
		logger.LogInfof("MUDAE: characters.txt reload sync: %s", status.Message)
	} else {
		logger.LogErrorf("MUDAE: characters.txt reload sync failed: %s", status.Message)
	}
}

// mudaeSyncStatusText renders the last synchronisation for admin output.
func mudaeSyncStatusText() string {
	s := mudaeLastSyncPtr.Load()
	if s == nil {
		return "MUDAE has not synchronised yet."
	}
	state := "FAILED"
	if s.OK {
		state = "OK"
	}
	return fmt.Sprintf("MUDAE sync %s at %s\n  source=%d added=%d reactivated=%d archived=%d\n  %s",
		state, s.At.Format(time.RFC3339), s.SourceCount, s.Added, s.Reactivated, s.Archived, s.Message)
}
