![Athena logo](resource/logo.png)

# Nyathena



**Nyathena is now archived and is no longer actively maintained.**

This decision follows ongoing concerns surrounding the direction of the Attorney Online 2 networking ecosystem, particularly the lack of communication and transparency surrounding the development of the new network specification and its apparent replacement by a closed-source networking library.

## Why is Nyathena being archived?

A significant part of Nyathena's purpose was to provide an extensible implementation of the Athena Attorney Online 2 server, while remaining compatible with the existing AO2 ecosystem.

Unfortunately, the direction of upstream networking development has made continuing this work increasingly difficult to justify.

A new networking protocol has apparently been developed without a publicly available  specification draft or meaningful documentation. Also there has been insufficient communication with independent developers and server operators. Nothing public has been made available at the time of writing and we are always just told to wait. But from what I know this new implementation appears to replace or substantially change the existing networking protocol, including the traditional `decryptor` handshake and existing packet structures.

This creates a serious compatibility concern for the wider AO2 ecosystem.

Existing clients and independent implementations have been built around the established protocol. Replacing that protocol without a transparent specification or a practical migration path risks breaking compatibility with existing clients, servers, and third-party projects.

The problem is not that AO2 should never change its networking protocol. The problem is when you do this without communication with other server operators in the ecosystem you claim to govern or you don't offer a migration path or a sufficient enough reason and from what I have seen. It has a few positives but it's just AO2 copy pasted in JSON. Protocols evolve and implementations improve, and older systems eventually need replacing. The problem is how those changes are introduced and how little consideration appears to have been given to the developers who depend on the existing ecosystem. There are no significant improves other than roundtrip times and more auth methods. The same pitfalls of this net spec have been carried over.

There has been no adequate public documentation for the new net spec. There has also been no clear migration strategy  and no meaningful opportunity for independent implementations to prepare for these changes. This is particularly concerning when server operators are expected to maintain compatibility with the latest supported AO2 client.

**Compatibility cannot reasonably be expected when the means to achieve it are inaccessible.**

## What happens next?

Rather than continuing to invest in a server implementation that is becoming increasingly difficult to maintain and may eventually be forced into an entirely different networking ecosystem, I have decided to archive Nyathena.

This does not necessarily mean that all of its work is being discarded.

There are useful features that other servers could take inspiration from here and implementation details within Nyathena that may be extracted and reused in other projects. The intention is to preserve the parts that are worth keeping without carrying forward the existing codebase and its accumulated complexity.

Future development may instead focus on a cleaner, more modular server architecture, with collaboration from other developers and an emphasis on extensibility.

Projects such as **aolib** provide a much more suitable foundation for this direction. Rather than reinventing the networking layer, the goal would be to build on an existing implementation of the established protocol and introduce extensions only where they are genuinely necessary.

The intention is not to reinvent the wheel, nor to introduce another incompatible implementation for the sake of it. And since they are claiming to reinvent the wheel without sufficient enough reworking, it's too much unnecessary effort since the protocol is still very similar other than the starting handshake and some other small differences. If you are going to reinvent the wheel, at least actually do that.

## A final note

I still believe that AO benefits from having independent servers, clients, libraries, and forks. They allow developers to experiment  fix problems and  introduce new features and are able to  explore ideas that might otherwise never be implemented.

That ecosystem should be treated as a positive to the pool.

However, maintaining independent implementations requires a reasonable degree of stability, transparency, and cooperation. When fundamental networking changes are developed without sufficient communication, it undermines the ability of independent developers to maintain their projects and meaningfully contribute to the ecosystem.

I am not opposed to progress, nor am I asking that the existing protocol be supported indefinitely. I am disappointed by the lack of communication and the apparent disregard for the compatibility concerns of the people who have invested time into maintaining alternative implementations.

Nyathena is therefore archived. Thank you to everyone who contributed, tested it, or took an interest in the project.

The code remains available for anyone who wishes to use it. Please ensure that you comply with the project's licence when using, modifying, or redistributing it.

**Nyathena** is a fork of [Athena](https://github.com/MangosArentLiterature/Athena) a lightweight AO2 (Attorney Online 2) server written in Go. It is maintained by [SyntaxNyah](https://github.com/syntaxnyah) with huge credits to [OmniTroid](https://github.com/OmniTroid) for supporting this project with many bug fixes, improvements and code cleanup — and for creating the [aolib-go](https://github.com/AO-Underground/aolib/tree/main/go) library and the JSON wire protocol it implements (co-authored with SyntaxNyah), which Nyathena now uses for all packet encoding. Huge shoutouts to them for the support.  Full credit for the original server, its design, and everything it's built on goes to [MangosArentLiterature](https://github.com/MangosArentLiterature).

This started as a personal server project and kind of spiralled. One punishment command becoming ten, a casino system, tag system, account system, a bunch of mini games and the whole time it kept being *fun* to add things, which is not always how software development goes. That's entirely down to how well Athena is built. Adding a new feature rarely meant slow build times or having to debug for hours in the codebase. It usually just meant writing the thing.

This fork is a **120+ command punishment system** designed to give moderators a ridiculous, embarrassing amount of creative control over players to abuse as much as they want and mess with whether it be; backwards text, forced haiku, dere archetypes, contagious plagues, area traps, reversed message order, coinflip PvP challenges. It's purposefully excessive and a little sadistic, and that's the point. Abuse players to your hearts content! Beyond that: a Discord bot, a casino with 11 games, a full Mafia minigame, and a lot of smaller quality-of-life things that accumulated over time.

---

## What's Different From Upstream Athena

### Punishment System (120+ Commands)

This is the main thing Nyathena exists for. All punishment commands support `-d <duration>`, `-r <reason>`, `-h` (hidden — applies silently without notifying the target), and the `global` keyword (applies to every non-moderator in the area). They accept comma-separated UIDs, auto-expire, and stack freely. Check what's on a player (or yourself) anytime with `/punishments [uid]`.

**Anti-Punishment Shield (`/antipunishshield`, ADMIN):** This makes a player immune to punishment effects until the server restarts. The moderator who tried to punish them sees their messages spoofed as if it worked; `backfire` also applies the punishment to that moderator. The shielded player gets a sneaky popup telling them who tried and whether it backfired. A backfire shield also reverses `/leash`: the shielded player becomes the master and the moderator who tried to leash them becomes the dog. It covers forced movement, forced shownames, character steals, kicks, bans, and the Discord bridge too — `/move -u` on a shielded player sends the moderator to that area instead, `/forcename` renames the moderator instead, `/charsteal` moves the moderator to a random character instead, `/kick`/`/ban` disconnect or ban the moderator instead, and Discord `/kick`, `/ban`, `/mute`, `/gag`, `/warn`, `/punish`, `/move`, and `/cleararea` silently no-op while the bot reports success. The character/appearance controls are covered too: `/charcurse`, `/charstuck`, `/curserandomchar`, `/forcerandomchar`, `/charselect`, `/forcepos`, `/tung`, `/areainiswap`, `/reversename`, `/charshuffle`, and `/nameshuffle` all respect the shield; in backfire mode the consequence lands on the issuer. `/forcepair` and `/leash` are covered too; `/mute` and `/kickarea` remain exempt.

**Text Effects (60):** `/whisper`, `/backward`, `/stutterstep`, `/elongate`, `/uppercase`, `/lowercase`, `/robotic`, `/alternating`, `/fancy`, `/uwu`, `/pirate`, `/shakespearean`, `/caveman`, `/censor`, `/fromsoftware`, `/confused`, `/paranoid`, `/drunk`, `/hiccup`, `/whistle`, `/mumble`, `/slang`, `/cherri`, `/albhed`, `/morse`, `/vowelhell`, `/upsidedown`, `/autospell`, `/thesaurusoverload`, `/valleygirl`, `/babytalk`, `/thirdperson`, `/unreliablenarrator`, `/uncannyvalley`, `/chef`, `/karen`, `/passiveaggressive`, `/nervous`, `/sarcasm`, `/academic`, `/philosopher`, `/poet`, `/quote`, `/spaghetti`, `/essay`, `/rng`, `/haiku`, `/dreamsequence`, `/timewarp`, `/zalgo`, `/leetspeak`, `/smallcaps`, `/piglatin`, `/vaporwave`, `/lisp`, `/spoonerism`, `/keysmash`, `/weeb` (350+ romaji corpus), `/politician`, `/clickbait`, `/markov` (babble brewed from the area's own chat history), `/alliteration`, `/cipher` (escalating ROT13 → BINARY → BASE64)

**Themed Quote Replacers (11):** `/gordonramsay` (60+ kitchen tirades), `/biblebot`, `/grounded`, `/mime`, `/subtitles`, `/spotlight`, `/recipe`, `/rickroll`, `/pickup`, `/brainrot`, `/gold` (AO Gold / Skrapegropen Premium paywall)

**Persona / Personality (5):** `/clown`, `/jester`, `/joker`, `/tourettes`, `/translator` (via DeepL API)

**Dere Archetypes (26):** `/tsundere`, `/yandere`, `/kuudere`, `/dandere`, `/deredere`, `/himedere`, `/kamidere`, `/undere`, `/bakadere`, `/mayadere`, `/smugdere`, `/deretsun`, `/bokodere`, `/thugdere`, `/teasedere`, `/dorodere`, `/hinedere`, `/hajidere`, `/rindere`, `/utsudere`, `/darudere`, `/butsudere`, `/sdere`, `/mdere`, `/tsuyodere`, and `/omnidere` (random dere flavour on every single message — maximum tonal whiplash).

**Animal Filters (12):** `/monkey`, `/snake`, `/dog`, `/cat`, `/bird`, `/cow`, `/frog`, `/duck`, `/horse`, `/lion`, `/zoo`, `/bunny`

**Alien Filter:** `/alien` — every word becomes a space-alien noise (`zeep zeep`, `zorp`, `bleem bleem`, `*radio static*`) and the chosen targets (`-u <uids>`, a bare list, or `global`) are forced to the `marcianito` character ID from `characters.txt`; `/alien off` clears the appearance

**Visibility / Cosmetic (8):** `/emoji`, `/invisible`, `/shrink`, `/grow`, `/wide`, `/areainiswap`, `/hidedisplay` (push the target's own sprite off-screen — funny on pairs), `/forcedisplay` (pin the target's character onto every IC sprite in the area — nobody else's character shows)

**Protocol / Viewport (6):** `/teleport` (sprite pops to random screen positions), `/shakecurse` (forced screenshake), `/randomflip` (coin-flipped sprite facing), `/forcecolor` (locked text colour — all-red rage or full rainbow), `/nopreanim`, `/forcepreanim`

**Timing (3):** `/slowpoke`, `/fastspammer`, `/lifo` (messages release in REVERSE order — say three things, they arrive backwards)

**Traps & Contagion (4):** `/contagious <type>` (plague mode — spreads to anyone who speaks within 5s of an infected player; mods immune), `/minefield` (1-in-6 chance per message to detonate a random 2-minute punishment), `/silencebell` (area trap: the next person to speak gets cursed), `/stealthmute` (messages echo back to the sender but reach nobody — they never know)

**Audio (2):** `/sfxcurse <uid> <sfx-url>` (forces an SFX on every IC message), `/unsfx`

**Stacking / Chaos:** `/stack` (supports many punishments examples including but not limited to;  `global`), `/torment`, `/lovebomb`, `/degrade`, `/emoticon`, `/51`, `/icwarp`, `/randompunishall`, `/togglerandompunish`
```
/stack <type1> <type2> [...] [-d duration] [-r reason] [-h] global | <uid>
```

**Tournament mode:** `/tournament start|status|stop` — volunteers get 2–3 random punishments; most IC messages sent wins.

**Self-applied:** `/maso` (random single effect, rerolls on repeat) and `/megamaso` (each call stacks another random punishment on top — you can pile on as many as you like).

**PvP:** `/coinflip <heads|tails>` — area-scoped 30-second challenge where both players must pick opposite sides.

**Remove:** `/unpunish <uid>` (everything including lag), `/unpunish -t <type> <uid>` (specific), or `/unpunish all` (entire area). Regular mods cannot lift punishments applied by an admin or shadow mod.

### Casino System (`enable_casino = true`)

Virtual currency (**Nyathena Chips**) stored in SQLite. New players start with 500 chips; cap is 10,000,000.

| Game | Command |
|------|---------|
| Blackjack (6-deck, split/double/insurance, up to 6 players) | `/bj` |
| Texas Hold'em (up to 9 players, 500-chip buy-in) | `/poker` |
| Slots with area jackpot pool | `/slots` |
| European Roulette (single-zero) | `/croulette` |
| Baccarat (player / banker / tie) | `/baccarat` |
| Craps (pass / don't-pass) | `/craps` |
| Crash multiplier | `/crash` |
| Minesweeper grid (1–24 mines, 5×5) | `/mines` |
| Keno (pick 1–10 from 1–80) | `/keno` |
| Prize wheel (~92.5% RTP) | `/wheel` |
| Bar (33 drinks of wildly varying variance) | `/bar` |

Economy: `/chips`, `/chips top`, `/chips give`, `/richest`. Earn passively via jobs (`/busker`, `/janitor`, `/paperboy`, `/clerk`, `/bailiffjob`) or win unscramble events that fire every 30 min–3 h.

Shop (`/shop`): 30 cosmetic tags (1,000–10,000,000 chips), job cooldown reduction passes, job reward bonus passes.

### Pebble Mode (`pebble_mode = true`)

A separate, no-stakes economy for servers that want activities without gambling.

- **Pebbles** are stored per IPID in SQLite. They are never wagered, lost, traded or awarded for playtime.
- **Earning:** `/daily` (+3, 20h), `/explore` (+2, 2h), `/cast` (+1, 1h), jobs, unscramble events, and random world events.
- **Casual mini-games:** `/minigame slots`, `/minigame blackjack`, `/minigame crash` — high scores and streaks only. They award no Pebbles and use no chips.
- **Duck pond:** `/pond feed` is free and awards nothing. The ducks may hand you a deterministic fortune-cookie quote.
- **Quiet activities:** `/cloudwatch`, `/stargaze`, `/nap` and `/fortune` are pure flavour. No rewards, no RNG outcomes.
- **Shop:** existing non-gambling tags are free for everyone with `/settag`. Only a couple of cheap Pebble tags are sold: `/shop activity`, `/shop community`. When MUDAE is enabled, `/shop mudae` also sells immediate character pulls for `paid_roll_cost` Pebbles.
- **World events:** once per day at 1-in-5 odds, a Wrecked Ship spawns in a random public area with players. `/claimwreck` or `/claim ship` wins. Smaller ambient events (lost satchel, wandering merchant, meteor shower, picnic basket) also spawn. All loot is a bonus; nothing is risked.
- **Alerts:** `/events off` hides global event alerts for you; `/events on` restores them.
- **Staff:** `/pebbleset minigames|events true|false` per area, `/grantpebbles <uid> <amount>`.
- **Coexistence:** `casino_enabled` / `enable_casino` are independent. If both are on, the legacy Casino keeps its chips and bets while `/minigame` remains a separate no-stakes surface.

Pebble Mode is enabled in every area by default. Staff can disable mini-games or world events in a specific area with `/pebbleset`.


### MUDAE Character Collection (`[Mudae] enabled = true`)

A Mudae-style collection, trading and auction system driven by `characters.txt`.
Disabled by default. Startup synchronisation runs in the background, so a large
character file never delays server boot; rolling stays disabled until the first
sync completes.

- **Rolling:** `/mudae roll`, one free roll per account every 12 hours, 72 hours
  of accumulated playtime required. `/mudae roll paid` buys an immediate extra
  pull for `paid_roll_cost` Pebbles (default 200) without changing the free-roll
  timer. Paid pulls are also sold through `/shop mudae` and `/mudae shop pulls`.
  Duplicate character+rarity pulls prompt `/mudae cashout <id>` in OOC; cashing
  out permanently removes the extra copy for the configured compensation
  (Common 10, Uncommon 50 by default) without returning limited-pool supply.
  First Edition is per character: only the first successful roll of each
  character can receive it. Later copies of that character — even in another
  rarity — do not get FE, and admin grants never claim it.
  18 rarity tiers with normalised weights and permanent lifetime supplies for
  Rare and above.
- **Announcements:** every roll is announced in the roller's area as OOC.
  Sub-1% rarities are also announced globally twice by default, with escalating
  rarity-specific message variants.
- **Pool lookup:** `/mudae pool <character> [rarity]` shows exactly how many
  copies of each rarity remain, including sold-out/retired status.
- **Ownership lookup:** `/mudae who <character> [rarity]` lists who owns each
  variation, for example `/mudae who Rena gold`; `/mudae who <rarity> [page]`
  lists every owner of that rarity, for example `/mudae who gold`.
- **Collections and showcases:** `/mudae collection`,
  `/mudae inventory [account] [page]`, `/mudae rarest [account]`, favourites,
  wishlists, locks, custom/automatic showcases and permanent slot upgrades.
- **Trading and sales:** `/mudae trade`, `/mudae sell <id> <price>`,
  `/mudae market`, `/mudae buy`, and a public OOC auction house
  (`/mudae ah`) with Pebbles auctions and character-for-character exchanges.
  Selling never pays out from the server — another player must buy the listing.
  Active auctions/exchanges are cancelled on restart, with bids refunded and
  collectibles returned to their owners.
- **Economy:** shared Nyathena Pebbles, cosmetics, titles, showcase upgrades,
  leaderboards, achievements, franchises, pity, seasonal events, battles,
  popularity voting and collectible levels.
- **Unobtainable characters:** missing `characters.txt` entries are tagged
  `[UNOBTAINABLE]`, removed from rolling, and kept forever for display and
  existing ownership. Reintroduced characters reuse their original records.

Full reference: `docs/MUDAE.md`. In-game: `/help mudae`.

### Hubs & the GM Controller (`enable_hub = true`)

A hub is a player-run cluster of RP rooms built on top of an ordinary area.
A player runs **`/gm`** while standing in a room, and *that room becomes the
hub's root* — or runs **`/gm new [name]`** to create their own personal hub room
anywhere (useful when the room they are in is protected). The GM expands it with
**`/hub area add <name>`**, and every added room is automatically GM-controlled
and **punishment-free** for as long as the hub exists. A personal hub room is
ephemeral: when the hub loses its last GM (after the grace period) it is deleted
with the rest, so empty GM-less hubs simply stop existing. The server keeps a cap
on concurrent hubs (`hub_max_hubs`, default 50). Hubs are never saved to disk by
the server; a GM can keep a copy of their layout locally with `/hub save`.

Expansion is server-side only, so it works on desktop AO2 2.8+ and WebAO with no
client changes: once a hub has more than one room, the area list shows a single
`🌍[H…]` entry; clicking it swaps that client's `FA` list to the hub's rooms
(with a back entry). Clicking a room moves you there. Players standing inside
the hub always see its rooms listed flat. The `FM` packet is used to
replace/extend each member's music list (see `/hub music replace`). The area
list columns stay live in every view: the server sends `FA` followed
immediately by the matching ARUP columns.

**GM controls** (all under the dedicated `/help hubs` category; `/help gm`
prints the GM-controller guide):

| Command | Effect |
|---------|--------|
| `/gm` | Turn the room you are in into a hub and become its GM. In an existing hub: report the GM(s), or reclaim it during the collapse grace window. |
| `/gm new [name]` | Create your own **personal hub room** (new area) anywhere, become its GM, and move into it. The room is deleted with the hub when no GM remains. |
| `/gm <uid1>,<uid2>…` / `/gm *` | Nominate additional GMs (must already be inside the hub; `*` = all of your own clients). |
| `/ungm` | Step down, or (GM/mod) remove other GMs. Moderators can use `/ungm <uid>` from anywhere, inside or outside the hub. Losing the last GM starts the collapse countdown. |
| `/hub` | Hub card: name, GM(s), root room, room/player counts, music mode, description. |
| `/hub list` | Every active hub with its rooms, players and GM(s). |
| `/hub rename <name>` | Rename the hub (same censor and reserved-character rules as area names). |
| `/hub desc [-c] [text]` | Set/clear the hub description shown in `/hub`. |
| `/hub areas` | List the hub's rooms with their `#` indexes and player counts. |
| `/hub area add <name>` | Add an RP room (cap: `hub_max_areas`, default 8). |
| `/hub area remove <#\|name>` | Delete an added room; everyone inside is moved to the root. |
| `/hub area rename <#\|name> <new name>` | Rename an added room (the root keeps `/area rename`). |
| `/hub music list \| add <track\|url> \| remove <#\|name> \| clear` | Manage the hub's own music list. URLs must be on the `cdns.txt` whitelist (File Garden etc. work). |
| `/hub music replace [on\|off]` | Make the hub list **replace** the server list instead of appending to it. Alias: `/toggle_replace_music` (KFO parity). Each change re-sends `FM` to every member. |
| `/hub music refresh` | Re-send the hub's effective music list to its members. |
| `/hub hide <on\|off>` | Hide the hub rooms' player counts in the area list. |
| `/hub move <uid> <room>` | Move a player **between this hub's rooms only**. A target outside the hub, or a destination outside it, is refused. |
| `/hub eject <uid>` | Move a player out of the hub's added rooms, back to the root. |
| `/hub transfer <uid>` | Hand GM ownership to another player inside the hub. The target must not already own another hub. |
| `/hub demote <uid>` | Moderator override: remove a GM from any hub without standing in it (same as `/ungm <uid>`). Also strips the CM rights that came with the GM role. |
| `/hub save [code\|json\|link]` | Export this hub's content (name, description, music, hidden counts, and every room's name/background/doc/description/motd/evidence mode/evidence). **Nothing is stored on disk** — pick one: `code` (default) prints a copyable `HUB1.…` code (gzip-packed when shorter); `json` prints the hub config JSON itself, one line; `link` prints a temporary download link (`<base>/hub-export/<token>`), deleted after the first download or after 5 minutes; at most 3 links a minute server-wide. |
| `/hub import <link\|json\|code>` (alias `/hub load`) | Restore a saved hub: paste a `HUB1.…` code, paste the JSON itself (one line, up to about 60 KB), or give a link — the temporary download link, or the JSON hosted on a `cdns.txt` host such as Discord CDN, Catbox or File Garden (`/hub import https://cdn.discordapp.com/attachments/…/myhub.json`). Updates the hub you manage, or creates a new personal hub room if you are not in one. Invalid/reused room names are skipped and reported; an invalid background name is ignored. Run `/hub import` bare (or `/help hub`) for the step-by-step. |
| `/hub close confirm` | Collapse the hub now (added rooms are deleted, occupants move to the root). |

**Behaviour notes**

- **Punishment-free:** every area owned by a live hub is treated exactly like
  an `antipunish = true` area — no punishment-system effect (text effects, dere
  archetypes, curses, traps, `/stack`, `/charcurse`, `/leash`, …) can be applied
  to a player standing there. Real moderation (`/ban`, `/mute`, `/kick`) still
  works. The immunity ends the moment the hub collapses.
- **Logging survives the hub:** activity in an added room is written into the
  **hub root's** report buffer and area-log file, with a `[hub room: <name>]`
  marker on the line. Deleting the room or collapsing the hub therefore cannot
  delete the only copy of what happened in it, and `/arealog disable` on the
  root silences the whole hub. Modcall reports are filed under the root too.
- **Moderation visibility:** modcalls and censor-trip alerts show both the area
  and the hub (`Area: Blue Archive (hub: Koharu's Hub)`), and the Discord
  modcall embed gains a `Hub` field.
- **GM = CM inside the hub:** a hub GM is treated as a CM in every room of that
  hub, including rooms added later (`/doc`, `/bg`, `/lock`, `/area rename`,
  testimony, etc.).
- **Collapse:** when the last GM **disconnects**, is demoted, or stays outside
  all of the hub's rooms for `hub_gm_leave_grace_seconds` (default 60 s), a
  `hub_gm_grace_seconds` countdown begins (default 600 s / 10 minutes, `0` =
  instant) with a warning to the hub. Walking out starts the 60-second presence
  timer; returning to any hub room cancels it before ownership is released. When
  the countdown ends, added rooms are deleted, occupants move to the hub root (or
  to the first area for a personal hub, whose root is deleted too), hub music and
  punishment immunity end. The GM can cancel it by reconnecting and running `/gm`
  before it fires.
- **Personal rooms:** `/gm new` creates a new root room instead of claiming an
  existing area. It is subject to the same anti-hoarding rule, the hub cap
  (`hub_max_hubs`, default 50) and the normal room-name validation, and it is
  deleted with the hub when no GM remains.
- **Export/import without server storage:** the hub's content is one JSON
  document that travels three ways: a `HUB1.…` code (`/hub save`, base64url of
  the JSON — gzipped when that is shorter), the JSON itself (`/hub save json`),
  or a temporary download link (`/hub save link`, kept in memory only and
  deleted on the first download or after 5 minutes; 3 links a minute
  server-wide, `hub_export_link_ttl_seconds` / `hub_export_rate_limit` /
  `hub_export_max_pending` in `[Hubs]`). `/hub import` takes any of them, or a
  link to the JSON on a `cdns.txt` host (upload the downloaded file to Discord
  or Catbox and paste the link). Imports create a personal hub room
  automatically when run outside a hub; music URLs are re-checked against
  `cdns.txt`, background names are validated, and evidence is restored and
  broadcast to the room. Type `/hub import` with no arguments, or `/help hub`,
  for the step-by-step guide.
- **One `/gm` per IPID:** a player — moderators included — can own only one hub
  at a time, no matter how many rooms they walk into. Claiming a second area is
  refused until their GM role is released. Walking out of all the hub's rooms
  starts `hub_gm_leave_grace_seconds` (default 60 s); returning to any hub room
  cancels it, while staying out releases the GM role. An explicit `/ungm` or a
  disconnect releases it immediately. After release the hub enters its normal
  `hub_gm_grace_seconds` collapse window, during which a GM can reclaim it.
  Every mini-area added inside their hub belongs to that same hub, so they are
  already GM there (and `/gm` there just reports the hub). Multiple clients
  sharing the IPID share the GM role and count as present while any of them is
  inside the hub. Moderators who need to free an identity can
  `/ungm <uid>` or `/hub demote <uid>` from anywhere; that also removes the CM
  rights the hub gave them.
- **Only no-CM rooms are protected from `/gm`:** a room users cannot `/cm` in
  (`allow_cms = false` / `/allowcms false`) cannot become a hub. A room that
  already has a CM belongs to that CM — only that CM can claim it as a hub; a
  visitor is refused. Punishment-safe (`antipunish` / `/punishmentsafe true`)
  and admin-locked rooms are claimable when they allow CMs; `/gm new [name]`
  remains the fallback for rooms someone else owns or that disallow CMs.
- The lobby (area 0) cannot be claimed unless `hub_allow_lobby_claim = true`.

Config (`[Hubs]` in `config.toml`): `enable_hub` (default `false`; when off,
`/gm`, `/ungm` and `/hub …` do not exist and areas stay classic `/cm` rooms),
`hub_max_hubs` (default 50), `hub_max_areas`, `hub_music_max_entries`,
`hub_gm_grace_seconds` (default 600), `hub_gm_leave_grace_seconds` (default 60),
`hub_hide_player_counts`, `hub_allow_lobby_claim`, `hub_show_expand_in_area_list`,
`hub_collapse_announce_seconds`.

### Discord Bot Integration

A full Discord bot with slash commands, mod-bridge embeds, area/player listings, and live security toggles — so moderators can respond to incidents without being logged into the AO server.

| Discord slash | Effect |
|---------------|--------|
| `/firewall on\|off` | Toggle IPHub VPN/proxy firewall |
| `/lockdown on\|off` | Toggle server-wide new-IPID lockdown. `on` also instantly kicks every connected non-moderator under the configured minimum-playtime threshold — the flood that's already inside, not just the next wave trying to join — and silently drops (never broadcasts) messages from anyone still under that threshold for as long as lockdown stays active. |
| `/lockdown whitelist_all` | Whitelist every currently-connected IPID |

### Mafia Social Deduction Minigame

Full in-server Mafia (4–20+ players) with automatic role pools, day/night phases, lynch voting, night actions, last wills, graveyard, whisper, and phase timers.

**Town:** Villager, Detective, Doctor, Sheriff, Bodyguard, Vigilante, Mayor, Escort  
**Mafia:** Mafia, Shapeshifter, Godfather  
**Neutral:** Jester, Witch, Lawyer, Arsonist, Serial Killer, Survivor

See `MAFIA_COMMANDS.md` for the full reference.

### Potions System

Self-applied fun effects via `/potion <name>` (default 5 min, `-d` to override). `/potions` lists the cabinet; `/potion off` flushes everything.

Available potions: `drunk`, `uwu`, `shy`, `dramatic`, `pirate`, `poet`, `caveman`, `fancy`, `chef`, `cherri`, `omnidere`, `zalgo` (corrupts your own text), `love` (💘 auto-sends a pair request to the next player who speaks — consent preserved), `character` (auto-rotates your sprite every 30 seconds).

### AutoMod

Word-list-based enforcement covering IC text, IC showname, OOC text, and OOC username. Actions: `shadow` (default), `ban`, `kick`, `mute`, or `torment`.

With the default `shadow` action a censored message is **shadow-sent**: the sender's client shows it as sent, but the packet is dropped for every other client — nobody sees the slur. The speaker's IPID is also added to the torment list, and every censor trip alerts online moderators in OOC (mods can opt out per-session with `/censoralerts off`). Inspect the list with `/tormentlist`; lift entries with `/untorment <ipid>` or purge everything with `/untorment all`.

### Join Captcha (`join_captcha = true`)

Makes a previously-unseen IPID answer one question before it can send IC or OOC
messages, run most commands, or change the music. Connecting, looking around,
picking a character and moving between areas all still work while unverified —
it gates speech, not the connection.

It targets raids specifically. A flood arrives from many IPIDs and HDIDs at once,
so bans and per-IP limits are always a step behind it; what none of those
connections can do is answer a question.

- **Nothing to copy.** The answer is never printed in the question. "Type ABC123
  to verify" is beaten by three lines of regex however random ABC123 is, so
  nothing here works that way — the answer always has to be derived (add two
  numbers written as words, reverse a token, count things, continue a sequence,
  pick out non-adjacent characters). Fifteen kinds, several phrasings each, and
  a randomised wrapper around all of them. The property is enforced at
  generation time, not just intended: a draw that would leak its own answer is
  re-rolled.
- **Running out of strikes mutes rather than kicks.** A kick is a loud,
  immediate signal, and there is no reason to hand one out for free. Set
  `join_captcha_action = "kick"` if you would rather disconnect them.
- **Can't be rerolled.** Challenges are derived as HMAC-SHA256(secret, IPID +
  time window), so reconnecting returns the *same* question — a bot whose solver
  only handles arithmetic can't reconnect until it draws one.
- **Can't be beaten from the source.** This repository is public, so the
  built-in questions are too. Write your own in `config/captcha_questions.txt`
  (hot-reloadable, never in the repo), or point `captcha_plugin` at your own
  program and the server stops generating questions entirely — see
  [docs/CAPTCHA_PLUGIN.md](docs/CAPTCHA_PLUGIN.md). In the plugin's token mode
  the answer never enters the server process at all.

**Regulars are never asked.** Moderators, anyone who has passed it once (stored
by IPID, surviving restarts), and any IPID with 5+ hours of accumulated playtime
(`join_captcha_min_playtime`) skip it outright.

The question is shown in OOC and in a client-side popup (desktop AO2 and WebAO).
Players answer with `/verify <answer>`, or by just typing the answer in OOC.
Signing in with `/login` clears it. Staff use `/joincaptcha status`, and
`/joincaptcha verify <uid>` to release a false positive — messages are kept in
the area log, tagged, and staff are alerted whenever it acts.

### IPHub VPN Firewall

When `iphub_api_key` is set, new connections are checked against IPHub. Known IPs are cached permanently so repeat visitors never cost an API call (respects the 1,000 req/day free tier). Toggle in-game or via Discord.

### Custom Tags (Moderator)

Moderators create cosmetic tags at runtime without touching config files or rebuilding — mint, grant, revoke and delete are all one moderator-level permission (`MUTE`), so no admin is needed for any of it.

```
/createtag <id> <display name>       # MUTE
/grantcustomtag <username> <tag_id>  # MUTE
/revokecustomtag <username> <tag_id> # MUTE
/deletetag <id>                      # MUTE
/listcustomtags                      # everyone
/mytags                              # everyone — list your own owned tags
```

Custom tags never appear in `/shop` and can only be granted by staff.

### Per-Area Logging

Daily-rotating log files per area under `logs/<AreaName>/`. Format: `[HH:MM:SS] | ACTION | CHARACTER | IPID | HDID | SHOWNAME | OOC_NAME | MESSAGE`. Enable with `enable_area_logging = true`.

### Persistent Pairing

UID-based mutual pairing that survives area and character changes. Pair messages use each player's showname when set. `/unpair` does a full bidirectional reset — no stale pair state left on the peer. Flag yourself `/lfp` (Looking For Pair) and browse the area's flagged players with `/pairlist`.

**`/leash <master uid> <dog uid>`** (`KICK`) claims a player as your dog: it force-pairs them to you, applies `/dog`, and drags them along on every area change — including through punishment-safe rooms. Claiming someone already paired pops `Your partner has been leashed` at their old partner. `/unpair` is refused for both ends — a dog gets `Dogs don't abandon their master` — so the claim is released with full `/unpunish`/`/unpunish all` or a moderator's `/forceunpair`. `/unpunish -t dog` removes only the barking and leaves the leash on. A dog carrying an `/antipunishshield ... backfire` bounces the command — the shielded player becomes the master and the moderator becomes the dog.

### Custom Command Builder (Console)

A console-only way to author new slash commands **at runtime** — no restart, no `git pull`, no Go. An operator types `customcmd` in the server console to open a beginner-friendly menu (numbered options, a guided wizard, keyword shortcuts, and one-liners like `customcmd quick mute uwu 10m`), or drops a JSON definition in `config/custom_commands/` and runs `customcmd reload`. Commands are built from small actions — `message`, `punish`, `kick`, `ban`, `mute`, `move`, `run` (any existing built-in), `random`, and more — with targets (`@args`, `@global`, …) and `{caller.name}`-style templating. Every command is testable with `customcmd test <name>` against a fake player, and grantable to any account via `grantcmd <username> <name>`.

**Opt-in and off by default** — set `enable_custom_commands = true` in `config.toml` to enable it. See [docs/CUSTOM_COMMANDS_GUIDE.md](docs/CUSTOM_COMMANDS_GUIDE.md) for a hands-on tutorial (with `/shoe` as the worked example), and [docs/CUSTOM_COMMANDS.md](docs/CUSTOM_COMMANDS.md) for the full field reference.

### Other Additions

- **`/punishments [uid]`** — the punishment dashboard: every active effect with remaining duration; players self-inspect, mods inspect anyone (includes lag/mute/jail and issuer tier)
- **`/clients <uid>`** — every connection sharing a target's IPID at a glance (multiclient overview, MUTE)
- **`/area rename <name>`** — CMs and moderators name the room they are standing in (`/area rename DR Killing Game`). The name is a loan: it reverts to the `areas.toml` default when the room empties or loses its last CM, and it goes through the same word filter as IC and OOC. `/area unrename` restores it early. See [docs/MOD_COMMANDS.md](docs/MOD_COMMANDS.md#renaming-an-area-area-rename)
- **`/area mute` / `/area unmute`** — silence everyone in the room except CMs and moderators; scoped to the room, so leaving lifts it
- **Doki Area Effect** — literature-club-themed chaos per area (`doki_area = true` in `areas.toml`)
- **Persistent `/musicban`** — bans an IPID from playing music across sessions; bypassed in areas with fewer than 3 people. `/musicunban` and `/musicbans` round out the set
- **Hot `/reload`** — atomic, race-free reload of `characters.txt` (append-only), `music.txt`, `cdns.txt`, `backgrounds.txt`, `parrot.txt`, `8ball.txt`, `banned_words.txt` and `config.toml` motd/desc without restarting; also bound to stdin `reload` and `SIGHUP`
- **`/mods`** — every online moderator grouped by the area they are currently in, with UIDs, so players can tell at a glance whether staff is reachable and where. Public, but shadow mods and `/admin hide`'d admins stay hidden from non-admins exactly as in `/gas` (admins see them tagged `(shadow)`/`(hidden)`)
- **Shadow Mod Visibility** — shadow mods are invisible in `/gas`/`/players` to non-admins
- **`/charshuffle` / `/uncharshuffle`** — Sattolo-permutes everyone's character sprite; originals remembered
- **`/reversename` / `/unreversename`** — flips showname rune order; stacks cleanly with `/forcename`
- **`/charcurse <uid> <charname|off>`** — one-time forced character swap; an unlisted folder name (not in `characters.txt`) is shown as an iniswap-only appearance, and `off` clears it
- **`/charstuck <uid> [charname]`** — locks the current character, or changes to `<charname>` first; unlisted folder names work as an iniswap-only appearance
- **`/areainiswap <charname>`** — forces the whole area to display as a character, including iniswap-only folders not listed in `characters.txt`
- **`/rps`** — PvP rock-paper-scissors with hidden simultaneous commitment
- **`/randomsong`** tiered cooldown (user / DJ / mod)
- **`/randomchar`** DJ and mod cooldown bypass
- **`/getmusic`** — re-sends the current music packet to the requester's client
- **`/8ball <question>`** — customisable response pool via `config/8ball.txt`
- **`/resetusername`** — account rename (capped at 3 per account)
- **`/playtime top`** pagination (25 per page, pass a page number)
- **`/reloadplaytime`** — admin IPID re-link and orphan playtime merge
- **`/profile`** DJ insignia (💿 shown for players with the DJ permission bit)
- **`/global`** shows the sender's tag in the prefix
- **`/gas`** hides empty areas with a count at the bottom
- Locked-room kick lockout bug fix (kicked players can no longer walk back in)
- Hot Potato, Quick Draw, Chip Giveaway, Area Roulette minigames
- **Deathroll** — `/deathroll host [limit]` opens a room-scoped lobby; players in that room join with `/deathroll join` and take turns rolling `1d<previous roll>`. A 1 loses and earns a `/maso` effect locked for 10 minutes. Hosts can change the limit with `/deathroll limit <n>`; anyone can mute broadcasts with `/deathroll hide`. See [docs/DEATHROLL_COMMANDS.md](docs/DEATHROLL_COMMANDS.md)
- Wardrobe management, in-place server restart via `syscall.Exec`

### Removed

- **`/possess`, `/fullpossess`, `/truepossess`, `/unpossess`, `/shadowdisconnect`, `/lag`** — these applied an effect the person on the receiving end could not see: speaking as somebody while silencing them, a disconnect indistinguishable from a bad router, ghosted messages for no stated reason. Nothing to notice, report or appeal is a bad property for a moderation tool, so they are gone rather than gated. The AutoMod censor still arms the torment list automatically, `/tormentlist` and `/untorment` still manage it, and the server console keeps `torment <ipid>` / `untorment <ipid|all>`. `/shadowundisconnect` and `/shadowdisconnectlist` remain so entries written before the removal can still be lifted.

---

## Inherited Features (Upstream Athena)

- WebAO (plain WebSocket)
- Concurrent client handling
- Moderator user system with configurable TOML roles and permission bitfields
- Privacy-oriented logging
- Testimony recorder
- CLI command parser (`mkusr`, etc.)
- bcrypt password storage

---

## Quick Start

```bash
make build
cp -r config_sample config
# edit config/config.toml, areas.toml, roles.toml, etc.
./bin/athena
# then in the CLI prompt:
mkusr
```

Pass `-c /path/to/config` for a custom config directory. Pass `-nocli` to disable stdin.

Binaries for common platforms are on the [releases page](https://github.com/syntaxnyah/nyathena/releases).

---

## Configuration

Key options beyond upstream defaults (`config/config.toml`):

| Key | Purpose |
|-----|---------|
| `enable_casino` | Enable casino and player accounts |
| `iphub_api_key` | IPHub key for VPN/proxy firewall |
| `automod_enabled` / `automod_action` | AutoMod word enforcement |
| `enable_area_logging` | Per-area rotating log files |
| `webhook_url` | Discord webhook for modcall notifications |
| `punishment_webhook_url` | Discord webhook for ban/kick embeds |
| `[Discord] bot_token` / `guild_id` | Discord bot credentials |

See `CLAUDE.md` for the full configuration reference.

### Configs that won't parse

`config.toml`, `areas.toml` and `roles.toml` are sanitised before they are parsed, so the usual Windows-vs-Linux encoding traps cannot stop the server from booting. A UTF-8 byte-order mark, UTF-16 text (what PowerShell's `>` and `Out-File` write by default) and stray NUL bytes are repaired in place, with a warning naming the file and what was fixed; parsing then uses the repaired copy in memory, so a read-only `config/` still boots. A file that cannot be repaired mechanically (Latin-1, Shift-JIS, …) is left untouched and the parser's own error is reported.

Setting up staff roles, or want to hand one player or moderator a single extra command (like `/ban`) without changing their role at all? See **[docs/PERMISSIONS_GUIDE.md](docs/PERMISSIONS_GUIDE.md)** — the full permission system reference, with copy-pasteable examples.

### WSS Setup

**Via reverse proxy (recommended for Cloudflare):**
```toml
enable_webao_secure = true
webao_secure_port   = 443
# leave tls_cert_path / tls_key_path empty
```

**Direct TLS:**
```toml
enable_webao_secure = true
webao_secure_port   = 443
tls_cert_path       = "/path/to/cert.crt"
tls_key_path        = "/path/to/key.key"
```

---

## Building From Source

Go 1.19+ required.

```bash
make build    # produces bin/athena
make test     # go test -v -race ./...
make all      # build + test
make release  # goreleaser
```

---

## License

GNU Affero General Public License v3.0, inherited from upstream Athena.

---

## Credits

### Upstream Athena by MangosArentLiterature

None of this would exist without **[Athena](https://github.com/MangosArentLiterature/Athena)** and [MangosArentLiterature](https://github.com/MangosArentLiterature)'s work on it.

Picking Go for an AO2 server was genuinely one of the best decisions that could have been made. And the result is a codebase that stays readable under the kind of chaotic mess that Nyathena has become. Adding a new command never feels like a chore its super simple and easy.

Spending months adding feature after feature to Nyathena and genuinely enjoying it the whole time  is a testament to how clean the original upstream base is is. 

The package layout makes alot of sense. The addition of using a TOML config is easy to extend. The permission system is flexible without being overengineered and I was able to extend it to things such as full on account systems. Every time something new needed to be integrated in, it went in without too much trouble. The discord bot, the casino, the punishment system with its considerly bloated amounts of code, all of it hooks into structure that MangosArentLiterature laid down first, and all of it hangs together because the base is solid.

If you're running an AO2 server and don't need the chaos layer, **please use upstream Athena**. It's focused, well-tested, and exactly what it sets out to be. Nyathena is the chaotic abusive insanity fork that spiraled way way way further  away from upstream Athena. If you want a solid AO experience without any bloat, it's recommended to use the real thing.

Genuine thanks and full credit to MangosArentLiterature for building something this good to start from.

---

**Nyathena** fork and most additions by [SyntaxNyah](https://github.com/syntaxnyah) with support, extra additions, bug fixes and cleanup from [OmniTroid](https://github.com/OmniTroid). The [aolib-go](https://github.com/AO-Underground/aolib/tree/main/go) library and the JSON wire protocol it implements were created by [OmniTroid](https://github.com/OmniTroid), co-authored with [SyntaxNyah](https://github.com/syntaxnyah).
