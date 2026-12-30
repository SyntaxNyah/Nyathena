# Command list (`CML`) — Akashi protocol extension

> Status: implemented. Ported 1:1 from Akashi v2.1.0-devel
> (`protocol/ao2/chat.h` `CommandListToClient`/`CommandListToServer`,
> `core/command_list_sender.cpp`, `commands/command_registry.cpp`). `CML` is an
> **ordinary AO2 packet**, not a JSON-envelope extension like `GP`/`PI`/`TP`;
> the server announces it with the FL feature `command_packets`.

## Why

AO2 clients have no way to discover what a server supports. `/help` is a
chat-text dump, and a client cannot render per-command arguments, choices or
availability without scraping it. Akashi's command-packet extension answers
this with a structured list carried inside a normal packet; `CML` is
Nyathena's port of exactly that packet.

The list is **derived from the existing `Commands` registry**, never
hand-written: descriptions come from each command's `desc`, forms are parsed
from its `usage` synopsis, and visibility uses the same permission
(`clientCanUseCommand`) and feature-gate (`commandModeAllowed`) checks that
`/help` and `ParseCommand` use. A command therefore cannot be advertised when
it would be refused, or hidden when it would run.

## Wire — FantaCode

Server → client, one field per command (Akashi's
`CommandListToClient::write() -> Packet(HEADER_CML, commands)`):

```
CML#{"name":"about","aliases":[],"description":"…","forms":[…]}#{…}#%
```

Each command is a compact JSON object in its own `#`-separated field, and the
packet ends with `#%`. Fields are AO2-escaped like every other packet — `&` →
`<and>`, `#` → `<num>`, `%` → `<percent>`, `$` → `<dollar>` — so a description
can never forge packet delimiters.

Client → server, subscription request:

```
CML#%
```

The request is an **empty** CML packet. Akashi's `CommandListHandler` ignores
its contents entirely; asking is subscribing. Like that handler (registered
with `permission::user`), the request only counts after the client has joined.

## Wire — Nyathena JSON transport

JSON-mode clients ask with the same packet in Nyathena's JSON mapping and
receive the same fields as an array:

```json
{"$header": "CML"}
{"$header": "CML", "commands": ["{\"name\":\"about\",…}", "…"]}
```

The answer takes the form of the request: a client on the JSON transport that asks
with `CML#%`, like AsyncAO, gets the FantaCode packet.

## Delivery

- One list immediately when the client asks.
- Afterwards the list is rebuilt when something can change it — an area move
  (`JoinArea`), a permission change (`SetPerms`, login/logout), `/cm`, hub GM
  grant/revocation and hub topology changes, and console `grantcmd`/`revokecmd`
  — mirroring Akashi's `areaIdChanged`, `Area::ownersChanged` and
  "permission grants changed" triggers.
- Like Akashi's `CommandListSender`, a rebuild is **only sent when it differs**
  from the list the client already has (per-client cached last list).
- Resends are free for everyone else: the hooks check the client's
  subscription flag before doing any work.

## Command JSON (Akashi `CommandRegistry::describe`)

```json
{
  "name": "ban",
  "aliases": [],
  "description": "Bans a player.",
  "forms": [
    {
      "usage": "/ban -u <uid1>,<uid2>... [-d duration] <reason>",
      "description": "…",
      "arguments": [
        {"name": "-u", "type": "choice", "description": "the word -u", "choices": ["-u"]},
        {"name": "uids", "type": "person", "description": "the UID of a player, or several with commas between them", "separator": ","},
        {"name": "reason", "type": "text", "description": "a text", "rest": true}
      ]
    }
  ]
}
```

| Key (command) | Type     | Notes                                             |
| ------------- | -------- | ------------------------------------------------- |
| `name`        | string   | Registry key, used as `/name`.                    |
| `aliases`     | string[] | Always present, always empty today (see below).   |
| `description` | string   | The command's `/help` description.                |
| `forms`       | object[] | Only the forms this client may perform.           |

| Key (form)    | Type     | Notes                                             |
| ------------- | -------- | ------------------------------------------------- |
| `usage`       | string   | Full `/name ...` synopsis for this alternative.   |
| `description` | string?  | Omitted when empty.                               |
| `arguments`   | object[] | May be empty.                                     |

| Key (argument) | Type      | Notes                                                            |
| -------------- | --------- | ---------------------------------------------------------------- |
| `name`         | string    | Placeholder (`uid`, `area`, …) or flag (`-d`).                    |
| `type`         | string    | `text`, `number`, `choice`, `duration` or `person` (a UID). |
| `description`  | string    | Always present ("a text", or "one of these: …" for choices).      |
| `optional`     | bool?     | Omitted when required; `true` for `[...]` groups.                 |
| `rest`         | bool?     | Omitted unless the synopsis ends the argument with `...`.         |
| `separator`    | string?   | What stands between several values: `,` for `<uid1>,<uid2>...` and a space for a last `[uid ...]`. Omitted for a single value. |
| `secret`       | bool?     | `true` for passwords.                                             |
| `default`      | string?   | Never emitted.                                                    |
| `choices`      | string[]? | Present for pure choice lists like `<true\|false>`.               |
| `min` / `max`  | int?      | Never emitted.                                                    |

A command with no form the client may perform is omitted entirely, exactly
like Akashi returning an empty object.

## Derivation from Nyathena's registry

Nyathena has no typed command registry, so every command JSON is derived from
the existing `Commands` map:

- `name`/`description` come from the registry key and `desc`.
- The synopsis is the **first line** of the `usage` string ("Usage: " prefix
  stripped), split on top-level `|` into one form per alternative. Options at
  the start, as in `[-d duration] global | <uid>`, count for every alternative.
- `<...>` is a required argument, `[...]` an optional one, and any other word is
  a `choice` with that one value, so `/shop buy <item_id>` has two arguments.
- `<uid1>,<uid2>...` is one argument, because it is typed as one word.
- Options (`[-d duration]`) are only in the usage line. CML arguments go by
  their position, and options have none.
- The type comes from the placeholder's name (`cmlValueKind` in `cml.go`): `uid`
  is a `person`, `amount` a `number`, a password is `secret`. A name without an
  entry is a `text`.
- Unbalanced brackets are an error. A malformed synopsis is a registry typo,
  and the CML coverage test fails CI on it.

## CI enforcement

`internal/athena/cml_test.go` (`TestCMLCoversEveryRegisteredCommand`) walks the
registry and requires every command to be described **exactly once**, with a
non-empty name, description, at least one form, a usage line that starts with
`/name`, and argument entries with a name, type and description that round-trip
through JSON. Because the list is derived, a new command is included
automatically — but a new command with a malformed `usage` synopsis (or a
command somehow filtered out entirely) fails the test, and therefore
`go test ./...` in CI. The wire itself is pinned by `TestCMLFantaWire` and
`TestCMLFantaEscaping` (including Akashi's `50% & #` field round-trip).

## Compatibility and privacy

- Any client that asks receives the list, on either transport: FantaCode
  clients get a normal `CML` packet, JSON clients get the `$header` mapping.
  Clients that never ask never see it.
- The list is filtered per client, so it never reveals commands (or the
  existence of moderator tools) the client could not already run; descriptions
  are the same strings `/help <cmd>` already prints.

## Limitations

- `aliases` is always empty because Nyathena registers each alias as its own
  command entry (e.g. `/pebbles` and `/daily` are normal entries). Clients may
  group entries by description.
- Bounds and defaults are not declared in usage strings, so `min`, `max` and
  `default` are never emitted.
- The usage of a console-authored command is free text. If it is no synopsis, it
  is sent as it is, without arguments.

## Running commands (`CMD`)

The same FL feature promises that commands may come as packets:

```
CMD#<ooc name>#<command>#<argument>...#%
{"$header": "CMD", "name": "...", "command": "...", "arguments": ["..."]}
```

The command has no slash, and the line is split at every single space.
`command_packet.go` puts it together again and hands it to the code for OOC
lines, so a command passes the same checks either way.

## Registration

Nyathena (`internal/athena/register.go`):

```go
packetutil.RegisterLocal("CML", cmlCodec())
```

aolib models CML canonically since 2.7.0 (`CMLToServer`/`CMLToClient`); Nyathena's
outbound list keeps its own type and local codec. On the wire it is still a
normal AO2 `CML#…#%` packet, and the `Send` path applies the same AO2 escaping
as every other packet.

Client:

```ts
registerPacket("CML", { fanta: fantaForm, json: jsonForm });
server.onCustom("CML", applyCommandList);
// Subscribe once, after join — FantaCode: send an empty CML packet.
sendFanta("CML#%");
```

