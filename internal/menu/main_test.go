package menu

import (
	"os"
	"path/filepath"
	"testing"
)

// The screens these tests draw reach for the machine's crontab, and Auto
// Refresh takes the "0" that leaves every other screen as "off" and writes it.
// So the package runs against a crontab of its own, which is empty and keeps
// nothing.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "menu-test-bin")
	if err != nil {
		panic(err)
	}
	stub := "#!/bin/sh\nif [ \"$1\" = -l ]; then echo 'no crontab for test' >&2; exit 1; fi\ncat >/dev/null\n"
	if err := os.WriteFile(filepath.Join(dir, "crontab"), []byte(stub), 0o755); err != nil {
		panic(err)
	}
	os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
