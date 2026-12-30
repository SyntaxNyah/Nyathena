package athena

// Registers Nyathena's nonstandard packets into the library's decode registry.
// The library (internal/packet) is a strict aolib-meta model; anything Nyathena
// parses differently — the extended MS, the Athena-only TT and the bidirectional
// FL — is wired up here via aolib.RegisterPacket
// instead of being baked into the library. SETCASE and CASEA are canonical since
// aolib 2.6.0 and use the generated session hooks directly.

import (
	"github.com/MangosArentLiterature/Athena/internal/packetutil"
)

func init() {
	// MS is canonical in aolib; inbound uses the session's OnMS. Its outbound
	// shape carries Nyathena extensions (blips, additional_chars) that aolib's
	// generated MSToClient can't represent, so it stays in the local dispatch
	// table for the outbound encode path only.
	packetutil.RegisterLocal("MS", msCodec())

	// TT is a Nyathena server extension, registered as a full both-wire codec —
	// the canonical aolib-go RegisterPacket extension point — so it carries a
	// FantaCode AND a JSON form through aolib.Encode/Decode.
	packetutil.Register[*TTPacket]("TT", ttCodec())

	// PI is a JSON-only extension: one player's UID/IPID pair for moderators.
	// Outbound-only and deliberately outside the canonical spec, like TP.
	packetutil.RegisterLocal("PI", playerInfoCodec())

	// TP is a JSON-only extension: an authoritative area/hub topology
	// snapshot. Outbound-only and outside the canonical spec, like PI.
	packetutil.RegisterLocal("TP", topologyCodec())

	// CML is Akashi's command-list protocol (FL feature "command_packets").
	// aolib models it canonically since 2.7.0 (CMLToServer/CMLToClient); the
	// outbound list keeps its own type and local codec here.
	packetutil.RegisterLocal("CML", cmlCodec())

}
