# Player Info (`PI`) — Nyathena extension

> Status: implemented. This is a **custom packet**, not part of the AO/aolib
> spec. It follows the same extension pattern as `GP` (`GROUP_PAIRING.md`).

## Why

`aolib` models `PU` data types 0–3 only, so the legacy IPID feed (`PU` type 4)
cannot be decoded by JSON clients such as LemmyAO. `PI` carries the same
moderation identity in a header both sides register at runtime.

## Wire

Server → client, JSON only:

```json
{ "$header": "PI", "uid": 100, "ipid": "a1b2c3d4" }
```

- `uid` is the same value used by `PR` / `PU` (the player's UID).
- `ipid` is the connection's IPID.
- One packet per player; the roster (`PR`/`PU`) remains the source of truth for
  names, characters and areas.

## Capability and privacy

- Recipients must currently hold **`BAN_INFO`**; the existing per-recipient
  gate in `broadcastIPIDToMods` / `sendModIPIDsToClient` is unchanged.
- Non-moderators never receive `PI` or the legacy `PU` type 4.
- Hidden players are never included.
- JSON-mode moderators receive `PI`; FantaCode moderators (desktop AO2) keep
  the legacy `PU#<uid>#4#<ipid>#%` feed. `PI` is not sent over FantaCode.

## Registration

Nyathena (`internal/athena/register.go`):

```go
packetutil.RegisterLocal("PI", playerInfoCodec()) // outbound-only, JSON-only
```

Client (aolib-ts):

```ts
registerPacket("PI", { fanta: noop, json: jsonForm });
server.onCustom("PI", applyPlayerInfo);
```

## Client handling

Write the value onto the live roster entry, never create one:

```ts
player.ipid = packet.ipid;
```

`uid` must be validated as an integer, and the player must already exist.
Display the IPID only when the current user is a moderator.
