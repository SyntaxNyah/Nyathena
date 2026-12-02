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
	"fmt"
	"strings"
)

// MudaeTrade is one row from MUDAE_TRADES.
type MudaeTrade struct {
	ID                int64
	Initiator         string
	Target            string
	Status            string
	InitiatorAccepted bool
	TargetAccepted    bool
	CreatedAt         int64
	ExpiresAt         int64
}

// MudaeTradeItem is one offered collectible in a trade.
type MudaeTradeItem struct {
	ID            int64
	TradeID       int64
	Side          string
	CollectibleID int64
	Status        string
}

func mudaeScanTrade(row mudaeRowScanner) (MudaeTrade, error) {
	var t MudaeTrade
	var initAcc, targetAcc int
	if err := row.Scan(&t.ID, &t.Initiator, &t.Target, &t.Status, &initAcc, &targetAcc, &t.CreatedAt, &t.ExpiresAt); err != nil {
		return t, err
	}
	t.InitiatorAccepted = initAcc != 0
	t.TargetAccepted = targetAcc != 0
	return t, nil
}

const mudaeTradeSelect = `SELECT ID, INITIATOR, TARGET, STATUS, INITIATOR_ACCEPTED, TARGET_ACCEPTED, CREATED_AT, EXPIRES_AT
	FROM MUDAE_TRADES`

// MudaeCreateTrade opens a pending trade between two distinct accounts.
func MudaeCreateTrade(initiator, target string, expiresAt, now int64) (int64, error) {
	if db == nil {
		return 0, fmt.Errorf("database unavailable")
	}
	if strings.TrimSpace(initiator) == "" || strings.TrimSpace(target) == "" {
		return 0, fmt.Errorf("missing account")
	}
	if strings.EqualFold(initiator, target) {
		return 0, fmt.Errorf("cannot trade with yourself")
	}
	var active int
	if err := db.QueryRow(`SELECT COUNT(*) FROM MUDAE_TRADES
		WHERE STATUS = 'pending' AND ((INITIATOR = ? AND TARGET = ?) OR (INITIATOR = ? AND TARGET = ?))`,
		initiator, target, target, initiator).Scan(&active); err != nil {
		return 0, err
	}
	if active > 0 {
		return 0, fmt.Errorf("you already have a pending trade with that account")
	}
	var id int64
	if err := db.QueryRow(`INSERT INTO MUDAE_TRADES
		(INITIATOR, TARGET, STATUS, CREATED_AT, EXPIRES_AT)
		VALUES(?, ?, 'pending', ?, ?) RETURNING ID`,
		initiator, target, now, expiresAt).Scan(&id); err != nil {
		return 0, err
	}
	return id, nil
}

// MudaeTradeByID loads one trade.
func MudaeTradeByID(id int64) (MudaeTrade, bool, error) {
	row := db.QueryRow(mudaeTradeSelect+` WHERE ID = ?`, id)
	t, err := mudaeScanTrade(row)
	if err == sql.ErrNoRows {
		return MudaeTrade{}, false, nil
	}
	if err != nil {
		return MudaeTrade{}, false, err
	}
	return t, true, nil
}

// MudaeActiveTradesFor returns pending trades involving account.
func MudaeActiveTradesFor(account string) ([]MudaeTrade, error) {
	rows, err := db.Query(mudaeTradeSelect+`
		WHERE STATUS = 'pending' AND (INITIATOR = ? OR TARGET = ?)
		ORDER BY ID ASC`, account, account)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeTrade
	for rows.Next() {
		t, err := mudaeScanTrade(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// MudaeTradeItems returns the currently offered items in a trade.
func MudaeTradeItems(tradeID int64) ([]MudaeTradeItem, error) {
	rows, err := db.Query(`SELECT ID, TRADE_ID, SIDE, COLLECTIBLE_ID, STATUS
		FROM MUDAE_TRADE_ITEMS WHERE TRADE_ID = ? AND STATUS = 'offered' ORDER BY ID ASC`, tradeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeTradeItem
	for rows.Next() {
		var it MudaeTradeItem
		if err := rows.Scan(&it.ID, &it.TradeID, &it.Side, &it.CollectibleID, &it.Status); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// MudaeAllTradeItems returns every item recorded for a trade, including
// completed and replaced offers, for history display.
func MudaeAllTradeItems(tradeID int64) ([]MudaeTradeItem, error) {
	rows, err := db.Query(`SELECT ID, TRADE_ID, SIDE, COLLECTIBLE_ID, STATUS
		FROM MUDAE_TRADE_ITEMS WHERE TRADE_ID = ? ORDER BY ID ASC`, tradeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeTradeItem
	for rows.Next() {
		var it MudaeTradeItem
		if err := rows.Scan(&it.ID, &it.TradeID, &it.Side, &it.CollectibleID, &it.Status); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// mudaeReleaseTradeItems releases every offered collectible back to its owner.
func mudaeReleaseTradeItems(tx *sql.Tx, tradeID int64, itemStatus string) error {
	if _, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET STATE = 'owned'
		WHERE STATE = 'trade' AND ID IN (
			SELECT COLLECTIBLE_ID FROM MUDAE_TRADE_ITEMS WHERE TRADE_ID = ? AND STATUS = 'offered'
		)`, tradeID); err != nil {
		return err
	}
	_, err := tx.Exec(`UPDATE MUDAE_TRADE_ITEMS SET STATUS = ? WHERE TRADE_ID = ? AND STATUS = 'offered'`,
		itemStatus, tradeID)
	return err
}

// MudaeTradeOffer offers or replaces one side's collectible in a trade. The
// offered collectible is locked as state='trade' until the trade closes.
func MudaeTradeOffer(tradeID int64, account string, collectibleID int64) error {
	if db == nil {
		return fmt.Errorf("database unavailable")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	var initiator, target, status string
	if err := tx.QueryRow(`SELECT INITIATOR, TARGET, STATUS FROM MUDAE_TRADES WHERE ID = ?`, tradeID).
		Scan(&initiator, &target, &status); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("trade not found")
		}
		return err
	}
	if status != "pending" {
		return fmt.Errorf("trade is not pending")
	}
	side := ""
	switch {
	case strings.EqualFold(account, initiator):
		side = "initiator"
	case strings.EqualFold(account, target):
		side = "target"
	default:
		return fmt.Errorf("you are not part of that trade")
	}
	var owner, state string
	var locked, removed int
	if err := tx.QueryRow(`SELECT OWNER, STATE, LOCKED, REMOVED FROM MUDAE_COLLECTIBLES WHERE ID = ?`, collectibleID).
		Scan(&owner, &state, &locked, &removed); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("collectible not found")
		}
		return err
	}
	if !strings.EqualFold(owner, account) {
		return fmt.Errorf("you do not own that collectible")
	}
	if removed != 0 {
		return fmt.Errorf("collectible has been removed")
	}
	if locked != 0 {
		return fmt.Errorf("collectible is locked")
	}
	if state != "owned" {
		return fmt.Errorf("collectible is currently %s", state)
	}
	var oldID int64
	if err := tx.QueryRow(`SELECT COLLECTIBLE_ID FROM MUDAE_TRADE_ITEMS
		WHERE TRADE_ID = ? AND SIDE = ? AND STATUS = 'offered'`, tradeID, side).Scan(&oldID); err == nil {
		if _, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET STATE = 'owned'
			WHERE ID = ? AND OWNER = ? AND STATE = 'trade'`, oldID, account); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE MUDAE_TRADE_ITEMS SET STATUS = 'replaced'
			WHERE TRADE_ID = ? AND SIDE = ? AND STATUS = 'offered'`, tradeID, side); err != nil {
			return err
		}
	} else if err != sql.ErrNoRows {
		return err
	}
	res, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET STATE = 'trade'
		WHERE ID = ? AND OWNER = ? AND STATE = 'owned' AND LOCKED = 0 AND REMOVED = 0`,
		collectibleID, account)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("collectible is no longer available")
	}
	if _, err := tx.Exec(`INSERT INTO MUDAE_TRADE_ITEMS(TRADE_ID, SIDE, COLLECTIBLE_ID, STATUS)
		VALUES(?, ?, ?, 'offered')`, tradeID, side, collectibleID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE MUDAE_TRADES SET INITIATOR_ACCEPTED = 0, TARGET_ACCEPTED = 0 WHERE ID = ?`, tradeID); err != nil {
		return err
	}
	return tx.Commit()
}

// MudaeTradeAccept records one side's confirmation and completes the swap when
// both sides have confirmed. Ownership is revalidated inside this transaction.
func MudaeTradeAccept(tradeID int64, account string, now int64) (bool, error) {
	if db == nil {
		return false, fmt.Errorf("database unavailable")
	}
	tx, err := db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback() //nolint:errcheck
	var initiator, target, status string
	var initAcc, targetAcc, expires int64
	if err := tx.QueryRow(`SELECT INITIATOR, TARGET, STATUS, INITIATOR_ACCEPTED, TARGET_ACCEPTED, EXPIRES_AT
		FROM MUDAE_TRADES WHERE ID = ?`, tradeID).
		Scan(&initiator, &target, &status, &initAcc, &targetAcc, &expires); err != nil {
		if err == sql.ErrNoRows {
			return false, fmt.Errorf("trade not found")
		}
		return false, err
	}
	if status != "pending" {
		return false, fmt.Errorf("trade is not pending")
	}
	if expires > 0 && now >= expires {
		if err := mudaeReleaseTradeItems(tx, tradeID, "expired"); err != nil {
			return false, err
		}
		if _, err := tx.Exec(`UPDATE MUDAE_TRADES SET STATUS = 'expired' WHERE ID = ?`, tradeID); err != nil {
			return false, err
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return false, fmt.Errorf("trade expired")
	}
	side := ""
	switch {
	case strings.EqualFold(account, initiator):
		side = "initiator"
		if initAcc == 0 {
			if _, err := tx.Exec(`UPDATE MUDAE_TRADES SET INITIATOR_ACCEPTED = 1 WHERE ID = ?`, tradeID); err != nil {
				return false, err
			}
			initAcc = 1
		}
	case strings.EqualFold(account, target):
		side = "target"
		if targetAcc == 0 {
			if _, err := tx.Exec(`UPDATE MUDAE_TRADES SET TARGET_ACCEPTED = 1 WHERE ID = ?`, tradeID); err != nil {
				return false, err
			}
			targetAcc = 1
		}
	default:
		return false, fmt.Errorf("you are not part of that trade")
	}
	if initAcc == 0 || targetAcc == 0 {
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return false, nil
	}
	items, err := func() ([]MudaeTradeItem, error) {
		rows, err := tx.Query(`SELECT ID, TRADE_ID, SIDE, COLLECTIBLE_ID, STATUS
			FROM MUDAE_TRADE_ITEMS WHERE TRADE_ID = ? AND STATUS = 'offered'`, tradeID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []MudaeTradeItem
		for rows.Next() {
			var it MudaeTradeItem
			if err := rows.Scan(&it.ID, &it.TradeID, &it.Side, &it.CollectibleID, &it.Status); err != nil {
				return nil, err
			}
			out = append(out, it)
		}
		return out, rows.Err()
	}()
	if err != nil {
		return false, err
	}
	var initItem, targetItem *MudaeTradeItem
	for i := range items {
		switch items[i].Side {
		case "initiator":
			initItem = &items[i]
		case "target":
			targetItem = &items[i]
		}
	}
	if initItem == nil || targetItem == nil {
		return false, fmt.Errorf("both players must offer a collectible")
	}
	type owned struct {
		owner string
		state string
	}
	load := func(id int64) (owned, error) {
		var o owned
		err := tx.QueryRow(`SELECT OWNER, STATE FROM MUDAE_COLLECTIBLES WHERE ID = ?`, id).Scan(&o.owner, &o.state)
		return o, err
	}
	a, err := load(initItem.CollectibleID)
	if err != nil {
		return false, err
	}
	b, err := load(targetItem.CollectibleID)
	if err != nil {
		return false, err
	}
	if !strings.EqualFold(a.owner, initiator) || a.state != "trade" {
		return false, fmt.Errorf("the initiator no longer owns their offered collectible")
	}
	if !strings.EqualFold(b.owner, target) || b.state != "trade" {
		return false, fmt.Errorf("the target no longer owns their offered collectible")
	}
	if _, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET OWNER = ?, STATE = 'owned' WHERE ID = ?`,
		target, initItem.CollectibleID); err != nil {
		return false, err
	}
	if _, err := tx.Exec(`UPDATE MUDAE_COLLECTIBLES SET OWNER = ?, STATE = 'owned' WHERE ID = ?`,
		initiator, targetItem.CollectibleID); err != nil {
		return false, err
	}
	for _, pair := range []struct {
		id  int64
		old string
	}{{initItem.CollectibleID, initiator}, {targetItem.CollectibleID, target}} {
		if _, err := tx.Exec(`DELETE FROM MUDAE_SHOWCASE WHERE USERNAME = ? AND COLLECTIBLE_ID = ?`, pair.old, pair.id); err != nil {
			return false, err
		}
		if _, err := tx.Exec(`DELETE FROM MUDAE_SHOWCASE_DRAFT WHERE USERNAME = ? AND COLLECTIBLE_ID = ?`, pair.old, pair.id); err != nil {
			return false, err
		}
	}
	if _, err := tx.Exec(`INSERT INTO MUDAE_TRANSACTIONS
		(COLLECTIBLE_ID, FROM_OWNER, TO_OWNER, TX_TYPE, PEBBLES, CREATED_AT, DETAILS)
		VALUES(?, ?, ?, 'trade', 0, ?, ?)`,
		initItem.CollectibleID, initiator, target, now, fmt.Sprintf("trade #%d", tradeID)); err != nil {
		return false, err
	}
	if _, err := tx.Exec(`INSERT INTO MUDAE_TRANSACTIONS
		(COLLECTIBLE_ID, FROM_OWNER, TO_OWNER, TX_TYPE, PEBBLES, CREATED_AT, DETAILS)
		VALUES(?, ?, ?, 'trade', 0, ?, ?)`,
		targetItem.CollectibleID, target, initiator, now, fmt.Sprintf("trade #%d", tradeID)); err != nil {
		return false, err
	}
	if _, err := tx.Exec(`UPDATE MUDAE_TRADE_ITEMS SET STATUS = 'completed' WHERE TRADE_ID = ? AND STATUS = 'offered'`, tradeID); err != nil {
		return false, err
	}
	if _, err := tx.Exec(`UPDATE MUDAE_TRADES SET STATUS = 'completed' WHERE ID = ?`, tradeID); err != nil {
		return false, err
	}
	_ = side // retained for clarity; both sides are required above
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// MudaeTradeClose declines or cancels a pending trade and releases all locks.
func MudaeTradeClose(tradeID int64, account, newStatus string, initiatorOnly bool) error {
	if db == nil {
		return fmt.Errorf("database unavailable")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	var initiator, target, status string
	if err := tx.QueryRow(`SELECT INITIATOR, TARGET, STATUS FROM MUDAE_TRADES WHERE ID = ?`, tradeID).
		Scan(&initiator, &target, &status); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("trade not found")
		}
		return err
	}
	if status != "pending" {
		return fmt.Errorf("trade is not pending")
	}
	if initiatorOnly {
		if !strings.EqualFold(account, initiator) {
			return fmt.Errorf("only the initiator can cancel that trade")
		}
	} else if !strings.EqualFold(account, initiator) && !strings.EqualFold(account, target) {
		return fmt.Errorf("you are not part of that trade")
	}
	if err := mudaeReleaseTradeItems(tx, tradeID, newStatus); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE MUDAE_TRADES SET STATUS = ? WHERE ID = ?`, newStatus, tradeID); err != nil {
		return err
	}
	return tx.Commit()
}

// MudaeExpireTrades releases a bounded batch of expired pending trades.
func MudaeExpireTrades(now int64, limit int) (int, error) {
	if db == nil {
		return 0, nil
	}
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	rows, err := db.Query(`SELECT ID FROM MUDAE_TRADES
		WHERE STATUS = 'pending' AND EXPIRES_AT > 0 AND EXPIRES_AT <= ? LIMIT ?`, now, limit)
	if err != nil {
		return 0, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if len(ids) == 0 {
		return 0, nil
	}
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback() //nolint:errcheck
	for _, id := range ids {
		if err := mudaeReleaseTradeItems(tx, id, "expired"); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(`UPDATE MUDAE_TRADES SET STATUS = 'expired' WHERE ID = ? AND STATUS = 'pending'`, id); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(ids), nil
}

// MudaeTradeHistory returns a player's closed trades, newest first.
func MudaeTradeHistory(account string) ([]MudaeTrade, error) {
	rows, err := db.Query(mudaeTradeSelect+`
		WHERE STATUS != 'pending' AND (INITIATOR = ? OR TARGET = ?)
		ORDER BY ID DESC LIMIT 20`, account, account)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MudaeTrade
	for rows.Next() {
		t, err := mudaeScanTrade(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
