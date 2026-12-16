package athena

import (
	"encoding/json"

	"github.com/MangosArentLiterature/Athena/internal/packetutil"
)

// TopologyHub is one hub in a TP snapshot. Rooms is root-first, matching
// Hub.AreaNames(). Entry is the exact collapsed FA entry so clients do not have
// to reconstruct the server's presentation suffix.
type TopologyHub struct {
	ID    int      `json:"id"`
	Name  string   `json:"name"`
	Entry string   `json:"entry"`
	Rooms []string `json:"rooms"`
}

// Topology is Nyathena's third JSON-only custom packet, after GP and PI. It is
// an authoritative area/hub snapshot:
//
//   - Areas: the full global area list, including rooms hidden in hubs.
//   - View: the collapsed root FA list the server would send to a client.
//   - Hubs: exact hub membership, so clients never have to infer room
//     boundaries from adjacent collapsed entries.
//
// TP is not part of the aolib/AO spec. It is registered locally through
// packetutil and only sent to JSON-mode clients; FantaCode AO2 clients keep
// their existing FA/FL behavior.
type Topology struct {
	Areas []string      `json:"areas"`
	View  []string      `json:"view"`
	Hubs  []TopologyHub `json:"hubs"`
}

// Header returns the wire header "TP".
func (p *Topology) Header() string { return "TP" }

// Args is unused: TP is JSON-only and never encoded as FantaCode.
func (p *Topology) Args() []string { return nil }

// topologyCodec registers TP's JSON-only outbound form.
func topologyCodec() packetutil.Codec {
	return packetutil.Codec{
		EncodeJSON: func(p any) ([]byte, error) {
			return json.Marshal(p.(*Topology))
		},
	}
}

// buildTopology snapshots the current area/hub topology.
func buildTopology() *Topology {
	areas := allAreaNames()
	t := &Topology{
		Areas: areas,
		View:  areas,
		Hubs:  []TopologyHub{},
	}
	if !hubViewEnabled() {
		return t
	}

	hubs := hubListSnapshot()
	t.View = buildAreaView(areaList(), hubs, areaViewKey{}).names
	for _, h := range hubs {
		if h == nil {
			continue
		}
		t.Hubs = append(t.Hubs, TopologyHub{
			ID:    h.ID(),
			Name:  h.Name(),
			Entry: hubExpandEntry(h),
			Rooms: h.AreaNames(),
		})
	}
	return t
}

// sendTopologyToClient sends the initial snapshot to a JSON client. Call before
// the join FA so the client has the master list before its first area view.
func sendTopologyToClient(c *Client) {
	if c == nil || c.Uid() == -1 || !c.JSONMode() {
		return
	}
	c.Send(buildTopology())
}

// broadcastTopology republishes the snapshot after a topology change. Only
// JSON clients receive it; FantaCode peers never see the custom header.
func broadcastTopology() {
	t := buildTopology()
	clients.ForEach(func(c *Client) {
		if c.Uid() == -1 || !c.JSONMode() {
			return
		}
		c.Send(t)
	})
}
