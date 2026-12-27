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

// Package settings handles reading and writing to Athena's configuration files.
package settings

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/MangosArentLiterature/Athena/internal/area"
	"github.com/MangosArentLiterature/Athena/internal/logger"
	"github.com/MangosArentLiterature/Athena/internal/permissions"
)

// Stores the path to the config directory
var ConfigPath string

type Config struct {
	ServerConfig  `toml:"Server"`
	LogConfig     `toml:"Logging"`
	MSConfig      `toml:"MasterServer"`
	DiscordConfig `toml:"Discord"`
	MudaeConfig   `toml:"Mudae"`
	HubConfig     `toml:"Hubs"`
}

type ServerConfig struct {
	Addr                                 string  `toml:"addr"`
	Port                                 int     `toml:"port"`
	AdvertiseHostname                    string  `toml:"advertise_hostname"`
	Name                                 string  `toml:"name"`
	Desc                                 string  `toml:"description"`
	MaxPlayers                           int     `toml:"max_players"`
	MaxMsg                               int     `toml:"max_message_length"`
	BanLen                               string  `toml:"default_ban_duration"`
	EnableWS                             bool    `toml:"enable_webao"`
	WSPort                               int     `toml:"webao_port"`
	EnableWSS                            bool    `toml:"enable_webao_secure"`
	WSSPort                              int     `toml:"webao_secure_port"`
	TLSCertPath                          string  `toml:"tls_cert_path"`
	TLSKeyPath                           string  `toml:"tls_key_path"`
	ReverseProxyMode                     bool    `toml:"reverse_proxy_mode"`
	ReverseProxyHTTPPort                 int     `toml:"reverse_proxy_http_port"`
	ReverseProxyHTTPSPort                int     `toml:"reverse_proxy_https_port"`
	MCLimit                              int     `toml:"multiclient_limit"`
	MulticlientIPLimit                   int     `toml:"multiclient_ip_limit"`
	AssetURL                             string  `toml:"asset_url"`
	WebhookURL                           string  `toml:"webhook_url"`
	WebhookPingRoleID                    string  `toml:"webhook_ping_role_id"`
	PunishmentWebhookURL                 string  `toml:"punishment_webhook_url"`
	MaxDice                              int     `toml:"max_dice"`
	MaxSide                              int     `toml:"max_side"`
	Motd                                 string  `toml:"motd"`
	MaxStatement                         int     `toml:"max_testimony"`
	RateLimit                            int     `toml:"message_rate_limit"`
	RateLimitWindow                      int     `toml:"message_rate_limit_window"`
	RateLimitKickAutoban                 bool    `toml:"rate_limit_kick_autoban"`
	RateLimitKickAutobanThreshold        int     `toml:"rate_limit_kick_autoban_threshold"`
	RateLimitKickAutobanWindow           int     `toml:"rate_limit_kick_autoban_window"`
	RateLimitKickAutobanDuration         string  `toml:"rate_limit_kick_autoban_duration"`
	RateLimitKickAutobanMinPlaytime      int     `toml:"rate_limit_kick_autoban_min_playtime"`
	RateLimitKickAutobanLenientPlaytime  int     `toml:"rate_limit_kick_autoban_lenient_playtime"`
	RateLimitKickAutobanLenientThreshold int     `toml:"rate_limit_kick_autoban_lenient_threshold"`
	RaidGuardEnabled                     bool    `toml:"raid_guard_enabled"`
	RaidGuardMaxAction                   string  `toml:"raid_guard_max_action"`
	RaidGuardMinPlaytime                 int     `toml:"raid_guard_min_playtime"`
	RaidGuardLenientPlaytime             int     `toml:"raid_guard_lenient_playtime"`
	RaidGuardLenientScale                int     `toml:"raid_guard_lenient_scale"`
	RaidGuardStrictPlaytime              int     `toml:"raid_guard_strict_playtime"`
	RaidGuardStrictScale                 int     `toml:"raid_guard_strict_scale"`
	RaidGuardUnderAttackScale            int     `toml:"raid_guard_under_attack_scale"`
	RaidGuardBanDuration                 string  `toml:"raid_guard_ban_duration"`
	RaidGuardScoreWatch                  int     `toml:"raid_guard_score_watch"`
	RaidGuardScoreChallenge              int     `toml:"raid_guard_score_challenge"`
	RaidGuardScoreSilence                int     `toml:"raid_guard_score_silence"`
	RaidGuardScoreKick                   int     `toml:"raid_guard_score_kick"`
	RaidGuardScoreBan                    int     `toml:"raid_guard_score_ban"`
	RaidGuardHeatHalfLife                int     `toml:"raid_guard_heat_half_life"`
	RaidGuardObjectionMinMsgs            int     `toml:"raid_guard_objection_min_msgs"`
	RaidGuardObjectionFraction           float64 `toml:"raid_guard_objection_fraction"`
	RaidGuardFastCharPickMs              int     `toml:"raid_guard_fast_charpick_ms"`
	RaidGuardFastSpeechMs                int     `toml:"raid_guard_fast_speech_ms"`
	RaidGuardCharChurnMs                 int     `toml:"raid_guard_char_churn_ms"`
	RaidGuardNameChurnMax                int     `toml:"raid_guard_name_churn_max"`
	RaidGuardCorrWindow                  int     `toml:"raid_guard_corr_window"`
	RaidGuardCorrIPIDs                   int     `toml:"raid_guard_corr_ipids"`
	RaidGuardCorrIPIDsWeak               int     `toml:"raid_guard_corr_ipids_weak"`
	RaidGuardCorrBreadth                 int     `toml:"raid_guard_corr_breadth"`
	RaidGuardCorrMinLen                  int     `toml:"raid_guard_corr_min_len"`
	RaidGuardCorrMaxEntries              int     `toml:"raid_guard_corr_max_entries"`
	RaidGuardArrivalBurst                int     `toml:"raid_guard_arrival_burst"`
	RaidGuardAutoLockdown                bool    `toml:"raid_guard_auto_lockdown"`
	RaidGuardSlurSevereWeight            int     `toml:"raid_guard_slur_severe_weight"`
	RaidGuardSlurFlaggedWeight           int     `toml:"raid_guard_slur_flagged_weight"`
	RaidGuardModcallJoinMs               int     `toml:"raid_guard_modcall_join_ms"`
	RaidGuardModcallDwell                int     `toml:"raid_guard_modcall_dwell"`
	RaidGuardModcallWindow               int     `toml:"raid_guard_modcall_window"`
	RaidGuardModcallMinAttempts          int     `toml:"raid_guard_modcall_min_attempts"`
	RaidGuardModcallFanout               int     `toml:"raid_guard_modcall_fanout"`
	RaidGuardModcallNuke                 bool    `toml:"raid_guard_modcall_nuke"`
	RaidGuardRerollWindow                int     `toml:"raid_guard_reroll_window"`
	RaidGuardRerollLimit                 int     `toml:"raid_guard_reroll_limit"`
	RaidGuardRerollMaxSession            int     `toml:"raid_guard_reroll_max_session"`
	RaidGuardCCWindow                    int     `toml:"raid_guard_cc_window"`
	RaidGuardCCFlagWindow                int     `toml:"raid_guard_cc_flag_window"`
	RaidGuardCCFlagLimit                 int     `toml:"raid_guard_cc_flag_limit"`
	RaidGuardChallengeStrikes            int     `toml:"raid_guard_challenge_strikes"`
	RaidGuardChallengeTimeout            int     `toml:"raid_guard_challenge_timeout"`
	ModcallCooldown                      int     `toml:"modcall_cooldown"`
	ConnRateLimit                        int     `toml:"connection_rate_limit"`
	ConnRateLimitWindow                  int     `toml:"connection_rate_limit_window"`
	AdmissionNormalScale                 int     `toml:"admission_normal_scale"`
	ConnFloodAutoban                     bool    `toml:"conn_flood_autoban"`
	ConnFloodAutobanThreshold            int     `toml:"conn_flood_autoban_threshold"`
	PacketFloodAutoban                   bool    `toml:"packet_flood_autoban"`
	RawPacketRateLimit                   int     `toml:"raw_packet_rate_limit"`
	RawPacketRateLimitWindow             float64 `toml:"raw_packet_rate_limit_window"`
	OOCRateLimit                         int     `toml:"ooc_rate_limit"`
	OOCRateLimitWindow                   int     `toml:"ooc_rate_limit_window"`
	PingRateLimit                        int     `toml:"ping_rate_limit"`
	PingRateLimitWindow                  int     `toml:"ping_rate_limit_window"`
	NewIPIDOOCCooldown                   int     `toml:"new_ipid_ooc_cooldown"`
	NewIPIDOOCCooldownNormal             int     `toml:"new_ipid_ooc_cooldown_normal"`
	NewIPIDICCooldown                    int     `toml:"new_ipid_ic_cooldown"`
	NewIPIDICCooldownNormal              int     `toml:"new_ipid_ic_cooldown_normal"`
	NewIPIDModcallCooldown               int     `toml:"new_ipid_modcall_cooldown"`
	NewIPIDModcallCooldownNormal         int     `toml:"new_ipid_modcall_cooldown_normal"`
	NewIPIDModcallLogLimit               bool    `toml:"new_ipid_modcall_log_limit"`
	NewIPIDModcallMinAgeHours            int     `toml:"new_ipid_modcall_min_age_hours"`
	NewIPIDModcallBufferHours            int     `toml:"new_ipid_modcall_buffer_hours"`
	GlobalNewIPRateLimit                 int     `toml:"global_new_ip_rate_limit"`
	GlobalNewIPRateLimitWindow           int     `toml:"global_new_ip_rate_limit_window"`
	IPRetentionDays                      int     `toml:"ip_retention_days"`
	WebAOAllowedOrigin                   string  `toml:"webao_allowed_origin"`
	AutoModEnabled                       bool    `toml:"automod_enabled"`
	AutoModWordlist                      string  `toml:"automod_wordlist"`
	AutoModAction                        string  `toml:"automod_action"`
	AutoModNukeBanDuration               string  `toml:"automod_nuke_ban_duration"`
	RandomSongCooldown                   int     `toml:"random_song_cooldown"`
	RandomSongCooldownDJ                 int     `toml:"random_song_cooldown_dj"`
	RandomSongCooldownMod                int     `toml:"random_song_cooldown_mod"`
	BotBanPlaytimeThreshold              int     `toml:"botban_playtime_threshold"`
	IPHubAPIKey                          string  `toml:"iphub_api_key"`
	EnableTranslator                     bool    `toml:"enable_translator_punishment"`
	TranslatorAPIURL                     string  `toml:"translator_api_url"`
	TranslatorAPIKey                     string  `toml:"translator_api_key"`
	TranslateCooldown                    int     `toml:"translate_cooldown"`
	// EnableCasino is the legacy casino switch. It is kept for backwards
	// compatibility; CasinoEnabled is the canonical replacement. Either one
	// being true enables the legacy Nyathena Chips casino.
	EnableCasino bool `toml:"enable_casino"`
	// CasinoEnabled is the canonical legacy-casino switch.
	CasinoEnabled bool `toml:"casino_enabled"`
	// PebbleMode enables the no-stakes Pebble economy, casual mini-games,
	// daily activities and world events. It is independent of the legacy
	// casino: both can be enabled at once.
	PebbleMode bool `toml:"pebble_mode"`
	// PebbleEventChance is the "1 in N" daily chance for the Wrecked Ship
	// world event. Values below 1 fall back to 5.
	PebbleEventChance int `toml:"pebble_event_chance"`
	// PebbleEventTimeoutMinutes is how long an unclaimed world event stays
	// in the world before drifting away. Values below 1 fall back to 5.
	PebbleEventTimeoutMinutes int `toml:"pebble_event_timeout_minutes"`
	// EnableCustomCommands turns on the console-only custom command builder.
	// Off by default: when false, no definition files are scanned at startup,
	// the dispatch path never consults the custom-command registry, and the
	// "customcmd" console menu refuses with a notice.
	EnableCustomCommands bool `toml:"enable_custom_commands"`

	EnableAccounts         bool     `toml:"enable_accounts"`
	RegisterCaptcha        bool     `toml:"register_captcha"`
	JoinCaptcha            bool     `toml:"join_captcha"`
	JoinCaptchaStrikes     int      `toml:"join_captcha_strikes"`
	JoinCaptchaTimeout     int      `toml:"join_captcha_timeout"`
	JoinCaptchaMuteTimeout int      `toml:"join_captcha_mute_timeout"`
	JoinCaptchaKinds       []string `toml:"join_captcha_kinds"`
	JoinCaptchaRemember    bool     `toml:"join_captcha_remember"`
	JoinCaptchaMinPlaytime int      `toml:"join_captcha_min_playtime"`
	JoinCaptchaAction      string   `toml:"join_captcha_action"`
	JoinCaptchaQuestions   string   `toml:"join_captcha_questions"`
	JoinCaptchaCustomOnly  bool     `toml:"join_captcha_custom_only"`
	JoinCaptchaSecret      string   `toml:"join_captcha_secret"`
	JoinCaptchaRotate      int      `toml:"join_captcha_rotate"`
	CaptchaPlugin          string   `toml:"captcha_plugin"`
	CaptchaPluginTimeout   int      `toml:"captcha_plugin_timeout"`
	JoinCaptchaPopup       bool     `toml:"join_captcha_popup"`
	Halloween              bool     `toml:"halloween"`
	// JoinPopup and JoinPopupMessage are the join popup (see joinpopup.go):
	// an operator-authored welcome message -- rules, a Discord invite, a
	// website -- shown once to any HDID connecting to this server for the
	// very first time ever. Independent of the join captcha above, though it
	// reuses the same client-side AO2 BB dialog to make it unmissable.
	// JoinPopupMessage supports multiple lines (a triple-quoted TOML string);
	// a blank message disables the feature even if JoinPopup is true.
	JoinPopup           bool   `toml:"join_popup"`
	JoinPopupMessage    string `toml:"join_popup_message"`
	EnableCommunityVote bool   `toml:"enable_community_vote"`

	// Layouts of pairing groups. Ordinary pairs don't need them.
	EnablePairGroups      bool     `toml:"enable_pair_groups"`
	PairFollow            bool     `toml:"pair_follow"`
	PairWide              bool     `toml:"pair_wide"`
	PairCommentary        bool     `toml:"pair_commentary"`
	PairGroupSize         int      `toml:"pair_group_size"`
	PairInvitationSeconds int      `toml:"pair_invitation_seconds"`
	PairCommentLength     int      `toml:"pair_comment_length"`
	VoteThreshold         int      `toml:"vote_threshold"`
	VoteThresholdPercent  int      `toml:"vote_threshold_percent"`
	VoteUserCooldown      int      `toml:"vote_user_cooldown"`
	VoteGlobalCooldown    int      `toml:"vote_global_cooldown"`
	VoteDuration          int      `toml:"vote_duration"`
	VoteActions           []string `toml:"vote_actions"`
	VoteMuteDuration      int      `toml:"vote_mute_duration"`
	TypingRacePhrases     []string `toml:"typing_race_phrases"`
	DailyQuote            bool     `toml:"dailyquote"`
	Icebreaker            bool     `toml:"icebreaker"`
	BotTextColor          string   `toml:"bot_text_color"`
	BotIniCharacter       string   `toml:"bot_ini_character"`
	BotEmote              string   `toml:"bot_emote"`
	EnableNewspaper       bool     `toml:"enable_newspaper"`
	NewspaperInterval     string   `toml:"newspaper_interval"`
	NewspaperSections     []string `toml:"newspaper_sections"`
	// YouTubePlayPrefix, when non-empty and starting with "http", turns on the
	// /play <youtube-link> integration. The prefix is the URL stem that
	// clients fetch the downloaded MP3 from (e.g. "https://cdn.example.com/yt/").
	// The literal token "{ASSET_URL}" is expanded to ServerConfig.AssetURL at
	// use time so operators don't have to repeat the asset host.
	YouTubePlayPrefix string `toml:"youtube_play_prefix"`
	// YouTubeDownloadDestination is the destination URI for downloaded mp3s.
	// Only file:// (local filesystem) is supported right now — e.g.
	// "file:///var/lib/athena/yt".
	YouTubeDownloadDestination string `toml:"youtube_download_destination"`
	// YouTubeMaxDurationSeconds rejects videos longer than this when probed.
	// 0 falls back to 600 (10 minutes).
	YouTubeMaxDurationSeconds int `toml:"youtube_max_duration_seconds"`
	// YouTubeCookiesPath, when non-empty, is passed to yt-dlp as
	// --cookies <path>. Used to bypass YouTube's bot-detection / age-gate
	// walls by presenting a logged-in session.
	YouTubeCookiesPath string `toml:"youtube_cookies_path"`
	// MaxConnectionGoroutines caps the number of concurrent connection-handling
	// goroutines.  When the pool is full, new connections wait until a slot
	// becomes available rather than spinning up an unbounded number of goroutines.
	// 0 (the default) disables the pool and preserves the original unbounded behaviour.
	MaxConnectionGoroutines int `toml:"max_connection_goroutines"`

	// PingTimeout is the number of seconds a joined client may go without sending
	// a CH (ping) packet before being forcibly disconnected.  0 disables the check.
	PingTimeout int `toml:"ping_timeout"`

	// PlayerLockdownThreshold is the player count at which the server automatically
	// stops accepting new connections.  When the connected player count reaches this
	// value, new join attempts are rejected with a "server is full" message.
	// 0 disables the threshold (only the hard max_players cap applies).
	// Mods can change this at runtime with /setplayerlimit.
	PlayerLockdownThreshold int `toml:"player_lockdown_threshold"`

	// LockdownMinPlaytime is the minimum accumulated playtime, in minutes, a
	// connected IPID needs to survive the purge that runs the instant lockdown
	// is switched on (in-game /lockdown or the Discord bot's /lockdown on).
	// Every currently-connected, non-moderator client below this is kicked
	// immediately -- lockdown's new-connection block only stops the next wave
	// of a flood, it does nothing about the flood that's already inside.
	// 0 disables the purge (lockdown still only blocks new IPIDs, as before).
	// Mods can change this at runtime with /setlockdownplaytime.
	LockdownMinPlaytime int `toml:"lockdown_min_playtime"`
	LockdownTTL         int `toml:"lockdown_ttl"`

	// SecretSeed is a server-private key used to derive lockdown whitelist
	// passkeys (HMAC-SHA256 of an IPID, keyed by this value) -- a per-IPID
	// credential shown to a player blocked by lockdown that staff can redeem
	// with /lockdown whitelist <passkey> to let them in and permanently
	// exempt them from the playtime purge, without needing them online or
	// needing staff to know their IPID up front. Treat this like a password:
	// anyone who has it can mint a valid passkey for ANY IPID. Leave blank to
	// disable the whole passkey system (the "not a ban" message and
	// /lockdown whitelist <passkey> both go inert; /lockdown add and
	// /lockdown whitelist all are unaffected). Changing this invalidates
	// every previously-issued passkey.
	SecretSeed string `toml:"secretseed"`

	// LockdownString is the message template shown to a player blocked by
	// lockdown (rejected at connect, or kicked by the playtime purge),
	// explaining that it's not a ban and giving them their passkey to relay
	// to staff. The literal token "{id}" is replaced with their passkey; if
	// omitted, the passkey is appended to the end instead. Only used when
	// SecretSeed is set.
	LockdownString string `toml:"lockdownstring"`

	// EnableTUI, when true, starts the read-only terminal dashboard at server
	// launch -- the same effect as passing the -tui CLI flag. The flag still
	// wins if it is explicitly set; this entry is for operators who want the
	// dashboard to be the default without remembering the flag.
	EnableTUI bool `toml:"enable_tui"`
}

type LogConfig struct {
	// BufSize caps the number of lines retained in each area's /modcall
	// report buffer, as a safety valve against unbounded memory use in an
	// extremely active area. Retention is otherwise governed by a rolling
	// 24-hour window (see Area.UpdateBuffer); <= 0 means no cap.
	BufSize              int      `toml:"log_buffer_size"`
	LogLevel             string   `toml:"log_level"`
	LogDir               string   `toml:"log_directory"`
	LogMethods           []string `toml:"log_methods"`
	EnableAreaLogging    bool     `toml:"enable_area_logging"`
	EnableNetworkLogging bool     `toml:"enable_network_logging"`
}

type MSConfig struct {
	Advertise bool     `toml:"advertise"`
	MSAddr    string   `toml:"addr"`  // legacy single endpoint; overrides addrs when set
	Addrs     []string `toml:"addrs"` // one or more master server endpoints to advertise to
}

type DiscordConfig struct {
	BotToken  string `toml:"bot_token"`
	GuildID   string `toml:"guild_id"`
	ModRoleID string `toml:"mod_role_id"`
}

// MudaeConfig controls the MUDAE character-collection system. Every gameplay
// number is configurable; the defaults reproduce the documented MUDAE rules.
//
// MUDAE is deliberately disabled out of the box. When enabled, its startup
// synchronisation runs in the background so a large characters.txt can never
// delay the server accepting connections. Rolling stays disabled until the
// first synchronisation completes successfully.
type MudaeConfig struct {
	Enabled bool `toml:"enabled"`

	// MinPlaytimeHours is the accumulated AO playtime required before an
	// account may roll, trade, buy or use the auction house. Help remains
	// accessible to everyone.
	MinPlaytimeHours int `toml:"min_playtime_hours"`

	// RollCooldownHours is the per-account roll cooldown. The reservation is
	// atomic, so duplicate requests cannot produce two rolls.
	RollCooldownHours int `toml:"roll_cooldown_hours"`

	// PaidRollCost is the Pebble price of one immediate extra pull. Paid pulls
	// bypass the free roll cooldown. 0 disables paid pulls.
	PaidRollCost int64 `toml:"paid_roll_cost"`

	// AnnounceArea sends every completed roll to the roller's area as OOC.
	AnnounceArea bool `toml:"announce_area"`

	// GlobalAnnounceBelowPercent sends an additional global OOC announcement
	// when the selected rarity's probability is below this percentage. The
	// default (1.0) makes Ultra Rare and above global with the default weights.
	GlobalAnnounceBelowPercent float64 `toml:"global_announce_below_percent"`

	// GlobalAnnounceRepeat is how many times that global announcement is sent.
	GlobalAnnounceRepeat int `toml:"global_announce_repeat"`

	// GlobalAnnounceBasis selects "probability" (default) or "weight" when
	// deciding whether a roll qualifies for the global announcement.
	GlobalAnnounceBasis string `toml:"global_announce_basis"`

	// RarityWeights, LifetimeSupply, Compensation and RarityPoints are
	// index-aligned with the 18 built-in rarity tiers (Common..Omniversal).
	// Supply value 0 means unlimited.
	RarityWeights  []float64 `toml:"rarity_weights"`
	LifetimeSupply []int64   `toml:"lifetime_supply"`
	Compensation   []int64   `toml:"compensation"`
	RarityPoints   []int64   `toml:"rarity_points"`

	// SyncMassArchiveRatio aborts a synchronisation that would archive more
	// than this fraction of the known active pool. 0.5 = refuse when the
	// source shrank by more than half. Set to 0 to disable the guard.
	SyncMassArchiveRatio float64 `toml:"sync_mass_archive_ratio"`

	// Rate limits for read-only MUDAE commands, in seconds. Roll has its own
	// persistent cooldown above.
	InfoRateLimitSeconds      int  `toml:"info_rate_limit_seconds"`
	MarketRateLimitSeconds    int  `toml:"market_rate_limit_seconds"`
	CollectionPageSize        int  `toml:"collection_page_size"`
	LeaderboardPageSize       int  `toml:"leaderboard_page_size"`
	MaxListingsPerAccount     int  `toml:"max_listings_per_account"`
	MaxWishlist               int  `toml:"max_wishlist"`
	MaxCharacterNameLength    int  `toml:"max_character_name_length"`
	MaxSourceCharacterCount   int  `toml:"max_source_character_count"`
	RollLogRetentionDays      int  `toml:"roll_log_retention_days"`
	SyncLogRetentionDays      int  `toml:"sync_log_retention_days"`
	FirstEditionEnabled       bool `toml:"first_edition_enabled"`
	AchievementRewardsEnabled bool `toml:"achievement_rewards_enabled"`

	// Showcase capacity is permanent per account. Capacities and costs are
	// index-aligned: cost[0] buys capacities[1], etc.
	ShowcaseBaseSlots    int     `toml:"showcase_base_slots"`
	ShowcaseCapacities   []int   `toml:"showcase_capacities"`
	ShowcaseUpgradeCosts []int64 `toml:"showcase_upgrade_costs"`

	// Pebble costs. MUDAE uses the existing Nyathena Pebble ledger.
	LevelUpgradeBaseCost int64 `toml:"level_upgrade_base_cost"`

	// Pity is optional and never bypasses supply or availability.
	PityEnabled   bool `toml:"pity_enabled"`
	PityEpic      int  `toml:"pity_epic"`
	PityLegendary int  `toml:"pity_legendary"`
	PityMythical  int  `toml:"pity_mythical"`

	// Trading and auctions.
	AuctionDurationHours int   `toml:"auction_duration_hours"`
	AuctionMinIncrement  int64 `toml:"auction_min_increment"`
	TradeExpiryHours     int   `toml:"trade_expiry_hours"`

	// AuctionSweepSeconds enables a lightweight periodic expiry sweep.
	// 0 keeps expiry fully lazy: due auctions are settled when an auction
	// command is next used, so MUDAE adds no idle CPU or DB load.
	AuctionSweepSeconds int `toml:"auction_sweep_seconds"`
}

// Mudae default values. These are intentionally data-only so the settings
// package has no dependency on the athena package.
var (
	DefaultMudaeRarityWeights = []float64{
		40, 25, 15, 8, 5, 3, 1.5, 1, 0.7, 0.4, 0.25, 0.1,
		0.05, 0.025, 0.015, 0.007, 0.002, 0.001,
	}
	DefaultMudaeLifetimeSupply = []int64{
		0, 0, 15, 12, 10, 8, 6, 5, 4, 3, 3, 3, 2, 2, 2, 2, 2, 1,
	}
	DefaultMudaeCompensation = []int64{
		10, 50, 100, 150, 200, 300, 400, 500, 750, 1000, 1500, 2000,
		3000, 4000, 5000, 7500, 10000, 15000,
	}
	DefaultMudaeRarityPoints = []int64{
		1, 2, 5, 10, 20, 30, 50, 75, 100, 250, 500, 1000,
		2500, 5000, 10000, 25000, 50000, 100000,
	}
	DefaultMudaeShowcaseCapacities   = []int{3, 4, 5, 6, 7, 8, 9, 10, 12, 15}
	DefaultMudaeShowcaseUpgradeCosts = []int64{
		500, 1000, 1750, 2750, 4000, 5500, 7500, 12000, 20000,
	}
)

// DefaultMudaeConfig returns the documented MUDAE defaults.
func DefaultMudaeConfig() MudaeConfig {
	return MudaeConfig{
		Enabled:                    false,
		MinPlaytimeHours:           72,
		RollCooldownHours:          12,
		PaidRollCost:               200,
		AnnounceArea:               true,
		GlobalAnnounceBelowPercent: 1.0,
		GlobalAnnounceRepeat:       2,
		GlobalAnnounceBasis:        "probability",
		RarityWeights:              append([]float64(nil), DefaultMudaeRarityWeights...),
		LifetimeSupply:             append([]int64(nil), DefaultMudaeLifetimeSupply...),
		Compensation:               append([]int64(nil), DefaultMudaeCompensation...),
		RarityPoints:               append([]int64(nil), DefaultMudaeRarityPoints...),
		SyncMassArchiveRatio:       0.5,
		InfoRateLimitSeconds:       1,
		MarketRateLimitSeconds:     3,
		CollectionPageSize:         10,
		LeaderboardPageSize:        10,
		MaxListingsPerAccount:      20,
		MaxWishlist:                50,
		MaxCharacterNameLength:     64,
		MaxSourceCharacterCount:    200000,
		RollLogRetentionDays:       365,
		SyncLogRetentionDays:       180,
		FirstEditionEnabled:        true,
		AchievementRewardsEnabled:  true,
		ShowcaseBaseSlots:          3,
		ShowcaseCapacities:         append([]int(nil), DefaultMudaeShowcaseCapacities...),
		ShowcaseUpgradeCosts:       append([]int64(nil), DefaultMudaeShowcaseUpgradeCosts...),
		LevelUpgradeBaseCost:       500,
		PityEnabled:                false,
		PityEpic:                   500,
		PityLegendary:              2500,
		PityMythical:               10000,
		AuctionDurationHours:       24,
		AuctionMinIncrement:        10,
		TradeExpiryHours:           24,
		AuctionSweepSeconds:        0,
	}
}

// HubConfig controls the optional hub system: a player runs /gm in an area to
// claim it as a hub, then expands it with sub-areas via /hub area add. Hubs are
// ephemeral (never persisted) and collapse when their last GM disappears.
// Disabled by default, which leaves /gm and every /hub command unavailable and
// keeps the classic /cm flow untouched.
type HubConfig struct {
	EnableHub            bool `toml:"enable_hub"`
	MaxHubs              int  `toml:"hub_max_hubs"`
	MaxAreas             int  `toml:"hub_max_areas"`
	MusicMaxEntries      int  `toml:"hub_music_max_entries"`
	GMGraceSeconds       int  `toml:"hub_gm_grace_seconds"`
	GMLeaveGraceSeconds  int  `toml:"hub_gm_leave_grace_seconds"`
	HidePlayerCounts     bool `toml:"hub_hide_player_counts"`
	AllowLobbyClaim      bool `toml:"hub_allow_lobby_claim"`
	ShowHubInAreaList    bool `toml:"hub_show_expand_in_area_list"`
	CollapseAnnounceSecs int  `toml:"hub_collapse_announce_seconds"`
	// HubExportBaseURL is the public http(s) origin used for temporary hub
	// download links (<base>/hub-export/<token>). Empty derives it from
	// advertise_hostname and the reverse-proxy / websocket port settings; when
	// that is empty too, /hub save link is unavailable and codes/JSON still work.
	HubExportBaseURL string `toml:"hub_export_base_url"`
	// HubExportRateLimit is how many temporary hub download links may be
	// created server-wide per HubExportRateWindowSeconds.
	HubExportRateLimit int `toml:"hub_export_rate_limit"`
	// HubExportRateWindowSeconds is the global export-link rate limit window.
	HubExportRateWindowSeconds int `toml:"hub_export_rate_window_seconds"`
	// HubExportLinkTTLSeconds is how long a temporary hub download stays
	// available before it is deleted (a download deletes it immediately).
	HubExportLinkTTLSeconds int `toml:"hub_export_link_ttl_seconds"`
	// HubExportMaxPending caps how many temporary hub downloads may exist at
	// the same time, bounding the memory they hold.
	HubExportMaxPending int `toml:"hub_export_max_pending"`
}

// Returns a default configuration.
func defaultConfig() *Config {
	return DefaultConfig()
}

// DefaultConfig returns the default server configuration. Exported for testing.
func DefaultConfig() *Config {
	return &Config{
		ServerConfig{
			Addr:                                 "",
			Port:                                 27016,
			AdvertiseHostname:                    "",
			Name:                                 "Unnamed Server",
			Desc:                                 "",
			MaxPlayers:                           100,
			MaxMsg:                               256,
			BotTextColor:                         "yellow",
			BotIniCharacter:                      "hans christian andersen (fgo)",
			BotEmote:                             "adult/normal",
			BanLen:                               "3d",
			EnableWS:                             false,
			WSPort:                               27017,
			EnableWSS:                            false,
			WSSPort:                              443,
			TLSCertPath:                          "",
			TLSKeyPath:                           "",
			ReverseProxyMode:                     false,
			ReverseProxyHTTPPort:                 80,
			ReverseProxyHTTPSPort:                443,
			MCLimit:                              16,
			MulticlientIPLimit:                   0,
			LockdownTTL:                          300,
			MaxDice:                              100,
			MaxSide:                              100,
			MaxStatement:                         10,
			RateLimit:                            20,
			RateLimitWindow:                      10,
			RateLimitKickAutoban:                 true,
			RateLimitKickAutobanThreshold:        2,
			RateLimitKickAutobanWindow:           600,
			RateLimitKickAutobanDuration:         "15m",
			RateLimitKickAutobanMinPlaytime:      1200, // 20 hours
			RateLimitKickAutobanLenientPlaytime:  120,  // 2 hours
			RateLimitKickAutobanLenientThreshold: 5,
			RaidGuardEnabled:                     false,
			RaidGuardMaxAction:                   "captcha",
			RaidGuardMinPlaytime:                 1200, // 20 hours -- never acted on
			RaidGuardLenientPlaytime:             120,  // 2 hours -- thresholds doubled
			RaidGuardLenientScale:                200,  // 2h+: needs twice the evidence
			RaidGuardStrictPlaytime:              15,   // under 15m of history = brand new
			RaidGuardStrictScale:                 70,
			RaidGuardUnderAttackScale:            70, // brand new: needs 30% less
			RaidGuardBanDuration:                 "30m",
			RaidGuardScoreWatch:                  40,
			RaidGuardScoreChallenge:              60,
			RaidGuardScoreSilence:                80,
			RaidGuardScoreKick:                   100,
			RaidGuardScoreBan:                    160,
			RaidGuardHeatHalfLife:                300,
			RaidGuardObjectionMinMsgs:            3,
			RaidGuardObjectionFraction:           0.8,
			RaidGuardFastCharPickMs:              250,
			RaidGuardFastSpeechMs:                1500,
			RaidGuardCharChurnMs:                 1000,
			RaidGuardNameChurnMax:                3,
			RaidGuardCorrWindow:                  30,
			RaidGuardCorrIPIDs:                   4,
			RaidGuardCorrIPIDsWeak:               2,
			RaidGuardCorrBreadth:                 3,
			RaidGuardCorrMinLen:                  15,
			RaidGuardCorrMaxEntries:              4096,
			RaidGuardArrivalBurst:                12,
			RaidGuardAutoLockdown:                false,
			RaidGuardSlurSevereWeight:            40,
			RaidGuardSlurFlaggedWeight:           20,
			RaidGuardModcallJoinMs:               2500,
			RaidGuardModcallDwell:                60,
			RaidGuardModcallWindow:               2400,
			RaidGuardModcallMinAttempts:          5,
			RaidGuardModcallFanout:               3,
			RaidGuardModcallNuke:                 true,
			RaidGuardRerollWindow:                600,
			RaidGuardRerollLimit:                 4,
			RaidGuardRerollMaxSession:            300,
			RaidGuardCCWindow:                    60,
			RaidGuardCCFlagWindow:                1800,
			RaidGuardCCFlagLimit:                 3,
			RaidGuardChallengeStrikes:            2,
			RaidGuardChallengeTimeout:            60,
			ModcallCooldown:                      0,
			ConnRateLimit:                        10,
			AdmissionNormalScale:                 100,
			ConnRateLimitWindow:                  10,
			ConnFloodAutoban:                     true,
			ConnFloodAutobanThreshold:            6,
			PacketFloodAutoban:                   true,
			RawPacketRateLimit:                   20,
			RawPacketRateLimitWindow:             2,
			OOCRateLimit:                         4,
			OOCRateLimitWindow:                   1,
			PingRateLimit:                        10,
			PingRateLimitWindow:                  5,
			NewIPIDOOCCooldown:                   10,
			NewIPIDICCooldown:                    10,
			NewIPIDModcallCooldown:               60,
			NewIPIDModcallLogLimit:               true,
			NewIPIDModcallMinAgeHours:            10,
			NewIPIDModcallBufferHours:            1,
			GlobalNewIPRateLimit:                 5,
			GlobalNewIPRateLimitWindow:           10,
			IPRetentionDays:                      0,
			WebAOAllowedOrigin:                   "web.aceattorneyonline.com",
			AutoModEnabled:                       false,
			AutoModWordlist:                      "banned_words.txt",
			AutoModAction:                        "shadow",
			AutoModNukeBanDuration:               "permanent",
			RandomSongCooldown:                   20,
			RandomSongCooldownDJ:                 5,
			RandomSongCooldownMod:                0,
			BotBanPlaytimeThreshold:              120,
			EnableTranslator:                     false,
			TranslatorAPIURL:                     "https://api-free.deepl.com/v2/translate",
			TranslatorAPIKey:                     "",
			TranslateCooldown:                    25,
			EnableCasino:                         false,
			CasinoEnabled:                        false,
			PebbleMode:                           false,
			PebbleEventChance:                    5,
			PebbleEventTimeoutMinutes:            5,
			EnableAccounts:                       true,
			RegisterCaptcha:                      true,
			JoinCaptcha:                          false,
			JoinCaptchaStrikes:                   3,
			JoinCaptchaTimeout:                   180,
			JoinCaptchaMuteTimeout:               300,
			JoinCaptchaKinds:                     nil,
			JoinCaptchaRemember:                  true,
			JoinCaptchaMinPlaytime:               300,
			JoinCaptchaAction:                    "mute",
			JoinCaptchaQuestions:                 "captcha_questions.txt",
			JoinCaptchaCustomOnly:                false,
			JoinCaptchaSecret:                    "",
			JoinCaptchaRotate:                    3600,
			CaptchaPlugin:                        "",
			CaptchaPluginTimeout:                 3000,
			JoinCaptchaPopup:                     true,
			Halloween:                            false,
			JoinPopup:                            false,
			JoinPopupMessage:                     "",
			EnableCommunityVote:                  false,
			EnablePairGroups:                     true,
			PairFollow:                           true,
			PairWide:                             true,
			PairCommentary:                       false,
			PairGroupSize:                        8,
			PairInvitationSeconds:                60,
			PairCommentLength:                    120,
			VoteThreshold:                        3,
			VoteThresholdPercent:                 66,
			VoteUserCooldown:                     600,
			VoteGlobalCooldown:                   300,
			VoteDuration:                         120,
			VoteActions:                          []string{"kick"},
			VoteMuteDuration:                     300,
			YouTubePlayPrefix:                    "",
			YouTubeDownloadDestination:           "",
			YouTubeMaxDurationSeconds:            600,
			YouTubeCookiesPath:                   "",
		},
		LogConfig{
			BufSize:              0,
			LogLevel:             "info",
			LogDir:               "logs",
			LogMethods:           []string{"stdout"},
			EnableAreaLogging:    false,
			EnableNetworkLogging: false,
		},
		MSConfig{
			Advertise: false,
			MSAddr:    "",
			Addrs:     []string{"https://servers.aceattorneyonline.com/servers", "https://servers.umineko.online/servers"},
		},
		DiscordConfig{
			BotToken:  "",
			GuildID:   "",
			ModRoleID: "",
		},
		DefaultMudaeConfig(),
		HubConfig{
			EnableHub:                  false,
			MaxHubs:                    50,
			MaxAreas:                   8,
			MusicMaxEntries:            200,
			GMGraceSeconds:             600,
			GMLeaveGraceSeconds:        60,
			HidePlayerCounts:           false,
			AllowLobbyClaim:            false,
			ShowHubInAreaList:          true,
			CollapseAnnounceSecs:       10,
			HubExportBaseURL:           "",
			HubExportRateLimit:         3,
			HubExportRateWindowSeconds: 60,
			HubExportLinkTTLSeconds:    300,
			HubExportMaxPending:        16,
		},
	}
}

// CasinoOn reports whether the legacy Nyathena Chips casino is enabled.
// Either the canonical casino_enabled flag or the legacy enable_casino alias
// turns it on. Safe to call on a nil receiver.
func (conf *Config) CasinoOn() bool {
	return conf != nil && (conf.EnableCasino || conf.CasinoEnabled)
}

// PebbleOn reports whether Pebble Mode is enabled. Safe to call on a nil
// receiver.
func (conf *Config) PebbleOn() bool {
	return conf != nil && conf.PebbleMode
}

// MudaeOn reports whether the MUDAE character-collection system is enabled.
// Safe to call on a nil receiver.
func (conf *Config) MudaeOn() bool {
	return conf != nil && conf.MudaeConfig.Enabled
}

// Load reads the server's main configuration file. The file is repaired first
// if it was saved with a BOM or as UTF-16 (see decodeTOMLFile).
func (conf *Config) Load() error {
	_, err := decodeTOMLFile(ConfigPath+"/config.toml", conf)
	if err != nil {
		return err
	}
	return nil
}

// GetConfig returns the server's config options.
func GetConfig() (*Config, error) {
	conf := defaultConfig()
	err := conf.Load()

	if err != nil {
		return nil, err
	}

	return conf, nil
}

// LoadMusic reads the server's music file, returning it's contents.
func LoadMusic() ([]string, error) {
	var musicList []string
	f, err := os.Open(ConfigPath + "/music.txt")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	in := bufio.NewScanner(f)
	for in.Scan() {
		musicList = append(musicList, in.Text())
	}
	if len(musicList) == 0 {
		return nil, fmt.Errorf("empty musiclist")
	}
	if strings.ContainsRune(musicList[0], '.') {
		musicList = append([]string{"Songs"}, musicList...)
	}
	return musicList, nil
}

// LoadCDNs reads the CDN whitelist from cdns.txt.
// Returns an empty slice (no error) if the file does not exist.
// Lines starting with # and blank lines are skipped.
func LoadCDNs() []string {
	f, err := os.Open(ConfigPath + "/cdns.txt")
	if err != nil {
		return nil
	}
	defer f.Close()
	var list []string
	in := bufio.NewScanner(f)
	for in.Scan() {
		line := strings.TrimSpace(in.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		list = append(list, strings.ToLower(line))
	}
	return list
}

// LoadFile reads a server file, returning it's contents.
func LoadFile(file string) ([]string, error) {
	var l []string
	f, err := os.Open(ConfigPath + file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	in := bufio.NewScanner(f)
	lineNo := 0
	skipped := 0
	for in.Scan() {
		lineNo++
		line := in.Text()
		// AO2 list packets (SC, SM, etc.) are emitted on the WebSocket as text
		// frames, which RFC 6455 requires to be valid UTF-8. A single Latin-1 /
		// Shift-JIS / cp1252 byte anywhere in the list aborts the entire frame
		// with a StatusProtocolError close from the browser — the symptom is
		// "every WebAO client disconnects mid-handshake". Skip the bad line and
		// log its number so the operator can fix the source file.
		if !utf8.ValidString(line) {
			logger.LogWarningf("settings: %v line %d contains invalid UTF-8, skipped: %q", file, lineNo, line)
			skipped++
			continue
		}
		// AO2 packets use '#' as the field delimiter and '#%' as the packet
		// terminator. A '#' inside any list entry (character name, music filename,
		// etc.) splits it into two protocol fields, injecting a phantom entry and
		// shifting every subsequent ID by one — the symptom is character-selection
		// failures and dropped IC messages for all characters after the bad entry.
		if strings.ContainsRune(line, '#') {
			logger.LogWarningf("settings: %v line %d contains '#' which breaks AO2 protocol packets, skipped: %q", file, lineNo, line)
			skipped++
			continue
		}
		l = append(l, line)
	}
	if skipped > 0 {
		logger.LogWarningf("settings: %v had %d invalid-UTF-8 line(s) removed; re-save the file as UTF-8 to keep them", file, skipped)
	}
	return l, nil
}

// LoadAreas reads the server's area configuration file, returning it's contents.
func LoadAreas() ([]area.AreaData, error) {
	var conf struct {
		Area []area.AreaData
	}
	_, err := decodeTOMLFile(ConfigPath+"/areas.toml", &conf)
	if err != nil {
		return conf.Area, err
	}
	if len(conf.Area) == 0 {
		return conf.Area, fmt.Errorf("empty arealist")
	}
	return conf.Area, nil
}

// LoadAreas reads the server's role configuration file, returning it's contents.
func LoadRoles() ([]permissions.Role, error) {
	var conf struct {
		Role []permissions.Role
	}
	_, err := decodeTOMLFile(ConfigPath+"/roles.toml", &conf)
	if err != nil {
		return conf.Role, err
	}
	if len(conf.Role) == 0 {
		return conf.Role, fmt.Errorf("empty rolelist")
	}
	return conf.Role, nil
}
