package athena

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/MangosArentLiterature/Athena/internal/logger"
	"github.com/MangosArentLiterature/Athena/internal/packetutil"
)

// cmlArgument is one argument slot of a command form, matching the key names of
// Akashi's CommandRegistry::describeForm (and, for its optional keys, the
// Argument fields it inserts). Nyathena derives every argument from the registry
// usage string, so optional keys are omitted whenever they would be defaults.
type cmlArgument struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Description string   `json:"description"`
	Optional    bool     `json:"optional,omitempty"`
	Rest        bool     `json:"rest,omitempty"`
	Choices     []string `json:"choices,omitempty"`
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
// Nyathena registers CML through packetutil only because aolib does not model
// this Akashi extension yet; on the wire it is a normal `CML#…#%` packet, so
// any AO2 client (FantaCode or Nyathena's JSON transport) can read it.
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
	casinoOn, pebbleOn, accountsOn, voiceOn, hubOn, mudaeOn := commandModes()
	names := make([]string, 0, len(Commands))
	for name := range Commands {
		names = append(names, name)
	}
	sort.Strings(names)
	list := &CML{Commands: make([]string, 0, len(names))}
	for _, name := range names {
		cmd := Commands[name]
		if !commandModeAllowed(cmd, casinoOn, pebbleOn, accountsOn, voiceOn, hubOn, mudaeOn) {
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
		list.Commands = append(list.Commands, raw)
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
	return &cmlCommand{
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
	c.Send(list)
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
		c.Send(list)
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
// '[...]' is a choice separator, not a form separator). Within a form, each
// '<...>' group is a required argument, each '[...]' group an optional one,
// a trailing "..." marks the argument as repeatable, and a bare '-flag' word
// is a required argument. Everything else (area names, literal keywords like
// "global") is command vocabulary and stays in the usage line only.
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
	if line == "" {
		return nil, fmt.Errorf("usage string %q has no synopsis", usage)
	}
	alternatives, err := splitTopLevel(line, '|')
	if err != nil {
		return nil, err
	}
	forms := make([]cmlForm, 0, len(alternatives))
	for _, alt := range alternatives {
		alt = trimCommandPrefix(strings.TrimSpace(alt))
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

// scanArguments extracts the argument slots of one usage form.
func scanArguments(s string) ([]cmlArgument, error) {
	args := make([]cmlArgument, 0, 2)
	for i := 0; i < len(s); {
		switch {
		case s[i] == '<' || s[i] == '[':
			inner, next, rest, err := scanGroup(s, i)
			if err != nil {
				return nil, err
			}
			arg := cmlArgument{Optional: s[i] == '['}
			arg.Name, arg.Choices = argumentName(inner)
			arg.Rest = rest || strings.Contains(inner, "...")
			// Akashi's describe(): a choice advertises its values as
			// "one of these: …", and everything Nyathena derives from a usage
			// string is otherwise a text argument.
			if len(arg.Choices) > 0 {
				arg.Type = "choice"
				arg.Description = "one of these: " + strings.Join(arg.Choices, ", ")
			} else {
				arg.Type = "text"
				arg.Description = "a text"
			}
			args = append(args, arg)
			i = next
		case s[i] == '-' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t'):
			// A bare flag word (-u, -i, -g, ...) outside a bracket group.
			j := i
			for j < len(s) && s[j] != ' ' && s[j] != '\t' && s[j] != '<' && s[j] != '[' {
				j++
			}
			if j > i+1 { // a lone "-" is punctuation, not a flag
				args = append(args, cmlArgument{Name: s[i:j], Type: "text", Description: "a text"})
			}
			i = j
		default:
			i++
		}
	}
	return args, nil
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

// argumentName derives a placeholder name and, for pure choice lists like
// <true|false>, the advertised choices from one group's inner text.
func argumentName(inner string) (string, []string) {
	inner = strings.ReplaceAll(inner, "...", " ")
	inner = strings.TrimSpace(inner)
	if inner == "" {
		return "value", nil
	}
	// A pure choice list advertises its values instead of a placeholder.
	if !strings.ContainsAny(inner, " \t<>[]") && strings.Contains(inner, "|") {
		choices := strings.Split(inner, "|")
		for i := range choices {
			choices[i] = strings.TrimSpace(choices[i])
		}
		return strings.Join(choices, "|"), choices
	}
	// Otherwise the leading word is the placeholder; nested brackets and
	// alternations stay in the usage line.
	if words := strings.Fields(inner); len(words) > 0 {
		if name := strings.Trim(words[0], "<>[](),"); name != "" {
			return name, nil
		}
	}
	return "value", nil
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
