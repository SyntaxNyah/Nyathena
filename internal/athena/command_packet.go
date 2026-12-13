package athena

import (
	"encoding/json"
	"strings"

	aolib "github.com/AO-Underground/aolib/go/v2"
)

// commandPacket is the JSON-transport form of CMD.
type commandPacket struct {
	Name      string   `json:"name"`
	Command   string   `json:"command"`
	Arguments []string `json:"arguments"`
}

// commandPacketToCT turns a CMD packet into the CT line the same command would
// be, so both run through pktOOC and its checks (rate limits, lockdown, join
// captcha) alike.
//
// The wire is CMD#<ooc name>#<command>#<argument>...#%. The command has no
// slash, and the client splits its line at every single space and keeps empty
// parts, so joining with spaces gives back exactly what was typed.
func commandPacketToCT(wire []byte) (*aolib.CTToServer, bool) {
	var p commandPacket
	if len(wire) > 0 && wire[0] == '{' {
		if json.Unmarshal(wire, &p) != nil {
			return nil, false
		}
	} else {
		pkt, err := aolib.NewPacket(strings.TrimSuffix(string(wire), "%"))
		if err != nil || len(pkt.Body) < 2 {
			return nil, false
		}
		p.Name, p.Command = decode(pkt.Body[0]), decode(pkt.Body[1])
		for _, argument := range pkt.Body[2:] {
			p.Arguments = append(p.Arguments, decode(argument))
		}
	}
	if strings.TrimSpace(p.Command) == "" {
		return nil, false
	}
	line := "/" + strings.Join(append([]string{p.Command}, p.Arguments...), " ")
	return &aolib.CTToServer{Name: p.Name, Message: line}, true
}
