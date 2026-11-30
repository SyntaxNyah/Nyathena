package bot

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestParseAuditLineFormats(t *testing.T) {
	entry := parseAuditLine("[2026/11/30] 12:34:56 | BAN | IPID:abc | spam | By: Mod")
	if entry.action != "BAN" {
		t.Fatalf("action = %q, want BAN", entry.action)
	}
	if !entry.hasTime {
		t.Fatal("expected a time-bearing audit line")
	}
	if got := entry.when.UTC().Format("2006-01-02 15:04:05"); got != "2026-11-30 12:34:56" {
		t.Fatalf("timestamp = %q, want 2026-11-30 12:34:56", got)
	}
	if entry.details != "IPID:abc | spam | By: Mod" {
		t.Fatalf("details = %q", entry.details)
	}

	punish := parseAuditLine("[2026/11/30] PUNISH: Alice (UID 1, IPID abc) applied 'x'")
	if punish.action != "PUNISH" {
		t.Fatalf("PUNISH action = %q", punish.action)
	}
	if punish.hasTime {
		t.Fatal("PUNISH entries should use a date-only timestamp")
	}
	if got := punish.when.UTC().Format("2006-01-02"); got != "2026-11-30" {
		t.Fatalf("PUNISH date = %q", got)
	}
	if !strings.Contains(punish.details, "Alice") {
		t.Fatalf("PUNISH details = %q", punish.details)
	}

	raw := parseAuditLine("unstructured audit text")
	if raw.action != "" || raw.details != "unstructured audit text" {
		t.Fatalf("raw entry = %+v", raw)
	}
}

func TestFormatAuditLineReadable(t *testing.T) {
	got := formatAuditLine("[2026/11/30] 12:34:56 | BAN | IPID:abc | spam *now* | By: Mod")
	for _, want := range []string{
		"<t:",
		"**🔨 BAN**",
		"IPID `abc`",
		`spam \*now\*`,
		"By **Mod**",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("formatAuditLine() = %q, missing %q", got, want)
		}
	}
}

func TestFormatModAuditLineReadable(t *testing.T) {
	got := formatAuditLine("[2026/11/30] 12:34:56 | MOD | Phoenix | abc123 | Alice | muted Bob for spam")
	for _, want := range []string{
		"**🛠️ MOD**",
		"Phoenix (Alice)",
		"IPID `abc123`",
		"muted Bob for spam",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("formatAuditLine() = %q, missing %q", got, want)
		}
	}
}

func TestChunkAuditEntriesPreservesOrderingAndBudget(t *testing.T) {
	entries := []string{"alpha", "bravo", "charlie", "delta"}
	pages := chunkAuditEntries(entries, 10)
	if got, want := strings.Join(pages, "\n"), strings.Join(entries, "\n"); got != want {
		t.Fatalf("chunked text = %q, want %q", got, want)
	}
	for idx, page := range pages {
		if got := utf8.RuneCountInString(page); got > 10 {
			t.Fatalf("page %d has %d runes, want <= 10", idx, got)
		}
	}
}

func TestChunkAuditEntriesSplitsOversizedEntry(t *testing.T) {
	long := strings.Repeat("x", 25)
	pages := chunkAuditEntries([]string{long}, 10)
	if len(pages) != 3 {
		t.Fatalf("got %d pages, want 3", len(pages))
	}
	if got := strings.Join(pages, ""); got != long {
		t.Fatalf("split text lost data: %q", got)
	}
}

func TestAuditFooter(t *testing.T) {
	if got := auditFooter(10, 50, 1, 3); !strings.Contains(got, "10 matching entries") || !strings.Contains(got, "page 1/3") {
		t.Fatalf("footer = %q", got)
	}
	if got := auditFooter(50, 50, 2, 2); !strings.Contains(got, "latest 50") || !strings.Contains(got, "page 2/2") {
		t.Fatalf("footer = %q", got)
	}
}

func TestAuditOutputNeedsAttachment(t *testing.T) {
	if auditOutputNeedsAttachment([]string{"short", "entries"}) {
		t.Fatal("small output should stay inline")
	}
	long := strings.Repeat("x", auditInlineMaxRunes+1)
	if !auditOutputNeedsAttachment([]string{long}) {
		t.Fatal("oversized output should use the attachment path")
	}
}

func TestAuditPreviewIsBounded(t *testing.T) {
	entries := []string{
		"[2026/11/30] 12:00:01 | BAN | IPID:abc | reason",
		"[2026/11/30] 12:00:00 | WARN | IPID:def | reason",
		strings.Repeat("x", 3000),
	}
	got := auditPreview(entries, 120)
	if got == "" {
		t.Fatal("preview should include at least the first entry")
	}
	if utf8.RuneCountInString(got) > 120 {
		t.Fatalf("preview has %d runes, want <= 120", utf8.RuneCountInString(got))
	}
}
