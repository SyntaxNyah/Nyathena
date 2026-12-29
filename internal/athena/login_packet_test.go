package athena

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MangosArentLiterature/Athena/internal/db"
	"github.com/MangosArentLiterature/Athena/internal/permissions"
)

func TestLoginCredentials(t *testing.T) {
	for _, wire := range []string{
		"AUTH#Phoenix#50<percent> <and> <num>1#%",
		`{"$header":"AUTH","credentials":["Phoenix","50% & #1"]}`,
	} {
		username, password, ok := loginCredentials([]byte(wire))
		if !ok || username != "Phoenix" || password != "50% & #1" {
			t.Errorf("%s: got %q, %q, %v", wire, username, password, ok)
		}
	}
	for _, wire := range []string{"AUTH#%", "AUTH#only#%", "AUTH##x#%", "AUTH#x##%", "AUTH#a#b#c#%", `{"$header":"AUTH"}`, "{"} {
		if _, _, ok := loginCredentials([]byte(wire)); ok {
			t.Errorf("%s was read as a login", wire)
		}
	}
}

func TestAUTHLogsIn(t *testing.T) {
	initCommands()
	cmlAllFeaturesConfig(t)
	if methods := slices.DeleteFunc(serverFeatures(), func(name string) bool {
		return !strings.HasPrefix(name, "auth_") || name == "auth_packet"
	}); !slices.Equal(methods, []string{"auth_basic"}) {
		t.Fatalf("announced login methods: %q, want only auth_basic", methods)
	}
	previousPath := db.DBPath
	db.DBPath = filepath.Join(t.TempDir(), "login.db")
	if err := db.Open(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Close()
		db.DBPath = previousPath
	})
	for name, perms := range map[string]uint64{"edgeworth": permissions.PermissionField["ADMIN"], "larry": 0} {
		if err := db.CreateUser(name, []byte("secret"), perms); err != nil {
			t.Fatal(err)
		}
	}

	login := func(uid int, wire string) (*Client, string) {
		conn := &capturingConn{}
		c := cmlAllPermsClient(conn)
		c.SetUid(uid)
		c.handleUnknownHeader("AUTH", []byte(wire))
		return c, strings.Join(conn.snapshot(), "")
	}

	c, out := login(1, "AUTH#edgeworth#wrong#%")
	if c.Authenticated() || !strings.Contains(out, "AUTH#0#%") {
		t.Errorf("wrong password: logged in %v, got %q", c.Authenticated(), out)
	}
	clearLoginAttempts(c.Ipid())
	c, out = login(1, "AUTH#edgeworth#secret#%")
	if !c.Authenticated() || !strings.Contains(out, "AUTH#1#%") {
		t.Errorf("moderator: logged in %v, got %q", c.Authenticated(), out)
	}
	// AUTH#1 would show the tools of a moderator.
	c, out = login(1, "AUTH#larry#secret#%")
	if !c.Authenticated() || strings.Contains(out, "AUTH#") {
		t.Errorf("player: logged in %v, got %q", c.Authenticated(), out)
	}
	if c, out = login(-1, "AUTH#edgeworth#secret#%"); c.Authenticated() || out != "" {
		t.Errorf("before joining: logged in %v, got %q", c.Authenticated(), out)
	}
}
