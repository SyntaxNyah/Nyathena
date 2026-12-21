package athena

// Temporary hub downloads: /hub save link stores the hub's export JSON in
// memory under an unguessable token and prints <base>/hub-export/<token>.
// Downloading the link deletes it; an unused one is deleted when its TTL
// passes. Nothing is ever written to disk, creation is rate-limited
// server-wide, and the number of files held at once is capped so memory stays
// bounded.

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// hubExportLinkPath is the URL path prefix temporary downloads live under.
	hubExportLinkPath = "/hub-export/"
	// hubExportTokenBytes is the token's entropy (144 bits, base64url).
	hubExportTokenBytes = 18
)

// hubExportLink is one temporary hub download.
type hubExportLink struct {
	fileName  string
	data      []byte
	expiresAt time.Time
}

// hubExportLinkStore holds the temporary downloads and the creation timestamps
// that back the server-wide ("global") export rate limit.
type hubExportLinkStore struct {
	mu      sync.Mutex
	links   map[string]hubExportLink
	created []time.Time
	now     func() time.Time
}

var hubExportLinks = &hubExportLinkStore{
	links: make(map[string]hubExportLink),
	now:   time.Now,
}

// hubExportRateLimit is how many links may be created per window, server-wide.
func hubExportRateLimit() int {
	if config != nil && config.HubExportRateLimit > 0 {
		return config.HubExportRateLimit
	}
	return 3
}

// hubExportRateWindow is the rate limit window ("3 exports a minute").
func hubExportRateWindow() time.Duration {
	seconds := 60
	if config != nil && config.HubExportRateWindowSeconds > 0 {
		seconds = config.HubExportRateWindowSeconds
	}
	return time.Duration(seconds) * time.Second
}

// hubExportLinkTTL is how long an unused temporary download survives.
func hubExportLinkTTL() time.Duration {
	seconds := 300
	if config != nil && config.HubExportLinkTTLSeconds > 0 {
		seconds = config.HubExportLinkTTLSeconds
	}
	return time.Duration(seconds) * time.Second
}

// hubExportMaxPending caps how many temporary downloads may be held at once.
func hubExportMaxPending() int {
	if config != nil && config.HubExportMaxPending > 0 {
		return config.HubExportMaxPending
	}
	return 16
}

// pruneLocked drops expired downloads. Caller holds s.mu.
func (s *hubExportLinkStore) pruneLocked(now time.Time) {
	for token, l := range s.links {
		if !l.expiresAt.After(now) {
			delete(s.links, token)
		}
	}
}

// allowLocked reports whether a new link may be created now; when it may not,
// retryAfter is how long until the oldest creation leaves the window. Caller
// holds s.mu.
func (s *hubExportLinkStore) allowLocked(now time.Time, limit int, window time.Duration) (allowed bool, retryAfter time.Duration) {
	cutoff := now.Add(-window)
	kept := s.created[:0]
	for _, t := range s.created {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	s.created = kept
	if len(s.created) < limit {
		return true, 0
	}
	wait := s.created[0].Add(window).Sub(now)
	if wait < time.Second {
		wait = time.Second
	}
	return false, wait
}

// create stores a new temporary download and returns its token. It enforces
// the pending-files cap first (memory bound) and the server-wide rate limit.
func (s *hubExportLinkStore) create(data []byte, fileName string, ttl time.Duration) (string, error) {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(now)
	if maxPending := hubExportMaxPending(); len(s.links) >= maxPending {
		return "", fmt.Errorf("there are already %d temporary hub downloads waiting — try again in a few minutes", maxPending)
	}
	if ok, wait := s.allowLocked(now, hubExportRateLimit(), hubExportRateWindow()); !ok {
		return "", fmt.Errorf("too many hub download links were created recently — try again in %d seconds", int(wait.Seconds())+1)
	}
	token := ""
	for attempt := 0; attempt < 4 && token == ""; attempt++ {
		raw := make([]byte, hubExportTokenBytes)
		if _, err := rand.Read(raw); err != nil {
			return "", fmt.Errorf("could not generate a download token")
		}
		if candidate := base64.RawURLEncoding.EncodeToString(raw); s.links[candidate].data == nil {
			token = candidate
		}
	}
	if token == "" {
		return "", fmt.Errorf("could not generate a download token")
	}
	s.links[token] = hubExportLink{fileName: fileName, data: data, expiresAt: now.Add(ttl)}
	s.created = append(s.created, now)
	return token, nil
}

// peek returns a live download without consuming it.
func (s *hubExportLinkStore) peek(token string) (hubExportLink, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(s.now())
	l, ok := s.links[token]
	return l, ok
}

// take returns a live download and deletes it.
func (s *hubExportLinkStore) take(token string) (hubExportLink, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(s.now())
	l, ok := s.links[token]
	if ok {
		delete(s.links, token)
	}
	return l, ok
}

// remove deletes a download by token; missing tokens are ignored.
func (s *hubExportLinkStore) remove(token string) {
	s.mu.Lock()
	delete(s.links, token)
	s.mu.Unlock()
}

// hubExportBaseURL returns the public http(s) origin temporary download links
// are served from: hub_export_base_url when set, else advertise_hostname with
// the scheme and port the server advertises to the master server. "" when the
// server has no public address configured.
func hubExportBaseURL() string {
	if config == nil {
		return ""
	}
	if base := strings.TrimRight(strings.TrimSpace(config.HubExportBaseURL), "/"); base != "" {
		return base
	}
	host := strings.TrimSpace(config.AdvertiseHostname)
	if host == "" {
		return ""
	}
	if config.ReverseProxyMode {
		return hubExportOrigin("https", host, config.ReverseProxyHTTPSPort)
	}
	if config.EnableWSS {
		return hubExportOrigin("https", host, config.WSSPort)
	}
	return hubExportOrigin("http", host, config.WSPort)
}

// hubExportOrigin renders scheme://host[:port], dropping the scheme's default port.
func hubExportOrigin(scheme, host string, port int) string {
	if port == 0 || (scheme == "https" && port == 443) || (scheme == "http" && port == 80) {
		return scheme + "://" + host
	}
	return fmt.Sprintf("%s://%s:%d", scheme, host, port)
}

// hubExportFileName turns a hub name into a download file name:
// "Movie Studio 3 Hub" → "movie-studio-3-hub.json"; unnamed → "hub.json".
func hubExportFileName(hubName string) string {
	const maxSlugLen = 64
	var b strings.Builder
	pendingDash := false
	for _, r := range strings.ToLower(hubName) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if pendingDash && b.Len() > 0 {
				if b.Len() >= maxSlugLen {
					break
				}
				b.WriteByte('-')
			}
			pendingDash = false
			if b.Len() >= maxSlugLen {
				break
			}
			b.WriteRune(r)
			continue
		}
		pendingDash = true
	}
	if b.Len() == 0 {
		return "hub.json"
	}
	return b.String() + ".json"
}

// createHubExportLink stores the hub's JSON as a temporary download and returns
// the public link and its lifetime.
func createHubExportLink(h *Hub) (link string, ttl time.Duration, err error) {
	base := hubExportBaseURL()
	if base == "" {
		return "", 0, fmt.Errorf("this server has no public address configured (set hub_export_base_url or advertise_hostname) — use /hub save or /hub save json instead")
	}
	data, err := exportHubJSON(h)
	if err != nil {
		return "", 0, err
	}
	ttl = hubExportLinkTTL()
	token, err := hubExportLinks.create(data, hubExportFileName(h.Name()), ttl)
	if err != nil {
		return "", 0, err
	}
	return base + hubExportLinkPath + token, ttl, nil
}

func peekHubExportLink(token string) (hubExportLink, bool) { return hubExportLinks.peek(token) }
func takeHubExportLink(token string) (hubExportLink, bool) { return hubExportLinks.take(token) }
func removeHubExportLink(token string)                     { hubExportLinks.remove(token) }

// registerHubExportRoute adds the temporary download handler to a mux. Both the
// WS and WSS listeners call this; the more specific path wins over "/".
func registerHubExportRoute(mux *http.ServeMux) {
	mux.HandleFunc(hubExportLinkPath, handleHubExportDownload)
}

// handleHubExportDownload serves a temporary hub download. A GET consumes the
// file (it is deleted before the response goes out); HEAD answers with the
// headers only and leaves the file in place. Unknown or expired tokens are 404.
func handleHubExportDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	token := strings.TrimPrefix(r.URL.Path, hubExportLinkPath)
	if token == "" || strings.Contains(token, "/") {
		http.NotFound(w, r)
		return
	}
	var link hubExportLink
	var ok bool
	if r.Method == http.MethodHead {
		link, ok = peekHubExportLink(token)
	} else {
		link, ok = takeHubExportLink(token)
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Content-Disposition", `attachment; filename="`+link.fileName+`"`)
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Length", strconv.Itoa(len(link.data)))
	if r.Method == http.MethodGet {
		_, _ = w.Write(link.data)
	}
}

// hubExportHTTPClient downloads hub JSON links. Every redirect hop is
// re-checked against the CDN allowlist and redirects are capped, so a
// whitelisted host cannot bounce the server to an arbitrary address.
var hubExportHTTPClient = &http.Client{
	Timeout: 10 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return fmt.Errorf("too many redirects")
		}
		if !isAllowedCDN(req.URL.String()) {
			return fmt.Errorf("redirect target is not an allowed download host")
		}
		return nil
	},
}

// fetchHubExportJSON downloads a hub config file from a cdns.txt host. The body
// is capped at maxHubExportJSON, so a hostile file cannot fill memory.
func fetchHubExportJSON(link string) ([]byte, error) {
	if !isAllowedCDN(link) {
		return nil, fmt.Errorf("that link is not on one of the server's allowed download hosts (see cdns.txt) — upload the JSON to Discord or Catbox and use that link, or paste the JSON itself; see /hub import")
	}
	resp, err := hubExportHTTPClient.Get(link)
	if err != nil {
		return nil, fmt.Errorf("could not download that hub config link")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("that hub config link answered %s", resp.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxHubExportJSON+1))
	if err != nil {
		return nil, fmt.Errorf("could not download that hub config link")
	}
	if len(raw) > maxHubExportJSON {
		return nil, fmt.Errorf("that hub config file is larger than the %d KiB limit", maxHubExportJSON/1024)
	}
	return raw, nil
}
