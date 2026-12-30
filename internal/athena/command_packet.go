package athena

import (
	"strings"

	aolib "github.com/AO-Underground/aolib/go/v2"
)

// commandPacketToCT turns a CMD packet into the CT line the same command would
// be, so both run through pktOOC and its checks (rate limits, lockdown, join
// captcha) alike.
//
// aolib decodes CMD on either wire (CMD#<ooc name>#<command>#<argument>...#%
// or its JSON envelope), so the fields arrive unescaped. The command has no
// slash, and the client splits its line at every single space and keeps empty
// parts, so joining the arguments with spaces gives back exactly what was
// typed.
func commandPacketToCT(cmd *aolib.CMD) (*aolib.CTToServer, bool) {
	if strings.TrimSpace(cmd.Command) == "" {
		return nil, false
	}
	line := "/" + strings.Join(append([]string{cmd.Command}, cmd.Arguments...), " ")
	return &aolib.CTToServer{Name: cmd.Name, Message: line}, true
}
