package athena

import (
	"encoding/json"
	"strings"

	aolib "github.com/AO-Underground/aolib/go/v2"
)

// loginCredentials reads an AUTH packet from a client, which carries what the
// login method in FL asks for. For "auth_basic" that is the username and the
// password: AUTH#<username>#<password>#%, or the list "credentials" in JSON.
func loginCredentials(wire []byte) (username, password string, ok bool) {
	var p struct {
		Credentials []string `json:"credentials"`
	}
	if len(wire) > 0 && wire[0] == '{' {
		if json.Unmarshal(wire, &p) != nil {
			return "", "", false
		}
	} else {
		pkt, err := aolib.NewPacket(strings.TrimSuffix(string(wire), "%"))
		if err != nil {
			return "", "", false
		}
		for _, field := range pkt.Body {
			p.Credentials = append(p.Credentials, decode(field))
		}
	}
	if len(p.Credentials) != 2 || p.Credentials[0] == "" || p.Credentials[1] == "" {
		return "", "", false
	}
	return p.Credentials[0], p.Credentials[1], true
}

// pktLogin logs a client in like /login, behind the same flood and lockdown
// checks. The join captcha lets logins through, so it is not asked here.
func pktLogin(client *Client, wire []byte) {
	if client.CheckRateLimit() || checkIPOOCRateLimit(client.Ipid()) {
		client.KickForRateLimit()
		return
	}
	if serverLockdown.Load() && lockdownShouldSilence(client) {
		return
	}
	username, password, ok := loginCredentials(wire)
	if !ok {
		client.Send(&aolib.AUTH{AuthState: aolib.AuthStateFailed})
		return
	}
	cmdLogin(client, []string{username, password}, "")
}
