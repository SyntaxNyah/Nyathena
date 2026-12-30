package athena

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/MangosArentLiterature/Athena/internal/logger"
	"github.com/MangosArentLiterature/Athena/internal/packetutil"
)

// cmlArgument is one argument slot of a command form, matching the key names of
// Akashi's CommandRegistry::describeForm (and, for its optional keys, the
// Argument fields it inserts). Nyathena derives every argument from the registry
// usage string, so optional keys are omitted whenever they would be defaults.
type cmlArgument struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description"`
	Optional    bool   `json:"optional,omitempty"`
	Rest        bool   `json:"rest,omitempty"`
	Secret      bool   `json:"secret,omitempty"`
	// Separator stands between the values of an argument that takes several.
	Separator string   `json:"separator,omitempty"`
	Choices   []string `json:"choices,omitempty"`
}

// cmlForm is one usage variant of a command ("description" is only emitted
// when a form carries its own explanation, matching Akashi's describeForm).
type cmlForm struct {
	Usage       string        `json:"usage"`
	Description string        `json:"description,omitempty"`
	Arguments   []cmlArgument `json:"arguments"`
}

// cmlCommand is one command entry. Aliases is always emitted (possibly empty)
// because Nyathena registers every alias as its own command, exactly like
// Akashi's registry does for its canonical name; clients can group entries by
// description if they want to.
type cmlCommand struct {
	Name        string    `json:"name"`
	Aliases     []string  `json:"aliases"`
	Description string    `json:"description"`
	Forms       []cmlForm `json:"forms"`
	cmlGroup
}

// cmlGroup is where a client shows a command. Icon is one of the pictures named
// in AsyncAO's docs/PROTOCOL.md, and Section is the heading above some groups.
type cmlGroup struct {
	Title   string `json:"group"`
	Icon    string `json:"icon"`
	Section string `json:"section"`
}

// cmlGroups are the categories of /help in their order, with the kinds of
// punishments in place of the one category. The maps lead to a place in it.
var cmlGroups, cmlCategoryPlaces, cmlPunishmentPlaces = listCMLGroups()

func listCMLGroups() (groups []cmlGroup, categories, punishments map[string]int) {
	categories, punishments = map[string]int{}, map[string]int{}
	for _, category := range helpCategoryList {
		group := cmlGroup{Title: category.title, Icon: category.icon, Section: category.section}
		if category.name == "punishment" {
			for _, kind := range punishmentHelpGroups {
				for _, name := range kind.cmds {
					punishments[name] = len(groups)
				}
				groups = append(groups, cmlGroup{Title: kind.title, Icon: kind.icon, Section: category.section})
			}
			group.Title = "Other punishments"
		}
		categories[category.name] = len(groups)
		groups = append(groups, group)
	}
	return groups, categories, punishments
}

// cmlGroupOf returns the group of a command and its place among the groups. A
// category that /help doesn't have comes from a custom command and goes last.
func cmlGroupOf(name string, cmd Command) (cmlGroup, int) {
	place, ok := cmlPunishmentPlaces[name]
	if !ok || cmd.category != "punishment" {
		place, ok = cmlCategoryPlaces[cmd.category]
	}
	if ok {
		return cmlGroups[place], place
	}
	first, size := utf8.DecodeRuneInString(cmd.category)
	title := string(unicode.ToUpper(first)) + cmd.category[size:]
	return cmlGroup{Title: title, Icon: "star", Section: "Custom commands"}, len(cmlGroups)
}

// cmlEntry is an encoded command, to be put in order.
type cmlEntry struct {
	place     int
	name, raw string
}

// CML is Akashi's command-list protocol packet (HEADER_CML, FL feature
// "command_packets"), ported 1:1 onto Nyathena. It is an ordinary AO2 packet,
// not a JSON-envelope extension like GP/PI/TP:
//
//   - A client asks for the list (and subscribes to its changes) by sending an
//     empty CML packet. Akashi's CommandListHandler ignores the contents; the
//     request itself is the subscription.
//   - The server answers with one CML whose fields are the commands the client
//     can use: each field is one compact JSON object, exactly as Akashi's
//     CommandListToClient carries them (QStringList commands → '#'-separated
//     fields on the FantaCode wire).
//   - The list is re-sent only when it actually changed (Akashi's
//     CommandListSender compares against the last sent list).
//
// aolib models CML canonically since 2.7.0 (CMLToServer/CMLToClient); the
// outbound list keeps its own type and local packetutil codec. On the wire it
// is a normal `CML#…#%` packet, so any AO2 client (FantaCode or Nyathena's
// JSON transport) can read it.
type CML struct {
	Commands []string `json:"commands"`
}

// Header returns the wire header "CML".
func (p *CML) Header() string { return "CML" }

// Args returns one field per command: the FantaCode wire form of
// CommandListToClient (ao2::CommandListToClient::write() -> Packet(HEADER_CML,
// commands)).
func (p *CML) Args() []string { return p.Commands }

// cmlCodec registers CML's outbound forms. The FantaCode form is the packet's
// fields verbatim (AO2 escaping is applied by the Send path, exactly like every
// other packet); the JSON form is Nyathena's JSON-transport mapping of the same
// packet.
func cmlCodec() packetutil.Codec {
	return packetutil.Codec{
		EncodeFanta: func(p any) ([]string, error) {
			return p.(*CML).Commands, nil
		},
		EncodeJSON: func(p any) ([]byte, error) {
			return json.Marshal(p.(*CML))
		},
	}
}

// buildCommandList describes every command the client may currently run. The
// permission filter is the same pair /help uses (clientCanUseCommand plus
// commandModeAllowed), so CML can never advertise a command that ParseCommand
// would refuse, or hide one it would accept.
func buildCommandList(c *Client) (*CML, error) {
	casinoOn, pebbleOn, accountsOn, hubOn, mudaeOn := commandModes()
	entries := make([]cmlEntry, 0, len(Commands))
	for name, cmd := range Commands {
		if !commandModeAllowed(cmd, casinoOn, pebbleOn, accountsOn, hubOn, mudaeOn) {
			continue
		}
		if !clientCanUseCommand(c, name, cmd) {
			continue
		}
		raw, ok := cmlDescriptions[name]
		if !ok {
			// A command registered after initCommands (or one whose usage
			// failed to pre-serialize) is described on demand so late
			// registrations still show up.
			var err error
			if raw, err = describeCommandJSON(name, cmd); err != nil {
				return nil, err
			}
		}
		_, place := cmlGroupOf(name, cmd)
		entries = append(entries, cmlEntry{place, name, raw})
	}
	if customCommandsEnabled() {
		custom, err := describeCustomCommands(c)
		if err != nil {
			return nil, err
		}
		entries = append(entries, custom...)
	}
	// Clients show the groups in the order in which they first come.
	slices.SortFunc(entries, func(a, b cmlEntry) int {
		return cmp.Or(cmp.Compare(a.place, b.place), strings.Compare(a.name, b.name))
	})
	list := &CML{Commands: make([]string, len(entries))}
	for i, entry := range entries {
		list.Commands[i] = entry.raw
	}
	return list, nil
}

// describeCustomCommands describes the console-authored commands the client may
// run, by the same checks as dispatchCustomCommand. Their usage is free text, so
// one that is no synopsis is sent as it is, without arguments.
func describeCustomCommands(c *Client) ([]cmlEntry, error) {
	var list []cmlEntry
	for name, custom := range getCustomCommands() {
		custom = custom.resolved()
		cmd := Command{usage: custom.Usage, desc: custom.Desc, reqPerms: custom.reqPermBits(), category: custom.Category}
		if _, builtIn := Commands[name]; builtIn ||
			!customAccountAllows(custom, c.Authenticated(), c.ModName()) || !clientCanUseCommand(c, custom.Name, cmd) {
			continue
		}
		group, place := cmlGroupOf(name, cmd)
		desc, err := describeCommand(name, cmd)
		if err != nil {
			desc = &cmlCommand{cmlGroup: group, Name: name, Aliases: []string{}, Description: cmd.desc,
				Forms: []cmlForm{{Usage: cmd.usage, Arguments: []cmlArgument{}}}}
		}
		raw, err := json.Marshal(desc)
		if err != nil {
			return nil, fmt.Errorf("cml: encode %q: %w", name, err)
		}
		list = append(list, cmlEntry{place, name, string(raw)})
	}
	return list, nil
}

// cmlDescriptions caches the compact JSON form of every registered command,
// keyed by name. It depends only on the registry, never on the requesting
// client, so it is rebuilt once per initCommands instead of re-marshalling
// hundreds of command objects on every area move. Registry mutation after
// startup is unsupported (see RegisterCommand); buildCommandList falls back to
// an on-demand description for any name missing here.
var cmlDescriptions map[string]string

// buildCMLDescriptions pre-serializes every registered command. Errors are
// skipped here on purpose — a malformed registry must not crash the server, and
// buildCommandList re-derives such a command and surfaces the error instead.
// The CML coverage test is what turns a malformed usage string into a CI
// failure.
func buildCMLDescriptions() {
	descs := make(map[string]string, len(Commands))
	for name, cmd := range Commands {
		raw, err := describeCommandJSON(name, cmd)
		if err != nil {
			continue
		}
		descs[name] = raw
	}
	cmlDescriptions = descs
}

// describeCommand builds one command entry from its registry definition.
func describeCommand(name string, cmd Command) (*cmlCommand, error) {
	forms, err := parseCommandUsage(name, cmd.usage)
	if err != nil {
		return nil, fmt.Errorf("cml: command %q: %w", name, err)
	}
	group, _ := cmlGroupOf(name, cmd)
	return &cmlCommand{
		cmlGroup:    group,
		Name:        name,
		Aliases:     []string{},
		Description: cmd.desc,
		Forms:       forms,
	}, nil
}

// describeCommandJSON is describeCommand plus the compact JSON encoding CML
// stores per command.
func describeCommandJSON(name string, cmd Command) (string, error) {
	desc, err := describeCommand(name, cmd)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(desc)
	if err != nil {
		return "", fmt.Errorf("cml: encode %q: %w", name, err)
	}
	return string(raw), nil
}

// sendCMLToClient answers one CML request: it sends the list unconditionally
// (Akashi's CommandListSender::sendTo) and records it for change detection.
// Only joined clients have a stable permission state to describe.
func sendCMLToClient(c *Client) {
	if c == nil || c.Uid() == -1 {
		return
	}
	list, err := buildCommandList(c)
	if err != nil {
		logger.LogErrorf("%v", err)
		return
	}
	c.cmlMu.Lock()
	c.cmlSent = list.Commands
	c.cmlMu.Unlock()
	c.sendCommandList(list)
}

// sendCommandList sends the list in the wire format the client asked in.
func (client *Client) sendCommandList(list *CML) {
	if !client.cmlFanta.Load() || !client.JSONMode() {
		client.Send(list)
		return
	}
	fields := append([]string{list.Header()}, escapeOutgoing(list.Header(), slices.Clone(list.Commands))...)
	client.sendBytes([]byte(strings.Join(fields, "#") + "#%"))
}

// resendCML re-sends the command list to one subscriber after a change that can
// affect it. Mirrors Akashi's CommandListSender::sendChanges: the list is
// rebuilt and only sent when it differs from the one the client already has.
func resendCML(c *Client) {
	if c == nil || !c.wantsCML.Load() || c.Uid() == -1 {
		return
	}
	list, err := buildCommandList(c)
	if err != nil {
		logger.LogErrorf("%v", err)
		return
	}
	c.cmlMu.Lock()
	changed := !slices.Equal(c.cmlSent, list.Commands)
	if changed {
		c.cmlSent = list.Commands
	}
	c.cmlMu.Unlock()
	if changed {
		c.sendCommandList(list)
	}
}

// resendCMLToAll re-sends the command list to every subscribed client after a
// server-wide change (console grants, hub topology).
func resendCMLToAll() {
	clients.ForEach(func(c *Client) {
		resendCML(c)
	})
}

// parseCommandUsage converts a registry usage string into CML forms.
//
// Only the first line is the synopsis; everything after the newline is
// player-facing help text and stays out of the packet. The synopsis is split
// on top-level '|' into one form per alternative (a '|' inside '<...>' or
// '[...]' separates choices, not forms). Within a form, each '<...>' group is a
// required argument, each '[...]' group an optional one, and any other word has
// to be typed as it is, which makes it a choice with one value. Options like
// '[-d duration]' stay in the usage line only: the arguments of a CML form go by
// their position, and options have none.
//
// Unbalanced brackets are returned as an error: a malformed synopsis is a
// registry typo, and the CML coverage test turns that error into a CI failure
// naming the command.
func parseCommandUsage(name, usage string) ([]cmlForm, error) {
	line := usage
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	line = strings.TrimSpace(line)
	// The registry convention prefixes the synopsis with "Usage:" (or the
	// rarer "Usage " without a colon); both are stripped.
	if len(line) >= 5 && strings.EqualFold(line[:5], "usage") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line[5:]), ":"))
	}
	// A remark behind the synopsis, like "   (alias of /gold)".
	for _, remark := range []string{"  (", "  —"} {
		line, _, _ = strings.Cut(line, remark)
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return nil, fmt.Errorf("usage string %q has no synopsis", usage)
	}
	alternatives, err := splitTopLevel(line, '|')
	if err != nil {
		return nil, err
	}
	forms := make([]cmlForm, 0, len(alternatives))
	options := ""
	for i, alt := range alternatives {
		alt = strings.TrimSpace(alt)
		ownLine := strings.HasPrefix(alt, "/")
		alt = trimCommandPrefix(alt)
		if i == 0 {
			options = leadingOptions(alt)
		} else if !ownLine && !strings.HasPrefix(alt, "[-") {
			// "[-d duration] global | <uid>": the options are for both.
			alt = options + alt
		}
		args, err := scanArguments(alt)
		if err != nil {
			return nil, err
		}
		form := cmlForm{Usage: "/" + name, Arguments: args}
		if alt != "" {
			form.Usage += " " + alt
		}
		forms = append(forms, form)
	}
	return forms, nil
}

// splitTopLevel splits s on sep wherever the bracket depth is zero.
func splitTopLevel(s string, sep byte) ([]string, error) {
	var parts []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '<', '[':
			depth++
		case '>', ']':
			depth--
			if depth < 0 {
				return nil, fmt.Errorf("unbalanced %q in usage %q", s[i], s)
			}
		case sep:
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	if depth != 0 {
		return nil, fmt.Errorf("unclosed bracket in usage %q", s)
	}
	parts = append(parts, s[start:])
	return parts, nil
}

// leadingOptions returns the option groups a form starts with, "[-d duration] ".
func leadingOptions(s string) string {
	end := 0
	for strings.HasPrefix(s[end:], "[-") {
		_, next, _, err := scanGroup(s, end)
		if err != nil {
			break
		}
		for next < len(s) && s[next] == ' ' {
			next++
		}
		end = next
	}
	return s[:end]
}

// scanArguments extracts the argument slots of one usage form.
func scanArguments(s string) ([]cmlArgument, error) {
	args := make([]cmlArgument, 0, 2)
	for i := 0; i < len(s); {
		switch s[i] {
		case ' ', '\t':
			i++
		case '<', '[':
			inner, next, rest, err := scanGroup(s, i)
			if err != nil {
				return nil, err
			}
			// "<uid1>,<uid2>..." is one word with commas in it.
			list := false
			for next+1 < len(s) && s[next] == ',' {
				list = true
				if s[next+1] != '<' && s[next+1] != '[' {
					next += len(s[next:]) - len(strings.TrimLeft(s[next:], ",."))
					break
				}
				if _, next, _, err = scanGroup(s, next+1); err != nil {
					return nil, err
				}
			}
			if !strings.HasPrefix(inner, "-") {
				found, err := groupArguments(inner, s[i] == '[')
				if err != nil {
					return nil, err
				}
				if last := &found[len(found)-1]; list {
					last.Name = strings.TrimRight(last.Name, "0123456789") + "s"
					last.Description += ", or several with commas between them"
					last.Separator = ","
				} else if rest {
					last.Rest = true
				}
				args = append(args, found...)
			}
			i = next
		default:
			end := i + strings.IndexAny(s[i:]+" ", " \t<[")
			args = append(args, fixedWord(s[i:end]))
			i = end
		}
	}
	// Only the last argument can take the rest of the line.
	for i := range args[:max(len(args)-1, 0)] {
		args[i].Rest = false
		if args[i].Separator == " " {
			args[i].Separator = ""
		}
	}
	return args, nil
}

// fixedWord is a word that is typed as it is, like "buy" in "/shop buy <item>".
func fixedWord(word string) cmlArgument {
	return cmlArgument{Name: word, Type: "choice", Description: "the word " + word, Choices: []string{word}}
}

// optionalWords are the words that stand alone in "[...]" and are typed as they
// are. Any other word there names a value, like "[reason]".
var optionalWords = []string{"backfire", "off", "status", "top"}

// groupArguments describes what is inside one "<...>" or "[...]" group.
func groupArguments(inner string, optional bool) ([]cmlArgument, error) {
	inner = strings.TrimSpace(inner)
	alternatives, err := splitTopLevel(inner, '|')
	if err != nil {
		return nil, err
	}
	var args []cmlArgument
	switch {
	case len(alternatives) > 1:
		args = []cmlArgument{oneOf(alternatives)}
	case optional && (strings.ContainsAny(inner, "<[") || slices.Contains(optionalWords, inner)):
		// "[top [n]]" or "[<uid> <front|back>]"
		if args, err = scanArguments(inner); err != nil {
			return nil, err
		}
	}
	if len(args) == 0 {
		args = []cmlArgument{valueArgument(strings.TrimSuffix(inner, "..."))}
		args[0].Rest = args[0].Rest || strings.HasSuffix(inner, "...")
		if strings.HasSuffix(inner, " ...") { // "[uid ...]", but not "<text...>"
			args[0].Separator = " "
			args[0].Description += ", or several with spaces between them"
		}
	}
	for i := range args {
		args[i].Optional = args[i].Optional || optional
	}
	return args, nil
}

// oneOf describes alternatives: a choice when each starts with a fixed word, and
// otherwise a value, because "<uid|all>" cannot list what may be typed.
func oneOf(alternatives []string) cmlArgument {
	var words []string
	value := cmlArgument{Type: "text"}
	isValue := false
	for _, alternative := range alternatives {
		fields := strings.Fields(alternative)
		if len(fields) == 0 || fields[0] == "..." {
			continue
		}
		first, _, isList := strings.Cut(fields[0], ",") // "uid1,uid2..."
		word := strings.Trim(first, "<>[].")
		if isList {
			value.Separator = ","
			word = strings.TrimRight(word, "0123456789") + "s"
		}
		if word == "" {
			word = fields[0]
		}
		kind, known := cmlValueKind(strings.Trim(first, "<>[]."))
		if known || strings.HasPrefix(fields[0], "<") {
			isValue = true
			if kind.Type == "person" {
				value.Type = kind.Type
			}
		}
		if !slices.Contains(words, word) {
			words = append(words, word)
		}
	}
	name := strings.Join(words, "|")
	if !isValue {
		return cmlArgument{Name: name, Type: "choice", Description: "one of these: " + strings.Join(words, ", "), Choices: words}
	}
	value.Name, value.Description = name, "one of these: "+strings.Join(words, ", ")
	return value
}

// valueArgument describes a placeholder by its name.
func valueArgument(name string) cmlArgument {
	if name = strings.TrimSpace(name); name == "" {
		name = "value"
	}
	arg, _ := cmlValueKind(name)
	arg.Name = name
	return arg
}

// cmlValueKind tells from a placeholder's name what is typed there. known is
// false for a name it has no entry for, which is then a text.
func cmlValueKind(name string) (kind cmlArgument, known bool) {
	name = strings.ToLower(strings.TrimRight(name, "0123456789"))
	switch name {
	case "uid", "master uid", "dog uid", "target uid":
		return cmlArgument{Type: "person", Description: "the UID of a player"}, true
	case "ipid":
		return cmlArgument{Type: "text", Description: "the IPID of a player"}, true
	case "duration":
		return cmlArgument{Type: "duration", Description: "a time span like 1h30m"}, true
	case "amount", "bet", "n", "page", "limit", "seconds", "minutes", "mines", "offset", "lines", "number",
		"area_id", "option_number", "ticket_cost", "secs":
		return cmlArgument{Type: "number", Description: "a whole number"}, true
	case "message", "reason", "description", "name", "question", "display name", "char name", "character name",
		"charname", "song", "doc", "note", "item", "answer", "character", "track", "char name or number",
		"question and options", "new name", "args":
		return cmlArgument{Type: "text", Description: "a text", Rest: true}, true
	case "type", "word", "letter", "passkey", "room", "target", "sfx-url":
		return cmlArgument{Type: "text", Description: "a text"}, true
	}
	if strings.Contains(name, "password") {
		return cmlArgument{Type: "text", Description: "a password", Secret: true}, true
	}
	return cmlArgument{Type: "text", Description: "a text"}, false
}

// scanGroup reads the bracket group opening at s[start] and returns its inner
// text, the index just past it (and past a trailing "..."), and whether that
// trailing ellipsis was present.
func scanGroup(s string, start int) (inner string, next int, rest bool, err error) {
	depth := 0
	for i := start; i < len(s); i++ {
		switch s[i] {
		case '<', '[':
			depth++
		case '>', ']':
			depth--
			if depth == 0 {
				next = i + 1
				if strings.HasPrefix(s[next:], "...") {
					rest = true
					next += 3
				}
				return s[start+1 : i], next, rest, nil
			}
		}
	}
	return "", 0, false, fmt.Errorf("unclosed %q in usage %q", s[start], s)
}

// trimCommandPrefix strips a leading "/name" from one usage alternative, so
// "/bar buy <drink>" and "menu" both reduce to their argument part.
func trimCommandPrefix(s string) string {
	if !strings.HasPrefix(s, "/") {
		return s
	}
	i := 1
	for i < len(s) {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			i++
			continue
		}
		break
	}
	if i == 1 { // a bare "/" is not a command prefix
		return s
	}
	return strings.TrimSpace(s[i:])
}
