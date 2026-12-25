// The Manage screen: everything that acts on a tunnel that already exists.

package menu

import (
	"fmt"

	"github.com/backpack/backpack/internal/manage"
	"github.com/backpack/backpack/internal/tui"
)

// manageMenu is main-menu item 3.
func manageMenu() {
	for {
		tui.Clear()
		idx := tui.ChooseOpt("Manage", []tui.Option{
			{Title: "Manage Tunnels", Desc: "edit, start/stop, log, delete", Group: "Tunnels"},
			{Title: "Set Up From A Link", Desc: "paste the other server's link", Group: "Tunnels"},
			{Title: "Restart All", Desc: "every tunnel at once", Group: "Tunnels"},
			{Title: "Auto Refresh", Desc: "restart all every N hours — " + refreshLabel(), Group: "Tunnels"},
			{Title: "Status", Desc: "live tunnel table", Group: "Watch"},
			{Title: "Tunnel Metrics", Desc: "traffic, loss, FEC", Group: "Watch"},
			{Title: "Health Check", Desc: "problems and fixes", Group: "Watch"},
			{Title: "Ping All", Desc: "latency and loss to every tunnel's far end", Group: "Watch"},
			{Title: "Exit Health", Desc: "rank the Iran addresses", Group: "Watch"},
			{Title: "Link Test", Desc: "latency, loss, a transport for it", Group: "Test"},
			{Title: "IP Spoofing Tester", Desc: "which forged sources pass", Group: "Test"},
			{Title: "Built-in Proxy", Desc: "SOCKS5/HTTP backend — " + proxyLabel(), Group: "Tools"},
			{Title: "File Locations", Desc: "configs, services, backups", Group: "Tools"},
		})

		switch idx {
		case 0:
			manage.ManageTunnels()
		case 1:
			manage.SetupFromLink()
		case 2:
			ok, failed := manage.RestartAll()
			tui.Success(fmt.Sprintf("Restarted %d Tunnels (%d Failed).", ok, failed))
			tui.PressEnter()
		case 3:
			autoRefreshMenu()
		case 4:
			manage.StatusLive()
		case 5:
			manage.TunnelMetrics()
		case 6:
			manage.HealthCheck()
		case 7:
			manage.PingAllMenu()
		case 8:
			manage.ExitHealth()
		case 9:
			manage.LinkTest()
		case 10:
			manage.SpoofTest()
		case 11:
			builtinProxyMenu()
		case 12:
			manage.FileLocations()
		default:
			return
		}
	}
}
