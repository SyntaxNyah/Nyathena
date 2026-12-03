# MUDAE — Character Collection, Trading & Economy

MUDAE is Nyathena's Mudae-style character collection system. It runs entirely
through AO chat commands, uses `characters.txt` as its source of obtainable
characters, and stores every character, collectible, listing and transaction in
the existing SQLite database. It never modifies `characters.txt` and never
interferes with normal AO character selection.

MUDAE is **disabled by default**. Enable it in `config/config.toml`:

```toml
[Mudae]
enabled = true
```

The full default block lives in `config_sample/config.toml`. Every gameplay
number is configurable; the defaults reproduce the intended rules.

## Eligibility

Players must be logged into an AO account with at least **72 hours of
accumulated playtime** to perform actions: rolling, bidding, buying, selling,
trading, shop purchases and showcase edits. Playtime is account-linked
and survives reconnects and restarts.

Logged-out players can still **look**: `/mudae help`, `/help mudae`, pool
lookups, character information, the market, auction board, auction details,
leaderboards and other public read-only views. They cannot bid or otherwise
interact until they log in.

The standard ineligible message is:

```
[MUDAE] You need at least 72 hours of accumulated AO playtime before using MUDAE. You currently have 38/72 hours. Keep playing and come back when you qualify!
```

## Startup synchronisation

When the server starts, MUDAE synchronises its database against
`characters.txt` on a **background goroutine**. Server boot, login, chat and
normal AO gameplay never wait for it. Rolling stays disabled until the first
sync completes successfully.

The sync:

- adds newly appended characters;
- reactivates previously unobtainable characters when they return;
- marks missing characters `UNOBTAINABLE` without deleting any records;
- preserves lifetime issuance, ownership and history;
- refuses destructive mass-archives when the source shrank suspiciously;
- logs the result to `MUDAE_SYNC_LOG`.

A missing, empty, malformed or partially-readable `characters.txt` never causes
mass archival. MUDAE keeps the previous database and disables rolls until an
administrator fixes the source or runs:

```
/mudae admin sync force
```

`/reload` also refreshes appended characters and franchise metadata.

## Rarity and lifetime supply

There are 18 tiers: Common, Uncommon, Rare, Super Rare, Bronze, Epic, Silver,
Ultra Rare, Gold, Legendary, Platinum, Mythical, Diamond, Celestial, Divine,
Transcendent, Eternal, Omniversal.

Default weights are normalised across the 18 tiers. Default lifetime supplies:

| Rarity | Supply |
|---|---:|
| Common / Uncommon | Unlimited |
| Rare | 15 |
| Super Rare | 12 |
| Bronze | 10 |
| Epic | 8 |
| Silver | 6 |
| Ultra Rare | 5 |
| Gold | 4 |
| Legendary / Platinum / Mythical | 3 |
| Diamond / Celestial / Divine / Transcendent / Eternal | 2 |
| Omniversal | 1 |

Lifetime issued never decreases. Trading, selling or removing a collectible does
not restore supply. Sold-out variations are permanently retired unless an admin
explicitly reopens them with the audited `--reopen` flag.

## Rolling and announcements

```
/mudae roll
/mudae roll paid
```

One free roll per account every 12 hours by default. A paid pull costs
`paid_roll_cost` Pebbles (default **200**) and can be used immediately, even
while the free roll is on cooldown. A paid pull **does not reset or shorten the
free-roll timer**: if 10 hours remain, they still remain after the paid pull.
Set `paid_roll_cost = 0` to disable paid pulls. They are also available from
the Pebble shop: `/shop mudae`, `/shop buy waifu_pull`, or
`/mudae buy waifu_pull`.

If a pull duplicates a character and rarity you already own, the OOC result
includes `/mudae cashout <id>`. Cashing out permanently removes that extra copy
and pays the rarity's configured compensation (Common **10**, Uncommon **50**
by default; higher rarities use their configured values). For limited rarities,
the copy is gone for good: lifetime issuance is not reduced, so it is not
returned to the pool.

**First Edition** is per character: only the first successful roll of each
character receives it. Later copies of the same character — even in another
rarity — do not get FE. Admin grants never claim First Edition. Existing
databases are normalised once so each character keeps only its earliest rolled
First Edition.

Every completed roll is
announced once in the roller's area as OOC. If the selected rarity's normalised
probability is below `global_announce_below_percent` (default 1%), it is also
announced globally `global_announce_repeat` times (default twice).

With the default weights the global threshold starts at **Ultra Rare**
(≈0.999%). Silver (≈1.499%) stays area-scoped.

Each rarity has multiple escalating message variants. Top-tier and sub-1%
messages are deliberately more dramatic. Sold-out rolls award the configured
Pebble compensation instead of a collectible.

## Pool lookups

```
/mudae pool <character> [rarity]
/mudae supply <character> [rarity]
```

Shows maximum, issued, existing and remaining copies for every rarity, including
`SOLD OUT / PERMANENTLY RETIRED` and `[UNOBTAINABLE]` status. The same data is
included in `/mudae info`, `/mudae waifu` and `/mudae rarity`.

## Commands

The full, paginated command reference is available in-game:

```
/help mudae
/help mudae 2
/mudae help
```

Highlights:

- Collection: `/mudae collection [account] [page]`, `inventory [account] [page]`,
  `rarest`, `count`, `search`, `favorites`, `wishlist`, `lock`, `unlock`
- Showcase: `/mudae showcase`, `showcase build/add/remove/clear/move/preview/save`,
  `showcase auto/manual/slots`, `/mudae buy showcase`
- Sales: `/mudae sell <id> <price>`, `/mudae market`, `/mudae buy <listing_id>`,
  `/mudae listings`, `/mudae unlist`, `/mudae sales`, `/mudae purchases`
- Direct trades: `/mudae trade`, `offer`, `request`, `accept`, `decline`,
  `cancel`, `trades`, `tradehistory`
- Auction house: `/mudae ah` / `/mudae auctionhouse`, `ah view`, `ah mine`,
  `ah search`, `ah cancel`, `auction`, `bid`, `auctions`, `auctioninfo`,
  `cancelauction`
- Character-for-character AH: `/mudae auctionhouse trade ...`
- Information: `info`, `waifu`, `owner`, `who`, `rarity`, `history`, `value`,
  `serial`, `active`, `archived`. `/mudae who <character> [rarity]` shows who
  owns each variation, for example `/mudae who Rena gold`. Use
  `/mudae who <rarity> [page]` to list every owner of a rarity, for example
  `/mudae who gold`.
- Competition: `leaderboard ...`, `achievements`, `franchises`, `battle`,
  `compare`, `vote`, `popularity`, `level`
- Profile: `/profile <account>` includes MUDAE totals, points, title, showcase
  and (privacy permitting) Pebbles

## Restart behaviour for auctions

On every server start, MUDAE cancels any **Pebbles auction** or
**character-for-character auction-house listing** that was active before the
restart:

- escrowed bids are refunded to the bidders;
- every listed/offered collectible is returned to its owner;
- those listings are marked cancelled;
- fixed-price marketplace listings are left active, because they hold no
  escrowed currency and their collectible simply remains owned by the seller.

Only listings created **before** the current startup are affected, so new
listings created after the server comes up are not cancelled.

## Administrative commands

All commands require `ADMIN` and are written to `MUDAE_ADMIN_LOG` with actor,
target, action, details and timestamp.

```
/mudae admin give <account> <character> <rarity> [--exception]
/mudae admin remove <account> <collectible_id>
/mudae admin currency <account> <amount>
/mudae admin cooldown <account> [reset]
/mudae admin inspect <account>
/mudae admin supply <character> <rarity> <amount> [--reopen]
/mudae admin archive <character>
/mudae admin reactivate <character>
/mudae admin rarity [character] [rarity]
/mudae admin history <account> [page]
/mudae admin event <list|add|stop>
/mudae admin franchises [reload]
/mudae sync [status|force]
```

`give` consumes lifetime supply by default. `--exception` explicitly bypasses
supply and is recorded as `admin_exception`; it never counts as first edition.
`remove` never restores lifetime issuance. `supply` cannot drop below the number
already issued and requires `--reopen` to reopen a permanently retired
variation.

## Performance and storage

MUDAE is designed not to slow down the server:

- Startup sync runs in the background; it never blocks server boot.
- The active character pool, rarity distribution and event weights are atomic
  in-memory snapshots. Rolls do not scan the character table.
- Supply issuance, cooldowns, currency transfers and ownership changes are
  short atomic SQLite transactions.
- The default auction sweep is **lazy** (`auction_sweep_seconds = 0`): due
  auctions settle when the next auction command runs, so there is no idle
  background work. A periodic sweep can be enabled if desired.
- Read commands are rate-limited with a small bounded in-memory map.
- All listings and collections are paginated and capped.
- `characters.txt` sync is incremental and skips writes when the source set is
  unchanged.

Storage is tiny: rows are text/integers, sprites are not stored, and growth is
linear with rolls/transactions. Optional log retention is configurable:

```toml
roll_log_retention_days = 365   # 0 = forever
sync_log_retention_days = 180
```

Permanent collectible, supply and transaction records are kept as required.

## Franchises

Create `config/mudae_franchises.toml`:

```toml
[Franchises]
"Ace Attorney" = ["Phoenix", "Maya", "Edgeworth"]
"Umineko" = ["Battler", "Beatrice"]
```

Completion is based on owning at least one collectible of each listed
character, regardless of rarity. Unknown names are logged and skipped. Reload
with:

```
/mudae admin franchises reload
```

## Testing

Targeted suites:

```bash
go test ./internal/db -run TestMudae -v
go test ./internal/athena -run TestMudae -v
go vet ./...
```

The tests cover sync/archive/reactivation, atomic supply and duplicate-roll
prevention, sold-out compensation, fixed-price sales, two-sided trades,
outbid refunds, auction settlement, character-for-character swaps, wildcard
escaping, rarity probabilities and announcement thresholds.

