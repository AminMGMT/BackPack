package manage

import (
	"fmt"

	"github.com/backpack/backpack/config"
)

// supportsAddressHealth reports whether automatic failover between addresses
// can judge this tunnel. It scores an address by ping and by connecting to its
// tunnel port, and only a TCP port can be asked that way. On KCP, QUIC and the
// raw-packet carriers an address that answers ping and serves nothing counts as
// healthy, and the switch moves a working tunnel onto it.
func supportsAddressHealth(s *TunnelSpec) bool {
	fallbacks := make([]config.TransportType, 0, len(s.FallbackTransports))
	for _, f := range s.FallbackTransports {
		fallbacks = append(fallbacks, config.TransportType(f))
	}
	return config.ChainHasTCPControl(config.TransportType(s.Transport), fallbacks)
}

var errNoAddressHealth = fmt.Errorf("automatic failover needs a transport with a TCP tunnel port " +
	"(tcp, tcpmux, ws, wss, wsmux, wssmux, stealth or udp) in the chain: on this one an address that " +
	"answers ping but serves nothing would be taken as healthy. Backup addresses still work when a connection fails")
