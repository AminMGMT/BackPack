package client

import (
	"errors"

	"github.com/backpack/backpack/internal/plain/core"
	"github.com/backpack/backpack/internal/utils/network"
	"github.com/sirupsen/logrus"
)

// proveFailed reports a handshake that failed, and whether the dialer is to
// stop because the tunnel moves to the v2.0.0 engine.
//
// A server that twice does not answer predates the handshake: it runs v2.0.0,
// whose engine proves both ends too, so moving there gives nothing up. A wrong
// answer never moves the tunnel.
func proveFailed(logger *logrus.Logger, err error, unanswered *int, onLegacy func()) bool {
	if errors.Is(err, core.ErrNotProven) {
		logger.Errorf("control channel refused: %v. Behind a CDN or a proxy that ends the TLS, set simple_auth = true on both ends", err)
		return false
	}
	logger.Warnf("control channel: %v", err)
	*unanswered++
	if *unanswered < network.PeerAuthMissThreshold || onLegacy == nil {
		return false
	}
	logger.Info("the Iran server does not take this handshake: using the v2.0.0 engine, which proves both ends too")
	onLegacy()
	return true
}
