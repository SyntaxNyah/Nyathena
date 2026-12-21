package athena

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MangosArentLiterature/Athena/internal/area"
	"github.com/MangosArentLiterature/Athena/internal/settings"
)

// resetHubExportLinks empties the temporary-download store, its limiter and
// its clock. Tests that touch the store call this on entry and cleanup.
func resetHubExportLinks() {
	hubExportLinks.mu.Lock()
	hubExportLinks.links = make(map[string]hubExportLink)
	hubExportLinks.created = nil
	hubExportLinks.now = time.Now
	hubExportLinks.mu.Unlock()
}

// extractHubExportLink pulls the first <base>/hub-export/<token> link out of a
// captured packet stream.
func extractHubExportLink(t *testing.T, raw, base string) string {
	t.Helper()
	i := strings.Index(raw, base+hubExportLinkPath)
	if i < 0 {
		t.Fatalf("no temporary link in %q", raw)
	}
	rest := raw[i:]
	if end := strings.IndexAny(rest, "#%\r\n"); end >= 0 {
		rest = rest[:end]
	}
	return rest
}

// hubExportLinkSetup builds a hub with a public export base URL and a frozen
// clock for the temporary-download store.
func hubExportLinkSetup(t *testing.T) (gm *Client, gmConn *captureConn, lobby *area.Area, h *Hub, now *time.Time) {
	t.Helper()
	gm, _, gmConn, _, lobby, root, _ := hubTestSetup(t)
	resetHubExportLinks()
	t.Cleanup(resetHubExportLinks)
	config.HubExportBaseURL = "https://hub.example"
	frozen := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	hubExportLinks.now = func() time.Time { return frozen }
	cmdGM(gm, nil, "")
	return gm, gmConn, lobby, hubForArea(root), &frozen
}

// The server-wide limiter allows 3 links a minute by default, no matter who
// asks, and lets the next one through once the window has passed.
func TestHubExportLinkGlobalRateLimit(t *testing.T) {
	_, _, _, h, now := hubExportLinkSetup(t)

	var links []string
	for i := 0; i < 3; i++ {
		link, _, err := createHubExportLink(h)
		if err != nil {
			t.Fatalf("link %d: %v", i, err)
		}
		if !strings.HasPrefix(link, "https://hub.example"+hubExportLinkPath) {
			t.Fatalf("link %d = %q", i, link)
		}
		links = append(links, link)
	}
	if _, _, err := createHubExportLink(h); err == nil {
		t.Fatal("a 4th link inside the same minute was allowed")
	} else if !strings.Contains(err.Error(), "try again") {
		t.Fatalf("rate limit error = %v", err)
	}
	if len(links) != 3 {
		t.Fatalf("created %d links, want 3", len(links))
	}

	*now = now.Add(61 * time.Second)
	if _, _, err := createHubExportLink(h); err != nil {
		t.Fatalf("link after the window: %v", err)
	}
}

// A download is deleted the moment it is fetched; HEAD leaves it in place.
func TestHubExportLinkDownloadIsOneShot(t *testing.T) {
	_, _, _, h, _ := hubExportLinkSetup(t)
	h.setDescription("download me")

	link, _, err := createHubExportLink(h)
	if err != nil {
		t.Fatalf("createHubExportLink: %v", err)
	}
	token := link[strings.LastIndex(link, "/")+1:]

	mux := http.NewServeMux()
	registerHubExportRoute(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, hubExportLinkPath+token, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("HEAD status = %d", rec.Code)
	}
	if _, ok := peekHubExportLink(token); !ok {
		t.Fatal("HEAD consumed the download")
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, hubExportLinkPath+token, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type = %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment;") || !strings.HasSuffix(cd, `.json"`) {
		t.Fatalf("Content-Disposition = %q", cd)
	}
	var exp hubExport
	if err := json.Unmarshal(rec.Body.Bytes(), &exp); err != nil {
		t.Fatalf("downloaded body is not hub JSON: %v", err)
	}
	if exp.Name != h.Name() || exp.Description != "download me" || len(exp.Rooms) == 0 {
		t.Fatalf("downloaded hub JSON misread: %+v", exp)
	}
	if _, ok := peekHubExportLink(token); ok {
		t.Fatal("download was not deleted after the GET")
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, hubExportLinkPath+token, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("second GET status = %d, want 404", rec.Code)
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, hubExportLinkPath+token, nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d, want 405", rec.Code)
	}
}

// An unused download disappears when its TTL passes (300 s by default).
func TestHubExportLinkExpiresAfterTTL(t *testing.T) {
	_, _, _, h, now := hubExportLinkSetup(t)
	link, _, err := createHubExportLink(h)
	if err != nil {
		t.Fatalf("createHubExportLink: %v", err)
	}
	token := link[strings.LastIndex(link, "/")+1:]

	*now = now.Add(299 * time.Second)
	if _, ok := peekHubExportLink(token); !ok {
		t.Fatal("download expired before its TTL")
	}
	*now = now.Add(2 * time.Second)
	if _, ok := peekHubExportLink(token); ok {
		t.Fatal("download is still there after its TTL")
	}
}

// /hub save link prints a download link and /hub import consumes that link.
func TestHubSaveLinkAndImportOwnLink(t *testing.T) {
	gm, gmConn, lobby, h, _ := hubExportLinkSetup(t)
	cmdHubArea(gm, []string{"add", "Link Room"})
	h.setDescription("linked hub")
	room := hubRoomByName(t, h, "Link Room")
	room.AddEvidence("Sword&Sharp&sword.png")
	room.SetMotd("welcome")

	gmConn.buf.Reset()
	cmdHub(gm, []string{"save", "link"}, "")
	out := gmConn.String()
	if !strings.Contains(out, "Temporary hub download") {
		t.Fatalf("/hub save link output: %q", out)
	}
	link := extractHubExportLink(t, out, "https://hub.example")

	// Importing the link from outside the hub creates a fresh personal hub.
	collapseHub(h, "test collapse")
	gm.SetArea(lobby)
	gmConn.buf.Reset()
	cmdHub(gm, []string{"import", link}, "")
	if !strings.Contains(gmConn.String(), "Hub config loaded into") {
		t.Fatalf("own-link import did not load: %q", gmConn.String())
	}
	hubs := hubListSnapshot()
	if len(hubs) != 1 {
		t.Fatalf("import did not create a hub (got %d)", len(hubs))
	}
	h2 := hubs[0]
	if h2.Description() != "linked hub" {
		t.Fatalf("linked hub description = %q", h2.Description())
	}
	roomOut := hubRoomByName(t, h2, "Link Room")
	if roomOut.Motd() != "welcome" {
		t.Fatalf("link room motd = %q", roomOut.Motd())
	}
	if got := roomOut.Evidence(); len(got) != 1 || got[0] != "Sword&Sharp&sword.png" {
		t.Fatalf("link room evidence = %v", got)
	}

	// The link is used up by the successful import.
	token := link[strings.LastIndex(link, "/")+1:]
	if _, ok := peekHubExportLink(token); ok {
		t.Fatal("own temporary link was not consumed by the import")
	}
	gmConn.buf.Reset()
	cmdHub(gm, []string{"import", link}, "")
	if !strings.Contains(gmConn.String(), "expired or was already used") {
		t.Fatalf("reused link message: %q", gmConn.String())
	}
}

// A JSON hosted on a cdns.txt host imports through its link.
func TestHubImportFetchesCDNLink(t *testing.T) {
	gm, _, gmConn, _, _, root, _ := hubTestSetup(t)
	origCDNs := getCDNs()
	setCDNs([]string{"127.0.0.1"})
	t.Cleanup(func() { setCDNs(origCDNs) })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/myhub.json" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, `{"v":1,"name":"CDN Hub","rooms":[{"name":"Root Room","bg":"gs4"},{"name":"CDN Room","bg":"gs4","evidence":[{"name":"Clue","description":"A clue","image":"clue.png"}]}]}`)
	}))
	defer srv.Close()

	cmdGM(gm, nil, "")
	h := hubForArea(root)
	gmConn.buf.Reset()
	cmdHub(gm, []string{"import", srv.URL + "/myhub.json"}, "")
	if !strings.Contains(gmConn.String(), "Hub config loaded into") {
		t.Fatalf("CDN import did not load: %q", gmConn.String())
	}
	roomOut := hubRoomByName(t, h, "CDN Room")
	if got := roomOut.Evidence(); len(got) != 1 || got[0] != "Clue&A clue&clue.png" {
		t.Fatalf("CDN room evidence = %v", got)
	}
	if h.Root().Background() != "gs4" {
		t.Fatalf("CDN root bg = %q", h.Root().Background())
	}
}

// Link bases come from hub_export_base_url, else from the advertised host and
// the websocket / reverse-proxy scheme, mirroring the master-server advert.
func TestHubExportBaseURLDerivation(t *testing.T) {
	_, _, _, _, _ = hubExportLinkSetup(t)
	cases := []struct {
		name string
		edit func(c *settings.Config)
		want string
	}{
		{"explicit override wins", func(c *settings.Config) { c.HubExportBaseURL = "https://hub.example/" }, "https://hub.example"},
		{"reverse proxy uses https", func(c *settings.Config) { c.HubExportBaseURL = ""; c.AdvertiseHostname = "ao.example"; c.ReverseProxyMode = true; c.ReverseProxyHTTPSPort = 443 }, "https://ao.example"},
		{"reverse proxy non-default port", func(c *settings.Config) { c.HubExportBaseURL = ""; c.AdvertiseHostname = "ao.example"; c.ReverseProxyMode = true; c.ReverseProxyHTTPSPort = 8443 }, "https://ao.example:8443"},
		{"wss port", func(c *settings.Config) { c.HubExportBaseURL = ""; c.AdvertiseHostname = "ao.example"; c.ReverseProxyMode = false; c.EnableWSS = true; c.WSSPort = 3141 }, "https://ao.example:3141"},
		{"plain ws port", func(c *settings.Config) { c.HubExportBaseURL = ""; c.AdvertiseHostname = "ao.example"; c.ReverseProxyMode = false; c.EnableWSS = false; c.WSPort = 3141 }, "http://ao.example:3141"},
		{"no public host means no links", func(c *settings.Config) { c.HubExportBaseURL = ""; c.AdvertiseHostname = "" }, ""},
	}
	for _, tc := range cases {
		conf := settings.DefaultConfig()
		tc.edit(conf)
		config = conf
		if got := hubExportBaseURL(); got != tc.want {
			t.Errorf("%s: hubExportBaseURL() = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// The download file name is a slug of the hub name, and the TTL reads as plain
// minutes or seconds.
func TestHubExportFileNameAndTTL(t *testing.T) {
	if got := hubExportFileName("Movie Studio 3 Hub"); got != "movie-studio-3-hub.json" {
		t.Errorf("hubExportFileName = %q", got)
	}
	if got := hubExportFileName("  "); got != "hub.json" {
		t.Errorf("empty name = %q", got)
	}
	if got := hubExportFileName(strings.Repeat("A", 200)); len(got) > 70 {
		t.Errorf("long name not capped: %d chars", len(got))
	}
	if got := formatHubExportTTL(5 * time.Minute); got != "5 minutes" {
		t.Errorf("TTL(5m) = %q", got)
	}
	if got := formatHubExportTTL(60 * time.Second); got != "1 minute" {
		t.Errorf("TTL(1m) = %q", got)
	}
	if got := formatHubExportTTL(45 * time.Second); got != "45 seconds" {
		t.Errorf("TTL(45s) = %q", got)
	}
}

// Off-allowlist hosts, off-allowlist redirects and oversized downloads are
// refused before anything is applied.
func TestHubImportLinkRejectsBadResponses(t *testing.T) {
	gm, _, gmConn, _, _, _, _ := hubTestSetup(t)
	origCDNs := getCDNs()
	setCDNs([]string{"127.0.0.1"})
	t.Cleanup(func() { setCDNs(origCDNs) })

	var huge atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !huge.Load() {
			http.Redirect(w, r, "http://evil.invalid/hub.json", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"v":1,"rooms":[{"name":"x","doc":"`+strings.Repeat("a", maxHubExportJSON+16)+`"}]}`)
	}))
	defer srv.Close()

	cmdGM(gm, nil, "")

	gmConn.buf.Reset()
	cmdHub(gm, []string{"import", "https://not-on-the-list.example/hub.json"}, "")
	if !strings.Contains(gmConn.String(), "allowed download hosts") {
		t.Fatalf("off-allowlist host was not refused: %q", gmConn.String())
	}

	gmConn.buf.Reset()
	cmdHub(gm, []string{"import", srv.URL + "/hub.json"}, "")
	if !strings.Contains(gmConn.String(), "could not download") {
		t.Fatalf("off-allowlist redirect was not refused: %q", gmConn.String())
	}

	huge.Store(true)
	gmConn.buf.Reset()
	cmdHub(gm, []string{"import", srv.URL + "/hub.json"}, "")
	if !strings.Contains(gmConn.String(), "larger than the 1024 KiB limit") {
		t.Fatalf("oversized download was not refused: %q", gmConn.String())
	}
}
