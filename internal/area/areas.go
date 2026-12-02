/* Athena - A server for Attorney Online 2 written in Go
Copyright (C) 2022 MangosArentLiterature <mango@transmenace.dev>

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published
by the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program.  If not, see <https://www.gnu.org/licenses/>. */

package area

import (
	"math/rand"
	"strings"
	"sync"
	"time"
)

// icMsg stores a single decoded IC message sent in an area, timestamped for
// the 24-hour pruning window used by the icwarp punishment.
type icMsg struct {
	text string
	at   time.Time
}

// reportLine pairs a formatted area-log line (IC, OOC, MOD, CMD, MUSIC, ...)
// with the time it was recorded. Area.buffer keeps every line from the past
// reportBufferWindow instead of a fixed entry count, so a busy area's buffer
// still covers the full window mods expect when reviewing a /modcall report
// instead of rotating out after just a few hours of activity.
type reportLine struct {
	text string
	at   time.Time
}

// reportBufferWindow is how far back Area.buffer retains lines for.
const reportBufferWindow = 24 * time.Hour

type EvidenceMode int
type Status int
type Lock int
type TRState int

const (
	EviMods EvidenceMode = iota
	EviAny
	EviCMs
)
const (
	StatusIdle Status = iota
	StatusPlayers
	StatusCasing
	StatusRecess
	StatusRP
	StatusGaming
)
const (
	LockFree Lock = iota
	LockSpectatable
	LockLocked
)

const (
	TRIdle TRState = iota
	TRRecording
	TRPlayback
	TRUpdating
	TRInserting
)

type TestimonyRecorder struct {
	Testimony []string
	Index     int
	State     TRState
}

type Poll struct {
	ID        int64
	Question  string
	Options   []string
	CreatedAt time.Time
	ClosesAt  time.Time
	CreatedBy string
}

type CoinflipChallenge struct {
	PlayerName string
	Choice     string
	CreatedAt  time.Time
}

// Banishment is one area-scoped, IPID-keyed eviction. The athena package
// enforces it only while the issuing CM is still in this area with CM status;
// leaving, disconnecting, or losing CM status makes the record inert until it
// is cleared by an area reset or /areaunbanish.
type Banishment struct {
	IPID       string
	TargetUID  int
	TargetName string
	IssuerUID  int
	IssuerIPID string
	IssuerName string
	Reason     string
	At         time.Time
}

type Area struct {
	data                AreaData
	defaults            defaults
	mu                  sync.Mutex
	taken               []bool
	players             int
	visiblePlayers      int
	defhp               int
	prohp               int
	evidence            []string
	buffer              []reportLine
	bufCap              int // safety cap on retained report lines; <= 0 means unlimited (bounded only by reportBufferWindow)
	cms                 map[int]struct{}
	last_msg            int
	evi_mode            EvidenceMode
	status              Status
	lock                Lock
	adminLocked         bool // /adminlock: only admins may enter; even BYPASS_LOCK mods/shadow mods are refused
	invited             map[int]struct{}
	banishments         map[string]Banishment
	doc                 string
	description         string
	motd                string
	motdHeldByCM        bool // whether the current room motd was set while the area had a CM
	tr                  TestimonyRecorder
	activePoll          *Poll
	lastPollTime        time.Time
	pollVotes           map[int]int
	playerVotes         map[int]int
	activeCoinflip      *CoinflipChallenge
	lastCoinflipTime    time.Time
	spectateMode        bool
	spectateInvited     map[int]struct{}
	casinoEnabled       bool
	casinoMinBet        int
	casinoMaxBet        int
	casinoMaxTables     int
	casinoJackpot       bool
	casinoJackpotPool   int64
	pebbleMinigames     bool   // /minigame availability in this area
	pebbleEvents        bool   // whether world events may spawn here
	currentSong         string // last broadcast song name (encoded), used by /getmusic
	randomPunishEnabled bool
	mirrorArea          bool
	punishmentArea      bool
	dokiArea            bool
	punishmentSafe      bool               // /punishmentsafe: shields players here from moderator-issued punishment-system effects
	judgeAllowed        bool               // whether the WT/CE judge buttons are usable in this area
	icWarpGlobal        bool               // whether global icwarp is enabled
	icWarpExemptUID     int                // UID exempt from global icwarp (-1 = none)
	icMessages          map[string][]icMsg // per-IPID IC message history for icwarp
	logSilenced         bool               // whether area-log writing and modcall forwarding are suppressed
	voiceAllowed        bool               // runtime toggle: whether voice chat is permitted in this area
	musicFrozen         bool               // hard music lock: no one (including CMs/DJs/mods) can change music
	nameHeldByCM        bool               // whether the current runtime name (/area rename) was set while the area had a CM
}

type AreaData struct {
	Name              string `toml:"name"`
	Description       string `toml:"description"`
	Evi_mode          string `toml:"evidence_mode"`
	Allow_iniswap     bool   `toml:"allow_iniswap"`
	Force_noint       bool   `toml:"force_nointerrupt"`
	Bg                string `toml:"background"`
	Allow_cms         bool   `toml:"allow_cms"`
	Force_bglist      bool   `toml:"force_bglist"`
	Lock_bg           bool   `toml:"lock_bg"`
	Lock_music        bool   `toml:"lock_music"`
	Casino_enabled    bool   `toml:"casino_enabled"`
	Casino_min_bet    int    `toml:"casino_min_bet"`
	Casino_max_bet    int    `toml:"casino_max_bet"`
	Casino_max_tables int    `toml:"casino_max_tables"`
	Casino_jackpot    bool   `toml:"casino_slots_jackpot"`
	// Pebble_minigames and Pebble_events are tri-state: nil means enabled
	// (the default), explicit true/false overrides the area.
	Pebble_minigames *bool `toml:"pebble_minigames"`
	Pebble_events    *bool `toml:"pebble_events"`
	Mirror_area      bool  `toml:"mirror_area"`
	Punishment_area  bool  `toml:"punishment_area"`
	Doki_area        bool  `toml:"doki_area"`
	// Antipunish, when true, shields every player currently in this area from
	// moderator-issued punishment-system effects: mods, shadow mods, and
	// admins cannot apply text effects, dere archetypes, protocol/voice curses,
	// traps, /stack, /charcurse, or any other punishment-system command to a
	// player standing here. Real moderation enforcement — /ban, /mute, /kick —
	// is unaffected.
	Antipunish bool `toml:"antipunish"`
	// Judge_allowed is tri-state: nil means "judge buttons enabled" (the
	// default, preserving upstream behaviour), an explicit false in areas.toml
	// disables the WT/CE judge buttons so they can't be spammed in that area.
	Judge_allowed *bool `toml:"judge"`
	// Voice_allowed is tri-state: nil means "inherit the server default", an
	// explicit true/false in areas.toml overrides it.  This lets operators
	// keep voice off by default for a quiet RP area even when the server has
	// voice globally enabled.
	Voice_allowed *bool `toml:"voice_allowed"`
}

type defaults struct {
	// name is the area's name exactly as areas.toml declared it. /area rename
	// overwrites data.Name at runtime; this is what ResetName restores.
	name              string
	evi_mode          EvidenceMode
	allow_iniswap     bool
	force_noint       bool
	bg                string
	description       string
	allow_cms         bool
	force_bglist      bool
	lock_bg           bool
	lock_music        bool
	casino_enabled    bool
	casino_min_bet    int
	casino_max_bet    int
	casino_max_tables int
	casino_jackpot    bool
	pebble_minigames  bool
	pebble_events     bool
	mirror_area       bool
	punishment_area   bool
}

// NewArea returns a new area.  Voice defaults to allowed; use
// NewAreaWithVoiceDefault to override the default for operators who want
// voice disabled unless explicitly enabled per-area.
func NewArea(data AreaData, charlen int, bufsize int, evi_mode EvidenceMode) *Area {
	return NewAreaWithVoiceDefault(data, charlen, bufsize, evi_mode, true)
}

// NewAreaWithVoiceDefault returns a new area, resolving voice_allowed against
// the supplied server-level default when the TOML field is absent (nil).
func NewAreaWithVoiceDefault(data AreaData, charlen int, bufsize int, evi_mode EvidenceMode, serverDefaultVoiceAllowed bool) *Area {
	voiceAllowed := serverDefaultVoiceAllowed
	if data.Voice_allowed != nil {
		voiceAllowed = *data.Voice_allowed
	}
	// Judge buttons default to enabled; only an explicit `judge = false` in
	// areas.toml turns them off for the area.
	judgeAllowed := true
	if data.Judge_allowed != nil {
		judgeAllowed = *data.Judge_allowed
	}
	pebbleMinigames := true
	if data.Pebble_minigames != nil {
		pebbleMinigames = *data.Pebble_minigames
	}
	pebbleEvents := true
	if data.Pebble_events != nil {
		pebbleEvents = *data.Pebble_events
	}
	return &Area{
		data: data,
		defaults: defaults{
			name:              data.Name,
			evi_mode:          evi_mode,
			allow_iniswap:     data.Allow_iniswap,
			force_noint:       data.Force_noint,
			bg:                data.Bg,
			description:       data.Description,
			allow_cms:         data.Allow_cms,
			force_bglist:      data.Force_bglist,
			lock_bg:           data.Lock_bg,
			lock_music:        data.Lock_music,
			casino_enabled:    data.Casino_enabled,
			casino_min_bet:    data.Casino_min_bet,
			casino_max_bet:    data.Casino_max_bet,
			casino_max_tables: data.Casino_max_tables,
			casino_jackpot:    data.Casino_jackpot,
			pebble_minigames:  pebbleMinigames,
			pebble_events:     pebbleEvents,
			mirror_area:       data.Mirror_area,
			punishment_area:   data.Punishment_area,
		},
		dokiArea:            data.Doki_area,
		punishmentSafe:      data.Antipunish,
		judgeAllowed:        judgeAllowed,
		pebbleMinigames:     pebbleMinigames,
		pebbleEvents:        pebbleEvents,
		taken:               make([]bool, charlen),
		defhp:               10,
		prohp:               10,
		bufCap:              bufsize,
		last_msg:            -1,
		evi_mode:            evi_mode,
		description:         data.Description,
		cms:                 make(map[int]struct{}),
		invited:             make(map[int]struct{}),
		banishments:         make(map[string]Banishment),
		spectateInvited:     make(map[int]struct{}),
		casinoEnabled:       data.Casino_enabled,
		casinoMinBet:        data.Casino_min_bet,
		casinoMaxBet:        data.Casino_max_bet,
		casinoMaxTables:     data.Casino_max_tables,
		casinoJackpot:       data.Casino_jackpot,
		randomPunishEnabled: true,
		mirrorArea:          data.Mirror_area,
		punishmentArea:      data.Punishment_area,
		icWarpExemptUID:     -1,
		voiceAllowed:        voiceAllowed,
	}
}

// Name returns the area's name.
func (a *Area) Name() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.data.Name
}

// SetName renames the area at runtime (/area rename). The caller is responsible
// for republishing anything derived from the name -- the server-wide area-name
// string, the pre-built SM blob, and the area list the clients hold -- since the
// area package has no way to reach any of that.
//
// It also records whether the area had a CM at the time, which is what decides
// later whether the name is released when the area runs out of CMs. See
// NameHeldByCM.
func (a *Area) SetName(name string) {
	a.mu.Lock()
	a.data.Name = name
	a.nameHeldByCM = len(a.cms) > 0
	a.mu.Unlock()
}

// NameHeldByCM reports whether the area's current runtime name was set while
// somebody was CMing the area.
//
// A moderator does not have to be a CM to rename a room, so "this area has no
// CMs" cannot on its own mean "the name's owner is gone" -- for a room that
// never had a CM it is true from the moment of the rename, and would drop the
// name on the next unrelated departure. Recording it at rename time is what
// makes the release rule mean what it says: the name goes when the person
// running the room does.
func (a *Area) NameHeldByCM() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.nameHeldByCM
}

// DefaultName returns the name areas.toml gave this area, regardless of any
// runtime rename.
func (a *Area) DefaultName() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.defaults.name
}

// Renamed reports whether the area currently carries a runtime rename rather
// than its configured name.
func (a *Area) Renamed() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.data.Name != a.defaults.name
}

// ResetName restores the configured name, reporting whether it actually changed
// anything. The bool is what lets a caller skip the (server-wide) republish when
// there was no rename to undo.
func (a *Area) ResetName() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.data.Name == a.defaults.name {
		return false
	}
	a.data.Name = a.defaults.name
	a.nameHeldByCM = false
	return true
}

// Taken returns the area's taken list, where "-1" is taken and "0" is free
func (a *Area) Taken() []string {
	a.mu.Lock()
	takenList := make([]string, len(a.taken))
	for i, t := range a.taken {
		if t {
			takenList[i] = "-1"
		} else {
			takenList[i] = "0"
		}
	}
	a.mu.Unlock()
	return takenList
}

// AddChar adds a new player to the area.
func (a *Area) AddChar(char int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if char != -1 {
		if a.taken[char] {
			return false
		} else {
			a.taken[char] = true
		}
	}
	a.players++
	return true
}

// SwitchChar switches a player's character.
func (a *Area) SwitchChar(old int, new int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if new == -1 {
		if old != -1 {
			a.taken[old] = false
		}
		return true
	} else {
		if a.taken[new] {
			return false
		} else {
			a.taken[new] = true
			if old != -1 {
				a.taken[old] = false
			}
		}
		return true
	}
}

// RemoveChar removes a player from the area.
func (a *Area) RemoveChar(char int) {
	a.mu.Lock()
	if char != -1 {
		a.taken[char] = false
	}
	a.players--
	a.mu.Unlock()
}

// HP returns the values of the area's def and pro HP bars.
func (a *Area) HP() (int, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.defhp, a.prohp
}

// SetHP sets either the def or pro HP to the specified value.
// The bar must be 1 for the defense HP, 2 for pro HP.
// The value must be between 0 and 10.
func (a *Area) SetHP(bar int, v int) bool {
	if v > 10 || v < 0 {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	switch bar {
	case 1:
		a.defhp = v
	case 2:
		a.prohp = v
	default:
		return false
	}
	return true
}

// PlayerCount returns the number of players in the area.
func (a *Area) PlayerCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.players
}

// VisiblePlayerCount returns the number of non-hidden players in the area.
func (a *Area) VisiblePlayerCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.visiblePlayers
}

// AddVisiblePlayer increments the visible player count by one.
func (a *Area) AddVisiblePlayer() {
	a.mu.Lock()
	a.visiblePlayers++
	a.mu.Unlock()
}

// RemoveVisiblePlayer decrements the visible player count by one.
func (a *Area) RemoveVisiblePlayer() {
	a.mu.Lock()
	a.visiblePlayers--
	a.mu.Unlock()
}

// Evidence returns a list of evidence in the area.
func (a *Area) Evidence() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.evidence
}

// AddEvidence adds a piece of evidence to the area.
func (a *Area) AddEvidence(evi string) {
	a.mu.Lock()
	a.evidence = append(a.evidence, evi)
	a.mu.Unlock()
}

// RemoveEvidence removes a piece of evidence to the area.
func (a *Area) RemoveEvidence(id int) {
	a.mu.Lock()
	if id >= 0 && id < len(a.evidence) {
		copy(a.evidence[id:], a.evidence[id+1:])
		a.evidence = a.evidence[:len(a.evidence)-1]
	}
	a.mu.Unlock()
}

// EditEvidence replaces a piece of evidence.
func (a *Area) EditEvidence(id int, evi string) {
	a.mu.Lock()
	if id >= 0 && id < len(a.evidence) {
		a.evidence[id] = evi
	}
	a.mu.Unlock()
}

// SwapEvidence swaps the indexes of two pieces of evidence.
func (a *Area) SwapEvidence(x int, y int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if x < 0 || y < 0 || len(a.evidence) < x+1 || len(a.evidence) < y+1 {
		return false
	}
	a.evidence[x], a.evidence[y] = a.evidence[y], a.evidence[x]
	return true
}

// UpdateBuffer appends a new line to the area's report buffer, then prunes
// entries older than reportBufferWindow so the buffer reflects a rolling
// 24-hour window rather than a fixed entry count. bufCap acts as a safety
// valve bounding memory in an extremely active area; <= 0 means no cap, so
// retention is governed purely by age.
func (a *Area) UpdateBuffer(s string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.buffer = append(a.buffer, reportLine{text: s, at: time.Now()})

	cutoff := time.Now().Add(-reportBufferWindow)
	start := 0
	for start < len(a.buffer) && a.buffer[start].at.Before(cutoff) {
		start++
	}
	if a.bufCap > 0 && len(a.buffer)-start > a.bufCap {
		start = len(a.buffer) - a.bufCap
	}
	if start > 0 {
		a.buffer = append(a.buffer[:0], a.buffer[start:]...)
	}
}

// Buffer returns every line in the area's report buffer, oldest first --
// every action logged in this area within the past reportBufferWindow (or
// fewer, if bufCap trimmed it further). Backs /modcall reports, /log, and
// the Discord bot's per-player log lookup.
func (a *Area) Buffer() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.buffer) == 0 {
		return nil
	}
	out := make([]string, len(a.buffer))
	for i, e := range a.buffer {
		out[i] = e.text
	}
	return out
}

// CMs returns a slice of UID values for all CMs in the area.
func (a *Area) CMs() []int {
	a.mu.Lock()
	defer a.mu.Unlock()
	result := make([]int, 0, len(a.cms))
	for uid := range a.cms {
		result = append(result, uid)
	}
	return result
}

// AddCM adds a new CM to the area.
func (a *Area) AddCM(uid int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, exists := a.cms[uid]; exists {
		return false
	}
	a.cms[uid] = struct{}{}
	return true
}

// RemoveCM removes a CM from the area.
func (a *Area) RemoveCM(uid int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, exists := a.cms[uid]; !exists {
		return false
	}
	delete(a.cms, uid)
	if len(a.cms) == 0 && a.motdHeldByCM {
		a.motd = ""
		a.motdHeldByCM = false
	}
	return true
}

// HasCM returns whether the given uid is a CM in the area.
func (a *Area) HasCM(uid int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, exists := a.cms[uid]
	return exists
}

// EvidenceMode returns the area's evidence mode.
func (a *Area) EvidenceMode() EvidenceMode {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.evi_mode
}

// SetEvidenceMode sets the area's evidence mode.
func (a *Area) SetEvidenceMode(mode EvidenceMode) {
	a.mu.Lock()
	a.evi_mode = mode
	a.mu.Unlock()
}

// IniswapAllowed returns whether iniswapping is allowed in the area.
func (a *Area) IniswapAllowed() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.data.Allow_iniswap
}

// SetIniswapAllowed sets iniswapping in the area.
func (a *Area) SetIniswapAllowed(b bool) {
	a.mu.Lock()
	a.data.Allow_iniswap = b
	a.mu.Unlock()
}

// NoInterrupt returns whether preanims must not interrupt in the area.
func (a *Area) NoInterrupt() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.data.Force_noint
}

// SetNoInterrupt sets non-interrupting preanims in the area.
func (a *Area) SetNoInterrupt(b bool) {
	a.mu.Lock()
	a.data.Force_noint = b
	a.mu.Unlock()
}

// LastSpeaker returns the character of the the last speaker.
func (a *Area) LastSpeaker() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.last_msg
}

// SetLastSpeaker sets the area's last speaker.
func (a *Area) SetLastSpeaker(char int) {
	a.mu.Lock()
	a.last_msg = char
	a.mu.Unlock()
}

// Background returns the area's current background.
func (a *Area) Background() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.data.Bg
}

// SetBackground sets the area's background.
func (a *Area) SetBackground(bg string) {
	a.mu.Lock()
	a.data.Bg = bg
	a.mu.Unlock()
}

// GrowTaken expands the area's character-slot tracking array to at least n
// entries, preserving every existing slot and its taken/free state. It is used
// when characters are appended via a live config reload (/reload) so that the
// newly-added character slots can be selected without an out-of-bounds panic on
// the taken[] array. Shrinking is unsupported and a smaller n is a no-op.
func (a *Area) GrowTaken(n int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if n <= len(a.taken) {
		return
	}
	grown := make([]bool, n)
	copy(grown, a.taken)
	a.taken = grown
}

// IsTaken returns whether the given character is taken in the area.
func (a *Area) IsTaken(char int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if char != -1 {
		return a.taken[char]
	} else {
		return false
	}
}

// CMsAllowed returns whether CMs are allowed in the area.
func (a *Area) CMsAllowed() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.data.Allow_cms
}

// SetCMsAllowed sets allowing CMs in the area.
func (a *Area) SetCMsAllowed(b bool) {
	a.mu.Lock()
	a.data.Allow_cms = b
	a.mu.Unlock()
}

// Status returns the area's current status.
func (a *Area) Status() Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.status
}

// SetStatus sets the area's status.
func (a *Area) SetStatus(status Status) {
	a.mu.Lock()
	a.status = status
	a.mu.Unlock()
}

// Lock returns the area's lock type.
func (a *Area) Lock() Lock {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lock
}

// SetLock sets the area's lock.
func (a *Area) SetLock(lock Lock) {
	a.mu.Lock()
	a.lock = lock
	a.mu.Unlock()
}

// AdminLocked returns whether the area is sealed by /adminlock. An admin-locked
// area refuses entry to everyone except administrators — even moderators and
// shadow mods who hold BYPASS_LOCK, and even players on the invite list.
func (a *Area) AdminLocked() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.adminLocked
}

// SetAdminLocked sets the area's admin-lock state.
func (a *Area) SetAdminLocked(b bool) {
	a.mu.Lock()
	a.adminLocked = b
	a.mu.Unlock()
}

// AddInvited adds a new UID to the area's invite list.
func (a *Area) AddInvited(uid int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, exists := a.invited[uid]; exists {
		return false
	}
	a.invited[uid] = struct{}{}
	return true
}

// RemoveInvited removes a UID from the area's invite list.
func (a *Area) RemoveInvited(uid int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, exists := a.invited[uid]; !exists {
		return false
	}
	delete(a.invited, uid)
	return true
}

// ClearInvited clears the area's invite list.
func (a *Area) ClearInvited() {
	a.mu.Lock()
	a.invited = make(map[int]struct{})
	a.mu.Unlock()
}

// Invited returns the area's invite list as a slice of UIDs.
func (a *Area) Invited() []int {
	a.mu.Lock()
	defer a.mu.Unlock()
	result := make([]int, 0, len(a.invited))
	for uid := range a.invited {
		result = append(result, uid)
	}
	return result
}

// HasInvited returns whether the given UID is on the area's invite list.
func (a *Area) HasInvited(uid int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, exists := a.invited[uid]
	return exists
}

// Ban adds or replaces the IPID-keyed banishment in this area.
func (a *Area) Ban(b Banishment) {
	if b.IPID == "" {
		return
	}
	a.mu.Lock()
	if a.banishments == nil {
		a.banishments = make(map[string]Banishment)
	}
	a.banishments[b.IPID] = b
	a.mu.Unlock()
}

// Banishment returns a copy of the banishment recorded for ipid.
func (a *Area) Banishment(ipid string) (Banishment, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	b, ok := a.banishments[ipid]
	return b, ok
}

// Unbanish removes the banishment for ipid and returns the removed record.
func (a *Area) Unbanish(ipid string) (Banishment, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	b, ok := a.banishments[ipid]
	if !ok {
		return Banishment{}, false
	}
	delete(a.banishments, ipid)
	return b, true
}

// UnbanishByTargetUID removes a banishment whose original target UID matches
// uid, returning the removed record. This lets /areaunbanish work by UID even
// after the target has reconnected under a different UID.
func (a *Area) UnbanishByTargetUID(uid int) (Banishment, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for ipid, b := range a.banishments {
		if b.TargetUID == uid {
			delete(a.banishments, ipid)
			return b, true
		}
	}
	return Banishment{}, false
}

// RemoveBanishmentsByIssuer removes every banishment issued by uid and returns
// the number of records removed.
func (a *Area) RemoveBanishmentsByIssuer(uid int) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	removed := 0
	for ipid, b := range a.banishments {
		if b.IssuerUID == uid {
			delete(a.banishments, ipid)
			removed++
		}
	}
	return removed
}

// Banishments returns a snapshot of all current banishment records.
func (a *Area) Banishments() []Banishment {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]Banishment, 0, len(a.banishments))
	for _, b := range a.banishments {
		out = append(out, b)
	}
	return out
}

// Reset returns all area settings to their default values. It deliberately does NOT
// restore the name: a rename is visible server-wide (the area-name string, the
// SM blob, every connected client's area list) and undoing it needs a republish
// this package cannot perform. The athena package resets it alongside this call
// -- see releaseAreaNameIfUnattended.
func (a *Area) Reset() {
	a.mu.Lock()
	a.evidence = []string{}
	a.invited = make(map[int]struct{})
	a.banishments = make(map[string]Banishment)
	a.status = StatusIdle
	a.lock = LockFree
	a.adminLocked = false
	a.cms = make(map[int]struct{})
	a.last_msg = -1
	a.defhp = 10
	a.prohp = 10
	a.evi_mode = a.defaults.evi_mode
	a.data.Allow_cms = a.defaults.allow_cms
	a.data.Allow_iniswap = a.defaults.allow_iniswap
	a.data.Force_noint = a.defaults.force_noint
	a.data.Bg = a.defaults.bg
	a.data.Force_bglist = a.defaults.force_bglist
	a.data.Lock_bg = a.defaults.lock_bg
	a.data.Lock_music = a.defaults.lock_music
	a.casinoEnabled = a.defaults.casino_enabled
	a.casinoMinBet = a.defaults.casino_min_bet
	a.casinoMaxBet = a.defaults.casino_max_bet
	a.casinoMaxTables = a.defaults.casino_max_tables
	a.casinoJackpot = a.defaults.casino_jackpot
	a.pebbleMinigames = a.defaults.pebble_minigames
	a.pebbleEvents = a.defaults.pebble_events
	a.tr.Index = 0
	a.tr.State = TRIdle
	a.tr.Testimony = []string{}
	a.activePoll = nil
	a.pollVotes = nil
	a.playerVotes = nil
	a.spectateMode = false
	a.spectateInvited = make(map[int]struct{})
	a.motd = ""
	a.motdHeldByCM = false
	a.mu.Unlock()
}

// VoiceAllowed returns whether voice chat is currently permitted in this area.
// Separate from the server-level enable_voice toggle: even when voice is
// globally enabled, an area can opt out.
func (a *Area) VoiceAllowed() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.voiceAllowed
}

// SetVoiceAllowed updates the runtime voice permission for this area.  Callers
// are responsible for ejecting any currently-joined voice peers when toggling
// this to false.
func (a *Area) SetVoiceAllowed(b bool) {
	a.mu.Lock()
	a.voiceAllowed = b
	a.mu.Unlock()
}

// SpectateMode returns whether spectate mode is enabled in the area.
func (a *Area) SpectateMode() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.spectateMode
}

// SetSpectateMode sets spectate mode in the area.
func (a *Area) SetSpectateMode(b bool) {
	a.mu.Lock()
	a.spectateMode = b
	if !b {
		a.spectateInvited = make(map[int]struct{})
	}
	a.mu.Unlock()
}

// AddSpectateInvited adds a UID to the spectate IC invite list.
func (a *Area) AddSpectateInvited(uid int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, exists := a.spectateInvited[uid]; exists {
		return false
	}
	a.spectateInvited[uid] = struct{}{}
	return true
}

// RemoveSpectateInvited removes a UID from the spectate IC invite list.
func (a *Area) RemoveSpectateInvited(uid int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, exists := a.spectateInvited[uid]; !exists {
		return false
	}
	delete(a.spectateInvited, uid)
	return true
}

// HasSpectateInvited returns whether the given UID is in the spectate IC invite list.
func (a *Area) HasSpectateInvited(uid int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, exists := a.spectateInvited[uid]
	return exists
}

// ForceBGList returns whether the server BG list is enforced in the area.
func (a *Area) ForceBGList() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.data.Force_bglist
}

// SetForceBGList sets enforciing the server BG list in the area.
func (a *Area) SetForceBGList(b bool) {
	a.mu.Lock()
	a.data.Force_bglist = b
	a.mu.Unlock()
}

// LockBG returns whether the BG is locked in the area.
func (a *Area) LockBG() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.data.Lock_bg
}

// SetLockBG sets locking the area's BG.
func (a *Area) SetLockBG(b bool) {
	a.mu.Lock()
	a.data.Lock_bg = b
	a.mu.Unlock()
}

// LockMusic returns whether music in the area is CM-only.
func (a *Area) LockMusic() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.data.Lock_music
}

// SetLockMusic sets CM-only music in the area.
func (a *Area) SetLockMusic(b bool) {
	a.mu.Lock()
	a.data.Lock_music = b
	a.mu.Unlock()
}

// MusicFrozen returns whether the area has a music lock that blocks
// regular players from changing the music. Moderators and CMs are
// exempt and can still change music normally.
func (a *Area) MusicFrozen() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.musicFrozen
}

// SetMusicFrozen sets or clears the hard music lock.
func (a *Area) SetMusicFrozen(b bool) {
	a.mu.Lock()
	a.musicFrozen = b
	a.mu.Unlock()
}

// Doc returns the area's doc.
func (a *Area) Doc() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.doc
}

// SetDoc sets the area's doc.
func (a *Area) SetDoc(s string) {
	a.mu.Lock()
	a.doc = s
	a.mu.Unlock()
}

// Description returns the area's description shown to players on entry.
func (a *Area) Description() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.description
}

// SetDescription sets the area's entry description.
func (a *Area) SetDescription(s string) {
	a.mu.Lock()
	a.description = s
	a.mu.Unlock()
}

// Motd returns the area's room motd, shown to players as a popup on entry.
func (a *Area) Motd() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.motd
}

// SetMotd sets the area's room motd. It also records whether the area had a CM
// at the time, which is what decides later whether the motd is cleared when the
// area runs out of CMs. See MotdHeldByCM.
func (a *Area) SetMotd(s string) {
	a.mu.Lock()
	a.motd = s
	a.motdHeldByCM = len(a.cms) > 0
	a.mu.Unlock()
}

// MotdHeldByCM reports whether the current room motd was set while somebody was
// CMing the area. Mirrors NameHeldByCM: a moderator with the global CM
// permission does not have to be an area CM to set a motd, so "no CMs are left"
// cannot on its own mean the motd's owner is gone.
func (a *Area) MotdHeldByCM() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.motdHeldByCM
}

// HasTestimony returns whether the area has a recorded testimony.
//
// Anything past the title counts: a titled testimony with a single statement is
// a real (if short) testimony and can be played back, exactly as Akashi's
// recorder treats statementCount()-1 > 0. The old len > 2 threshold silently
// refused to play anything with fewer than two statements, which also meant a
// testimony saved and reloaded with one statement could never be examined.
func (a *Area) HasTestimony() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.tr.Testimony) > 1
}

// Testimony returns the area's recorded testimony.
func (a *Area) Testimony() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	var rl []string
	for i, s := range a.tr.Testimony {
		if i == 0 {
			continue
		}
		rl = append(rl, strings.Split(s, "#")[4])
	}
	return rl
}

// String returns the string representation of the status.
func (status Status) String() string {
	switch status {
	case StatusIdle:
		return "IDLE"
	case StatusPlayers:
		return "LOOKING-FOR-PLAYERS"
	case StatusCasing:
		return "CASING"
	case StatusRecess:
		return "RECESS"
	case StatusRP:
		return "RP"
	case StatusGaming:
		return "GAMING"
	}
	return ""
}

// String returns the string representation of the lock.
func (lock Lock) String() string {
	switch lock {
	case LockFree:
		return "FREE"
	case LockSpectatable:
		return "SPECTATABLE"
	case LockLocked:
		return "LOCKED"
	}
	return ""
}

// String returns the string representation of the evimod.
func (evimod EvidenceMode) String() string {
	switch evimod {
	case EviAny:
		return "any"
	case EviCMs:
		return "cms"
	case EviMods:
		return "mods"
	}
	return ""
}

// String returns the string representation of the testimony recorder state.
func (tr TRState) String() string {
	switch tr {
	case TRIdle:
		return "idle"
	case TRRecording:
		return "recording"
	case TRPlayback:
		return "playback"
	case TRUpdating:
		return "updating"
	case TRInserting:
		return "inserting"
	}
	return ""
}

// ActivePoll returns the area's active poll.
func (a *Area) ActivePoll() *Poll {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.activePoll
}

// SetActivePoll sets the area's active poll.
func (a *Area) SetActivePoll(p *Poll) {
	a.mu.Lock()
	a.activePoll = p
	a.mu.Unlock()
}

// LastPollTime returns the time of the last poll in the area.
func (a *Area) LastPollTime() time.Time {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lastPollTime
}

// SetLastPollTime sets the time of the last poll in the area.
func (a *Area) SetLastPollTime(t time.Time) {
	a.mu.Lock()
	a.lastPollTime = t
	a.mu.Unlock()
}

// PollVotes returns the poll votes map.
func (a *Area) PollVotes() map[int]int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.pollVotes
}

// SetPollVotes sets the poll votes map.
func (a *Area) SetPollVotes(votes map[int]int) {
	a.mu.Lock()
	a.pollVotes = votes
	a.mu.Unlock()
}

// PlayerVotes returns the player votes map.
func (a *Area) PlayerVotes() map[int]int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.playerVotes
}

// SetPlayerVotes sets the player votes map.
func (a *Area) SetPlayerVotes(votes map[int]int) {
	a.mu.Lock()
	a.playerVotes = votes
	a.mu.Unlock()
}

// ActiveCoinflip returns the area's active coinflip challenge.
func (a *Area) ActiveCoinflip() *CoinflipChallenge {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.activeCoinflip
}

// SetActiveCoinflip sets the area's active coinflip challenge.
func (a *Area) SetActiveCoinflip(c *CoinflipChallenge) {
	a.mu.Lock()
	a.activeCoinflip = c
	a.mu.Unlock()
}

// LastCoinflipTime returns the time of the last coinflip in the area.
func (a *Area) LastCoinflipTime() time.Time {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lastCoinflipTime
}

// SetLastCoinflipTime sets the time of the last coinflip in the area.
func (a *Area) SetLastCoinflipTime(t time.Time) {
	a.mu.Lock()
	a.lastCoinflipTime = t
	a.mu.Unlock()
}

// AddPlayerVote adds a player's vote to the poll.
func (a *Area) AddPlayerVote(uid int, option int) {
	a.mu.Lock()
	if a.playerVotes == nil {
		a.playerVotes = make(map[int]int)
	}
	if a.pollVotes == nil {
		a.pollVotes = make(map[int]int)
	}
	a.playerVotes[uid] = option
	a.pollVotes[option]++
	a.mu.Unlock()
}

// HasPlayerVoted checks if a player has already voted.
func (a *Area) HasPlayerVoted(uid int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.playerVotes == nil {
		return false
	}
	_, voted := a.playerVotes[uid]
	return voted
}

// ClearPoll clears the active poll and related data.
func (a *Area) ClearPoll() {
	a.mu.Lock()
	a.activePoll = nil
	a.pollVotes = nil
	a.playerVotes = nil
	a.mu.Unlock()
}

// CasinoEnabled returns whether the casino is enabled for this area.
func (a *Area) CasinoEnabled() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.casinoEnabled
}

// SetCasinoEnabled enables or disables the casino for this area.
func (a *Area) SetCasinoEnabled(v bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.casinoEnabled = v
}

// CasinoMinBet returns the minimum bet for this area's casino.
func (a *Area) CasinoMinBet() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.casinoMinBet
}

// SetCasinoMinBet sets the minimum bet for this area's casino.
func (a *Area) SetCasinoMinBet(v int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.casinoMinBet = v
}

// CasinoMaxBet returns the maximum bet for this area's casino.
func (a *Area) CasinoMaxBet() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.casinoMaxBet
}

// SetCasinoMaxBet sets the maximum bet for this area's casino.
func (a *Area) SetCasinoMaxBet(v int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.casinoMaxBet = v
}

// CasinoMaxTables returns the maximum active tables allowed in this area.
func (a *Area) CasinoMaxTables() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.casinoMaxTables
}

// SetCasinoMaxTables sets the maximum active tables for this area's casino.
func (a *Area) SetCasinoMaxTables(v int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.casinoMaxTables = v
}

// CasinoJackpot returns whether the slots jackpot is enabled for this area.
func (a *Area) CasinoJackpot() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.casinoJackpot
}

// SetCasinoJackpot enables or disables the slots jackpot for this area.
func (a *Area) SetCasinoJackpot(v bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.casinoJackpot = v
}

// CasinoJackpotPool returns the current jackpot pool size for this area's slots.
func (a *Area) CasinoJackpotPool() int64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.casinoJackpotPool
}

// PebbleMinigames returns whether /minigame is available in this area.
func (a *Area) PebbleMinigames() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.pebbleMinigames
}

// SetPebbleMinigames enables or disables casual Pebble mini-games here.
func (a *Area) SetPebbleMinigames(v bool) {
	a.mu.Lock()
	a.pebbleMinigames = v
	a.mu.Unlock()
}

// PebbleEvents returns whether world events may spawn in this area.
func (a *Area) PebbleEvents() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.pebbleEvents
}

// SetPebbleEvents enables or disables world-event spawning here.
func (a *Area) SetPebbleEvents(v bool) {
	a.mu.Lock()
	a.pebbleEvents = v
	a.mu.Unlock()
}

// AddCasinoJackpotPool adds amount to the jackpot pool.
func (a *Area) AddCasinoJackpotPool(amount int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.casinoJackpotPool += amount
}

// ResetCasinoJackpotPool resets the jackpot pool to zero.
func (a *Area) ResetCasinoJackpotPool() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.casinoJackpotPool = 0
}

// RandomPunishEnabled returns whether /randompunishall is allowed in this area.
func (a *Area) RandomPunishEnabled() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.randomPunishEnabled
}

// SetRandomPunishEnabled enables or disables /randompunishall for this area.
func (a *Area) SetRandomPunishEnabled(v bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.randomPunishEnabled = v
}

// MirrorArea reports whether this area reverses every IC message server-side
// before broadcasting it. Configured via the `mirror_area = true` TOML field
// on the area definition.
func (a *Area) MirrorArea() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.mirrorArea
}

// SetMirrorArea toggles mirror mode at runtime. Useful for staff to flip the
// effect on a per-area basis without restarting.
func (a *Area) SetMirrorArea(v bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.mirrorArea = v
}

// DokiArea reports whether this area applies the Doki Doki Literature Club
// chaos effect: random "J-just Haschen"-style takeovers, zalgo scrambles,
// dark Haschen anagrams, and surprise background swaps. Configured via
// `doki_area = true` on the area's TOML entry.
func (a *Area) DokiArea() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.dokiArea
}

// SetDokiArea toggles Doki mode at runtime.
func (a *Area) SetDokiArea(v bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.dokiArea = v
}

// PunishmentSafe reports whether this area shields the players in it from
// moderator-issued punishment-system effects. Configured via
// `antipunish = true` on the area's TOML entry, or toggled at runtime with
// /punishmentsafe.
func (a *Area) PunishmentSafe() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.punishmentSafe
}

// SetPunishmentSafe toggles punishment-safe mode at runtime.
func (a *Area) SetPunishmentSafe(v bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.punishmentSafe = v
}

// JudgeAllowed reports whether the WT/CE judge buttons (the RT packet) may be
// used in this area. Defaults to true; set `judge = false` on the area's TOML
// entry to disable them so they can't be spammed.
func (a *Area) JudgeAllowed() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.judgeAllowed
}

// SetJudgeAllowed toggles the judge buttons at runtime.
func (a *Area) SetJudgeAllowed(v bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.judgeAllowed = v
}

// PunishmentArea reports whether this area applies a random, one-shot
// punishment effect to every IC message. The effect is chosen per-message,
// never persisted, and clears the moment the speaker leaves the area.
// Configured via `punishment_area = true` in the area's TOML entry.
func (a *Area) PunishmentArea() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.punishmentArea
}

// SetPunishmentArea toggles random-per-message punishment mode at runtime.
func (a *Area) SetPunishmentArea(v bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.punishmentArea = v
}

// RecordICMessage appends a decoded IC message for the given IPID to this
// area's icwarp history. Messages older than 24 hours are pruned on each call.
// At most 500 messages per IPID are kept to bound memory use.
func (a *Area) RecordICMessage(ipid, text string) {
	if text == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.icMessages == nil {
		a.icMessages = make(map[string][]icMsg)
	}
	cutoff := time.Now().Add(-24 * time.Hour)
	msgs := a.icMessages[ipid]
	// Prune messages older than the 24-hour window.
	start := 0
	for start < len(msgs) && msgs[start].at.Before(cutoff) {
		start++
	}
	msgs = msgs[start:]
	msgs = append(msgs, icMsg{text: text, at: time.Now()})
	// Hard-cap at 500 entries per IPID.
	if len(msgs) > 500 {
		msgs = msgs[len(msgs)-500:]
	}
	a.icMessages[ipid] = msgs
}

// RandomPastICMessage returns a random IC message sent by the given IPID in
// the past 24 hours in this area. Returns ("", false) when no history exists.
func (a *Area) RandomPastICMessage(ipid string) (string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.icMessages == nil {
		return "", false
	}
	msgs := a.icMessages[ipid]
	cutoff := time.Now().Add(-24 * time.Hour)
	start := 0
	for start < len(msgs) && msgs[start].at.Before(cutoff) {
		start++
	}
	msgs = msgs[start:]
	if len(msgs) == 0 {
		return "", false
	}
	return msgs[rand.Intn(len(msgs))].text, true
}

// RecentICMessages returns up to max IC messages recorded in this area within
// the past 24 hours, drawn across every speaker. Used as the corpus for the
// /markov punishment; ordering is not guaranteed (a markov chain doesn't care).
func (a *Area) RecentICMessages(max int) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.icMessages == nil || max <= 0 {
		return nil
	}
	cutoff := time.Now().Add(-24 * time.Hour)
	out := make([]string, 0, max)
	for _, msgs := range a.icMessages {
		for i := len(msgs) - 1; i >= 0 && len(out) < max; i-- {
			if msgs[i].at.Before(cutoff) {
				break
			}
			out = append(out, msgs[i].text)
		}
		if len(out) >= max {
			break
		}
	}
	return out
}

// ICWarpGlobal reports whether global IC warp is currently enabled in this area.
func (a *Area) ICWarpGlobal() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.icWarpGlobal
}

// ICWarpExemptUID returns the UID of the player who is exempt from the global
// IC warp effect (typically the moderator who toggled it on). Returns -1 when
// no exemption is set.
func (a *Area) ICWarpExemptUID() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.icWarpExemptUID
}

// SetICWarpGlobal enables or disables global IC warp for this area.
// exemptUID is the UID of the moderator who will not be affected; pass -1
// to clear any exemption (e.g. when disabling the effect).
func (a *Area) SetICWarpGlobal(enabled bool, exemptUID int) {
	a.mu.Lock()
	a.icWarpGlobal = enabled
	a.icWarpExemptUID = exemptUID
	a.mu.Unlock()
}

// LogSilenced reports whether area-log file writing and modcall forwarding are
// suppressed for this area (set via /area log disable).
func (a *Area) LogSilenced() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.logSilenced
}

// SetLogSilenced enables or disables log silencing for this area.
// When true, messages are not written to the area log file and modcall
// notifications are not forwarded to moderators or the Discord webhook.
func (a *Area) SetLogSilenced(v bool) {
	a.mu.Lock()
	a.logSilenced = v
	a.mu.Unlock()
}

// CurrentSong returns the last song that was broadcast as the area's BGM.
// Used by /getmusic so a player whose client missed the MC packet (or
// dropped the audio) can re-fetch the URL and re-trigger playback locally.
// Returns "" when no track has played yet in the area.
func (a *Area) CurrentSong() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.currentSong
}

// SetCurrentSong records the most-recently-broadcast song name. Called
// from the IC/music packet handler whenever an MC change goes out.
func (a *Area) SetCurrentSong(s string) {
	a.mu.Lock()
	a.currentSong = s
	a.mu.Unlock()
}
