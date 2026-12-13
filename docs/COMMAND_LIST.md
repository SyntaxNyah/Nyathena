# Command list (`CML`) — Nyathena extension

> Status: implemented. This is a **custom packet**, not part of the AO/aolib
> spec. It follows the same extension pattern as `GP` (`GROUP_PAIRING.md`),
> `PI` (`PLAYER_INFO.md`) and `TP` (`TOPOLOGY.md`), and implements Akashi's
> "command packets" feature under the same header and schema.

## Why

AO2 clients have no way to discover what a server supports. `/help` is a
chat-text dump, and a JSON client cannot render per-command arguments, choices
or availability without scraping it. Akashi's command-packet extension answers
this with a structured list; `CML` is Nyathena's implementation of it.

The list is **derived from the existing `Commands` registry**, never
hand-written: descriptions come from each command's `desc`, forms are parsed
from its `usage` synopsis, and visibility uses the same permission
(`clientCanUseCommand`) and feature-gate (`commandModeAllowed`) checks that
`/help` and `ParseCommand` use. A command therefore cannot be advertised when
it would be refused, or hidden when it would run.

## Subscription

`CML` is opt-in per client:

1. The server advertises the `FL` feature `command_packets`.
2. A client that wants the list sends an empty JSON frame:

   ```json
   {"$header": "CML"}
   ```

3. The server answers with one `CML` immediately and re-sends a fresh list
   whenever the client's usable commands can change:
   - an area move (`JoinArea`, the funnel every movement path uses),
   - a permission change (`SetPerms`) or login/logout,
   - `/cm` (CM status gates a large share of the registry),
   - hub GM grant/revocation and hub topology changes,
   - console `grantcmd` / `revokecmd` (account command grants).

   Resends are free for everyone else: the hooks check the client's
   subscription flag before doing any work.

## Wire

Server → client, JSON only:

```json
{
  "$header": "CML",
  "commands": [
    "{\"name\":\"about\",\"aliases\":[],\"description\":\"Prints Nyathena version and credit information.\",\"forms\":[{\"usage\":\"/about\",\"arguments\":[]}]}"
  ]
}
```

`commands` is an array of **compact JSON strings**, one per command — that is
Akashi's wire shape. Each string decodes to:

| Key           | Type     | Notes                                                        |
| ------------- | -------- | ------------------------------------------------------------ |
| `name`        | string   | Registry key, used as `/name`.                                |
| `aliases`     | string[] | Always present, always empty today (see Limitations).         |
| `description` | string   | The command's `/help` description.                            |
| `forms`       | object[] | One entry per top-level `\|` alternative in the synopsis.     |

Each form:

| Key           | Type     | Notes                                                         |
| ------------- | -------- | ------------------------------------------------------------- |
| `usage`       | string   | Full `/name ...` synopsis for this alternative.                |
| `description` | string?  | Omitted; Nyathena's usage strings carry no per-form blurb.     |
| `arguments`   | object[] | Parsed from the synopsis; may be empty.                        |

Each argument:

| Key           | Type     | Notes                                                          |
| ------------- | -------- | -------------------------------------------------------------- |
| `name`        | string   | Placeholder (`uid`, `area`, ...) or flag (`-d`).                |
| `type`        | string   | Always `text`; Nyathena's usage strings carry no type hints.    |
| `description` | string   | Always present, currently empty.                               |
| `optional`    | bool?    | Omitted when required; `true` for `[...]` groups.               |
| `rest`        | bool?    | Omitted unless the synopsis ends the argument with `...`.       |
| `choices`     | string[]?| Present only for pure choice lists like `<true\|false>`.        |

## Parsing rules

The synopsis is the **first line** of the registry `usage` string ("Usage: "
prefix stripped), split on top-level `|` into one form per alternative. Inside
a form:

- `<...>` → required argument, `[...]` → optional argument;
- a trailing `...` (after the group or inside it) → `rest`;
- a bare `-flag` word outside brackets → required flag argument;
- any other text (`global`, `off`, area names) is command vocabulary and stays
  in the usage line only.

Unbalanced brackets are an error. That is deliberate: a malformed synopsis is
a registry typo, and the CML coverage test fails CI on it.

## CI enforcement

`internal/athena/cml_test.go` (`TestCMLCoversEveryRegisteredCommand`) walks the
registry and requires every command to be described **exactly once**, with a
non-empty name, description, at least one form, a usage line that starts with
`/name`, and argument entries that round-trip through JSON. Because the list is
derived, a new command is included automatically — but a new command with a
malformed `usage` synopsis (or a command somehow filtered out entirely) fails
the test, and therefore `go test ./...` in CI.

## Compatibility and privacy

- Only JSON-mode clients that subscribed receive `CML`; FantaCode AO2 clients
  never see the header and keep their existing `/help` behavior.
- The list is filtered per client, so it never reveals commands (or the
  existence of moderator tools) the client could not already run; descriptions
  are the same strings `/help <cmd>` already prints.
- Other JSON clients that do not register the header ignore it.

## Limitations

- `aliases` is always empty because Nyathena registers each alias as its own
  command entry (e.g. `/pebbles` and `/daily` are normal entries). Clients may
  group entries by description.
- Arguments are best-effort hints parsed from English usage strings; `type`
  is always `text` and nested alternatives collapse to their leading word.
  Clients must render `usage` as the source of truth.
- Console-authored custom commands (`enable_custom_commands`) are not part of
  the `Commands` registry and therefore not included.

## Registration

Nyathena (`internal/athena/register.go`):

```go
packetutil.RegisterLocal("CML", cmlCodec()) // outbound-only, JSON-only
```

Client (aolib-ts):

```ts
registerPacket("CML", { fanta: noop, json: jsonForm });
server.onCustom("CML", applyCommandList);
// Ask for the list once, after join:
send({ $header: "CML" });
```

