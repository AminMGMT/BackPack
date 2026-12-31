package manage

import (
	"strings"
	"testing"

	"github.com/backpack/backpack/config"
)

func nativeKernelConfig() config.Config {
	return config.Config{Kernel: config.KernelConfig{Method: "ipip", Role: "iran", LocalAddr: "192.0.2.1", RemoteAddr: "192.0.2.2",
		LocalIP: "10.77.1.1/30", PeerIP: "10.77.1.2", Token: strings.Repeat("k", 48)}}
}

func TestPanelShowsAKernelTunnelWithNothingToChangeItInto(t *testing.T) {
	s, ok := nativeSettings("k", nativeKernelConfig())
	if !ok || s.Carrier != "kernel-ipip" || s.Side != "iran" || !s.HoldsPorts || !s.Kernel || s.Token != "" || len(s.Carriers) != 1 {
		t.Fatalf("settings = %+v ok=%v", s, ok)
	}
	if _, ok := nativeSettings("x", config.Config{}); ok {
		t.Fatal("a config with no native engine was taken for one")
	}
}

func TestPanelEditsAKernelTunnelsPortsAndLimitsOnly(t *testing.T) {
	ports, udp, pp, max := "8080=8081", "both", true, 50
	body, ok, err := nativeEditBody(nativeKernelConfig(), DirectEdit{Ports: &ports, PortProtocol: &udp, ProxyProtocol: &pp, MaxConnections: &max})
	if !ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	for _, want := range []string{"8080=8081", "accept_udp = true", "proxy_protocol = true", "max_connections = 50"} {
		if !strings.Contains(body, want) {
			t.Errorf("edited file lacks %q:\n%s", want, body)
		}
	}
	cfg := nativeKernelConfig()
	cfg.Kernel.ProxyProtocol = true
	if s, ok := nativeSettings("k", cfg); !ok || !s.ProxyProtocol {
		t.Fatalf("expected proxyProtocol=true in settings, got %+v ok=%v", s, ok)
	}
	carrier := "gre"
	if _, _, err := nativeEditBody(nativeKernelConfig(), DirectEdit{Carrier: &carrier}); err == nil {
		t.Fatal("a kernel tunnel was moved onto another carrier")
	}
	kharej := nativeKernelConfig()
	kharej.Kernel.Role = "kharej"
	if _, _, err := nativeEditBody(kharej, DirectEdit{Ports: &ports}); err == nil {
		t.Fatal("the kharej end was given forwarded ports")
	}
}
