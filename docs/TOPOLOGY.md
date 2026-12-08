# Area topology (`TP`) — Nyathena extension

> Status: implemented. This is a **custom packet**, not part of the AO/aolib
> spec. It follows the same extension pattern as `GP` (`GROUP_PAIRING.md`) and
> `PI` (`PLAYER_INFO.md`).

## Why

`SM` is the full global area list, but `FA` is a per-client presentation: hubs
collapse into one entry, a player inside a hub sees its rooms flat, and a hub
room can be added or removed after a client has already joined. Without a
fresh `SM`, clients cannot reconstruct the global list or exact hub membership.

`TP` is an authoritative snapshot of that topology. It is sent to JSON clients
on join and whenever the area/hub layout changes.

## Wire

Server → client, JSON only:

```json
{
  "$header": "TP",
  "areas": ["Lobby", "Hub Root", "Extra Room", "RP Room", "Court"],
  "view": [
    "Lobby",
    "🌍[H3] Corner ▸ double-click to see its rooms",
    "Extra Room",
    "Court"
  ],
  "hubs": [
    {
      "id": 3,
      "name": "Corner",
      "entry": "🌍[H3] Corner ▸ double-click to see its rooms",
      "rooms": ["Hub Root", "RP Room"]
    }
  ]
}
```

- `areas`: the full global area list in server index order. Player `area_id`
  values are indexes into this list, even when a room is not next to its hub
  root in the list.
- `view`: the collapsed root `FA` list the server would send to an ordinary
  client. It contains the hub expander entries, or the flat area list when hub
  view is disabled.
- `hubs`: exact hub membership. `rooms` is root-first and matches
  `Hub.AreaNames()`; `entry` is the exact expander string.
- When hub view is disabled (`show_hub_in_area_list = false`), `view` equals
  `areas` and `hubs` is empty.

## Delivery

- **Join:** sent to JSON clients after UID assignment and before the first
  `FA`, so the client has the master list before its first area view.
- **Topology changes:** broadcast from `broadcastAreaLists()`, which covers hub
  room add/remove/rename, hub creation/collapse, area rename, and area-list
  reloads.
- Not sent for player joins, ARUP/status/lock/CM changes, music changes, or
  hub browsing.

## Compatibility and privacy

- Only `client.JSONMode()` recipients receive `TP`.
- FantaCode AO2 clients never see it; their existing `SM`/`FA`/`FL`/`PU`
  behavior is unchanged.
- Other JSON clients that do not register the header ignore it; compatible
  clients register it at runtime.
- `TP` contains only public area/hub names; it has no player or moderation
  data.

## Registration

Nyathena (`internal/athena/register.go`):

```go
packetutil.RegisterLocal("TP", topologyCodec()) // outbound-only, JSON-only
```

Client (aolib-ts):

```ts
registerPacket("TP", { fanta: noop, json: jsonForm });
server.onCustom("TP", applyTopology);
```
