package cores

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMove: a new version that runs stays (and older ones than the one before go); one that does not gives
// way to the version before, with its processes restarted once more; what did not run before says nothing.
func TestMove(t *testing.T) {
	base := t.TempDir()
	have := func(vs ...string) {
		t.Helper()
		for _, v := range vs {
			dir := Dir(base, "realm", v)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "realm"), []byte("x"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	have("2.9.4", "2.9.5", "2.9.6", "2.9.7")
	if err := switchCore(base, "realm", "2.9.5"); err != nil {
		t.Fatal(err)
	}
	var ran []string
	var bad []string
	move := func(v string, up ...string) (string, int, error) {
		ran = nil
		return Move{Base: base, Name: "realm", Version: v, Up: up, Unsteady: func(names []string) []string {
			if len(names) == 0 {
				return nil
			}
			return bad
		}, Why: func(string) string { return "unknown field" },
			Restart: func() (int, error) { ran = append(ran, Current(base, "realm")); return 1, nil }}.Do(t.Context())
	}
	if prev, n, err := move("2.9.6", "realm-1"); prev != "2.9.5" || n != 1 || err != nil || Current(base, "realm") != "2.9.6" {
		t.Errorf("one that runs: %q %d %v, now %s", prev, n, err, Current(base, "realm"))
	}
	if _, err := os.Stat(Dir(base, "realm", "2.9.4")); !errors.Is(err, os.ErrNotExist) {
		t.Error("versions older than the one before are kept")
	}
	have("2.9.7")
	bad = []string{"realm-1"}
	_, n, err := move("2.9.7", "realm-1")
	if err == nil || !strings.Contains(err.Error(), "rolled back to 2.9.6: unknown field") || n != 0 {
		t.Errorf("one that does not run: %d %v", n, err)
	}
	if Current(base, "realm") != "2.9.6" || strings.Join(ran, " ") != "2.9.7 2.9.6" {
		t.Errorf("after going back: %s, restarted with %v", Current(base, "realm"), ran)
	}
	if _, _, err := move("2.9.7"); err != nil {
		t.Errorf("nothing ran before, so nothing says the new one is bad: %v", err)
	}
}
