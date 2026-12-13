package athena

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	aolib "github.com/AO-Underground/aolib/go/v2"

	"github.com/MangosArentLiterature/Athena/internal/packetutil"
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
	conf.EnableVoice = true
	conf.EnableHub = true
	conf.MudaeConfig.Enabled = true
	config = conf
	t.Cleanup(func() { config = orig })
}

// cmlAllPermsClient is an all-permission client: every permission check
// short-circuits on HasPermission, so clientCanUseCommand never has to consult
// area or hub state.
func cmlAllPermsClient(conn *capturingConn) *Client {
	c := &Client{uid: 1, char: -1, perms: math.MaxUint64}
	if conn != nil {
		c.conn = conn
	}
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
			usage:    "Usage: /jail <uid> [area_id] [-d duration] [-r reason]",
			forms:    1,
			firstArg: cmlArgument{Name: "uid", Type: "text", Description: "a text"},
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
			firstArg: cmlArgument{},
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

func TestCMLRestAndFlags(t *testing.T) {
	// The real /ban synopsis: two forms, each with flags and a repeatable uid
	// list. This is the shape most punishment commands share.
	forms, err := parseCommandUsage("ban", "Usage: /ban -u <uid1>,<uid2>... | -i <ipid1>,<ipid2>... [-d duration] <reason>")
	if err != nil {
		t.Fatalf("parseCommandUsage(ban): %v", err)
	}
	if len(forms) != 2 {
		t.Fatalf("forms = %d, want 2: %+v", len(forms), forms)
	}
	if forms[0].Usage != "/ban -u <uid1>,<uid2>..." {
		t.Errorf("form 0 usage = %q", forms[0].Usage)
	}
	args := forms[0].Arguments
	if len(args) != 3 || args[0].Name != "-u" || args[1].Name != "uid1" || args[2].Name != "uid2" {
		t.Fatalf("form 0 arguments = %+v, want -u, uid1, uid2", args)
	}
	if !args[2].Rest {
		t.Errorf("last uid argument should be repeatable: %+v", args[2])
	}
	if args[0].Optional {
		t.Errorf("a top-level flag is required in its own form: %+v", args[0])
	}
	args = forms[1].Arguments
	if len(args) == 0 || args[len(args)-1].Name != "reason" || args[len(args)-1].Optional {
		t.Errorf("form 1 arguments = %+v, want a required reason last", args)
	}
	foundOptionalDuration := false
	for _, arg := range args {
		if arg.Name == "-d" && arg.Optional {
			foundOptionalDuration = true
		}
	}
	if !foundOptionalDuration {
		t.Errorf("form 1 arguments = %+v, want optional -d", args)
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
	c.handleUnknownHeader("CML", []byte("CML#%"))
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
	c := &Client{conn: conn, uid: 1, char: -1}
	c.area = makeTestArea("CML Lobby")
	c.jsonMode.Store(true)
	clients.AddClient(c)
	clients.RegisterUID(c)

	// Ask the way a JSON-transport client does.
	c.handleUnknownHeader("CML", []byte(`{"$header":"CML"}`))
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
	fanta.handleUnknownHeader("CML", []byte("CML#%"))
	fantaFrames := fantaConn.snapshot()
	if len(fantaFrames) != 1 || !strings.HasPrefix(fantaFrames[0], "CML#") || !strings.HasSuffix(fantaFrames[0], "#%") {
		t.Fatalf("FantaCode client got %v, want one CML#...#%% frame", fantaFrames)
	}

	jsonConn := &capturingConn{}
	jsonClient := cmlAllPermsClient(jsonConn)
	jsonClient.jsonMode.Store(true)
	jsonClient.handleUnknownHeader("CML", []byte(`{"$header":"CML"}`))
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
	c := &Client{conn: conn, uid: -1, char: -1}
	c.handleUnknownHeader("CML", []byte("CML#%"))
	if c.WantsCML() {
		t.Error("pre-join client subscribed to CML")
	}
	if got := conn.snapshot(); len(got) != 0 {
		t.Errorf("pre-join client received %v, want nothing", got)
	}
}
