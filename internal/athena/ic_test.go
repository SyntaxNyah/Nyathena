package athena

import (
	"testing"

	aolib "github.com/AO-Underground/aolib/go/v2"
)

// msBodyWithShout builds a client -> server MS body whose only meaningful
// field is the shout_modifier at slot 10. The slot carries the raw wire text,
// exactly as aolib.NewPacket leaves it (wire escapes intact).
func msBodyWithShout(shoutModifier string) []string {
	body := make([]string, 27)
	body[0] = "1"
	body[1] = "-"
	body[2] = "beatrice aa"
	body[3] = "normal"
	body[4] = "hi"
	body[5] = "pro"
	body[6] = "1"
	body[7] = "0"
	body[8] = "0"
	body[9] = "0"
	body[10] = shoutModifier
	body[11] = "0"
	body[12] = "0"
	body[13] = "0"
	body[14] = "0"
	body[16] = "-1"
	body[17] = "0<and>0"
	return body
}

// TestMSCustomShoutSurvivesWireRoundTrip pins the custom-objection relay. The
// client escapes '&' as "<and>" on the wire, so the shout_modifier arrives as
// "4<and>blue truth.webp". The parser must decode before splitting on '&', or
// the modifier fails to parse and the shout is downgraded to a plain message
// (no bubble, no sound). The outgoing direction must re-escape to the same
// wire token so the receiving client decodes it back to "4&blue truth.webp".
func TestMSCustomShoutSurvivesWireRoundTrip(t *testing.T) {
	ms := ParseMSToServer(msBodyWithShout("4<and>blue truth.webp"))
	if ms.ShoutModifier != aolib.ShoutModifierCustom {
		t.Fatalf("ShoutModifier = %v, want custom", ms.ShoutModifier)
	}
	if ms.ShoutName != "blue truth.webp" {
		t.Fatalf("ShoutName = %q, want %q", ms.ShoutName, "blue truth.webp")
	}

	out := ms.ToClient()
	args := out.Args()
	if args[10] != "4&blue truth.webp" {
		t.Fatalf("outgoing shout_modifier = %q, want %q", args[10], "4&blue truth.webp")
	}
	wire := escapeOutgoing("MS", args)[10]
	if wire != "4<and>blue truth.webp" {
		t.Fatalf("wire shout_modifier = %q, want %q", wire, "4<and>blue truth.webp")
	}
}

// TestMSCustomShoutNameWithEscapedAmpersand pins that an objection name which
// itself contains '&' survives both directions without double-escaping.
func TestMSCustomShoutNameWithEscapedAmpersand(t *testing.T) {
	ms := ParseMSToServer(msBodyWithShout("4<and>salt<and>pepper.webp"))
	if ms.ShoutModifier != aolib.ShoutModifierCustom {
		t.Fatalf("ShoutModifier = %v, want custom", ms.ShoutModifier)
	}
	if ms.ShoutName != "salt&pepper.webp" {
		t.Fatalf("ShoutName = %q, want %q", ms.ShoutName, "salt&pepper.webp")
	}
	wire := escapeOutgoing("MS", ms.ToClient().Args())[10]
	if wire != "4<and>salt<and>pepper.webp" {
		t.Fatalf("wire shout_modifier = %q, want %q", wire, "4<and>salt<and>pepper.webp")
	}
}

// TestParseShoutPlainModifiers pins the numeric-only tokens: the four built-in
// shouts and "no shout" must keep decoding without a name.
func TestParseShoutPlainModifiers(t *testing.T) {
	cases := []struct {
		raw  string
		want aolib.ShoutModifier
	}{
		{"0", aolib.ShoutModifierNone},
		{"1", aolib.ShoutModifierHoldIt},
		{"2", aolib.ShoutModifierObjection},
		{"3", aolib.ShoutModifierTakeThat},
		{"4", aolib.ShoutModifierCustom},
	}
	for _, c := range cases {
		mod, name := parseShout(c.raw)
		if mod != c.want {
			t.Errorf("parseShout(%q) modifier = %v, want %v", c.raw, mod, c.want)
		}
		if name != "" {
			t.Errorf("parseShout(%q) name = %q, want empty", c.raw, name)
		}
	}
}
