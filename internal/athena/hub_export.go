package athena

// Hub config export/import: one JSON document describes a hub's content — the
// hub's name, description, hidden-counts flag and music list, and every room's
// name, background, doc, description, motd, evidence mode and evidence.
//
// The same JSON travels three ways:
//   - HUB1.<base64url(JSON)> — a code string from /hub save (gzip-compressed
//     when that makes the code shorter).
//   - the JSON itself — printed by /hub save json and pasted into /hub import.
//   - a file — served by a temporary /hub-export/<token> download (/hub save
//     link), or hosted on a cdns.txt host and imported from its link.
//
// The server never writes a hub config to disk; a temporary download lives in
// memory only (hub_export_link.go) and deletes itself.

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strings"

	aolib "github.com/AO-Underground/aolib/go/v2"
	"github.com/MangosArentLiterature/Athena/internal/area"
)

const (
	// hubExportPrefix marks a hub config code.
	hubExportPrefix = "HUB1."
	// hubExportVersion is the only document version this server reads.
	hubExportVersion = 1
	// maxHubExportLen caps a config code. An inbound AO2 chat packet is capped
	// at 64 KiB, so a longer code could not be pasted into /hub import anyway.
	maxHubExportLen = 60 * 1024
	// maxHubExportJSON caps the decoded JSON of any import form (code, pasted
	// JSON, downloaded file) and the decompressed size of a gzip code, so a
	// hostile code cannot inflate without bound.
	maxHubExportJSON = 1 << 20
)

// hubExportEvidence is one evidence entry: the stored "name&description&image"
// record split into fields, so the JSON is readable and editable.
type hubExportEvidence struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Image       string `json:"image,omitempty"`
}

// hubExportRoom is one room's content in export form.
type hubExportRoom struct {
	Name        string              `json:"name"`
	Background  string              `json:"bg,omitempty"`
	Doc         string              `json:"doc,omitempty"`
	Description string              `json:"description,omitempty"`
	Motd        string              `json:"motd,omitempty"`
	EviMode     string              `json:"evi_mode,omitempty"`
	Evidence    []hubExportEvidence `json:"evidence,omitempty"`
}

// hubExport is the whole hub document behind every export route.
type hubExport struct {
	V            int             `json:"v"`
	Name         string          `json:"name,omitempty"`
	Description  string          `json:"description,omitempty"`
	HideCounts   bool            `json:"hide_counts,omitempty"`
	ReplaceMusic bool            `json:"replace_music,omitempty"`
	Music        []string        `json:"music,omitempty"`
	Rooms        []hubExportRoom `json:"rooms"`
}

// snapshotHubExport captures the whole hub in its export form.
func snapshotHubExport(h *Hub) hubExport {
	exp := hubExport{
		V:            hubExportVersion,
		Name:         h.Name(),
		Description:  h.Description(),
		HideCounts:   h.HideCounts(),
		ReplaceMusic: h.replaceMusicEnabled(),
		Music:        h.MusicEntries(),
	}
	for _, a := range h.Areas() {
		exp.Rooms = append(exp.Rooms, snapshotHubRoom(a))
	}
	return exp
}

// snapshotHubRoom captures one room's content in its export form.
func snapshotHubRoom(a *area.Area) hubExportRoom {
	r := hubExportRoom{
		Name:        a.Name(),
		Background:  a.Background(),
		Doc:         a.Doc(),
		Description: a.Description(),
		Motd:        a.Motd(),
		EviMode:     a.EvidenceMode().String(),
	}
	for _, entry := range a.Evidence() {
		name, description, image := splitAmpTriple(entry)
		r.Evidence = append(r.Evidence, hubExportEvidence{Name: name, Description: description, Image: image})
	}
	return r
}

// exportHubJSON renders the hub's export document as compact one-line JSON —
// the form temporary downloads serve and /hub import accepts pasted in OOC.
func exportHubJSON(h *Hub) ([]byte, error) {
	raw, err := json.Marshal(snapshotHubExport(h))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxHubExportJSON {
		return nil, hubExportSizeError(len(raw))
	}
	return raw, nil
}

// hubExportSizeError explains a config that exceeds maxHubExportJSON.
func hubExportSizeError(size int) error {
	return fmt.Errorf("this hub's config is too large to export (%d KiB, the limit is %d KiB) — reduce room docs, evidence or music entries",
		(size+1023)/1024, maxHubExportJSON/1024)
}

// exportHubCode serialises the hub to its HUB1 code: base64url of the JSON,
// gzip-compressed first when that makes the code shorter, so evidence-heavy
// hubs still fit one chat message.
func exportHubCode(h *Hub) (string, error) {
	raw, err := exportHubJSON(h)
	if err != nil {
		return "", err
	}
	code := hubExportPrefix + base64.RawURLEncoding.EncodeToString(raw)
	if compressed, ok := gzipHubJSON(raw); ok {
		if gz := hubExportPrefix + base64.RawURLEncoding.EncodeToString(compressed); len(gz) < len(code) {
			code = gz
		}
	}
	if len(code) > maxHubExportLen {
		return "", fmt.Errorf("this hub's config is too large to export as one code (%d KiB, the limit is %d KiB) — use /hub save link or /hub save json instead",
			(len(code)+1023)/1024, maxHubExportLen/1024)
	}
	return code, nil
}

// gzipHubJSON compresses raw for the code form; ok is false if gzip failed.
func gzipHubJSON(raw []byte) ([]byte, bool) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		return nil, false
	}
	if err := zw.Close(); err != nil {
		return nil, false
	}
	return buf.Bytes(), true
}

// errNotAHubConfig is the shared refusal for input that is neither a code, JSON
// nor a link.
var errNotAHubConfig = fmt.Errorf("that is not a hub config: paste a HUB1.… code, the JSON itself, or a link to the JSON file (see /hub import)")

// errDamagedHubCode is the shared refusal for a code that cannot be decoded.
var errDamagedHubCode = fmt.Errorf("the hub config code is damaged or incomplete")

// parseHubExport reads a hub config from a HUB1 code or from the JSON itself.
// Links are resolved by resolveHubImport, which can also fetch them.
func parseHubExport(input string) (*hubExport, error) {
	input = strings.TrimSpace(input)
	switch {
	case strings.HasPrefix(input, hubExportPrefix):
		return parseHubExportCode(input)
	case strings.HasPrefix(input, "{"):
		return decodeHubExportJSON([]byte(input), "that hub config JSON")
	}
	return nil, errNotAHubConfig
}

// parseHubExportCode decodes a HUB1.<base64url> code, plain or gzip.
func parseHubExportCode(code string) (*hubExport, error) {
	if len(code) > maxHubExportLen {
		return nil, fmt.Errorf("that hub config code is too large (%d KiB, the limit is %d KiB)",
			(len(code)+1023)/1024, maxHubExportLen/1024)
	}
	raw, err := base64.RawURLEncoding.DecodeString(code[len(hubExportPrefix):])
	if err != nil {
		return nil, errDamagedHubCode
	}
	// JSON always starts with '{', so a gzip magic number is unambiguous.
	if len(raw) >= 2 && raw[0] == 0x1f && raw[1] == 0x8b {
		zr, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return nil, errDamagedHubCode
		}
		defer zr.Close()
		raw, err = io.ReadAll(io.LimitReader(zr, maxHubExportJSON+1))
		if err != nil {
			return nil, errDamagedHubCode
		}
		if len(raw) > maxHubExportJSON {
			return nil, fmt.Errorf("that hub config code unpacks to more than the %d KiB limit", maxHubExportJSON/1024)
		}
	}
	return decodeHubExportJSON(raw, "the hub config code")
}

// decodeHubExportJSON validates the JSON document behind every import form.
// what names the source in error messages ("the hub config code", "that link", …).
func decodeHubExportJSON(raw []byte, what string) (*hubExport, error) {
	if len(raw) > maxHubExportJSON {
		return nil, fmt.Errorf("%s is too large (%d KiB, the limit is %d KiB)", what, (len(raw)+1023)/1024, maxHubExportJSON/1024)
	}
	var exp hubExport
	if err := json.Unmarshal(raw, &exp); err != nil {
		return nil, fmt.Errorf("%s is not valid hub config JSON (it is damaged or incomplete)", what)
	}
	if exp.V != hubExportVersion {
		if exp.V > hubExportVersion {
			return nil, fmt.Errorf("%s was made by a newer version of Nyathena (v%d, this server reads v%d)", what, exp.V, hubExportVersion)
		}
		return nil, fmt.Errorf("%s is missing its version (expected v: %d)", what, hubExportVersion)
	}
	if len(exp.Rooms) == 0 {
		return nil, fmt.Errorf("%s has no rooms", what)
	}
	return &exp, nil
}

// looksLikeHubLink reports whether arg is a URL or a bare host/path link such
// as cdn.discordapp.com/attachments/… (no spaces, and a dot in the host part).
func looksLikeHubLink(arg string) bool {
	if strings.HasPrefix(arg, "http://") || strings.HasPrefix(arg, "https://") {
		return true
	}
	if arg == "" || strings.ContainsAny(arg, " \t\r\n\"{}") {
		return false
	}
	host := arg
	if i := strings.IndexByte(host, '/'); i >= 0 {
		host = host[:i]
	}
	return strings.Contains(host, ".")
}

// normalizeHubLink adds https:// to a bare host/path link.
func normalizeHubLink(arg string) string {
	if strings.HasPrefix(arg, "http://") || strings.HasPrefix(arg, "https://") {
		return arg
	}
	return "https://" + arg
}

// hubLinkToken returns the download token when link points at a /hub-export/
// path. The token is the secret, so the host does not matter: a token that is
// not in this server's store is simply unknown.
func hubLinkToken(link string) (string, bool) {
	u, err := url.Parse(link)
	if err != nil || !strings.HasPrefix(u.Path, hubExportLinkPath) {
		return "", false
	}
	token := strings.TrimPrefix(u.Path, hubExportLinkPath)
	if token == "" || strings.Contains(token, "/") {
		return "", false
	}
	return token, true
}

// resolveHubImport turns the argument of /hub import into a hub config. It
// accepts a HUB1 code, the JSON itself, this server's temporary download link,
// or a link to the JSON file on a cdns.txt host. ownToken is the temporary
// download the config came from ("" otherwise); the caller deletes it once the
// import succeeds, so a failed import never consumes the download.
func resolveHubImport(arg string) (exp *hubExport, ownToken string, err error) {
	arg = strings.TrimSpace(arg)
	if strings.HasPrefix(arg, hubExportPrefix) || strings.HasPrefix(arg, "{") {
		exp, err = parseHubExport(arg)
		return exp, "", err
	}
	if !looksLikeHubLink(arg) {
		return nil, "", errNotAHubConfig
	}
	link := normalizeHubLink(arg)
	if token, ok := hubLinkToken(link); ok {
		download, found := peekHubExportLink(token)
		if !found {
			return nil, "", fmt.Errorf("that temporary hub download has expired or was already used — run /hub save link for a new one")
		}
		exp, err = decodeHubExportJSON(download.data, "that hub download")
		if err != nil {
			return nil, "", err
		}
		return exp, token, nil
	}
	raw, err := fetchHubExportJSON(link)
	if err != nil {
		return nil, "", err
	}
	exp, err = decodeHubExportJSON(raw, "that hub config link")
	if err != nil {
		return nil, "", err
	}
	return exp, "", nil
}

// safeImportBackground returns bg when /bg would accept it, else "" so an
// imported config can never install a background name /bg itself refuses.
func safeImportBackground(bg string) string {
	bg = strings.TrimSpace(bg)
	if bg == "" || backgroundNameProblem(bg) != "" {
		return ""
	}
	return bg
}

// parseImportEvidenceMode maps an exported evidence mode name onto the enum.
func parseImportEvidenceMode(s string) (area.EvidenceMode, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "any":
		return area.EviAny, true
	case "cms":
		return area.EviCMs, true
	case "mods":
		return area.EviMods, true
	}
	return 0, false
}

// applyHubRoomState writes an exported room's content onto a live room. Doc,
// description and motd are replaced (empty clears them, as the old loader did
// for doc/description). The background is only applied when it is a name /bg
// would accept. Evidence replaces the room's list and is broadcast so clients
// standing there see it.
func applyHubRoomState(a *area.Area, r hubExportRoom) {
	if a == nil {
		return
	}
	if bg := safeImportBackground(r.Background); bg != "" {
		a.SetBackground(bg)
	}
	a.SetDoc(r.Doc)
	a.SetDescription(r.Description)
	a.SetMotd(r.Motd)
	if mode, ok := parseImportEvidenceMode(r.EviMode); ok {
		a.SetEvidenceMode(mode)
	}
	evi := make([]string, 0, len(r.Evidence))
	for _, e := range r.Evidence {
		evi = append(evi, joinEvidenceEntry(e.Name, e.Description, e.Image))
	}
	a.SetEvidence(evi)
	broadcastToArea(a, &aolib.LE{Evidence: leEvidenceItems(evi)})
}

// applyHubExportMeta applies hub-level settings (name, description, music,
// hidden counts) from an exported config. Invalid names are ignored.
func applyHubExportMeta(h *Hub, exp *hubExport) {
	if name := strings.TrimSpace(exp.Name); name != "" && hubNameRejection(h, name) == "" {
		h.setName(name)
	}
	h.setDescription(exp.Description)
	h.setHideCounts(exp.HideCounts)
	limit := 200
	if config != nil && config.MusicMaxEntries > 0 {
		limit = config.MusicMaxEntries
	}
	music := make([]string, 0, len(exp.Music))
	for _, entry := range exp.Music {
		entry = strings.TrimSpace(entry)
		if entry == "" || len(music) >= limit {
			continue
		}
		if isMusicURL(entry) {
			if !isAllowedCDN(entry) {
				continue
			}
		} else {
			shadowed := false
			for _, a := range areaList() {
				if strings.EqualFold(a.Name(), entry) {
					shadowed = true
					break
				}
			}
			if shadowed {
				continue
			}
		}
		music = append(music, entry)
	}
	h.mu.Lock()
	h.music = music
	h.replaceMusic = exp.ReplaceMusic
	h.rebuildMusicViewLocked()
	h.mu.Unlock()
}

// applyHubExportRooms recreates missing rooms and applies every exported room's
// state to the matching room or root. Returns counts and skip messages.
func applyHubExportRooms(h *Hub, exp *hubExport) (created, updated int, skipped []string) {
	if len(exp.Rooms) == 0 {
		return
	}
	// The root is applied first so rooms created below inherit its settings.
	applyHubRoomState(h.Root(), exp.Rooms[0])
	for _, r := range exp.Rooms[1:] {
		name := strings.TrimSpace(r.Name)
		if name == "" {
			skipped = append(skipped, "(unnamed room)")
			continue
		}
		var target *area.Area
		for _, a := range h.Areas() {
			if strings.EqualFold(a.Name(), name) {
				target = a
				break
			}
		}
		if target == nil {
			a, errMsg := createHubSubArea(h, name)
			if errMsg != "" {
				skipped = append(skipped, name+": "+errMsg)
				continue
			}
			target = a
			created++
		} else {
			updated++
		}
		applyHubRoomState(target, r)
	}
	return
}
