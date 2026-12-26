package e2e

import (
	"fmt"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"
)

// Users already waiting when a mux session comes up get their stream opened the
// moment the upgrade is done. On wsmux and wssmux those first bytes reached the
// kharej together with the upgrade response and were lost, and the connection
// was never answered.
func TestUsersWaitingForASessionAreAllAnswered(t *testing.T) {
	if testing.Short() {
		t.Skip("starts real engines")
	}
	bin := currentBinary(t)
	for _, transport := range []string{"wsmux", "wssmux"} {
		t.Run(transport, func(t *testing.T) {
			backend := startEchoBackend(t).addr
			dir := t.TempDir()
			tunnelPort, entryPort := freePort(t), freePort(t)
			const common = "token = \"early-bytes-token-0123456789\"\nlog_level = \"error\"\nskip_optz = true\nmux_version = 1\n"
			srv := filepath.Join(dir, "srv.toml")
			writeFile(t, srv, fmt.Sprintf("[server]\nbind_addr = \"127.0.0.1:%d\"\ntransport = \"%s\"\nports = [\"%d=%s\"]\nmux_con = 2\n%s",
				tunnelPort, transport, entryPort, backend, common))
			cli := filepath.Join(dir, "cli.toml")
			writeFile(t, cli, fmt.Sprintf("[client]\nremote_addr = \"127.0.0.1:%d\"\ntransport = \"%s\"\nretry_interval = 1\nconnection_pool = 4\n%s",
				tunnelPort, transport, common))
			entry := net.JoinHostPort("127.0.0.1", fmt.Sprint(entryPort))
			startEngine(t, bin, srv)
			time.Sleep(700 * time.Millisecond)
			startEngine(t, bin, cli)

			// Far more than the first pool holds, so sessions are asked for
			// while users wait, again and again.
			deadline := time.Now().Add(15 * time.Second)
			for askEcho(entry, time.Second) != nil {
				if time.Now().After(deadline) {
					t.Fatal("the tunnel never carried traffic")
				}
				time.Sleep(200 * time.Millisecond)
			}
			const users = 64
			for round := range 3 {
				var open []net.Conn
				for range users {
					c, err := net.DialTimeout("tcp", entry, 5*time.Second)
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { _ = c.Close() })
					_ = c.SetDeadline(time.Now().Add(10 * time.Second))
					if _, err := c.Write([]byte("x")); err != nil {
						t.Fatal(err)
					}
					open = append(open, c)
				}
				unanswered := 0
				for _, c := range open {
					if _, err := io.ReadFull(c, make([]byte, 1)); err != nil {
						unanswered++
					}
				}
				if unanswered > 0 {
					t.Fatalf("round %d: %d of %d waiting users got no answer", round, unanswered, users)
				}
				// The next round needs more again: these stay open.
			}
		})
	}
}

func askEcho(entry string, within time.Duration) error {
	c, err := net.DialTimeout("tcp", entry, within)
	if err != nil {
		return err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(within))
	if _, err := c.Write([]byte("x")); err != nil {
		return err
	}
	_, err = io.ReadFull(c, make([]byte, 1))
	return err
}
