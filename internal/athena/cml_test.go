package athena

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	aolib "github.com/AO-Underground/aolib/go/v2"

	"github.com/MangosArentLiterature/Athena/internal/packetutil"
	"github.com/MangosArentLiterature/Athena/internal/permissions"
	"github.com/MangosArentLiterature/Athena/internal/settings"
)

// cmlAllFeaturesConfig installs a config that turns every command-mode gate on,
// so buildCommandList's filter reduces to permissions alone.
func cmlAllFeaturesConfig(t *testing.T) {
	t.Helper()
	orig := config
	conf := settings.DefaultConfig()
	conf.EnableCasino = true
	conf.PebbleMode = true
	conf.EnableAccounts = true
	conf.EnableHub = true
	conf.MudaeConfig.Enabled = true
	config = conf
	t.Cleanup(func() { config = orig })
}

// cmlClientSeq gives every built client its own IPID: the per-IP limits (OOC
// timestamps, AUTH logins, connection counts) are keyed by it, so one test
// client must never spend the budget of another.
var cmlClientSeq atomic.Int64

func nextCmlIPID() string { return fmt.Sprintf("ip-cml-%d", cmlClientSeq.Add(1)) }

// cmlClient is a joined client with a live aolib session, so raw frames can be
// fed to it through receive like a connected player's. sendCh is nil so every
// reply lands on conn at once.
func cmlClient(conn *capturingConn) *Client {
	if conn == nil {
		conn = &capturingConn{}
	}
	c := NewClient(conn, nextCmlIPID())
	c.sendCh = nil // written at once
	c.uid, c.char = 1, -1
	return c
}

// cmlAllPermsClient is an all-permission client: every permission check
// short-circuits on HasPermission, so clientCanUseCommand never has to consult
// area or hub state.
func cmlAllPermsClient(conn *capturingConn) *Client {
	c := cmlClient(conn)
	c.perms = math.MaxUint64
	return c
}

// TestCMLCoversEveryRegisteredCommand is the CI gate for the command list: every
// registered command must be described exactly once, with a name, description,
// a parseable synopsis and argument metadata that round-trips through JSON.
// Adding a command to the registry without maintaining its usage string makes
// this test fail.
func TestCMLCoversEveryRegisteredCommand(t *testing.T) {
	initCommands()
	cmlAllFeaturesConfig(t)

	list, err := buildCommandList(cmlAllPermsClient(nil))
	if err != nil {
		t.Fatalf("buildCommandList: %v", err)
	}
	if len(list.Commands) != len(Commands) {
		t.Fatalf("CML describes %d commands, registry has %d", len(list.Commands), len(Commands))
	}

	seen := make(map[string]int, len(list.Commands))
	for _, entry := range list.Commands {
		var cmd cmlCommand
		if err := json.Unmarshal([]byte(entry), &cmd); err != nil {
			t.Fatalf("CML entry %q is not a JSON object: %v", entry, err)
		}
		seen[cmd.Name]++
		if cmd.Name == "" {
			t.Fatalf("CML entry %q has no name", entry)
		}
		if cmd.Description == "" {
			t.Errorf("command %q has no description", cmd.Name)
		}
		if cmd.Aliases == nil {
			t.Errorf("command %q encodes aliases as null, want an array", cmd.Name)
		}
		if len(cmd.Forms) == 0 {
			t.Errorf("command %q has no forms", cmd.Name)
			continue
		}
		for i, form := range cmd.Forms {
			want := "/" + cmd.Name
			if form.Usage != want && !strings.HasPrefix(form.Usage, want+" ") {
				t.Errorf("command %q form %d usage %q does not start with %q", cmd.Name, i, form.Usage, want)
			}
			if form.Arguments == nil {
				t.Errorf("command %q form %d encodes arguments as null, want an array", cmd.Name, i)
			}
			for _, arg := range form.Arguments {
				if arg.Name == "" {
					t.Errorf("command %q form %d has an unnamed argument", cmd.Name, i)
				}
				if arg.Type == "" {
					t.Errorf("command %q argument %q has no type", cmd.Name, arg.Name)
				}
				// Akashi's describeForm always inserts a description.
				if arg.Description == "" {
					t.Errorf("command %q argument %q has no description", cmd.Name, arg.Name)
				}
			}
		}
	}

	for name := range Commands {
		switch seen[name] {
		case 0:
			t.Errorf("command %q is registered but missing from CML", name)
		case 1:
			// expected
		default:
			t.Errorf("command %q appears %d times in CML", name, seen[name])
		}
	}
	for name := range seen {
		if _, ok := Commands[name]; !ok {
			t.Errorf("CML advertises %q, which is not in the registry", name)
		}
	}
}

// TestCMLUsageStringsParse reports every unparseable synopsis at once, instead
// of the single first failure buildCommandList would return.
func TestCMLUsageStringsParse(t *testing.T) {
	initCommands()
	for name, cmd := range Commands {
		forms, err := parseCommandUsage(name, cmd.usage)
		if err != nil {
			t.Errorf("command %q usage %q does not parse: %v", name, cmd.usage, err)
			continue
		}
		if len(forms) == 0 {
			t.Errorf("command %q usage %q produced no forms", name, cmd.usage)
		}
	}
}

func TestCMLParseCommandUsage(t *testing.T) {
	cases := []struct {
		name     string
		usage    string
		forms    int
		firstArg cmlArgument
	}{
		{
			name:     "no arguments",
			usage:    "Usage: /about",
			forms:    1,
			firstArg: cmlArgument{},
		},
		{
			name:     "required and optional",
			usage:    "Usage: /jail [-d duration] [-r reason] <uid> [area_id]",
			forms:    1,
			firstArg: cmlArgument{Name: "uid", Type: "person", Description: "the UID of a player"},
		},
		{
			name:  "choices",
			usage: "Usage: /allowcms <true|false>",
			forms: 1,
			firstArg: cmlArgument{
				Name: "true|false", Type: "choice",
				Description: "one of these: true, false",
				Choices:     []string{"true", "false"},
			},
		},
		{
			name:     "top-level alternatives",
			usage:    "Usage: /bar menu | /bar buy <drink>",
			forms:    2,
			firstArg: cmlArgument{Name: "menu", Type: "choice", Description: "the word menu", Choices: []string{"menu"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			forms, err := parseCommandUsage("x", tc.usage)
			if err != nil {
				t.Fatalf("parseCommandUsage(%q): %v", tc.usage, err)
			}
			if len(forms) != tc.forms {
				t.Fatalf("forms = %d, want %d (%+v)", len(forms), tc.forms, forms)
			}
			if tc.firstArg.Name == "" {
				if len(forms[0].Arguments) != 0 {
					t.Fatalf("arguments = %+v, want none", forms[0].Arguments)
				}
				return
			}
			if len(forms[0].Arguments) == 0 {
				t.Fatalf("form %+v has no arguments", forms[0])
			}
			got := forms[0].Arguments[0]
			if got.Name != tc.firstArg.Name || got.Type != tc.firstArg.Type || got.Description != tc.firstArg.Description {
				t.Errorf("first argument = %+v, want %+v", got, tc.firstArg)
			}
			if len(tc.firstArg.Choices) > 0 {
				if strings.Join(got.Choices, ",") != strings.Join(tc.firstArg.Choices, ",") {
					t.Errorf("choices = %v, want %v", got.Choices, tc.firstArg.Choices)
				}
			}
		})
	}
}

func TestCMLParseCommandUsageRejectsUnbalanced(t *testing.T) {
	for _, usage := range []string{
		"Usage: /x <a",
		"Usage: /x a>",
		"Usage: /x [a",
		"Usage:",
	} {
		if _, err := parseCommandUsage("x", usage); err == nil {
			t.Errorf("parseCommandUsage(%q) = nil error, want one", usage)
		}
	}
}

// TestCMLSyntax pins what a client is told about the arguments: each as
// name:type, then what separates several values, "..." when it takes the rest
// and "?" when it can be left out.
func TestCMLSyntax(t *testing.T) {
	initCommands()
	for name, want := range map[string][]string{
		"ban": {
			"/ban -u <uid1>,<uid2>... [-d duration] <reason> => -u:choice uids:person, reason:text...",
			"/ban -i <ipid1>,<ipid2>... [-d duration] <reason> => -i:choice ipids:text, reason:text...",
		},
		"uwu": {
			"/uwu [-d duration] [-r reason] [-h] global => global:choice",
			"/uwu [-d duration] [-r reason] [-h] <uid1>,<uid2>... => uids:person,",
		},
		"pm":       {"/pm <uid1>,<uid2>... <message> => uids:person, message:text..."},
		"login":    {"/login <username> <password> => username:text password:text"},
		"chips":    {"/chips [top [n]] => top:choice? n:number?", "/chips [area [n]] => area:choice? n:number?", "/chips [give <uid> <amount>] => give:choice? uid:person? amount:number?"},
		"crash":    {"/crash bet <amount> => bet:choice amount:number", "/crash cashout => cashout:choice"},
		"kickarea": {"/kickarea <uid1>,<uid2>... [reason] => uids:person, reason:text...?"},
		"cm":       {"/cm [uid1],[uid2]... => uids:person,?"},
		"leash":    {"/leash [-d duration] [-r reason] [-h] <master uid> <dog uid> [dog uid ...] => master uid:person dog uid:person dog uid:person ...?"},
		"spectate": {"/spectate =>", "/spectate <invite|uninvite> <uid1>,<uid2>... => invite|uninvite:choice uids:person,"},
		"stack":    {"/stack [-d duration] [-r reason] [-h] <punishment1> <punishment2>... <global|uid1,uid2...> => punishment1:text punishment2:text global|uids:person,"},
		"areakick": {"/areakick <uid1>,<uid2>... [reason] => uids:person, reason:text...?"},
		"dc":       {"/dc [<minutes> | off | status] => minutes|off|status:text?"},
	} {
		forms, err := parseCommandUsage(name, Commands[name].usage)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, form := range forms {
			line := form.Usage + " =>"
			for _, arg := range form.Arguments {
				line += " " + arg.Name + ":" + arg.Type + arg.Separator
				if arg.Rest {
					line += "..."
				}
				if arg.Optional {
					line += "?"
				}
			}
			got = append(got, line)
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("/%s:\n%s\nwant:\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
	forms, _ := parseCommandUsage("login", Commands["login"].usage)
	if !forms[0].Arguments[1].Secret {
		t.Error("the password of /login is not marked as secret")
	}
}

// TestCMLFormsHaveEnoughArguments: a form that shows fewer words than the
// command needs would lead players into "Not enough arguments".
func TestCMLFormsHaveEnoughArguments(t *testing.T) {
	initCommands()
	for name, cmd := range Commands {
		forms, err := parseCommandUsage(name, cmd.usage)
		if err != nil {
			t.Error(err)
			continue
		}
		for _, form := range forms {
			// One argument that takes the rest of the line can be several words.
			n := len(form.Arguments)
			if n < cmd.minArgs && (n == 0 || !form.Arguments[n-1].Rest) {
				t.Errorf("%q has %d arguments, but /%s needs %d", form.Usage, n, name, cmd.minArgs)
			}
		}
	}
}

// TestCMLHasCustomCommands: commands made in the console are on the list too.
func TestCMLHasCustomCommands(t *testing.T) {
	initCommands()
	cmlAllFeaturesConfig(t)
	config.EnableCustomCommands = true
	setCustomCommands(map[string]CustomCommand{"shoe": {Name: "shoe", Desc: "Throws a shoe.", Usage: "/shoe <uid>"}})
	t.Cleanup(func() { setCustomCommands(nil) })
	list, err := buildCommandList(cmlAllPermsClient(&capturingConn{}))
	if err != nil {
		t.Fatal(err)
	}
	if last := list.Commands[len(list.Commands)-1]; !strings.Contains(last, `"name":"shoe"`) || !strings.Contains(last, `"type":"person"`) {
		t.Errorf("the custom command is missing, the last one is %s", last)
	}
}

// TestCMLFantaWire pins the 1:1 Akashi wire: a client asks with an empty CML
// packet ("CML#%"), and the answer is an ordinary AO2 packet whose fields are
// the compact JSON command objects — never a JSON envelope.
func TestCMLFantaWire(t *testing.T) {
	initCommands()
	cmlAllFeaturesConfig(t)

	conn := &capturingConn{}
	c := cmlAllPermsClient(conn) // FantaCode client: jsonMode stays false
	c.receive("CML#%")
	if !c.WantsCML() {
		t.Fatal("client did not subscribe after sending an empty CML packet")
	}
	frames := conn.snapshot()
	if len(frames) != 1 {
		t.Fatalf("request produced %d frames, want one CML: %v", len(frames), frames)
	}
	frame := frames[0]
	if !strings.HasPrefix(frame, "CML#") || !strings.HasSuffix(frame, "#%") {
		t.Fatalf("frame = %q, want Akashi's CML#<json>...#%% shape", frame)
	}
	if strings.Contains(frame, "$header") {
		t.Errorf("frame = %q, want no JSON envelope header", frame)
	}
	body := strings.TrimSuffix(strings.TrimPrefix(frame, "CML#"), "#%")
	fields := strings.Split(body, "#")
	if len(fields) != len(Commands) {
		t.Fatalf("frame has %d command fields, want %d", len(fields), len(Commands))
	}
	for _, field := range fields {
		var cmd cmlCommand
		if err := json.Unmarshal([]byte(field), &cmd); err != nil {
			t.Fatalf("field %q is not a JSON command object: %v", field, err)
		}
	}
}

// TestCMLFantaEscaping mirrors Akashi's protocol round-trip test
// (CommandListToClient{.commands = {"{\"name\":\"50% & #\"}", "{}"}}): a field's
// content must survive AO2 escaping on the way out.
func TestCMLFantaEscaping(t *testing.T) {
	conn := &capturingConn{}
	c := &Client{conn: conn, uid: 1, char: -1}
	c.Send(&CML{Commands: []string{`{"name":"x & y # 50% $z"}`}})
	frames := conn.snapshot()
	if len(frames) != 1 {
		t.Fatalf("got %d frames, want one CML: %v", len(frames), frames)
	}
	want := `CML#{"name":"x <and> y <num> 50<percent> <dollar>z"}#%`
	if frames[0] != want {
		t.Fatalf("frame = %q, want %q", frames[0], want)
	}
}

// TestCMLJSONEncode pins Nyathena's JSON-transport mapping of the same packet.
func TestCMLJSONEncode(t *testing.T) {
	list := &CML{Commands: []string{`{"name":"about"}`, `{"name":"daily"}`}}
	raw, err := packetutil.Encode(list, aolib.WireJSON)
	if err != nil {
		t.Fatalf("Encode(CML): %v", err)
	}
	var got struct {
		Header   string   `json:"$header"`
		Commands []string `json:"commands"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal CML: %v (%s)", err, raw)
	}
	if got.Header != "CML" {
		t.Errorf("header = %q, want CML", got.Header)
	}
	if len(got.Commands) != 2 || got.Commands[0] != `{"name":"about"}` {
		t.Errorf("commands = %v, want the two compact JSON strings", got.Commands)
	}
}

// TestCMLRequestSubscribesAndDeduplicates covers the request half and Akashi's
// change detection: the list is re-sent only when it actually differs from the
// one the client already has.
func TestCMLRequestSubscribesAndDeduplicates(t *testing.T) {
	initCommands()
	cmlAllFeaturesConfig(t)
	origClients := clients
	clients = &ClientList{list: make(map[*Client]struct{}), uidIndex: make(map[int]*Client), ipidCounts: make(map[string]int)}
	t.Cleanup(func() { clients = origClients })

	conn := &capturingConn{}
	c := cmlClient(conn)
	c.area = makeTestArea("CML Lobby")
	c.jsonMode.Store(true)
	clients.AddClient(c)
	clients.RegisterUID(c)

	// Ask the way a JSON-transport client does.
	c.receive(`{"$header":"CML"}`)
	if !c.WantsCML() {
		t.Fatal("client did not subscribe after sending a CML request")
	}
	frames := conn.snapshot()
	if len(frames) != 1 {
		t.Fatalf("request produced %d frames, want one CML: %v", len(frames), frames)
	}
	var plainList struct {
		Header   string   `json:"$header"`
		Commands []string `json:"commands"`
	}
	if err := json.Unmarshal([]byte(frames[0]), &plainList); err != nil {
		t.Fatalf("first frame is not JSON: %q (%v)", frames[0], err)
	}
	if plainList.Header != "CML" || len(plainList.Commands) == 0 {
		t.Fatalf("first frame = header %q with %d commands, want a non-empty CML", plainList.Header, len(plainList.Commands))
	}
	playerCount := len(plainList.Commands)

	// Same permissions: the list is unchanged, so nothing is re-sent.
	c.SetPerms(0)
	if got := conn.snapshot(); len(got) != 1 {
		t.Fatalf("unchanged list was re-sent: %v", got)
	}

	// A real permission change alters the list and re-sends exactly once.
	c.SetPerms(math.MaxUint64)
	frames = conn.snapshot()
	if len(frames) != 2 {
		t.Fatalf("permission change produced %d frames, want two: %v", len(frames), frames)
	}
	var adminList struct {
		Commands []string `json:"commands"`
	}
	if err := json.Unmarshal([]byte(frames[1]), &adminList); err != nil {
		t.Fatalf("second frame is not JSON: %q (%v)", frames[1], err)
	}
	if len(adminList.Commands) <= playerCount {
		t.Errorf("admin list has %d commands, want more than the player's %d", len(adminList.Commands), playerCount)
	}

	// Still unchanged: no extra frame.
	c.SetPerms(math.MaxUint64)
	if got := conn.snapshot(); len(got) != 2 {
		t.Fatalf("unchanged list was re-sent again: %v", got)
	}

	// Other unknown JSON headers are still ignored.
	c.handleUnknownHeader("NOPE", []byte(`{"$header":"NOPE"}`))
	if got := conn.snapshot(); len(got) != 2 {
		t.Fatalf("unknown JSON header produced extra frames: %v", got)
	}
}

// TestCMLGoesToBothWires proves the packet is read by FantaCode clients (as an
// AO2 packet) and by JSON-transport clients (as its envelope mapping).
func TestCMLGoesToBothWires(t *testing.T) {
	initCommands()
	cmlAllFeaturesConfig(t)

	fantaConn := &capturingConn{}
	fanta := cmlAllPermsClient(fantaConn)
	fanta.receive("CML#%")
	fantaFrames := fantaConn.snapshot()
	if len(fantaFrames) != 1 || !strings.HasPrefix(fantaFrames[0], "CML#") || !strings.HasSuffix(fantaFrames[0], "#%") {
		t.Fatalf("FantaCode client got %v, want one CML#...#%% frame", fantaFrames)
	}

	jsonConn := &capturingConn{}
	jsonClient := cmlAllPermsClient(jsonConn)
	jsonClient.jsonMode.Store(true)
	jsonClient.receive(`{"$header":"CML"}`)
	jsonFrames := jsonConn.snapshot()
	if len(jsonFrames) != 1 || !strings.Contains(jsonFrames[0], `"$header":"CML"`) {
		t.Fatalf("JSON client got %v, want one CML envelope", jsonFrames)
	}

	// Unsubscribed clients are never re-sent the list.
	quietConn := &capturingConn{}
	quiet := cmlAllPermsClient(quietConn)
	quiet.jsonMode.Store(true)
	resendCML(quiet)
	if out := strings.Join(quietConn.snapshot(), ""); out != "" {
		t.Errorf("unsubscribed client received %q, want nothing", out)
	}
}

// TestCMLRequestIgnoredBeforeJoin mirrors Akashi registering the handler with
// permission::user: a CML request before the handshake finished does nothing.
func TestCMLRequestIgnoredBeforeJoin(t *testing.T) {
	initCommands()
	cmlAllFeaturesConfig(t)

	conn := &capturingConn{}
	c := NewClient(conn, nextCmlIPID())
	c.sendCh = nil // written at once
	c.receive("CML#%")
	if c.WantsCML() {
		t.Error("pre-join client subscribed to CML")
	}
	if got := conn.snapshot(); len(got) != 0 {
		t.Errorf("pre-join client received %v, want nothing", got)
	}
}

// TestCMLAnswersInTheFormOfTheRequest: AsyncAO talks JSON to this server, but
// asks for the list with "CML#%" and reads only that form.
func TestCMLAnswersInTheFormOfTheRequest(t *testing.T) {
	initCommands()
	cmlAllFeaturesConfig(t)
	for request, start := range map[string]string{"CML#%": "CML#{", `{"$header":"CML"}`: "{"} {
		conn := &capturingConn{}
		c := cmlAllPermsClient(conn)
		c.area = makeTestArea("CML Form")
		c.jsonMode.Store(true)
		c.receive(request)
		c.SetPerms(0)
		frames := conn.snapshot()
		if len(frames) != 2 {
			t.Fatalf("%s: %d frames, want the list and its change", request, len(frames))
		}
		for _, frame := range frames {
			if !strings.HasPrefix(frame, start) {
				t.Errorf("%s was answered with %.40s", request, frame)
			}
		}
	}
}

// TestCMLGroups: the groups come in the order of /help, each section in one
// piece, and a custom command with a category of its own comes last.
func TestCMLGroups(t *testing.T) {
	cmlAllFeaturesConfig(t)
	config.EnableCustomCommands = true
	initCommands()
	setCustomCommands(map[string]CustomCommand{
		"boop": {Name: "boop", Desc: "Boops.", Usage: "/boop", Category: "fun"},
		"cosy": {Name: "cosy", Desc: "Makes the area cosy.", Usage: "/cosy", Category: "area"},
	})
	t.Cleanup(func() { setCustomCommands(nil) })
	c := &Client{conn: &capturingConn{}, uid: 1}
	c.SetPerms(permissions.PermissionField["ADMIN"])
	list, err := buildCommandList(c)
	if err != nil {
		t.Fatal(err)
	}
	icons := strings.Fields("gear person chat dice page lock shield list disk globe picture scales note grid star heart folder home hammer gag")
	groupOf := map[string]string{}
	var groups, sections []string
	for _, raw := range list.Commands {
		var got cmlCommand
		if err := json.Unmarshal([]byte(raw), &got); err != nil {
			t.Fatal(err)
		}
		groupOf[got.Name] = got.Title
		if !slices.Contains(icons, got.Icon) {
			t.Errorf("/%s has the unknown icon %q", got.Name, got.Icon)
		}
		if len(groups) == 0 || groups[len(groups)-1] != got.Title {
			if slices.Contains(groups, got.Title) {
				t.Errorf("group %q comes twice", got.Title)
			}
			groups = append(groups, got.Title)
		}
		if len(sections) == 0 || sections[len(sections)-1] != got.Section {
			sections = append(sections, got.Section)
		}
	}
	if got := strings.Join(sections, ", "); got != "Courtroom, Games, Moderation, Punishments, Server, Custom commands" {
		t.Errorf("sections: %s", got)
	}
	for name, want := range map[string]string{"pm": "General", "bg": "Area", "cosy": "Area", "kick": "Moderation", "tsundere": "Dere archetypes", "boop": "Fun"} {
		if groupOf[name] != want {
			t.Errorf("/%s is in %q, want %q", name, groupOf[name], want)
		}
	}
	if slices.Contains(groups, "Other punishments") {
		t.Error("a punishment is missing in punishmentHelpGroups")
	}
}
