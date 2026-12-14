package athena

import (
	"strings"
	"unicode/utf8"

	aolib "github.com/AO-Underground/aolib/go/v2"
	"github.com/MangosArentLiterature/Athena/internal/packetutil"
)

// MEX (FL feature "message_extras", also in Akashi) says how the character and
// the text of the next MS look. AsyncAO's docs/PROTOCOL.md describes it:
//
//	MEX#%                                       a client asks for them
//	MEX#<look>#<text effects>#%                 right before its MS
//	MEX#<look>#<text effects>#<partner's look>#% to clients, right before that MS
//
// It is always FantaCode, also on a connection that uses JSON, like CML. The
// server passes the values on without reading them.

// longestExtra is how many characters a value may have. A longer one is left out.
const longestExtra = 500

// messageExtras is what goes with one IC message.
type messageExtras struct {
	look, textEffects, partnerLook string
	// message and character are what the client sent (decoded), to notice when
	// the server showed something else.
	message, character string
}

// extrasWire returns the MEX for ms, nil when there is nothing to say.
func (ms *MSToClient) extrasWire() []byte {
	extras := ms.extras
	// The effects count the characters of the text, so they don't fit another one.
	// Spaces around the text are not counted.
	if strings.TrimSpace(decode(ms.Message)) != strings.TrimSpace(extras.message) {
		extras.textEffects = ""
	}
	// A look could tell who is hidden behind another character.
	if decode(ms.Character) != extras.character {
		extras.look, extras.partnerLook = "", ""
	}
	if extras.look == "" && extras.textEffects == "" && extras.partnerLook == "" {
		return nil
	}
	return []byte("MEX#" + encode(extras.look) + "#" + encode(extras.textEffects) + "#" + encode(extras.partnerLook) + "#%")
}

// receive handles one packet. A MEX only counts for the packet right after it.
func (client *Client) receive(rawPacket string) {
	client.sess.Receive([]byte(rawPacket))
	if !strings.HasPrefix(rawPacket, "MEX#") {
		client.nextExtras = messageExtras{}
	}
}

// pktMEX keeps the extras for the next message. An empty one asks to get those
// of other players.
func pktMEX(client *Client, p *aolib.Packet) {
	value := func(i int) string {
		text := decode(packetutil.GetStr(p.Body, i))
		if utf8.RuneCountInString(text) > longestExtra {
			return ""
		}
		return text
	}
	if strings.Join(p.Body, "") == "" {
		client.wantsExtras.Store(true)
		return
	}
	client.nextExtras = messageExtras{look: value(0), textEffects: value(1)}
}

// sendMessage sends an IC message with its extras in front. wire is the message
// as this client gets it. Both are queued under one lock, and so are messages
// without extras: otherwise another speaker's message could come in between and
// take the look.
func (client *Client) sendMessage(ms *MSToClient, wire []byte) {
	client.messageMu.Lock()
	defer client.messageMu.Unlock()
	if client.wantsExtras.Load() {
		if extras := ms.extrasWire(); extras != nil {
			client.sendBytes(extras)
		}
	}
	client.sendBytes(wire)
}
