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
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ── MUDAE persistent schema ───────────────────────────────────────────────────
//
// MUDAE keeps every historical character, collectible and transaction forever.
// Only characters can change status (active → unobtainable → active); nothing
// is ever deleted by synchronisation. All gameplay state lives in SQLite, never
// in memory, so a restart cannot lose a cooldown, a listing lock or a trade.

// MudaeCharacter is one row from MUDAE_CHARACTERS.
type MudaeCharacter struct {
	ID              int
	Name            string
	NameLower       string
	Sprite          string
	SourceIndex     int
	Status          string // "active" or "unobtainable"
	FirstImportedAt int64
	LastSyncedAt    int64
	UnobtainableAt  int64
	ReactivatedAt   int64
	Franchise       string
}

// Canonical character status values.
const MudaeStatusActive = "active"
const MudaeStatusUnobtainable = "unobtainable"

// MudaeSupply is one lifetime-supply row for a character/rarity pair.
// MaxSupply == 0 means unlimited.
type MudaeSupply struct {
	CharacterID     int
	RarityID        int
	MaxSupply       int64
	TotalIssued     int64
	CurrentExisting int64
	Retired         bool
}

// Remaining returns the number of additional copies that may ever be issued.
// Unlimited supplies return -1.
func (s MudaeSupply) Remaining() int64 {
	if s.MaxSupply == 0 {
		return -1
	}
	remaining := s.MaxSupply - s.TotalIssued
	if remaining < 0 {
		return 0
	}
	return remaining
}

// MudaeSyncResult summarises one characters.txt synchronisation.
type MudaeSyncResult struct {
	SourceCount      int
	Added            int
	Reactivated      int
	Archived         int
	Unchanged        int
	Skipped          bool
	Reason           string
	Duration         time.Duration
	AddedNames       []string
	ReactivatedNames []string
	ArchivedNames    []string
}

// MudaeRollResult is the outcome of one atomic roll.
type MudaeRollResult struct {
	CollectibleID   int64
	CharacterID     int
	CharacterName   string
	CharacterStatus string
	RarityID        int
	SoldOut         bool
	Compensated     bool
	Compensation    int64
	PebbleBalance   int64
	FirstEdition    bool
	Duplicate       bool
	TotalIssued     int64
	MaxSupply       int64
	Remaining       int64
}

// MudaeCooldownError reports an outstanding roll cooldown. Remaining is in
// seconds and is always positive.
type MudaeCooldownError struct {
	Remaining int64
}

func (e *MudaeCooldownError) Error() string {
	return fmt.Sprintf("roll cooldown: %d seconds remaining", e.Remaining)
}

// ErrMudaeCharacterUnavailable is returned when a character disappeared from
// the active pool between selection and the atomic roll transaction.
var ErrMudaeCharacterUnavailable = errors.New("mudae character unavailable")

// ErrMudaeInsufficientPebbles is returned by atomic purchasers.
var ErrMudaeInsufficientPebbles = errors.New("insufficient pebbles")

// ErrMudaeAlreadyOwned is returned by permanent unlocks.
var ErrMudaeAlreadyOwned = errors.New("already owned")

// initMudaeSchema creates every MUDAE table and index. It is idempotent and is
// called from Open; adding a new table here does not require a database
// version bump because every statement is CREATE ... IF NOT EXISTS.
func initMudaeSchema() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS MUDAE_CHARACTERS(
			ID                INTEGER PRIMARY KEY,
			NAME              TEXT    NOT NULL,
			NAME_LOWER        TEXT    NOT NULL UNIQUE,
			SPRITE            TEXT    NOT NULL DEFAULT '',
			SOURCE_INDEX      INTEGER NOT NULL DEFAULT -1,
			STATUS            TEXT    NOT NULL DEFAULT 'active',
			FIRST_IMPORTED_AT INTEGER NOT NULL DEFAULT 0,
			LAST_SYNCED_AT    INTEGER NOT NULL DEFAULT 0,
			UNOBTAINABLE_AT   INTEGER NOT NULL DEFAULT 0,
			REACTIVATED_AT    INTEGER NOT NULL DEFAULT 0,
			FRANCHISE         TEXT    NOT NULL DEFAULT '',
			MANUAL_ARCHIVE    INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX IF NOT EXISTS idx_mudae_characters_status ON MUDAE_CHARACTERS(STATUS)`,
		`CREATE INDEX IF NOT EXISTS idx_mudae_characters_source ON MUDAE_CHARACTERS(SOURCE_INDEX)`,

		`CREATE TABLE IF NOT EXISTS MUDAE_SUPPLY(
			CHAR_ID          INTEGER NOT NULL,
			RARITY_ID        INTEGER NOT NULL,
			MAX_SUPPLY       INTEGER NOT NULL DEFAULT 0,
			TOTAL_ISSUED     INTEGER NOT NULL DEFAULT 0,
			CURRENT_EXISTING INTEGER NOT NULL DEFAULT 0,
			RETIRED          INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (CHAR_ID, RARITY_ID)
		)`,

		`CREATE TABLE IF NOT EXISTS MUDAE_COLLECTIBLES(
			ID             INTEGER PRIMARY KEY AUTOINCREMENT,
			CHAR_ID        INTEGER NOT NULL,
			RARITY_ID      INTEGER NOT NULL,
			OWNER          TEXT    NOT NULL DEFAULT '',
			ORIGINAL_OWNER TEXT    NOT NULL DEFAULT '',
			ACQUIRED_AT    INTEGER NOT NULL DEFAULT 0,
			LOCKED         INTEGER NOT NULL DEFAULT 0,
			STATE          TEXT    NOT NULL DEFAULT 'owned',
			FIRST_EDITION  INTEGER NOT NULL DEFAULT 0,
			ISSUANCE_TYPE  TEXT    NOT NULL DEFAULT 'roll',
			POINTS         INTEGER NOT NULL DEFAULT 0,
			REMOVED        INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX IF NOT EXISTS idx_mudae_collectibles_owner ON MUDAE_COLLECTIBLES(OWNER, REMOVED)`,
		`CREATE INDEX IF NOT EXISTS idx_mudae_collectibles_char ON MUDAE_COLLECTIBLES(CHAR_ID, RARITY_ID)`,
		`CREATE INDEX IF NOT EXISTS idx_mudae_collectibles_rarity ON MUDAE_COLLECTIBLES(OWNER, RARITY_ID, REMOVED)`,
		`CREATE INDEX IF NOT EXISTS idx_mudae_collectibles_state ON MUDAE_COLLECTIBLES(STATE)`,
		`CREATE INDEX IF NOT EXISTS idx_mudae_collectibles_first ON MUDAE_COLLECTIBLES(FIRST_EDITION)`,

		`CREATE TABLE IF NOT EXISTS MUDAE_FIRST_EDITIONS_CHAR(
			CHAR_ID        INTEGER PRIMARY KEY,
			COLLECTIBLE_ID INTEGER NOT NULL DEFAULT 0,
			USERNAME       TEXT    NOT NULL DEFAULT '',
			CREATED_AT     INTEGER NOT NULL DEFAULT 0
		)`,

		`CREATE TABLE IF NOT EXISTS MUDAE_ACCOUNTS(
			USERNAME        TEXT    PRIMARY KEY,
			SHOWCASE_MODE   TEXT    NOT NULL DEFAULT 'manual',
			SHOWCASE_SLOTS  INTEGER NOT NULL DEFAULT 3,
			SHOW_PEBBLES    INTEGER NOT NULL DEFAULT 1,
			TOTAL_ROLLS     INTEGER NOT NULL DEFAULT 0,
			JACKPOT_ROLLS   INTEGER NOT NULL DEFAULT 0,
			LAST_ROLL_AT    INTEGER NOT NULL DEFAULT 0,
			CREATED_AT      INTEGER NOT NULL DEFAULT 0
		)`,

		`CREATE TABLE IF NOT EXISTS MUDAE_TRANSACTIONS(
			ID             INTEGER PRIMARY KEY AUTOINCREMENT,
			COLLECTIBLE_ID INTEGER NOT NULL,
			FROM_OWNER     TEXT    NOT NULL DEFAULT '',
			TO_OWNER       TEXT    NOT NULL DEFAULT '',
			TX_TYPE        TEXT    NOT NULL DEFAULT '',
			PEBBLES        INTEGER NOT NULL DEFAULT 0,
			CREATED_AT     INTEGER NOT NULL DEFAULT 0,
			DETAILS        TEXT    NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_mudae_transactions_char ON MUDAE_TRANSACTIONS(COLLECTIBLE_ID)`,
		`CREATE INDEX IF NOT EXISTS idx_mudae_transactions_from ON MUDAE_TRANSACTIONS(FROM_OWNER, CREATED_AT)`,
		`CREATE INDEX IF NOT EXISTS idx_mudae_transactions_to ON MUDAE_TRANSACTIONS(TO_OWNER, CREATED_AT)`,

		`CREATE TABLE IF NOT EXISTS MUDAE_ROLL_LOG(
			ID             INTEGER PRIMARY KEY AUTOINCREMENT,
			USERNAME       TEXT    NOT NULL,
			CHAR_ID        INTEGER NOT NULL,
			RARITY_ID      INTEGER NOT NULL,
			COLLECTIBLE_ID INTEGER NOT NULL DEFAULT 0,
			COMPENSATED    INTEGER NOT NULL DEFAULT 0,
			PEBBLES        INTEGER NOT NULL DEFAULT 0,
			ROLLED_AT      INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX IF NOT EXISTS idx_mudae_roll_log_user ON MUDAE_ROLL_LOG(USERNAME, ROLLED_AT)`,
		`CREATE INDEX IF NOT EXISTS idx_mudae_roll_log_rarity ON MUDAE_ROLL_LOG(RARITY_ID, ROLLED_AT)`,

		`CREATE TABLE IF NOT EXISTS MUDAE_WISHLIST(
			USERNAME TEXT    NOT NULL,
			CHAR_ID  INTEGER NOT NULL,
			ADDED_AT INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (USERNAME, CHAR_ID)
		)`,

		`CREATE TABLE IF NOT EXISTS MUDAE_PITY(
			USERNAME  TEXT    NOT NULL,
			MILESTONE TEXT    NOT NULL,
			FAILS     INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (USERNAME, MILESTONE)
		)`,

		`CREATE TABLE IF NOT EXISTS MUDAE_SHOWCASE(
			USERNAME       TEXT    NOT NULL,
			POSITION       INTEGER NOT NULL,
			COLLECTIBLE_ID INTEGER NOT NULL,
			PRIMARY KEY (USERNAME, POSITION),
			UNIQUE (USERNAME, COLLECTIBLE_ID)
		)`,
		`CREATE TABLE IF NOT EXISTS MUDAE_SHOWCASE_DRAFT(
			USERNAME       TEXT    NOT NULL,
			POSITION       INTEGER NOT NULL,
			COLLECTIBLE_ID INTEGER NOT NULL,
			PRIMARY KEY (USERNAME, POSITION),
			UNIQUE (USERNAME, COLLECTIBLE_ID)
		)`,

		`CREATE TABLE IF NOT EXISTS MUDAE_LISTINGS(
			ID               INTEGER PRIMARY KEY AUTOINCREMENT,
			COLLECTIBLE_ID   INTEGER NOT NULL,
			SELLER           TEXT    NOT NULL,
			LISTING_TYPE     TEXT    NOT NULL,
			PRICE            INTEGER NOT NULL DEFAULT 0,
			STARTING_PRICE   INTEGER NOT NULL DEFAULT 0,
			MIN_INCREMENT    INTEGER NOT NULL DEFAULT 0,
			CURRENT_BID      INTEGER NOT NULL DEFAULT 0,
			CURRENT_BIDDER   TEXT    NOT NULL DEFAULT '',
			WANTED_CHAR_ID   INTEGER NOT NULL DEFAULT 0,
			WANTED_RARITY_ID INTEGER NOT NULL DEFAULT -1,
			STATUS           TEXT    NOT NULL DEFAULT 'active',
			CREATED_AT       INTEGER NOT NULL DEFAULT 0,
			EXPIRES_AT       INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX IF NOT EXISTS idx_mudae_listings_status ON MUDAE_LISTINGS(LISTING_TYPE, STATUS, ID)`,
		`CREATE INDEX IF NOT EXISTS idx_mudae_listings_seller ON MUDAE_LISTINGS(SELLER, STATUS)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_mudae_listings_active_collectible ON MUDAE_LISTINGS(COLLECTIBLE_ID) WHERE STATUS = 'active'`,

		`CREATE TABLE IF NOT EXISTS MUDAE_BIDS(
			ID         INTEGER PRIMARY KEY AUTOINCREMENT,
			LISTING_ID INTEGER NOT NULL,
			BIDDER     TEXT    NOT NULL,
			AMOUNT     INTEGER NOT NULL,
			STATUS     TEXT    NOT NULL DEFAULT 'active',
			CREATED_AT INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX IF NOT EXISTS idx_mudae_bids_listing ON MUDAE_BIDS(LISTING_ID, STATUS)`,

		`CREATE TABLE IF NOT EXISTS MUDAE_AH_OFFERS(
			ID             INTEGER PRIMARY KEY AUTOINCREMENT,
			LISTING_ID     INTEGER NOT NULL,
			OFFERER        TEXT    NOT NULL,
			COLLECTIBLE_ID INTEGER NOT NULL,
			STATUS         TEXT    NOT NULL DEFAULT 'pending',
			CREATED_AT     INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX IF NOT EXISTS idx_mudae_ah_offers_listing ON MUDAE_AH_OFFERS(LISTING_ID, STATUS)`,

		`CREATE TABLE IF NOT EXISTS MUDAE_TRADES(
			ID                 INTEGER PRIMARY KEY AUTOINCREMENT,
			INITIATOR          TEXT    NOT NULL,
			TARGET             TEXT    NOT NULL,
			STATUS             TEXT    NOT NULL DEFAULT 'pending',
			INITIATOR_ACCEPTED INTEGER NOT NULL DEFAULT 0,
			TARGET_ACCEPTED    INTEGER NOT NULL DEFAULT 0,
			CREATED_AT         INTEGER NOT NULL DEFAULT 0,
			EXPIRES_AT         INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX IF NOT EXISTS idx_mudae_trades_status ON MUDAE_TRADES(STATUS, ID)`,
		`CREATE INDEX IF NOT EXISTS idx_mudae_trades_initiator ON MUDAE_TRADES(INITIATOR, STATUS)`,
		`CREATE INDEX IF NOT EXISTS idx_mudae_trades_target ON MUDAE_TRADES(TARGET, STATUS)`,

		`CREATE TABLE IF NOT EXISTS MUDAE_TRADE_ITEMS(
			ID             INTEGER PRIMARY KEY AUTOINCREMENT,
			TRADE_ID       INTEGER NOT NULL,
			SIDE           TEXT    NOT NULL,
			COLLECTIBLE_ID INTEGER NOT NULL,
			STATUS         TEXT    NOT NULL DEFAULT 'offered',
			UNIQUE (TRADE_ID, COLLECTIBLE_ID)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_mudae_trade_items_trade ON MUDAE_TRADE_ITEMS(TRADE_ID, STATUS)`,

		`CREATE TABLE IF NOT EXISTS MUDAE_ACHIEVEMENTS(
			USERNAME       TEXT    NOT NULL,
			ACHIEVEMENT_ID TEXT    NOT NULL,
			UNLOCKED_AT    INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (USERNAME, ACHIEVEMENT_ID)
		)`,

		`CREATE TABLE IF NOT EXISTS MUDAE_TITLES(
			USERNAME    TEXT    NOT NULL,
			TITLE_ID    TEXT    NOT NULL,
			EQUIPPED    INTEGER NOT NULL DEFAULT 0,
			UNLOCKED_AT INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (USERNAME, TITLE_ID)
		)`,

		`CREATE TABLE IF NOT EXISTS MUDAE_SHOP_PURCHASES(
			USERNAME     TEXT    NOT NULL,
			ITEM_ID      TEXT    NOT NULL,
			PURCHASED_AT INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (USERNAME, ITEM_ID)
		)`,

		`CREATE TABLE IF NOT EXISTS MUDAE_ADMIN_LOG(
			ID         INTEGER PRIMARY KEY AUTOINCREMENT,
			ACTOR      TEXT    NOT NULL DEFAULT '',
			ACTION     TEXT    NOT NULL DEFAULT '',
			TARGET     TEXT    NOT NULL DEFAULT '',
			DETAILS    TEXT    NOT NULL DEFAULT '',
			CREATED_AT INTEGER NOT NULL DEFAULT 0
		)`,

		`CREATE TABLE IF NOT EXISTS MUDAE_SYNC_LOG(
			ID           INTEGER PRIMARY KEY AUTOINCREMENT,
			STARTED_AT   INTEGER NOT NULL DEFAULT 0,
			SOURCE_COUNT INTEGER NOT NULL DEFAULT 0,
			ADDED        INTEGER NOT NULL DEFAULT 0,
			REACTIVATED  INTEGER NOT NULL DEFAULT 0,
			ARCHIVED     INTEGER NOT NULL DEFAULT 0,
			STATUS       TEXT    NOT NULL DEFAULT '',
			DETAILS      TEXT    NOT NULL DEFAULT ''
		)`,

		`CREATE TABLE IF NOT EXISTS MUDAE_EVENTS(
			ID                 INTEGER PRIMARY KEY AUTOINCREMENT,
			NAME               TEXT    NOT NULL,
			STARTS_AT          INTEGER NOT NULL DEFAULT 0,
			ENDS_AT            INTEGER NOT NULL DEFAULT 0,
			WEIGHT_MULTIPLIERS TEXT    NOT NULL DEFAULT '',
			REWARD             TEXT    NOT NULL DEFAULT ''
		)`,

		`CREATE TABLE IF NOT EXISTS MUDAE_FRANCHISE_CHARACTERS(
			FRANCHISE TEXT    NOT NULL,
			CHAR_ID   INTEGER NOT NULL,
			PRIMARY KEY (FRANCHISE, CHAR_ID)
		)`,

		`CREATE TABLE IF NOT EXISTS MUDAE_VOTES(
			USERNAME TEXT    NOT NULL,
			CHAR_ID  INTEGER NOT NULL,
			VOTED_AT INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (USERNAME, CHAR_ID)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_mudae_votes_char ON MUDAE_VOTES(CHAR_ID)`,

		`CREATE TABLE IF NOT EXISTS MUDAE_LEVELS(
			COLLECTIBLE_ID INTEGER PRIMARY KEY,
			XP             INTEGER NOT NULL DEFAULT 0,
			LEVEL          INTEGER NOT NULL DEFAULT 1
		)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("mudae schema: %w", err)
		}
	}
	if err := mudaeEnsureColumn("MUDAE_CHARACTERS", "MANUAL_ARCHIVE", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return fmt.Errorf("mudae schema migration: %w", err)
	}
	if err := mudaeMigrateFirstEditions(); err != nil {
		return fmt.Errorf("mudae first-edition migration: %w", err)
	}
	return nil
}

// mudaeMigrateFirstEditions upgrades databases created before First Edition
// became a per-character claim. When the claim table is empty, it keeps the
// earliest rolled collectible for each character and clears every other legacy
// FE flag. Once claims exist this is a no-op.
func mudaeMigrateFirstEditions() error {
	var claims int
	if err := db.QueryRow(`SELECT COUNT(*) FROM MUDAE_FIRST_EDITIONS_CHAR`).Scan(&claims); err != nil {
		return err
	}
	if claims > 0 {
		return nil
	}
	var legacy int
	if err := db.QueryRow(`SELECT COUNT(*) FROM MUDAE_COLLECTIBLES WHERE FIRST_EDITION = 1`).Scan(&legacy); err != nil {
		return err
	}
	if legacy == 0 {
		return nil
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if _, err := tx.Exec(`INSERT OR IGNORE INTO MUDAE_FIRST_EDITIONS_CHAR
		(CHAR_ID, COLLECTIBLE_ID, USERNAME, CREATED_AT)
		SELECT c.CHAR_ID, c.ID, c.OWNER, c.ACQUIRED_AT
		FROM MUDAE_COLLECTIBLES c
		WHERE c.ISSUANCE_TYPE = 'roll'
		  AND c.ID = (
			SELECT c2.ID FROM MUDAE_COLLECTIBLES c2
			WHERE c2.CHAR_ID = c.CHAR_ID AND c2.ISSUANCE_TYPE = 'roll'
			ORDER BY c2.ACQUIRED_AT ASC, c2.ID ASC
			LIMIT 1
		  )`); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET FIRST_EDITION = 0`); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET FIRST_EDITION = 1
		WHERE ID IN (SELECT COLLECTIBLE_ID FROM MUDAE_FIRST_EDITIONS_CHAR)`); err != nil {
		return err
	}
	return tx.Commit()
}

// mudaeEnsureColumn adds a column to an existing table. It is used only for
// columns introduced after the initial schema; fresh databases already have
// them from CREATE TABLE.
func mudaeEnsureColumn(table, column, definition string) error {
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return err
	}
	found := false
	for rows.Next() {
		var cid int
		var name, kind string
		var notNull, pk int
		var defaultValue any
		if err := rows.Scan(&cid, &name, &kind, &notNull, &defaultValue, &pk); err != nil {
			rows.Close()
			return err
		}
		if strings.EqualFold(name, column) {
			found = true
		}
	}
	rows.Close()
	if found {
		return nil
	}
	_, err = db.Exec("ALTER TABLE " + table + " ADD COLUMN " + column + " " + definition)
	return err
}

// MudaeSyncCharacters reconciles the MUDAE character table with the names read
// from characters.txt. It never deletes rows; archiveMissing controls whether
// characters missing from the source become unobtainable.
//
// The function is incremental: when the source and the stored active set are
// identical it performs a single update of LAST_SYNCED_AT and returns without
// rewriting every character row. That keeps ordinary restarts free of MUDAE
// write load.
func MudaeSyncCharacters(names []string, archiveMissing bool, now int64) (MudaeSyncResult, error) {
	var res MudaeSyncResult
	if db == nil {
		return res, fmt.Errorf("database unavailable")
	}
	res.SourceCount = len(names)
	start := time.Now()
	defer func() { res.Duration = time.Since(start) }()

	source := make(map[string]string, len(names))
	ordered := make([]string, 0, len(names))
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		lower := strings.ToLower(name)
		if _, exists := source[lower]; exists {
			continue
		}
		source[lower] = name
		ordered = append(ordered, name)
	}

	existing, err := mudaeLoadAllCharacters()
	if err != nil {
		return res, err
	}
	manualArchive := make(map[int]bool, len(existing))
	rows, err := db.Query(`SELECT ID, MANUAL_ARCHIVE FROM MUDAE_CHARACTERS`)
	if err != nil {
		return res, err
	}
	for rows.Next() {
		var id, manual int
		if err := rows.Scan(&id, &manual); err != nil {
			rows.Close()
			return res, err
		}
		manualArchive[id] = manual != 0
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return res, err
	}
	rows.Close()
	byLower := make(map[string]MudaeCharacter, len(existing))
	maxID := 0
	activeCount := 0
	for _, c := range existing {
		byLower[c.NameLower] = c
		if c.ID > maxID {
			maxID = c.ID
		}
		if c.Status == MudaeStatusActive {
			activeCount++
		}
	}

	same := activeCount == len(source)
	if same {
		for _, name := range ordered {
			c, ok := byLower[strings.ToLower(name)]
			if !ok || c.Status != MudaeStatusActive || c.SourceIndex < 0 {
				same = false
				break
			}
		}
	}
	if same {
		if _, err := db.Exec(`UPDATE MUDAE_CHARACTERS SET LAST_SYNCED_AT = ? WHERE STATUS = 'active'`, now); err != nil {
			return res, err
		}
		res.Unchanged = activeCount
		res.Skipped = true
		res.Reason = "source unchanged"
		return res, nil
	}

	tx, err := db.Begin()
	if err != nil {
		return res, err
	}
	defer tx.Rollback() //nolint:errcheck

	insert, err := tx.Prepare(`INSERT INTO MUDAE_CHARACTERS
		(ID, NAME, NAME_LOWER, SPRITE, SOURCE_INDEX, STATUS, FIRST_IMPORTED_AT, LAST_SYNCED_AT)
		VALUES(?, ?, ?, ?, ?, 'active', ?, ?)`)
	if err != nil {
		return res, err
	}
	defer insert.Close()
	update, err := tx.Prepare(`UPDATE MUDAE_CHARACTERS
		SET NAME = ?, SPRITE = ?, SOURCE_INDEX = ?, LAST_SYNCED_AT = ?,
		    STATUS = CASE WHEN MANUAL_ARCHIVE = 1 THEN STATUS ELSE 'active' END,
		    REACTIVATED_AT = CASE WHEN MANUAL_ARCHIVE = 0 AND STATUS = 'unobtainable' THEN ? ELSE REACTIVATED_AT END,
		    UNOBTAINABLE_AT = CASE WHEN MANUAL_ARCHIVE = 0 AND STATUS = 'unobtainable' THEN 0 ELSE UNOBTAINABLE_AT END
		WHERE ID = ?`)
	if err != nil {
		return res, err
	}
	defer update.Close()

	for idx, name := range ordered {
		lower := strings.ToLower(name)
		if c, ok := byLower[lower]; ok {
			wasUnobtainable := c.Status == MudaeStatusUnobtainable && !manualArchive[c.ID]
			if _, err := update.Exec(name, name, idx, now, now, c.ID); err != nil {
				return res, err
			}
			if wasUnobtainable {
				res.Reactivated++
				if len(res.ReactivatedNames) < 50 {
					res.ReactivatedNames = append(res.ReactivatedNames, name)
				}
			} else {
				res.Unchanged++
			}
			continue
		}
		id := idx
		if id <= 0 || id > maxID {
			id = maxID + 1
		}
		if _, err := insert.Exec(id, name, lower, name, idx, now, now); err != nil {
			id = maxID + 1
			if _, err2 := insert.Exec(id, name, lower, name, idx, now, now); err2 != nil {
				return res, err2
			}
		}
		if id > maxID {
			maxID = id
		}
		res.Added++
		if len(res.AddedNames) < 50 {
			res.AddedNames = append(res.AddedNames, name)
		}
	}

	if archiveMissing {
		missingUpdate, err := tx.Prepare(`UPDATE MUDAE_CHARACTERS
			SET STATUS = 'unobtainable', UNOBTAINABLE_AT = ?, LAST_SYNCED_AT = ?, MANUAL_ARCHIVE = 0
			WHERE ID = ? AND STATUS = 'active'`)
		if err != nil {
			return res, err
		}
		defer missingUpdate.Close()
		for _, c := range existing {
			if c.Status != MudaeStatusActive {
				continue
			}
			if _, ok := source[c.NameLower]; ok {
				continue
			}
			if _, err := missingUpdate.Exec(now, now, c.ID); err != nil {
				return res, err
			}
			res.Archived++
			if len(res.ArchivedNames) < 50 {
				res.ArchivedNames = append(res.ArchivedNames, c.Name)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return res, err
	}
	return res, nil
}

// mudaeLoadAllCharacters loads every character row.
func mudaeLoadAllCharacters() ([]MudaeCharacter, error) {
	rows, err := db.Query(`SELECT ID, NAME, NAME_LOWER, SPRITE, SOURCE_INDEX, STATUS,
		FIRST_IMPORTED_AT, LAST_SYNCED_AT, UNOBTAINABLE_AT, REACTIVATED_AT, FRANCHISE
		FROM MUDAE_CHARACTERS`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeCharacter
	for rows.Next() {
		var c MudaeCharacter
		if err := rows.Scan(&c.ID, &c.Name, &c.NameLower, &c.Sprite, &c.SourceIndex, &c.Status,
			&c.FirstImportedAt, &c.LastSyncedAt, &c.UnobtainableAt, &c.ReactivatedAt, &c.Franchise); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// MudaeActiveCharacters returns the active rolling pool in stable ID order.
func MudaeActiveCharacters() ([]MudaeCharacter, error) {
	rows, err := db.Query(`SELECT ID, NAME, NAME_LOWER, SPRITE, SOURCE_INDEX, STATUS,
		FIRST_IMPORTED_AT, LAST_SYNCED_AT, UNOBTAINABLE_AT, REACTIVATED_AT, FRANCHISE
		FROM MUDAE_CHARACTERS WHERE STATUS = 'active' ORDER BY ID`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeCharacter
	for rows.Next() {
		var c MudaeCharacter
		if err := rows.Scan(&c.ID, &c.Name, &c.NameLower, &c.Sprite, &c.SourceIndex, &c.Status,
			&c.FirstImportedAt, &c.LastSyncedAt, &c.UnobtainableAt, &c.ReactivatedAt, &c.Franchise); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// MudaeCharacterByName finds a character case-insensitively.
func MudaeCharacterByName(name string) (MudaeCharacter, bool, error) {
	var c MudaeCharacter
	err := db.QueryRow(`SELECT ID, NAME, NAME_LOWER, SPRITE, SOURCE_INDEX, STATUS,
		FIRST_IMPORTED_AT, LAST_SYNCED_AT, UNOBTAINABLE_AT, REACTIVATED_AT, FRANCHISE
		FROM MUDAE_CHARACTERS WHERE NAME_LOWER = ?`, strings.ToLower(strings.TrimSpace(name))).
		Scan(&c.ID, &c.Name, &c.NameLower, &c.Sprite, &c.SourceIndex, &c.Status,
			&c.FirstImportedAt, &c.LastSyncedAt, &c.UnobtainableAt, &c.ReactivatedAt, &c.Franchise)
	if err == sql.ErrNoRows {
		return MudaeCharacter{}, false, nil
	}
	if err != nil {
		return MudaeCharacter{}, false, err
	}
	return c, true, nil
}

// MudaeCharacterByID loads one character by stable ID.
func MudaeCharacterByID(id int) (MudaeCharacter, bool, error) {
	var c MudaeCharacter
	err := db.QueryRow(`SELECT ID, NAME, NAME_LOWER, SPRITE, SOURCE_INDEX, STATUS,
		FIRST_IMPORTED_AT, LAST_SYNCED_AT, UNOBTAINABLE_AT, REACTIVATED_AT, FRANCHISE
		FROM MUDAE_CHARACTERS WHERE ID = ?`, id).
		Scan(&c.ID, &c.Name, &c.NameLower, &c.Sprite, &c.SourceIndex, &c.Status,
			&c.FirstImportedAt, &c.LastSyncedAt, &c.UnobtainableAt, &c.ReactivatedAt, &c.Franchise)
	if err == sql.ErrNoRows {
		return MudaeCharacter{}, false, nil
	}
	if err != nil {
		return MudaeCharacter{}, false, err
	}
	return c, true, nil
}

// MudaeActiveCount returns the number of currently active characters.
func MudaeActiveCount() (int, error) {
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM MUDAE_CHARACTERS WHERE STATUS = 'active'`).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// MudaeSearchCharacters returns up to limit characters whose name contains
// query, case-insensitively. The query is escaped so user input cannot inject
// LIKE wildcards.
func MudaeSearchCharacters(query string, limit int) ([]MudaeCharacter, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	escaped := strings.ReplaceAll(query, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `%`, `\%`)
	escaped = strings.ReplaceAll(escaped, `_`, `\_`)
	like := "%" + strings.ToLower(escaped) + "%"
	rows, err := db.Query(`SELECT ID, NAME, NAME_LOWER, SPRITE, SOURCE_INDEX, STATUS,
		FIRST_IMPORTED_AT, LAST_SYNCED_AT, UNOBTAINABLE_AT, REACTIVATED_AT, FRANCHISE
		FROM MUDAE_CHARACTERS WHERE NAME_LOWER LIKE ? ESCAPE '\'
		ORDER BY STATUS = 'active' DESC, NAME ASC LIMIT ?`, like, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeCharacter
	for rows.Next() {
		var c MudaeCharacter
		if err := rows.Scan(&c.ID, &c.Name, &c.NameLower, &c.Sprite, &c.SourceIndex, &c.Status,
			&c.FirstImportedAt, &c.LastSyncedAt, &c.UnobtainableAt, &c.ReactivatedAt, &c.Franchise); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// MudaeSupplyFor returns the supply row for a character/rarity pair. When no
// row exists yet, it returns the configured default row without writing.
func MudaeSupplyFor(characterID, rarityID int, defaultMax int64) (MudaeSupply, error) {
	s := MudaeSupply{CharacterID: characterID, RarityID: rarityID, MaxSupply: defaultMax}
	err := db.QueryRow(`SELECT MAX_SUPPLY, TOTAL_ISSUED, CURRENT_EXISTING, RETIRED
		FROM MUDAE_SUPPLY WHERE CHAR_ID = ? AND RARITY_ID = ?`, characterID, rarityID).
		Scan(&s.MaxSupply, &s.TotalIssued, &s.CurrentExisting, &s.Retired)
	if err == sql.ErrNoRows {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	return s, nil
}

// MudaeSuppliesFor returns every persisted supply row for a character.
func MudaeSuppliesFor(characterID int) ([]MudaeSupply, error) {
	rows, err := db.Query(`SELECT CHAR_ID, RARITY_ID, MAX_SUPPLY, TOTAL_ISSUED, CURRENT_EXISTING, RETIRED
		FROM MUDAE_SUPPLY WHERE CHAR_ID = ? ORDER BY RARITY_ID`, characterID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeSupply
	for rows.Next() {
		var s MudaeSupply
		var retired int
		if err := rows.Scan(&s.CharacterID, &s.RarityID, &s.MaxSupply, &s.TotalIssued, &s.CurrentExisting, &retired); err != nil {
			return nil, err
		}
		s.Retired = retired != 0
		out = append(out, s)
	}
	return out, rows.Err()
}

// MudaeAccount is one row from MUDAE_ACCOUNTS.
type MudaeAccount struct {
	Username      string
	ShowcaseMode  string
	ShowcaseSlots int
	ShowPebbles   bool
	TotalRolls    int64
	JackpotRolls  int64
	LastRollAt    int64
	CreatedAt     int64
}

// MudaeEnsureAccount creates the account row if it does not exist and returns
// the current row. baseSlots is only used on creation.
func MudaeEnsureAccount(username string, baseSlots int, now int64) (MudaeAccount, error) {
	if db == nil {
		return MudaeAccount{}, fmt.Errorf("database unavailable")
	}
	if baseSlots < 1 {
		baseSlots = 1
	}
	if _, err := db.Exec(`INSERT OR IGNORE INTO MUDAE_ACCOUNTS
		(USERNAME, SHOWCASE_MODE, SHOWCASE_SLOTS, SHOW_PEBBLES, CREATED_AT)
		VALUES(?, 'manual', ?, 1, ?)`, username, baseSlots, now); err != nil {
		return MudaeAccount{}, err
	}
	account, err := MudaeGetAccount(username)
	if err != nil {
		return MudaeAccount{}, err
	}
	if account.ShowcaseSlots < 1 {
		if _, err := db.Exec(`UPDATE MUDAE_ACCOUNTS SET SHOWCASE_SLOTS = ? WHERE USERNAME = ?`,
			baseSlots, username); err != nil {
			return MudaeAccount{}, err
		}
		account.ShowcaseSlots = baseSlots
	}
	return account, nil
}

// MudaeGetAccount loads an account row without creating it.
func MudaeGetAccount(username string) (MudaeAccount, error) {
	var a MudaeAccount
	var show int
	err := db.QueryRow(`SELECT USERNAME, SHOWCASE_MODE, SHOWCASE_SLOTS, SHOW_PEBBLES,
		TOTAL_ROLLS, JACKPOT_ROLLS, LAST_ROLL_AT, CREATED_AT
		FROM MUDAE_ACCOUNTS WHERE USERNAME = ?`, username).
		Scan(&a.Username, &a.ShowcaseMode, &a.ShowcaseSlots, &show,
			&a.TotalRolls, &a.JackpotRolls, &a.LastRollAt, &a.CreatedAt)
	if err == sql.ErrNoRows {
		return MudaeAccount{Username: username, ShowcaseMode: "manual"}, nil
	}
	if err != nil {
		return MudaeAccount{}, err
	}
	a.ShowPebbles = show != 0
	return a, nil
}

// MudaeCooldownRemaining returns the seconds left on an account's roll
// cooldown, or 0 when the account may roll.
func MudaeCooldownRemaining(username string, cooldownSeconds, now int64) (int64, error) {
	var last int64
	err := db.QueryRow(`SELECT COALESCE(LAST_ROLL_AT, 0) FROM MUDAE_ACCOUNTS WHERE USERNAME = ?`, username).Scan(&last)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if cooldownSeconds <= 0 {
		return 0, nil
	}
	ready := last + cooldownSeconds
	if ready <= now {
		return 0, nil
	}
	return ready - now, nil
}

// MudaeResetCooldown clears an account's roll cooldown. Used by admins.
func MudaeResetCooldown(username string) error {
	_, err := db.Exec(`UPDATE MUDAE_ACCOUNTS SET LAST_ROLL_AT = 0 WHERE USERNAME = ?`, username)
	return err
}

// MudaeLogSync appends one synchronisation result to MUDAE_SYNC_LOG.
func MudaeLogSync(startedAt int64, sourceCount, added, reactivated, archived int, status, details string) error {
	_, err := db.Exec(`INSERT INTO MUDAE_SYNC_LOG
		(STARTED_AT, SOURCE_COUNT, ADDED, REACTIVATED, ARCHIVED, STATUS, DETAILS)
		VALUES(?, ?, ?, ?, ?, ?, ?)`,
		startedAt, sourceCount, added, reactivated, archived, status, details)
	return err
}

// MudaeLogAdmin appends one administrative action to MUDAE_ADMIN_LOG.
func MudaeLogAdmin(actor, action, target, details string, at int64) error {
	_, err := db.Exec(`INSERT INTO MUDAE_ADMIN_LOG
		(ACTOR, ACTION, TARGET, DETAILS, CREATED_AT)
		VALUES(?, ?, ?, ?, ?)`, actor, action, target, details, at)
	return err
}

// MudaeRoll performs one free, fully atomic roll. It reserves the cooldown,
// checks character availability, consumes a lifetime-supply slot (or awards
// Pebble compensation when sold out), creates the collectible, and records the
// transaction and roll log.
func MudaeRoll(username, pebbleIPID string, characterID, rarityID int, points, maxSupply, compensation int64,
	cooldownSeconds int64, firstEditionEnabled bool, jackpot bool, baseSlots int, now int64) (MudaeRollResult, error) {
	return mudaeRoll(username, pebbleIPID, characterID, rarityID, points, maxSupply, compensation,
		cooldownSeconds, firstEditionEnabled, jackpot, baseSlots, true, 0, now)
}

// MudaePaidRoll performs one immediate roll for Pebbles. It bypasses the free
// roll cooldown and deliberately does not reset that cooldown. The Pebble debit
// and the roll happen in the same transaction, so a failed roll is not charged.
func MudaePaidRoll(username, pebbleIPID string, characterID, rarityID int, points, maxSupply, compensation int64,
	firstEditionEnabled bool, jackpot bool, baseSlots int, cost, now int64) (MudaeRollResult, error) {
	if cost <= 0 {
		return MudaeRollResult{}, fmt.Errorf("invalid paid roll cost")
	}
	return mudaeRoll(username, pebbleIPID, characterID, rarityID, points, maxSupply, compensation,
		0, firstEditionEnabled, jackpot, baseSlots, false, cost, now)
}

// mudaeRoll is the shared atomic roll implementation. reserveCooldown is true
// for free rolls; paid rolls skip the cooldown and pay paidCost from PEBBLES.
func mudaeRoll(username, pebbleIPID string, characterID, rarityID int, points, maxSupply, compensation int64,
	cooldownSeconds int64, firstEditionEnabled bool, jackpot bool, baseSlots int, reserveCooldown bool, paidCost int64, now int64) (MudaeRollResult, error) {
	var res MudaeRollResult
	if db == nil {
		return res, fmt.Errorf("database unavailable")
	}
	if baseSlots < 1 {
		baseSlots = 1
	}
	tx, err := db.Begin()
	if err != nil {
		return res, err
	}
	defer tx.Rollback() //nolint:errcheck

	if _, err := tx.Exec(`INSERT OR IGNORE INTO MUDAE_ACCOUNTS
		(USERNAME, SHOWCASE_MODE, SHOWCASE_SLOTS, SHOW_PEBBLES, CREATED_AT)
		VALUES(?, 'manual', ?, 1, ?)`, username, baseSlots, now); err != nil {
		return res, err
	}

	var lastRoll int64
	if err := tx.QueryRow(`SELECT COALESCE(LAST_ROLL_AT, 0) FROM MUDAE_ACCOUNTS WHERE USERNAME = ?`, username).
		Scan(&lastRoll); err != nil {
		return res, err
	}
	if reserveCooldown && cooldownSeconds > 0 && lastRoll > 0 && now < lastRoll+cooldownSeconds {
		return res, &MudaeCooldownError{Remaining: lastRoll + cooldownSeconds - now}
	}

	if paidCost > 0 {
		if pebbleIPID == "" {
			return res, fmt.Errorf("paid roll requires a linked game connection")
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO PEBBLES(IPID, BALANCE) VALUES(?, 0)`, pebbleIPID); err != nil {
			return res, err
		}
		var balance int64
		if err := tx.QueryRow(`SELECT BALANCE FROM PEBBLES WHERE IPID = ?`, pebbleIPID).Scan(&balance); err != nil {
			return res, err
		}
		if balance < paidCost {
			return res, ErrMudaeInsufficientPebbles
		}
		res.PebbleBalance = balance - paidCost
		if _, err := tx.Exec(`UPDATE PEBBLES SET BALANCE = BALANCE - ? WHERE IPID = ? AND BALANCE >= ?`,
			paidCost, pebbleIPID, paidCost); err != nil {
			return res, err
		}
	}

	var charName, charStatus string
	if err := tx.QueryRow(`SELECT NAME, STATUS FROM MUDAE_CHARACTERS WHERE ID = ?`, characterID).
		Scan(&charName, &charStatus); err != nil {
		if err == sql.ErrNoRows {
			return res, ErrMudaeCharacterUnavailable
		}
		return res, err
	}
	if charStatus != MudaeStatusActive {
		return res, ErrMudaeCharacterUnavailable
	}
	res.CharacterID = characterID
	res.CharacterName = charName
	res.CharacterStatus = charStatus
	res.RarityID = rarityID

	if maxSupply < 0 {
		maxSupply = 0
	}
	if _, err := tx.Exec(`INSERT OR IGNORE INTO MUDAE_SUPPLY
		(CHAR_ID, RARITY_ID, MAX_SUPPLY, TOTAL_ISSUED, CURRENT_EXISTING, RETIRED)
		VALUES(?, ?, ?, 0, 0, 0)`, characterID, rarityID, maxSupply); err != nil {
		return res, err
	}

	var newIssued, storedMax int64
	err = tx.QueryRow(`UPDATE MUDAE_SUPPLY
		SET TOTAL_ISSUED = TOTAL_ISSUED + 1,
		    CURRENT_EXISTING = CURRENT_EXISTING + 1,
		    RETIRED = CASE WHEN MAX_SUPPLY > 0 AND TOTAL_ISSUED + 1 >= MAX_SUPPLY THEN 1 ELSE RETIRED END
		WHERE CHAR_ID = ? AND RARITY_ID = ?
		  AND (MAX_SUPPLY = 0 OR (RETIRED = 0 AND TOTAL_ISSUED < MAX_SUPPLY))
		RETURNING TOTAL_ISSUED, MAX_SUPPLY`, characterID, rarityID).Scan(&newIssued, &storedMax)
	if err == sql.ErrNoRows {
		res.SoldOut = true
		res.Compensated = compensation > 0
		res.Compensation = compensation
		if compensation > 0 && pebbleIPID != "" {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO PEBBLES(IPID, BALANCE) VALUES(?, 0)`, pebbleIPID); err != nil {
				return res, err
			}
			if err := tx.QueryRow(`UPDATE PEBBLES SET BALANCE = MIN(BALANCE + ?, ?)
				WHERE IPID = ? RETURNING BALANCE`, compensation, MaxPebbleBalance, pebbleIPID).
				Scan(&res.PebbleBalance); err != nil {
				return res, err
			}
		}
		res.TotalIssued = storedMax
		res.MaxSupply = storedMax
		if err := tx.QueryRow(`SELECT MAX_SUPPLY, TOTAL_ISSUED FROM MUDAE_SUPPLY
			WHERE CHAR_ID = ? AND RARITY_ID = ?`, characterID, rarityID).
			Scan(&res.MaxSupply, &res.TotalIssued); err != nil {
			return res, err
		}
		res.Remaining = 0
	} else if err != nil {
		return res, err
	} else {
		res.TotalIssued = newIssued
		res.MaxSupply = storedMax
		if storedMax > 0 {
			res.Remaining = storedMax - newIssued
			if res.Remaining < 0 {
				res.Remaining = 0
			}
		} else {
			res.Remaining = -1
		}
		res.FirstEdition = false
		var existingCopies int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM MUDAE_COLLECTIBLES
			WHERE OWNER = ? AND CHAR_ID = ? AND RARITY_ID = ? AND REMOVED = 0`,
			username, characterID, rarityID).Scan(&existingCopies); err != nil {
			return res, err
		}
		res.Duplicate = existingCopies > 0
		if err := tx.QueryRow(`INSERT INTO MUDAE_COLLECTIBLES
			(CHAR_ID, RARITY_ID, OWNER, ORIGINAL_OWNER, ACQUIRED_AT, LOCKED, STATE, FIRST_EDITION, ISSUANCE_TYPE, POINTS, REMOVED)
			VALUES(?, ?, ?, ?, ?, 0, 'owned', 0, 'roll', ?, 0)
			RETURNING ID`,
			characterID, rarityID, username, username, now, points).Scan(&res.CollectibleID); err != nil {
			return res, err
		}
		if firstEditionEnabled {
			claim, err := tx.Exec(`INSERT OR IGNORE INTO MUDAE_FIRST_EDITIONS_CHAR
				(CHAR_ID, COLLECTIBLE_ID, USERNAME, CREATED_AT)
				VALUES(?, ?, ?, ?)`, characterID, res.CollectibleID, username, now)
			if err != nil {
				return res, err
			}
			n, _ := claim.RowsAffected()
			if n > 0 {
				res.FirstEdition = true
				if _, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET FIRST_EDITION = 1 WHERE ID = ?`,
					res.CollectibleID); err != nil {
					return res, err
				}
			}
		}
		if _, err := tx.Exec(`INSERT INTO MUDAE_TRANSACTIONS
			(COLLECTIBLE_ID, FROM_OWNER, TO_OWNER, TX_TYPE, PEBBLES, CREATED_AT, DETAILS)
			VALUES(?, '', ?, 'roll', 0, ?, ?)`,
			res.CollectibleID, username, now, fmt.Sprintf("rarity=%d", rarityID)); err != nil {
			return res, err
		}
	}

	jackpotValue := 0
	if jackpot {
		jackpotValue = 1
	}
	if reserveCooldown {
		if _, err := tx.Exec(`UPDATE MUDAE_ACCOUNTS
			SET LAST_ROLL_AT = ?, TOTAL_ROLLS = TOTAL_ROLLS + 1, JACKPOT_ROLLS = JACKPOT_ROLLS + ?
			WHERE USERNAME = ?`, now, jackpotValue, username); err != nil {
			return res, err
		}
	} else {
		if _, err := tx.Exec(`UPDATE MUDAE_ACCOUNTS
			SET TOTAL_ROLLS = TOTAL_ROLLS + 1, JACKPOT_ROLLS = JACKPOT_ROLLS + ?
			WHERE USERNAME = ?`, jackpotValue, username); err != nil {
			return res, err
		}
	}
	compensated := 0
	if res.Compensated {
		compensated = 1
	}
	if _, err := tx.Exec(`INSERT INTO MUDAE_ROLL_LOG
		(USERNAME, CHAR_ID, RARITY_ID, COLLECTIBLE_ID, COMPENSATED, PEBBLES, ROLLED_AT)
		VALUES(?, ?, ?, ?, ?, ?, ?)`,
		username, characterID, rarityID, res.CollectibleID, compensated, res.Compensation, now); err != nil {
		return res, err
	}
	if err := tx.Commit(); err != nil {
		return res, err
	}
	return res, nil
}
