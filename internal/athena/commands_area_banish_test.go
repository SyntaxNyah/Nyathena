package athena

import (
	"strings"
	"testing"

	"github.com/MangosArentLiterature/Athena/internal/area"
	"github.com/MangosArentLiterature/Athena/internal/permissions"
)

// areaBanishTestSetup is the /areakick fixture plus a real CM in the courtroom
// and readable OOC names for assertions.
func areaBanishTestSetup(t *testing.T) (cm, target *Client, cmConn, targetConn *captureConn, lobby, courtroom *area.Area) {
	t.Helper()
	cm, target, cmConn, targetConn, lobby, courtroom = areaKickTestSetup(t)
	// areaKickTestSetup assigns the area field but never runs JoinArea, so
	// seed the area's player count explicitly for reset-sensitive code.
	courtroom.AddChar(-1)
	courtroom.AddChar(-1)
	courtroom.AddCM(cm.Uid())
	cm.SetOocName("CM")
	target.SetOocName("Target")
	return
}

func TestAreaBanishMovesAndBlocksReentry(t *testing.T) {
	cm, target, cmConn, targetConn, lobby, courtroom := areaBanishTestSetup(t)

	cmdAreaBanish(cm, []string{"2", "Blue", "Archive", "spam"}, "")

	if target.Area() != lobby {
		t.Fatal("target was not sent to the default area")
	}
	b, ok := courtroom.Banishment(target.Ipid())
	if !ok {
		t.Fatal("no IPID banishment recorded")
	}
	if b.TargetUID != 2 || b.Reason != "Blue Archive spam" {
		t.Fatalf("unexpected banishment record: %+v", b)
	}
	if out := targetConn.String(); !strings.Contains(out, "banished from Courtroom") || !strings.Contains(out, "/areaunbanish") {
		t.Fatalf("target should be told how the banishment ends; got %q", out)
	}
	if out := cmConn.String(); !strings.Contains(out, "Banished 1 clients") {
		t.Fatalf("issuer should get a banish summary; got %q", out)
	}

	// Re-entry is refused while the issuing CM is still in the area.
	if target.ChangeArea(courtroom) {
		t.Fatal("banished target re-entered while the issuer remained")
	}
	if target.Area() != lobby {
		t.Fatal("blocked re-entry moved the target anyway")
	}
	if out := targetConn.String(); !strings.Contains(out, "You are banished from Courtroom") {
		t.Fatalf("target should receive the banish message on re-entry; got %q", out)
	}

	// The banishment dies when the issuer leaves the area.
	if !cm.ChangeArea(lobby) {
		t.Fatal("issuer could not leave the area")
	}
	if _, ok := courtroom.Banishment(target.Ipid()); ok {
		t.Fatal("banishment survived the issuer leaving")
	}
	if !target.ChangeArea(courtroom) {
		t.Fatal("target was still blocked after the issuer left")
	}
}

func TestAreaUnbanishByUIDAllowsReentry(t *testing.T) {
	cm, target, _, targetConn, lobby, courtroom := areaBanishTestSetup(t)

	cmdAreaBanish(cm, []string{"2"}, "")
	if target.ChangeArea(courtroom) {
		t.Fatal("target re-entered before being unbanished")
	}

	cmdAreaUnbanish(cm, []string{"2"}, "")
	if _, ok := courtroom.Banishment(target.Ipid()); ok {
		t.Fatal("/areaunbanish did not remove the record")
	}
	if out := targetConn.String(); !strings.Contains(out, "no longer banished") {
		t.Fatalf("target should be notified about the lifted banishment; got %q", out)
	}
	if target.Area() != lobby {
		t.Fatal("target moved before re-entering")
	}
	if !target.ChangeArea(courtroom) {
		t.Fatal("target was still blocked after /areaunbanish")
	}
}

func TestAreaBanishFollowsIPIDAcrossReconnect(t *testing.T) {
	cm, target, _, _, lobby, courtroom := areaBanishTestSetup(t)

	cmdAreaBanish(cm, []string{"2"}, "")

	// Same person, new UID, same IPID.
	reconnected := &Client{conn: &captureConn{}, uid: 3, ipid: target.Ipid(), area: lobby, char: -1}
	lobby.AddChar(-1)
	clients.AddClient(reconnected)
	clients.RegisterUID(reconnected)

	if reconnected.ChangeArea(courtroom) {
		t.Fatal("new UID on the same IPID bypassed the banishment")
	}
	if reconnected.Area() != lobby {
		t.Fatal("blocked reconnect was moved anyway")
	}

	cmdAreaUnbanish(cm, []string{"3"}, "")
	if _, ok := courtroom.Banishment(target.Ipid()); ok {
		t.Fatal("unbanish by the new UID did not clear the IPID record")
	}
	if !reconnected.ChangeArea(courtroom) {
		t.Fatal("reconnected client was still blocked after unbanish")
	}
}

func TestAreaBanishSkipsAdministrators(t *testing.T) {
	cm, target, _, _, _, courtroom := areaBanishTestSetup(t)
	target.SetPerms(permissions.PermissionField["ADMIN"])

	cmdAreaBanish(cm, []string{"2"}, "")

	if target.Area() != courtroom {
		t.Fatal("administrator was moved by /areabanish")
	}
	if _, ok := courtroom.Banishment(target.Ipid()); ok {
		t.Fatal("administrator received a banishment record")
	}
}

func TestAreaBanishExpiresWhenIssuerLosesCM(t *testing.T) {
	cm, target, _, _, lobby, courtroom := areaBanishTestSetup(t)

	cmdAreaBanish(cm, []string{"2"}, "")
	courtroom.RemoveCM(cm.Uid()) // simulates /uncm; cm has no CM permission bit

	if !target.ChangeArea(courtroom) {
		t.Fatal("banishment stayed enforced after the issuer lost CM status")
	}
	if target.Area() == lobby {
		t.Fatal("target did not enter the area after the issuer lost CM status")
	}
}

func TestAreaUnbanishListsActiveBans(t *testing.T) {
	cm, _, cmConn, _, _, _ := areaBanishTestSetup(t)

	cmdAreaBanish(cm, []string{"2", "Blue", "Archive"}, "")
	cmdAreaUnbanish(cm, nil, "")

	out := cmConn.String()
	if !strings.Contains(out, "Active area banishments") || !strings.Contains(out, "Target") {
		t.Fatalf("listing should include the active banishment; got %q", out)
	}
}

func TestAreaBanishHelpVisibility(t *testing.T) {
	initCommands()
	for _, name := range []string{"areabanish", "areaunbanish"} {
		cmd, ok := Commands[name]
		if !ok {
			t.Fatalf("/%s is not registered", name)
		}
		if !cmd.publicHelp {
			t.Fatalf("/%s must be publicHelp so non-CMs can find it in /help", name)
		}
		if cmd.reqPerms != permissions.PermissionField["CM"] {
			t.Fatalf("/%s reqPerms = %v, want CM", name, cmd.reqPerms)
		}
		if cmd.category != "area" {
			t.Fatalf("/%s category = %q, want area", name, cmd.category)
		}
	}

	newTestClients(t)
	lobby := makeTestArea("Lobby")
	conn := &captureConn{}
	client := &Client{conn: conn, uid: 1, ipid: "ip-help", area: lobby, char: -1}
	clients.AddClient(client)
	clients.RegisterUID(client)

	ParseCommand(client, "help", []string{"areabanish"})
	if out := conn.String(); !strings.Contains(out, "Usage: /areabanish") {
		t.Fatalf("/help areabanish did not show usage; got %q", out)
	}

	ParseCommand(client, "help", []string{"area"})
	out := conn.String()
	if !strings.Contains(out, "/areabanish") || !strings.Contains(out, "/areaunbanish") {
		t.Fatalf("/help area did not list the banish commands; got %q", out)
	}
}
