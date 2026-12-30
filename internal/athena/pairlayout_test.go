package athena

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MangosArentLiterature/Athena/internal/area"
)

// layoutWorld has Anna, Bob and Cleo in one area. Cleo has an old client.
type layoutWorld struct {
	area               *area.Area
	anna, bob, cleo    *Client
	annaC, bobC, cleoC *capturingConn
}

func newLayoutWorld(t *testing.T) *layoutWorld {
	t.Helper()
	newShieldTestWorld(t)
	config.MaxMsg = 256
	config.EnablePairGroups, config.PairFollow, config.PairWide, config.PairCommentary = true, true, true, false
	config.PairGroupSize, config.PairInvitationSeconds, config.PairCommentLength = 3, 60, 10
	before := charactersPtr.Load()
	names := []string{"Phoenix", "Edgeworth", "Maya"}
	charactersPtr.Store(&names)
	t.Cleanup(func() { charactersPtr.Store(before) })
	w := &layoutWorld{area: area.NewArea(area.AreaData{Name: "Pairs", Bg: "default"}, 50, 10, area.EviAny)}
	t.Cleanup(setupTestAreas([]*area.Area{w.area}))
	join := func(uid, char int, name string) (*Client, *capturingConn) {
		conn := &capturingConn{}
		c := NewClient(conn, "ip-"+name)
		c.sendCh = nil // written at once
		c.uid, c.area, c.oocName = uid, w.area, name
		c.SetCharID(char)
		clients.AddClient(c)
		clients.RegisterUID(c)
		return c, conn
	}
	w.anna, w.annaC = join(11, 0, "Anna")
	w.bob, w.bobC = join(12, 1, "Bob")
	w.cleo, w.cleoC = join(13, 2, "Cleo")
	w.anna.receive("PG#")
	w.bob.receive("PG#")
	return w
}

// packets returns what a client got since the last time that starts with prefix.
func packets(conn *capturingConn, prefix string) []string {
	var got []string
	for _, frame := range conn.snapshot() {
		// The player list is not of interest here.
		if strings.HasPrefix(frame, prefix) && !strings.HasPrefix(frame, "PU#") {
			got = append(got, frame)
		}
	}
	conn.mu.Lock()
	conn.written = nil
	conn.mu.Unlock()
	return got
}

func (w *layoutWorld) group(t *testing.T) {
	t.Helper()
	cmdGroupPair(w.anna, []string{"12", "13"}, "")
	cmdAccept(w.bob, nil, "")
	cmdAccept(w.cleo, nil, "")
	if g := w.anna.PairGroup(); g == nil || len(g.acceptedMembers()) != 3 {
		t.Fatal("no group of three")
	}
	packets(w.annaC, "")
	packets(w.bobC, "")
	packets(w.cleoC, "")
}

// line is an MS with an offset.
func line(text, character, charID, offset string) string {
	fields := strings.Split(chat(text, character, charID, "-1"), "#")
	fields[18] = offset
	return strings.Join(fields, "#")
}

func want(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestInvitationsToAPairGroup(t *testing.T) {
	w := newLayoutWorld(t)
	cmdGroupPair(w.anna, []string{"12"}, "")
	invitation := packets(w.bobC, "")
	if len(invitation) != 1 || !strings.HasPrefix(invitation[0], "PGI#11#") || !strings.HasSuffix(invitation[0], "#together#1#60##%") {
		t.Fatalf("Bob got %q", invitation)
	}
	want(t, packets(w.annaC, "PG#"), `PG#together#11#11##{"uid":11}#{"uid":12,"pending":true}#%`)
	cmdAccept(w.bob, nil, "")
	want(t, packets(w.bobC, "PG#"), `PG#together#11#11##{"uid":11}#{"uid":12}#%`)

	// Only the admin invites more, and an old client is asked in OOC.
	cmdGroupPair(w.bob, []string{"13"}, "")
	if w.cleo.PairGroup() != nil {
		t.Fatal("Bob is no admin")
	}
	cmdGroupPair(w.anna, []string{"13"}, "")
	if got := packets(w.cleoC, ""); len(got) != 1 || !strings.Contains(got[0], "/accept") {
		t.Fatalf("Cleo got %q", got)
	}
	cmdDeny(w.cleo, nil, "")

	cmdLeaveGroup(w.anna, nil, "")
	if w.bob.PairGroup() != nil {
		t.Fatal("Bob is in a group alone")
	}
	got := packets(w.bobC, "PG")
	want(t, got[len(got)-2:], "PG##-1#-1##%", "PGI#-1###0#0##%")
}

func TestAThirdPlayerAcceptsByAskingAnyMember(t *testing.T) {
	for name, answer := range map[string]func(w *layoutWorld){
		"the command":            func(w *layoutWorld) { cmdAccept(w.cleo, nil, "") },
		"the admin":              func(w *layoutWorld) { cmdPair(w.cleo, []string{"11"}, "") },
		"the other":              func(w *layoutWorld) { cmdPair(w.cleo, []string{"12"}, "") },
		"an old client, admin":   func(w *layoutWorld) { w.cleo.receive(picks("one", "Maya", "2", "0")) },
		"an old client, another": func(w *layoutWorld) { w.cleo.receive(picks("one", "Maya", "2", "1")) },
	} {
		t.Run(name, func(t *testing.T) {
			w := newLayoutWorld(t)
			cmdGroupPair(w.anna, []string{"12"}, "")
			cmdAccept(w.bob, nil, "")
			cmdGroupPair(w.anna, []string{"13"}, "")
			answer(w)
			if g := w.anna.PairGroup(); g == nil || len(g.acceptedMembers()) != 3 {
				t.Errorf("Cleo is not in the group: %q", packets(w.cleoC, "CT#"))
			}
		})
	}
}

func TestAnInvitationIsAnsweredBeforeInvitingOthers(t *testing.T) {
	w := newLayoutWorld(t)
	cmdGroupPair(w.anna, []string{"12"}, "")
	packets(w.bobC, "")
	cmdPair(w.bob, []string{"13"}, "")
	if got := packets(w.bobC, "CT#"); len(got) != 1 || !strings.Contains(got[0], "/deny") {
		t.Errorf("Bob got %q", got)
	}
	if w.cleo.PairGroup() != nil || len(w.anna.PairGroup().acceptedMembers()) != 1 {
		t.Error("Bob has invited or accepted")
	}
}

func TestPairGroupHasALimit(t *testing.T) {
	w := newLayoutWorld(t)
	config.PairGroupSize = 2
	cmdGroupPair(w.anna, []string{"12", "13"}, "")
	if w.anna.PairGroup() != nil {
		t.Fatal("the group is too large")
	}
}

func TestInvitationRunsOut(t *testing.T) {
	w := newLayoutWorld(t)
	config.PairInvitationSeconds = 1
	cmdGroupPair(w.anna, []string{"12"}, "")
	for deadline := time.Now().Add(5 * time.Second); w.bob.PairGroup() != nil || w.anna.PairGroup() != nil; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the invitation never ends, or Anna is in a group alone")
		}
	}
}

func TestOnlyTheAdminChangesThePairGroup(t *testing.T) {
	w := newLayoutWorld(t)
	w.group(t)
	cmdPairLayout(w.bob, []string{"wide"}, "")
	cmdPairFocus(w.bob, []string{"12"}, "")
	cmdPairOrder(w.bob, []string{"12", "front"}, "")
	cmdPairRemove(w.bob, []string{"13"}, "")
	want(t, packets(w.bobC, "PG#"))

	// What is turned off is not even named.
	cmdPairLayout(w.anna, []string{"commentary"}, "")
	if got := packets(w.annaC, ""); len(got) != 1 || strings.Contains(got[0], "commentary") {
		t.Errorf("Anna got %q", got)
	}
	want(t, pairFeatures(), "pair_groups", "pair_follow", "pair_wide")

	cmdPairLayout(w.anna, []string{"wide"}, "")
	cmdPairFocus(w.anna, []string{"13"}, "")
	cmdPairOrder(w.anna, []string{"12", "front"}, "")
	got := packets(w.bobC, "PG#")
	want(t, got[len(got)-1:], `PG#wide#11#13##{"uid":12}#{"uid":11}#{"uid":13}#%`)
	cmdLeaveGroup(w.anna, nil, "")
	want(t, packets(w.bobC, "PG#"), `PG#wide#12#13##{"uid":12}#{"uid":13}#%`)
}

func TestTheAdminNamesThePairGroup(t *testing.T) {
	w := newLayoutWorld(t)
	w.group(t)
	cmdPairName(w.bob, []string{"Defence"}, "")
	want(t, packets(w.bobC, "PG#"))
	cmdPairName(w.anna, []string{"The", "Defence"}, "")
	want(t, packets(w.bobC, "PG#"), `PG#together#11#11#The Defence#{"uid":11}#{"uid":12}#{"uid":13}#%`)
	cmdPairName(w.anna, []string{strings.Repeat("a", 41)}, "")
	want(t, packets(w.bobC, "PG#"))

	// An invited player reads it too.
	cmdPairRemove(w.anna, []string{"12"}, "")
	packets(w.bobC, "")
	cmdGroupPair(w.anna, []string{"12"}, "")
	if got := packets(w.bobC, "PGI"); len(got) != 1 || !strings.HasSuffix(got[0], "#60#The Defence#%") {
		t.Errorf("Bob got %q", got)
	}
	cmdAccept(w.bob, nil, "")
	packets(w.bobC, "")
	cmdPairName(w.anna, nil, "")
	want(t, packets(w.bobC, "PG#"), `PG#together#11#11##{"uid":11}#{"uid":13}#{"uid":12}#%`)
}

func TestAPairGroupIsNamedBeforeTheInvitation(t *testing.T) {
	w := newLayoutWorld(t)
	cmdPairName(w.anna, []string{"Defence"}, "")
	cmdPairName(w.cleo, []string{"Defence"}, "")
	cmdGroupPair(w.anna, []string{"12"}, "")
	if got := packets(w.bobC, "PGI"); len(got) != 1 || !strings.HasSuffix(got[0], "#60#Defence#%") {
		t.Errorf("Bob got %q", got)
	}
	cmdAccept(w.bob, nil, "")
	cmdLeaveGroup(w.bob, nil, "")
	packets(w.bobC, "")

	// The group of Cleo has the same name, and is another one.
	cmdGroupPair(w.cleo, []string{"12"}, "")
	cmdAccept(w.bob, nil, "")
	want(t, packets(w.bobC, "PG#"), `PG#together#13#13#Defence#{"uid":13}#{"uid":12}#%`)
	if w.anna.PairGroup() != nil || w.bob.PairGroup() != w.cleo.PairGroup() {
		t.Error("the groups are mixed up")
	}
	cmdLeaveGroup(w.cleo, nil, "")
	packets(w.bobC, "")

	// It was for that group only.
	cmdGroupPair(w.anna, []string{"12"}, "")
	if got := packets(w.bobC, "PGI"); len(got) == 0 || !strings.HasSuffix(got[len(got)-1], "#60##%") {
		t.Errorf("Bob got %q", got)
	}
}

func TestTheOthersSeeWhereAMemberStands(t *testing.T) {
	w := newLayoutWorld(t)
	w.anna.receive("PGP#20<and>-5#1#")
	if got := w.anna.PairInfo().nextOffset; got != "" {
		t.Errorf("alone, Anna moved to %q", got)
	}
	w.group(t)
	w.anna.receive("PGP#20<and>-500#1#")
	want(t, packets(w.bobC, "PG#"), `PG#together#11#11##{"uid":11,"x":20,"y":-100,"flip":true}#{"uid":12}#{"uid":13}#%`)
	w.anna.receive("PGP#20<and>-100#1#")
	// An empty PGP is the spec's defaults: offset 0&0, no flip.
	w.anna.receive("PGP#")
	want(t, packets(w.bobC, "PG#"), `PG#together#11#11##{"uid":11}#{"uid":12}#{"uid":13}#%`)
	// A slot that is no number reads as 0 too, which is where she already is.
	w.anna.receive("PGP#x#0#")
	want(t, packets(w.bobC, "PG#"))

	// On the stage she is where she last spoke.
	w.anna.receive(line("one", "Phoenix", "0", "30"))
	w.anna.receive("PGP#-40<and>0#1#")
	packets(w.cleoC, "")
	packets(w.bobC, "")
	w.bob.receive(line("two", "Edgeworth", "1", "0"))
	if got := packets(w.bobC, "PGS#"); len(got) != 1 || !strings.Contains(got[0], `"x":30,"y":0,"flip":false`) {
		t.Errorf("Bob got %q", got)
	}
	if got := packets(w.cleoC, "MS#"); len(got) != 1 || !strings.Contains(got[0], "#Phoenix#normal#0<and>0#30<and>0#") {
		t.Errorf("Cleo got %q", got)
	}
}

func TestMessageComesWithItsPairGroup(t *testing.T) {
	w := newLayoutWorld(t)
	w.group(t)
	w.bob.receive("MEX#")
	w.bob.receive("MEX#glow##")
	w.bob.receive(line("one", "Edgeworth", "1", "20<and>-5"))
	want(t, packets(w.annaC, "PG#"), `PG#together#11#11##{"uid":11}#{"uid":12,"x":20,"y":-5}#{"uid":13}#%`)
	got := slices.DeleteFunc(packets(w.bobC, ""), func(p string) bool { return strings.HasPrefix(p, "PG#") })
	if len(got) != 3 || got[0] != `PGS#together#11#12#{"uid":12}#%` || !strings.HasPrefix(got[1], "MEX#") || !strings.HasPrefix(got[2], "MS#") {
		t.Fatalf("Bob got %q", got)
	}
	packets(w.cleoC, "")
	w.anna.receive(line("two", "Phoenix", "0", "-30"))
	want(t, packets(w.bobC, "PGS"), `PGS#together#11#11#{"uid":11}#{"uid":12,"name":"Edgeworth","emote":"normal","pos":"def","x":20,"y":-5,"flip":false,"look":"glow"}#%`)

	// Cleo sees an ordinary pair.
	old := packets(w.cleoC, "")
	if len(old) != 1 || !strings.Contains(old[0], "#1#Edgeworth#normal#-30<and>0#20<and>-5#") {
		t.Fatalf("Cleo got %q", old)
	}
	// With the speaker in the middle the partner keeps the distance.
	cmdPairLayout(w.anna, []string{"follow"}, "")
	packets(w.cleoC, "")
	packets(w.bobC, "")
	w.anna.receive(line("three", "Phoenix", "0", "-30"))
	if old = packets(w.cleoC, ""); len(old) != 1 || !strings.Contains(old[0], "#1#Edgeworth#normal#0<and>0#50<and>-5#") {
		t.Errorf("Cleo got %q", old)
	}
	if now := packets(w.bobC, "MS#"); len(now) != 1 || !strings.Contains(now[0], "#-30<and>0#20<and>-5#") {
		t.Errorf("Bob got %q", now)
	}

	// Somebody at another position is not beside the speaker.
	w.bob.SetPos("pro")
	for _, layout := range []string{"together", "follow"} {
		cmdPairLayout(w.anna, []string{layout}, "")
		packets(w.cleoC, "")
		w.anna.receive(line("at "+layout, "Phoenix", "0", "-30"))
		if old = packets(w.cleoC, "MS#"); len(old) != 1 || strings.Contains(old[0], "Edgeworth") {
			t.Errorf("Cleo got %q", old)
		}
	}
	packets(w.bobC, "")

	// A new character looks different, which nobody knows yet.
	w.bob.SetCharID(1 + 2)
	w.anna.receive(line("four", "Phoenix", "0", "0"))
	want(t, packets(w.bobC, "PGS"), `PGS#follow#11#11#{"uid":11}#%`)
}

// picks is an MS of an old client that has a character as its partner.
func picks(text, character, charID, partner string) string {
	return chat(text, character, charID, partner)
}

func TestOldClientsInviteByCharacter(t *testing.T) {
	w := newLayoutWorld(t)
	w.cleo.receive(picks("one", "Maya", "2", "0"))
	want(t, packets(w.annaC, "PGI"), "PGI#13#Cleo#together#1#60##%")
	// The client repeats it with every message.
	w.cleo.receive(picks("two", "Maya", "2", "0"))
	want(t, packets(w.annaC, "PGI"))
	// Asking them back is a yes. What a new client says about characters does not count.
	cmdPair(w.anna, []string{"13"}, "")
	w.anna.receive(picks("three", "Phoenix", "0", "1"))
	packets(w.cleoC, "")
	w.anna.receive(picks("four", "Phoenix", "0", "2^1"))
	if got := packets(w.cleoC, "MS#"); len(got) != 1 || !strings.Contains(got[0], "#2^1#Maya#") {
		t.Errorf("Cleo got %q", got)
	}

	// Picking nobody ends it.
	w.cleo.receive(picks("five", "Maya", "2", "-1"))
	if w.anna.PairGroup() != nil || w.cleo.PairGroup() != nil {
		t.Error("the pair goes on")
	}

	// Who has picked them already does not have to answer.
	cmdGroupPair(w.anna, []string{"13"}, "")
	w.cleo.receive(picks("six", "Maya", "2", "0"))
	if g := w.anna.PairGroup(); g == nil || len(g.acceptedMembers()) != 2 {
		t.Error("no pair")
	}

	// Somebody else instead.
	packets(w.bobC, "")
	w.cleo.receive(picks("seven", "Maya", "2", "1"))
	want(t, packets(w.bobC, "PGI"), "PGI#13#Cleo#together#1#60##%")
	if w.anna.PairGroup() != nil {
		t.Error("the pair before goes on")
	}
}

func TestOldChoicesDoNoHarm(t *testing.T) {
	w := newLayoutWorld(t)
	w.cleo.receive(picks("one", "Maya", "2", "0"))
	cmdAccept(w.anna, nil, "")
	// After leaving they are asked again, although their client still names the partner.
	cmdLeaveGroup(w.cleo, nil, "")
	w.cleo.receive(picks("two", "Maya", "2", "0"))
	if w.cleo.PairGroup() != nil {
		t.Error("the choice was used again")
	}
	cmdGroupPair(w.anna, []string{"13"}, "")
	if g := w.anna.PairGroup(); g == nil || len(g.acceptedMembers()) != 1 {
		t.Error("nobody asked Cleo")
	}
	cmdAccept(w.cleo, nil, "")

	// A choice from before the group does not end it.
	w.cleo.SetPairWantedID(-1)
	w.cleo.receive(picks("three", "Maya", "2", "1"))
	if g := w.cleo.PairGroup(); g == nil || g != w.anna.PairGroup() {
		t.Error("the group is over")
	}
}

func TestWithoutPairGroupsCharactersArePaired(t *testing.T) {
	w := newLayoutWorld(t)
	config.EnablePairGroups = false
	w.cleo.receive(picks("one", "Maya", "2", "0"))
	w.anna.receive(picks("two", "Phoenix", "0", "2"))
	if got := packets(w.cleoC, "MS#"); len(got) != 2 || !strings.Contains(got[1], "#2#Maya#") {
		t.Errorf("Cleo got %q", got)
	}
	if w.anna.PairGroup() != nil {
		t.Error("there is a group")
	}
}

func TestCommentsAreShort(t *testing.T) {
	w := newLayoutWorld(t)
	config.PairCommentary = true
	w.group(t)
	cmdPairLayout(w.anna, []string{"commentary"}, "")
	w.anna.receive(line("as long as it has to be", "Phoenix", "0", "0"))
	packets(w.annaC, "")
	w.bob.receive(line("far too long for a comment", "Edgeworth", "1", "0"))
	want(t, packets(w.annaC, "MS#"))
	w.bob.receive(line("short", "Edgeworth", "1", "0"))
	if got := packets(w.annaC, "PGS#commentary#11#12#"); len(got) != 1 {
		t.Errorf("Anna got %q", got)
	}
}

func TestOnlyTheFocusIsCommentedOn(t *testing.T) {
	w := newLayoutWorld(t)
	config.PairCommentary = true
	cmdGroupPair(w.anna, []string{"12"}, "")
	cmdAccept(w.bob, nil, "")
	cmdPairLayout(w.anna, []string{"commentary"}, "")
	// scene says something, and checks who has the stage and who speaks.
	scene := func(c *Client, text, character, char, want string) {
		t.Helper()
		packets(w.annaC, "")
		c.receive(line(text, character, char, "0"))
		if got := packets(w.annaC, "PGS#"); len(got) != 1 || !strings.HasPrefix(got[0], want) {
			t.Errorf("%q: Anna got %q, want %q", text, got, want)
		}
	}
	// Nobody is on the stage yet.
	scene(w.bob, "one that is long", "Edgeworth", "1", "PGS#commentary#12#12#")
	scene(w.anna, "two", "Phoenix", "0", "PGS#commentary#11#11#")
	scene(w.bob, "three", "Edgeworth", "1", "PGS#commentary#11#12#")
	scene(w.bob, "four", "Edgeworth", "1", "PGS#commentary#11#12#")
	// Cleo is a stranger.
	w.cleo.receive(line("five", "Maya", "2", "0"))
	if got := packets(w.annaC, "MS#"); len(got) != 1 {
		t.Fatalf("Cleo was not heard: %q", got)
	}
	scene(w.bob, "six that is long", "Edgeworth", "1", "PGS#commentary#12#12#")
	scene(w.anna, "seven", "Phoenix", "0", "PGS#commentary#11#11#")
	scene(w.bob, "eight", "Edgeworth", "1", "PGS#commentary#11#12#")
}

func TestCommentsBeginWithTheLayout(t *testing.T) {
	w := newLayoutWorld(t)
	config.PairCommentary = true
	cmdGroupPair(w.anna, []string{"12"}, "")
	cmdAccept(w.bob, nil, "")
	said := 0
	scene := func(want string) {
		t.Helper()
		packets(w.annaC, "")
		said++ // nothing is said twice
		w.bob.receive(line(strconv.Itoa(said), "Edgeworth", "1", "0"))
		if got := packets(w.annaC, "PGS#"); len(got) != 1 || !strings.HasPrefix(got[0], want) {
			t.Errorf("Anna got %q, want %q", got, want)
		}
	}
	// Nobody has seen Anna yet.
	scene("PGS#together#11#12#")
	cmdPairLayout(w.anna, []string{"commentary"}, "")
	scene("PGS#commentary#12#12#")

	cmdPairLayout(w.anna, []string{"together"}, "")
	w.anna.receive(line("one", "Phoenix", "0", "0"))
	scene("PGS#together#11#12#")
	cmdPairLayout(w.anna, []string{"commentary"}, "")
	scene("PGS#commentary#11#12#")

	// A stranger keeps the stage.
	cmdPairLayout(w.anna, []string{"together"}, "")
	w.cleo.receive(line("two", "Maya", "2", "0"))
	cmdPairLayout(w.anna, []string{"commentary"}, "")
	scene("PGS#commentary#12#12#")
}

func TestLeavingTheAreaLeavesThePairGroup(t *testing.T) {
	w := newLayoutWorld(t)
	w.group(t)
	w.cleo.SetArea(area.NewArea(area.AreaData{Name: "Other"}, 50, 10, area.EviAny))
	leaveGroupOfArea(w.cleo)
	if w.cleo.PairGroup() != nil || w.bob.PairGroup() == nil {
		t.Error("only Cleo should have left")
	}
}

// Without the setting everything is as before.
func TestPairGroupsCanBeTurnedOff(t *testing.T) {
	w := newLayoutWorld(t)
	config.EnablePairGroups = false
	w.group(t)
	w.bob.receive(line("one", "Edgeworth", "1", "0"))
	want(t, packets(w.bobC, "PGS"))
	if len(pairFeatures()) != 0 {
		t.Error("announced although it is off")
	}
}
