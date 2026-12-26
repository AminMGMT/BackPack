package metrics

import (
	"os"
	"path/filepath"
	"testing"
)

func TestALinkMadeAgainKeepsWhatItCarried(t *testing.T) {
	dir := t.TempDir()
	old := netClassDir
	netClassDir = dir
	t.Cleanup(func() { netClassDir = old })
	stats := filepath.Join(dir, "bpk0", "statistics")
	set := func(v string) {
		if err := os.MkdirAll(stats, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(stats, "rx_bytes"), []byte(v+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	in, out := LinkCounters("bpk0")
	for _, step := range []struct {
		write string
		want  uint64
	}{{"", 0}, {"100", 100}, {"250", 250}, {"gone", 250}, {"40", 290}, {"60", 310}} {
		switch step.write {
		case "":
		case "gone":
			if err := os.RemoveAll(filepath.Join(dir, "bpk0")); err != nil {
				t.Fatal(err)
			}
		default:
			set(step.write)
		}
		if got := in(); got != step.want {
			t.Errorf("after %q: %d, want %d", step.write, got, step.want)
		}
	}
	if out() != 0 {
		t.Error("a counter that is not there read as traffic")
	}
}
