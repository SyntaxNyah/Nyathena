# Group Pairing (`/grouppair`) — Server Extension & Client Contract

> Server: **Nyathena** (Athena fork)
> Audience: **AsyncAO** (Go) and **LemmyAO** (TypeScript / aolib-ts) maintainers
> Status: **Implemented.** Supersedes the old fixed-size multi-pair (3–5) contract
> in `MULTI_PAIRING.md`.

---

## 0. Design principle

Group pairing is a **Nyathena server extension**, not a first-class aolib spec
change. It uses the library's custom-packet extension point
(`aolib.RegisterPacket` in Go, `registerPacket` in aolib-ts) for one new JSON-only
header, **`GP`**, plus the existing JSON-only `additional_chars` list on MS. The
canonical MS schema is untouched.

Ordering lives in **one place**: an ordered member list (front→back) that
**includes the speaker**. Both `GP.members` and `additional_chars` use this same
ordering.

---

## 1. Capability — `FL` feature `grouppair` (bidirectional)

- Server advertises `grouppair` in its server→client FL.
- Client advertises `grouppair` back in a client→server FL. The server only
  emits `GP` / `additional_chars` to peers that advertised `grouppair` **and**
  that are in JSON mode.

## 2. Custom packet `GP` (server→client, JSON-only)

Sent on every group change (formed / member accepted / member left / dissolved)
as an idempotent roster snapshot. Clients replace their group state on each.

```json
{
  "$header": "GP",
  "group_id": "100",
  "members": [
    { "uid": 100, "char_id": 0, "name": "Phoenix", "emote": "normal",
      "offset": { "x": 0, "y": 0 }, "flip": "none", "order": 0 },
    { "uid": 101, "char_id": 1, "name": "Maya", "emote": "normal",
      "offset": { "x": 0, "y": 0 }, "flip": "horizontal", "order": 1 }
  ]
}
```

- `members` is ordered **front→back** (`members[0]` front-most); `order` is the
  z-index. The speaker is always included at its position.
- `group_id` is the initiator's UID (string). Empty `members` means "dissolved".

## 3. MS render plane — `additional_chars` (JSON-only)

Nyathena's `msCodec()` injects `additional_chars` as the **full ordered roster
(speaker included)** for `grouppair` peers, so a group of N renders as one
ordered list. The canonical `paired_*` fields still carry the first accepted
partner for FantaCode/legacy clients.

```json
{ "charid": 0, "name": "Phoenix", "emote": "normal",
  "offset": { "x": 0, "y": 0 }, "flip": "none", "order": 0 }
```

## 4. Commands

| Command | Who | Behavior |
|---|---|---|
| `/grouppair <uid> [uid ...]` | any | initiator + UIDs form a group; each target must `/accept` |
| `/forcegrouppair <uid> [uid ...]` | mod | same, no accept needed; the moderator may list their own UID to join the group too |
| `/accept` | any | join a pending group (1 → pair, 2 → triple, …) |
| `/deny` | any | decline (only you leave the group) |
| `/leavegroup` | any | leave (group shrinks) |
| `/pairorder [<uid> <front/back/up/down>]` | any | reorder the roster (front→back); no args toggles your own front/back |
| disconnect | — | graceful auto-leave (group shrinks) |

Groups are keyed by **player UID** (not char id), so members may switch
characters without leaving. A group dissolves only when fewer than two members
remain. `pair_group_size` limits groups that players form themselves; whoever
changes area leaves those. See §11 for the admin and the layouts.

---

## 5. Rendering contract — `additional_chars` is authoritative per message

Both channels carry the **same ordered roster**, but for different purposes:

| channel | when | who receives it | purpose |
|---|---|---|---|
| `GP` | on group change (formed / accept / leave / dissolve) | group members only | group lifecycle + roster state |
| `additional_chars` | on **every** `MS` from a group member | everyone in the area | **the per-message render plane** |

Clients must render the group from `additional_chars` (present only when a group
member speaks), **not** from the `GP` roster. The roster is only for group
management (accept / leave / status). Rendering from the roster causes two
bugs:

1. a new unpaired joiner never received `GP`, so they render nothing;
2. a non-member speaks (their `MS` has no `additional_chars`), but a group
   member's client still holds the roster, so the non-member is drawn as a fake
   "4th partner".

## 6. Offset semantics

`offset` is `"x&y"`, in percent of the viewport. The FantaCode wire escapes `&`
as `<and>`, so the **stored** value is `"x<and>y"`. `parseOffset` (in
`pairgroup.go`) and `parseMSOffset` (in `ms_codec.go`) must both do
`strings.ReplaceAll(s, "<and>", "&")` **before** splitting on `&` — otherwise a
two-axis offset silently collapses to `{x:0, y:0}` and members pile up at the
default position.

## 7. `side` field

Each `GP.members[i]` and `additional_chars[i]` carries `"side"` (the member's AO
position, from `Client.Pos()`), so clients can place a member on their **own**
bench instead of the speaker's. Example member with side:

```json
{ "uid": 100, "char_id": 0, "name": "Phoenix", "emote": "normal",
  "side": "def", "offset": { "x": 0, "y": 0 }, "flip": "none", "order": 0 }
```

## 8. Gotchas / pitfalls

- **Gating is JSON-mode, not FL.** `Client.supportsGroupPair()` returns
  `client.jsonMode.Load()`; it does **not** consult the client's advertised
  `grouppair` FL. `GP` / `additional_chars` therefore flow to any JSON peer.
- **FL direction.** aolib models `FL` as server→client only (`x-receiver:
  client`); there is no typed client→server `FL`. Clients advertise their own
  support out-of-band (LemmyAO sends raw `FL#grouppair#%`; AsyncAO uses
  `NewTypedPacket(&aolib.FL{...})` + `reply`).
- **`<and>` unescape.** See §6 — forgetting it zeroes two-axis offsets.
- **Order is front→back, speaker included.** `members[0]` is front-most. The
  renderer draws the non-speaker members behind the speaker in roster order.
- **Legacy `paired_*` still carries the first partner.** The canonical pair
  fields are filled from the first accepted non-speaker member, so FantaCode /
  legacy clients still render a correct 2-person scene.

---

## 9. Pair order — `/pairorder`

The roster order (front→back, `members[0]` front-most) is user-reorderable:

| form | effect |
|---|---|
| `/pairorder` | toggle the caller front↔back |
| `/pairorder <uid> front\|back` | move that member to the front/back of the list |
| `/pairorder <uid> up\|down` | move that member one step toward the front/back |

Each successful reorder re-broadcasts `GP`, and the next `MS`'s
`additional_chars` reflects the new order automatically (it derives from
`acceptedMembers()` = `members` order). On FantaCode, group members still see
only the first partner via the `paired_*` fields; the full N-way order is a
JSON-only concept (`additional_chars` / `GP`). The classic non-group pair order
is unchanged: it rides the client-side `^0`/`^1` suffix on FantaCode, which
`/pairorder` does not touch.

---

## 10. Classic pair order — `paired_order`

The classic 2-person pair order is the aolib `MS.paired_order` field (integer
`0` = speaker in front, `1` = speaker behind). It is **first-class in aolib**:
on FantaCode it packs onto `paired_charid` as `<id>^1` (the `x-fanta-suffix-of`
codec hint), and on JSON it is a separate `paired_order` field. Nyathena's JSON
bridge (`encodeMSJSON` / `DecodeJSON` in `ms_codec.go`) preserves it in both
directions — `splitPairedID` parses the `^order` suffix for the JSON encode, and
aolib's `Args()` re-packs it on decode — so a FantaCode speaker's `^order`
reaches JSON clients and vice versa. This is distinct from `/pairorder` (§9),
which reorders the unbounded group roster.

Force-pair injection (`applyForcePairInjection` in `netprotocol.go`) rewrites
`paired_charid` to the partner's current character on every MS so the pair
survives character/position changes. That rewrite preserves the incoming `^1`
suffix (`pairIDWithOrder` in `ms_codec.go`); without it, every force-paired
speaker was silently reset to the default order (speaker in front). `^0` and
out-of-range values are normalized to a bare id. The client must actually send
a partner id for the suffix to exist — LemmyAO's Pair button now populates
`#pair_select` even when the character roster has not finished downloading, and
treats character slot 0 as a valid partner.

Note: `paired_order` is live in aolib-go **v2.6.1** (Nyathena) and aolib-ts
**2.6.1** (LemmyAO, once published to npm — the local `aolib` repo's
`ts/package.json` is already at 2.6.1).

---

## 11. Admin, layouts and invitations — `PG`, `PGI`, `PGS`

These work on FantaCode and JSON connections alike, and Akashi has the same.
They are always sent as FantaCode, like `MEX`. `GP` and `additional_chars` stay
as they are. `enable_pair_groups = false` turns off everything in this section,
and players pair by character as before.

With it, a pair is a group of two, and players are invited by UID:

- `/pair <uid>` is `/grouppair <uid>`. Asking anybody in the
  group that invited you is a yes.
- From a client that sent `PG`, the character of the partner in an `MS` does not
  count. In a pair it still sends it, because of the order: `4^1` when the
  speaker stands behind.
- Other clients name a character with every `MS`. A new choice invites the
  player with that character in the area, or accepts their invitation. `-1`
  after a choice leaves the group. Nobody is paired twice by the same choice.
- Of two players, the speaker says who is in front. `/pairorder` is for more.
- `/forcepair` and leashes stay as they are.

`FL` has `pair_groups`, and one name for each layout that is turned on:

| Layout | `FL` | Setting | Shows |
|---|---|---|---|
| `together` | | | everybody at their own offset |
| `follow` | `pair_follow` | `pair_follow` | the speaker in the middle, the others at the same distance as before |
| `wide` | `pair_wide` | `pair_wide` | everybody at their own position, and the picture moves to the speaker |
| `commentary` | `pair_commentary` | `pair_commentary` (off by default) | the focused member; the others in a corner, who can speak at the same time |

In `together` and `follow`, clients show only the members at the same position as
the speaker, as in every pair.

| Packet | Direction | When |
|---|---|---|
| `PG#%` | client → server | once, to get the others |
| `PGP#<offset>#<flip>#%` | client → server | where a member will stand with their next message, for the previews of the others; both are as in an `MS` |
| `PG#<layout>#<admin>#<focus>#<name>#<member>…#%` | to the members | on every change; without members there is no group |
| `PGI#<uid>#<name>#<layout>#<members>#<seconds>#<group>#%` | to an invited player | `seconds` is 0 when the invitation is over; `group` is the name of the group |
| `PGS#<layout>#<focus>#<speaker>#<member>…#%` | to the area | right before the `MEX` and `MS` of a member |

`admin`, `focus` and `speaker` are UIDs. A member is a JSON object as text, from
front to back: in `PG` `{"uid":12,"x":20,"y":-5,"flip":true,"pending":true}`, where
everything but the `uid` can be missing, in `PGS`
`{"uid":12,"name":"Edgeworth","emote":"normal","pos":"pro","x":20,"y":-5,"flip":false,"look":""}`.
The places in `PG` are those of the next messages, the ones in `PGS` those of the
last. The speaker only has a `uid`, the rest is in the `MS`. Members whose looks nobody
knows yet are left out.

A comment is a message in the `commentary` layout whose speaker is not the
focus, while the message of the focus is the last one on the main stage. When a
member spoke last and the group changes to `commentary` or to another focus, the
stage is given to the focus at once. When
somebody else spoke last, members speak as usual, and the `focus` of their `PGS`
is the speaker. A comment can have `pair_comment_length` characters and is not recorded in a
testimony.

Clients that did not ask see an ordinary pair of the speaker and the member who
spoke before. In `follow` their offsets are moved so that the speaker is in the
middle, in `commentary` everybody appears alone.

The one who starts a group is its admin, and the member who is there the longest
takes over. In a group, only the admin can use these and `/pairorder`:

| Command | Behavior |
|---|---|
| `/grouppair <uid> [uid ...]` | invites more players |
| `/pairlayout <layout>` | changes the layout |
| `/pairname [name]` | names the group, or takes its name away; at most 40 characters. In no group, it is for the next one that the player starts, so that the first invitation has it. The name is only for people to read, and several groups can have the same |
| `/pairfocus <uid>` | gives a member the main stage |
| `/pairremove <uid>` | takes a member or an invitation out |
