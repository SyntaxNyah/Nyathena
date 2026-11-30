package athena

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/MangosArentLiterature/Athena/internal/logger"
)

func auditLogTestFile(t *testing.T, content string) {
	t.Helper()
	prevPath := logger.LogPath
	logger.LogPath = t.TempDir()
	t.Cleanup(func() { logger.LogPath = prevPath })

	if err := os.WriteFile(filepath.Join(logger.LogPath, "audit.log"), []byte(content), 0644); err != nil {
		t.Fatalf("write audit.log: %v", err)
	}
}

func TestGetAuditLogNewestFirstAcrossChunks(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 2000; i++ {
		fmt.Fprintf(&b, "[2026/11/30] 12:00:00 | MOD | entry-%05d | %s\n", i, strings.Repeat("x", 40))
	}
	// Deliberately omit the trailing newline: the last line is still a line.
	auditLogTestFile(t, strings.TrimSuffix(b.String(), "\n"))

	got := NewServerAdapter().GetAuditLog("", 5)
	if len(got) != 5 {
		t.Fatalf("got %d entries, want 5", len(got))
	}
	for idx, want := range []string{"entry-01999", "entry-01998", "entry-01997", "entry-01996", "entry-01995"} {
		if !strings.Contains(got[idx], want) {
			t.Fatalf("entry %d = %q, want to contain %q", idx, got[idx], want)
		}
	}
}

func TestGetAuditLogFilterWalksBack(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 2000; i++ {
		fmt.Fprintf(&b, "[2026/11/30] 12:00:00 | MOD | entry-%05d | %s\n", i, strings.Repeat("x", 40))
	}
	auditLogTestFile(t, b.String())

	got := NewServerAdapter().GetAuditLog("ENTRY-00010", 1)
	if len(got) != 1 {
		t.Fatalf("got %d entries, want 1", len(got))
	}
	if !strings.Contains(got[0], "entry-00010") {
		t.Fatalf("filtered entry = %q", got[0])
	}
}

func TestGetAuditLogHandlesLongLineAcrossChunkBoundary(t *testing.T) {
	long := "[2026/11/30] 12:00:00 | MOD | " + strings.Repeat("A", auditTailChunk+100)
	auditLogTestFile(t, long+"\nshort\n")

	got := NewServerAdapter().GetAuditLog("", 2)
	if len(got) != 2 {
		t.Fatalf("got %d entries, want 2", len(got))
	}
	if got[0] != "short" {
		t.Fatalf("newest line = %q, want short", got[0])
	}
	if got[1] != long {
		t.Fatalf("long line was not reconstructed across the chunk boundary")
	}
}

func TestGetAuditLogEmptyFile(t *testing.T) {
	auditLogTestFile(t, "")
	if got := NewServerAdapter().GetAuditLog("", 10); got != nil {
		t.Fatalf("empty audit log returned %v, want nil", got)
	}
}

// TestReadAuditTailMatchesNaiveTail drives the reverse reader at every tiny
// chunk size (including one byte, which forces the carry path hardest) and
// compares it with a straightforward full-file scan.
func TestReadAuditTailMatchesNaiveTail(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	lines := make([]string, 0, 12)
	for i := 0; i < 10; i++ {
		line := fmt.Sprintf("[2026/11/30] 12:00:00 | MOD | line-%02d | %s",
			i, strings.Repeat("x", rng.Intn(80)))
		if i == 2 {
			line += " needle"
		}
		lines = append(lines, line)
	}
	// One line deliberately crosses every tested window size.
	lines = append(lines,
		"[2026/11/30] 12:00:00 | MOD | long | "+strings.Repeat("y", 300),
		"[2026/11/30] 12:00:00 | MOD | Ünicode-entry",
	)

	naive := func(filter string, limit int) []string {
		needle := strings.ToLower(filter)
		out := make([]string, 0, limit)
		for i := len(lines) - 1; i >= 0 && len(out) < limit; i-- {
			if needle != "" && !strings.Contains(strings.ToLower(lines[i]), needle) {
				continue
			}
			out = append(out, lines[i])
		}
		return out
	}

	for _, trailingNewline := range []bool{true, false} {
		content := strings.Join(lines, "\n")
		if trailingNewline {
			content += "\n"
		}
		auditLogTestFile(t, content)

		f, err := os.Open(filepath.Join(logger.LogPath, "audit.log"))
		if err != nil {
			t.Fatalf("open audit.log: %v", err)
		}
		info, err := f.Stat()
		if err != nil {
			f.Close()
			t.Fatalf("stat audit.log: %v", err)
		}

		for _, filter := range []string{"", "needle", "ünicode"} {
			for limit := 1; limit <= len(lines)+1; limit++ {
				want := naive(filter, limit)
				for chunkSize := 1; chunkSize <= 9; chunkSize++ {
					got, err := readAuditTailSize(f, info.Size(), filter, limit, chunkSize)
					if err != nil {
						f.Close()
						t.Fatalf("readAuditTailSize(filter=%q, limit=%d, chunk=%d): %v",
							filter, limit, chunkSize, err)
					}
					if !reflect.DeepEqual(got, want) {
						f.Close()
						t.Fatalf("filter=%q limit=%d chunk=%d trailingNewline=%v\n got: %#v\nwant: %#v",
							filter, limit, chunkSize, trailingNewline, got, want)
					}
				}
			}
		}
		f.Close()
	}
}
