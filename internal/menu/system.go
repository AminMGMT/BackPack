// Machine-level screens: the auto-refresh schedule, kernel and socket tuning,
// and uninstall.

package menu

import (
	"fmt"
	"os"

	"github.com/backpack/backpack/internal/app"
	"github.com/backpack/backpack/internal/manage"
	"github.com/backpack/backpack/internal/optimize"
	"github.com/backpack/backpack/internal/schedule"
	"github.com/backpack/backpack/internal/telegram"
	"github.com/backpack/backpack/internal/tui"
	"github.com/backpack/backpack/internal/webui"
)

// autoRefreshMenu lives under Manage.
func autoRefreshMenu() {
	tui.Clear()
	tui.Title("Auto Refresh Schedule")
	fmt.Println()
	tui.Info(fmt.Sprintf("Now: %s", refreshLabel()))
	fmt.Println()
	hours := tui.PromptInt("Restart Every (Hours, 0 = Off)", schedule.AutoRefreshHours())
	if err := schedule.SetAutoRefresh(hours); err != nil {
		tui.Error("Failed: " + err.Error())
	} else if hours <= 0 {
		tui.Success("Auto Refresh Off.")
	} else {
		// What the crontab will actually do, which is not always what was
		// typed: cron cannot say "every 36 hours", so anything above a day is
		// rounded down to whole days. Reporting the number that was asked for
		// would be repeating it back rather than confirming it.
		eff := schedule.EffectiveHours(hours)
		if eff != hours {
			tui.Info(fmt.Sprintf("Above 24 Hours It Is Whole Days: %d → %d.", hours, eff))
		}
		tui.Success(fmt.Sprintf("All Tunnels Restart Every %d Hour(s).", eff))
	}
	tui.PressEnter()
}

// optimizeMenu is main-menu item 7.
func optimizeMenu() {
	for {
		tui.Clear()
		st := manage.CurrentTuning()
		hc := "off"
		if st.HighConcurrency {
			hc = "on — source ports " + st.HighConcurrencyRange
		}
		idx := tui.ChooseOpt("Optimize", []tui.Option{
			{Title: "Apply Network Optimizations", Desc: "BBR, buffers, file limits"},
			{Title: "High-Concurrency Profile", Desc: "many connections: wider source ports — " + hc},
		})
		switch idx {
		case 0:
			applyOptimizationsMenu()
		case 1:
			highConcurrencyMenu(st)
		default:
			return
		}
	}
}

func applyOptimizationsMenu() {
	tui.Clear()
	tui.Title("Optimize — BBR, Buffers, Limits")
	fmt.Println()
	if !tui.Confirm("Apply Network Optimizations", true) {
		return
	}
	fmt.Println()
	optimize.Apply(func(line string) { tui.Info("• " + line) }, manage.ReservedPorts())
	fmt.Println()
	tui.Warn("Reboot To Fully Apply File Limits.")
	tui.PressEnter()
}

// highConcurrencyMenu turns the opt-in profile on or off. It is the menu's
// side of `backpack tune high-concurrency` and `backpack tune restore`.
func highConcurrencyMenu(st manage.TuningState) {
	tui.Clear()
	tui.Title("High-Concurrency Profile")
	fmt.Println()
	tui.Info("Widens The Source Ports To " + st.HighConcurrencyRange + " For A Server Carrying Very Many")
	tui.Info("Connections. Every Port A Tunnel Listens On Stays Reserved; Tunnels And")
	tui.Info("The Restart Schedule Are Not Touched. Busy-Poll Settings Are Turned Off.")
	fmt.Println()
	if st.HighConcurrency {
		tui.Info("It Is On Now.")
		if !tui.Confirm("Put The Original Port Range Back", false) {
			return
		}
		if err := manage.RestoreHighConcurrency(); err != nil {
			tui.Error(err.Error())
		} else {
			tui.Success("Original Port Range, Reservations And Busy-Poll Settings Restored.")
		}
		tui.PressEnter()
		return
	}
	if !tui.Confirm("Turn It On", false) {
		return
	}
	reserved, err := manage.EnableHighConcurrency()
	if err != nil {
		tui.Error(err.Error())
	} else {
		tui.Success("On. Reserved Ports: " + reserved)
		tui.Info("Applied Live And Saved For Boot. Existing Sockets Keep Their Old Busy-Read Option Until They Reconnect.")
	}
	tui.PressEnter()
}

// uninstallMenu is main-menu item 10.
func uninstallMenu() {
	tui.Clear()
	tui.Title("Uninstall Backpack")
	fmt.Println()
	tui.Warn("Removes Everything: Tunnels, Configs, The Binary And " + app.InstallDir + " (Backups Too).")
	if !tui.Confirm("Are You Sure", false) {
		return
	}

	// Capture the install path before we delete the config that records it.
	repo := manage.InstallPath()
	if repo == "" {
		repo = app.InstallDir
	}

	// Uninstalling must not leave the machine's port policy changed.
	if optimize.HighConcurrencyEnabled() {
		if err := optimize.RestoreHighConcurrency(); err != nil {
			tui.Error("Could Not Restore The Original Port Policy: " + err.Error())
			return
		}
	}
	for _, t := range manage.List() {
		_ = manage.Delete(t.Name)
	}
	_ = webui.Disable()
	_ = manage.DisableMonitorService()
	_ = schedule.SetAutoRefresh(0)
	_ = telegram.Disable()
	os.RemoveAll(app.ConfigDir)
	if err := os.Remove(app.BinPath); err != nil {
		tui.Warn("Could Not Remove " + app.BinPath + " — Remove It By Hand.")
	}
	if repo != "" && repo != "/" && repo != os.Getenv("HOME") {
		if err := os.RemoveAll(repo); err != nil {
			tui.Warn("Could Not Remove " + repo + " — Remove It By Hand.")
		} else {
			tui.Info("Removed: " + repo)
		}
	}
	tui.Success("Uninstalled. Goodbye!")
	os.Exit(0)
}
