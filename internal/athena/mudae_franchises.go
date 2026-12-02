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
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/MangosArentLiterature/Athena/internal/db"
	"github.com/MangosArentLiterature/Athena/internal/logger"
	"github.com/MangosArentLiterature/Athena/internal/settings"
)

type mudaeFranchiseFile struct {
	Franchises map[string][]string `toml:"Franchises"`
}

// mudaeLoadFranchises reads config/mudae_franchises.toml and replaces the
// franchise metadata. A missing file is a no-op; a malformed file is logged
// and leaves the previous metadata untouched.
func mudaeLoadFranchises() error {
	path := filepath.Join(settings.ConfigPath, "mudae_franchises.toml")
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var file mudaeFranchiseFile
	if _, err := toml.DecodeFile(path, &file); err != nil {
		return fmt.Errorf("decode mudae_franchises.toml: %w", err)
	}
	if len(file.Franchises) == 0 {
		return nil
	}
	entries := make(map[string][]int, len(file.Franchises))
	var missing []string
	for franchise, names := range file.Franchises {
		franchise = strings.TrimSpace(franchise)
		if franchise == "" {
			continue
		}
		seen := make(map[int]struct{}, len(names))
		for _, name := range names {
			c, ok, err := db.MudaeCharacterByName(name)
			if err != nil {
				return err
			}
			if !ok {
				missing = append(missing, franchise+":"+name)
				continue
			}
			if _, dup := seen[c.ID]; dup {
				continue
			}
			seen[c.ID] = struct{}{}
			entries[franchise] = append(entries[franchise], c.ID)
		}
	}
	if err := db.MudaeReplaceFranchises(entries); err != nil {
		return err
	}
	if len(missing) > 0 {
		if len(missing) > 10 {
			missing = append(missing[:10], "…")
		}
		logger.LogWarningf("mudae: franchises reference unknown characters: %s", strings.Join(missing, ", "))
	}
	logger.LogInfof("MUDAE: loaded %d franchise collection(s)", len(entries))
	return nil
}

// cmdMudaeFranchises shows franchise completion progress.
func cmdMudaeFranchises(client *Client, args []string) {
	account := ""
	if len(args) > 0 {
		account = strings.TrimSpace(args[0])
	}
	if account == "" {
		account = mudaeAccountName(client)
		if account == "" {
			client.SendServerMessage("Usage: /mudae franchises <account>")
			return
		}
	} else if resolved, err := mudaeResolveAccount(account); err == nil {
		account = resolved
	} else {
		client.SendServerMessage("No such account.")
		return
	}
	progress, err := db.MudaeFranchiseProgress(account)
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read franchise progress.")
		return
	}
	if len(progress) == 0 {
		client.SendServerMessage("[MUDAE] No franchises are configured. Add config/mudae_franchises.toml and run /mudae admin franchises reload.")
		return
	}
	names := make([]string, 0, len(progress))
	for name := range progress {
		names = append(names, name)
	}
	sort.Strings(names)
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[MUDAE] %s's franchise progress:\n", account))
	for _, name := range names {
		counts := progress[name]
		mark := ""
		if counts[0] >= counts[1] && counts[1] > 0 {
			mark = " ✓ COMPLETE"
		}
		sb.WriteString(fmt.Sprintf("  %s — %d/%d%s\n", name, counts[0], counts[1], mark))
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}

// cmdMudaeAdminFranchises reloads or lists franchise metadata.
func cmdMudaeAdminFranchises(client *Client, args []string) {
	if len(args) > 0 && strings.EqualFold(args[0], "reload") {
		if err := mudaeLoadFranchises(); err != nil {
			client.SendServerMessage("[MUDAE] Franchise reload failed: " + err.Error())
			return
		}
		db.MudaeLogAdmin(client.ModName(), "franchises_reload", "-", "", time.Now().Unix()) //nolint:errcheck
		client.SendServerMessage("[MUDAE] Franchise metadata reloaded.")
		return
	}
	progress, err := db.MudaeFranchiseProgress("")
	if err != nil {
		client.SendServerMessage("[MUDAE] Could not read franchises.")
		return
	}
	if len(progress) == 0 {
		client.SendServerMessage("[MUDAE] No franchises are configured. Create config/mudae_franchises.toml and use /mudae admin franchises reload.")
		return
	}
	names := make([]string, 0, len(progress))
	for name := range progress {
		names = append(names, name)
	}
	sort.Strings(names)
	var sb strings.Builder
	sb.WriteString("[MUDAE] Configured franchises:\n")
	for _, name := range names {
		sb.WriteString(fmt.Sprintf("  %s — %d character(s)\n", name, progress[name][1]))
	}
	client.SendServerMessage(strings.TrimRight(sb.String(), "\n"))
}
