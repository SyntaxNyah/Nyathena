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

	"github.com/MangosArentLiterature/Athena/internal/db"
)

// mudaeEligibility is the result of checking whether a connection may use
// gameplay features. Help is never gated by it.
type mudaeEligibility struct {
	Username  string
	Playtime  int64
	Required  int64
	OK        bool
	Anonymous bool
	Reason    string
}

// mudaeLoginRequiredMessage is the single gate message used by every MUDAE
// command except help.
func mudaeLoginRequiredMessage() string {
	return "You must be logged into an AO account to use MUDAE. Use /register or /login first.\nOnly /mudae help and /help mudae are available while logged out."
}

// mudaeCheckEligibility resolves the account and its accumulated playtime.
// Playtime is account-linked and includes the current live session, matching
// /profile and /playtime top.
func mudaeCheckEligibility(client *Client) mudaeEligibility {
	e := mudaeEligibility{}
	cfg := mudaeCfg()
	if cfg != nil {
		e.Required = mudaeHoursToSeconds(cfg.MinPlaytimeHours)
	}
	if client == nil || !client.Authenticated() {
		e.Anonymous = true
		e.Reason = "You must be logged into an AO account to use MUDAE. Use /register or /login first."
		return e
	}
	e.Username = strings.TrimSpace(client.ModName())
	if e.Username == "" {
		e.Anonymous = true
		e.Reason = "You must be logged into an AO account to use MUDAE. Use /register or /login first."
		return e
	}
	persisted, err := db.GetPlaytime(client.Ipid())
	if err != nil {
		e.Reason = "Could not read your accumulated playtime. Please try again later."
		return e
	}
	e.Playtime = persisted + livePlaytimeSeconds(client.Ipid())
	if e.Playtime < e.Required {
		good := e.Playtime / 3600
		need := e.Required / 3600
		e.Reason = fmt.Sprintf(
			"[MUDAE] You need at least %d hours of accumulated AO playtime before using MUDAE. You currently have %d/%d hours. Keep playing and come back when you qualify!",
			need, good, need)
		return e
	}
	e.OK = true
	return e
}

// mudaeEligibilityMessage is the standard welcome line shown once an account
// first qualifies. It is intentionally short; command output follows.
func mudaeEligibilityMessage(e mudaeEligibility) string {
	if e.OK {
		return "[MUDAE] Welcome to MUDAE! Your account is eligible. You can now start collecting characters!"
	}
	return e.Reason
}

// mudaeRequireEligible sends the appropriate message and reports whether the
// caller may continue. It never exposes another account's playtime.
func mudaeRequireEligible(client *Client) (mudaeEligibility, bool) {
	e := mudaeCheckEligibility(client)
	if !e.OK {
		client.SendServerMessage(mudaeEligibilityMessage(e))
		return e, false
	}
	return e, true
}

// mudaeRequireAccount only requires an authenticated account, not the full
// playtime threshold. Used by read-only commands such as /mudae balance where
// showing the account's own balance is harmless.
func mudaeRequireAccount(client *Client) (string, bool) {
	name := mudaeAccountName(client)
	if name == "" {
		client.SendServerMessage("You must be logged into an AO account to use that MUDAE command. Use /register or /login first.")
		return "", false
	}
	return name, true
}

// mudaeResolveAccount validates an account name and returns it. It does not
// accept IPIDs; MUDAE records are always keyed by account name.
func mudaeResolveAccount(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", fmt.Errorf("missing account name")
	}
	if len(name) > 20 {
		return "", fmt.Errorf("invalid account name")
	}
	if !db.UserExists(name) {
		return "", fmt.Errorf("no such account")
	}
	return name, nil
}

// mudaeAccountIPID resolves the current linked IPID for an account, used for
// the shared Pebble ledger. It returns "" when the account has never linked a
// connection.
func mudaeAccountIPID(username string) string {
	ipid, err := db.GetIPIDByUsername(username)
	if err != nil {
		return ""
	}
	return ipid
}
