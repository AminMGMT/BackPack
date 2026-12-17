package webui

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func useTempConfig(t *testing.T) {
	t.Helper()
	prev := configOverride
	configOverride = filepath.Join(t.TempDir(), "webui.json")
	t.Cleanup(func() { configOverride = prev })
}

// A path that was saved but not applied must say so. The restart's error used
// to be dropped, so the menu printed the new address for a panel that was
// still answering on the old one.
func TestAFailedPanelRestartIsReportedAfterTheSettingIsSaved(t *testing.T) {
	useTempConfig(t)
	old := restartUnit
	defer func() { restartUnit = old }()
	restartUnit = func(string) error { return errors.New("Unit not found") }

	c, err := SetBasePath("moved-panel")
	if err == nil {
		t.Fatal("the failed restart was swallowed")
	}
	for _, want := range []string{"saved", "did not restart", "systemctl restart"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not say %q", err, want)
		}
	}
	if c.BasePath != "moved-panel" || Load().BasePath != "moved-panel" {
		t.Errorf("the path was not saved: %q / %q", c.BasePath, Load().BasePath)
	}
}

func TestASuccessfulPanelRestartIsNotAnError(t *testing.T) {
	useTempConfig(t)
	old := restartUnit
	defer func() { restartUnit = old }()
	restartUnit = func(string) error { return nil }
	if _, err := SetBasePath("fine-path"); err != nil {
		t.Fatal(err)
	}
}
