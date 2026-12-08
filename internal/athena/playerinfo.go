package athena

import (
	"encoding/json"

	"github.com/MangosArentLiterature/Athena/internal/packetutil"
)

// PlayerInfo is Nyathena's second JSON-only custom packet, after GP. It
// carries one player's moderation identifiers to a recipient the server has
// verified holds BAN_INFO. Header "PI" is not part of the aolib spec; it is
// registered locally through packetutil, exactly like GP.
//
// JSON clients (LemmyAO and other aolib-ts peers) get this packet instead of
// the legacy raw PU type-4 IPID slot, which aolib only models up to type 3.
// FantaCode clients keep receiving PU type 4 so desktop AO2 mods are unchanged.
type PlayerInfo struct {
	UID  int    `json:"uid"`
	IPID string `json:"ipid"`
}

// Header returns the wire header "PI".
func (p *PlayerInfo) Header() string { return "PI" }

// Args is unused: PI is JSON-only and never encoded as FantaCode.
func (p *PlayerInfo) Args() []string { return nil }

// playerInfoCodec registers PI's JSON-only outbound form. There is no
// FantaCode form: the server sends PI only to JSON-mode recipients, so the
// EncodeFanta closure is intentionally left nil.
func playerInfoCodec() packetutil.Codec {
	return packetutil.Codec{
		EncodeJSON: func(p any) ([]byte, error) {
			return json.Marshal(p.(*PlayerInfo))
		},
	}
}
