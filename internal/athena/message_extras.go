package athena

import (
	"runtime/debug"
	"strings"
	"unicode/utf8"

	aolib "github.com/AO-Underground/aolib/go/v2"
	"github.com/MangosArentLiterature/Athena/internal/logger"
	"github.com/MangosArentLiterature/Athena/internal/packetutil"
)

// MEX (FL feature "message_extras", also in Akashi) says how the character and
// the text of the next MS look. AsyncAO's docs/PROTOCOL.md describes it:
//
//	MEX#%                                       a client asks for them
//	MEX#<look>#<text effects>#%                 right before its MS
//	MEX#<look>#<text effects>#<partner's look>#% to clients, right before that MS
//
// It is always FantaCode, also on a connection that uses JSON. The server passes
// the values on without reading them.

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

// receive feeds one inbound frame to the aolib session. A MEX only counts for
// the packet right after it.
//
// A CML request is answered in the form it came in (FantaCode CML#% or the
// {"$header":"CML"} envelope), and the typed CMLToServer the session decodes
// it to no longer carries that, so the request form is noted here first.
func (client *Client) receive(rawPacket string) {
	if isCMLRequest(rawPacket) {
		client.cmlFanta.Store(rawPacket[0] != '{')
	}
	client.decodeIntoSession(rawPacket)
	if !strings.HasPrefix(rawPacket, "MEX#") {
		client.nextExtras = messageExtras{}
	}
}

// decodeIntoSession hands one frame to the aolib session. The session is
// documented never to panic on inbound bytes, but aolib 2.7.0's generated
// ParseCMD slices past the body of a short CMD frame ("CMD#%", "CMD#name#%"),
// which would take the read loop's goroutine down with it. The panic is
// recovered and the frame dropped instead.
func (client *Client) decodeIntoSession(rawPacket string) {
	defer func() {
		if r := recover(); r != nil {
			preview := rawPacket
			if len(preview) > 120 {
				preview = preview[:120]
			}
			logger.LogErrorf("dropped %q frame from IPID:%v UID:%v — aolib decoder panic: %v\n%s",
				preview, client.Ipid(), client.Uid(), r, debug.Stack())
		}
	}()
	client.sess.Receive([]byte(rawPacket))
}

// isCMLRequest reports whether a raw inbound frame is a CML request, in either
// wire form (FantaCode CML#% or the JSON envelope). The substring test keeps
// the header parse off the JSON hot path for every other packet.
func isCMLRequest(rawPacket string) bool {
	if rawPacket == "CML" || strings.HasPrefix(rawPacket, "CML#") {
		return true
	}
	if !strings.HasPrefix(rawPacket, "{") || !strings.Contains(rawPacket, "CML") {
		return false
	}
	header, err := aolib.ReadHeader([]byte(rawPacket))
	return err == nil && header == "CML"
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

// sendMessage sends an IC message with its group and extras in front. wire is the message
// as this client gets it. Nothing may come between them: the extras would be
// dropped, or go with another speaker's message.
func (client *Client) sendMessage(ms *MSToClient, wire []byte) {
	var extras []byte
	if client.wantsExtras.Load() {
		extras = ms.extrasWire()
	}
	var packets [][]byte
	if ms.scene != nil && client.wantsGroups.Load() {
		packets = append(packets, ms.scene)
	}
	if extras != nil {
		packets = append(packets, extras)
	}
	packets = append(packets, client.wireFor(ms, wire))
	switch {
	case len(packets) == 1:
		client.sendBytes(packets[0])
	case client.sendCh == nil:
		for _, packet := range packets {
			client.write(string(packet))
		}
	case !client.closed.Load():
		client.enqueue(packets...)
	}
}
