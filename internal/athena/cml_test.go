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
			firstArg: cmlArgument{Name: "uid", Type: "text"},
		},
		{
			name:     "choices",
			usage:    "Usage: /allowcms <true|false>",
			forms:    1,
			firstArg: cmlArgument{Name: "true|false", Type: "text", Choices: []string{"true", "false"}},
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
			if got.Name != tc.firstArg.Name || got.Type != tc.firstArg.Type {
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

func TestCMLJSONOnlyEncode(t *testing.T) {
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

// TestCMLRequestSubscribes covers the inbound half: an empty JSON CML frame
// subscribes the client and answers with a list, and later changes re-send it
// only to subscribers.
func TestCMLRequestSubscribes(t *testing.T) {
	initCommands()
	cmlAllFeaturesConfig(t)
	origClients := clients
	clients = &ClientList{list: make(map[*Client]struct{}), uidIndex: make(map[int]*Client), ipidCounts: make(map[string]int)}
	t.Cleanup(func() { clients = origClients })

	conn := &capturingConn{}
	c := cmlAllPermsClient(conn)
	c.jsonMode.Store(true)
	clients.AddClient(c)
	clients.RegisterUID(c)

	c.handleUnknownHeader("CML", []byte(`{"$header":"CML"}`))
	if !c.WantsCML() {
		t.Fatal("client did not subscribe after sending a CML request")
	}
	frames := conn.snapshot()
	if len(frames) != 1 {
		t.Fatalf("request produced %d frames, want one CML: %v", len(frames), frames)
	}
	var first struct {
		Header   string   `json:"$header"`
		Commands []string `json:"commands"`
	}
	if err := json.Unmarshal([]byte(frames[0]), &first); err != nil {
		t.Fatalf("first frame is not JSON: %q (%v)", frames[0], err)
	}
	if first.Header != "CML" || len(first.Commands) != len(Commands) {
		t.Fatalf("first frame = header %q, %d commands; want CML with %d", first.Header, len(first.Commands), len(Commands))
	}

	// A permission change re-sends the list to the subscriber.
	c.SetPerms(math.MaxUint64)
	if got := conn.snapshot(); len(got) != 2 {
		t.Fatalf("SetPerms produced %d frames, want a second CML: %v", len(got), got)
	}

	// Requests for other unknown JSON headers are ignored, not answered.
	c.handleUnknownHeader("NOPE", []byte(`{"$header":"NOPE"}`))
	if got := conn.snapshot(); len(got) != 2 {
		t.Fatalf("unknown JSON header produced extra frames: %v", got)
	}
}

// TestCMLOnlyGoesToJSONClients proves a FantaCode client never receives the
// custom header even when it somehow carries the subscription flag.
func TestCMLOnlyGoesToJSONClients(t *testing.T) {
	initCommands()
	cmlAllFeaturesConfig(t)

	fantaConn := &capturingConn{}
	fanta := cmlAllPermsClient(fantaConn)
	fanta.wantsCML.Store(true)
	resendCML(fanta)
	if out := strings.Join(fantaConn.snapshot(), ""); out != "" {
		t.Errorf("FantaCode client received %q, want nothing", out)
	}

	jsonConn := &capturingConn{}
	jsonClient := cmlAllPermsClient(jsonConn)
	jsonClient.jsonMode.Store(true)
	jsonClient.wantsCML.Store(true)
	resendCML(jsonClient)
	frames := jsonConn.snapshot()
	if len(frames) != 1 {
		t.Fatalf("JSON client got %d frames, want one CML: %v", len(frames), frames)
	}
	if !strings.Contains(frames[0], `"$header":"CML"`) {
		t.Errorf("JSON client frame = %q, want a CML header", frames[0])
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
