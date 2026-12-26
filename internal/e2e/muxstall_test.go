package e2e

import (
	"fmt"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/backpack/backpack/internal/manage/tunnelspec"
)

// startPushBackend answers a request starting with 'B' with data until the
// reader goes away, and any other with its own first byte.
func startPushBackend(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				first := make([]byte, 1)
				if _, err := io.ReadFull(c, first); err != nil {
					return
				}
				if first[0] != 'B' {
					_, _ = c.Write(first)
					return
				}
				block := make([]byte, 64<<10)
				for {
					if _, err := c.Write(block); err != nil {
						return
					}
				}
			}()
		}
	}()
	return ln.Addr().String()
}

// Downloads that have stopped being read (a paused video, a sleeping phone)
// share their mux sessions with everyone else, and must not stop them.
func TestPausedDownloadsDoNotHoldOtherConnections(t *testing.T) {
	if testing.Short() {
		t.Skip("starts real engines")
	}
	bin := currentBinary(t)
	for _, preset := range []string{tunnelspec.PresetBalance, tunnelspec.PresetTurbo, tunnelspec.PresetAggressive} {
		for _, transport := range []string{"tcpmux", "wsmux"} {
			t.Run(preset+"/"+transport, func(t *testing.T) {
				s := tunnelspec.Spec{Role: "server", Transport: transport}
				tunnelspec.ApplyPreset(&s, preset)
				extra := fmt.Sprintf("mux_con = %d\nmux_version = %d\nmux_framesize = %d\nmux_recievebuffer = %d\nmux_streambuffer = %d\nchannel_size = %d\n",
					s.MuxCon, s.MuxVersion, s.MuxFrameSize, s.MuxRecvBuffer, s.MuxStreamBuffer, s.ChannelSize)
				clientExtra := extra + fmt.Sprintf("connection_pool = %d\n", s.ConnectionPool)
				dir := t.TempDir()
				tunnelPort, entryPort := freePort(t), freePort(t)
				const common = "token = \"paused-download-token-012345\"\nlog_level = \"error\"\nskip_optz = true\n"
				srv := filepath.Join(dir, "srv.toml")
				writeFile(t, srv, fmt.Sprintf("[server]\nbind_addr = \"127.0.0.1:%d\"\ntransport = \"%s\"\nports = [\"%d=%s\"]\n%s%s",
					tunnelPort, transport, entryPort, startPushBackend(t), common, extra))
				cli := filepath.Join(dir, "cli.toml")
				writeFile(t, cli, fmt.Sprintf("[client]\nremote_addr = \"127.0.0.1:%d\"\ntransport = \"%s\"\nretry_interval = 1\n%s%s",
					tunnelPort, transport, common, clientExtra))
				startEngine(t, bin, srv)
				time.Sleep(700 * time.Millisecond)
				startEngine(t, bin, cli)
				entry := net.JoinHostPort("127.0.0.1", fmt.Sprint(entryPort))
				waitAnswered(t, entry)

				for range 48 {
					c, err := net.Dial("tcp", entry)
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { _ = c.Close() })
					if _, err := c.Write([]byte("B")); err != nil {
						t.Fatal(err)
					}
				}
				time.Sleep(2 * time.Second)

				const fresh = 32
				answers := make(chan error, fresh)
				for range fresh {
					go func() { answers <- ask(entry, 5*time.Second) }()
				}
				held := 0
				for range fresh {
					if <-answers != nil {
						held++
					}
				}
				if held > 0 {
					t.Fatalf("%d of %d new connections got no answer while 48 downloads were paused", held, fresh)
				}
			})
		}
	}
}

func ask(entry string, within time.Duration) error {
	c, err := net.DialTimeout("tcp", entry, within)
	if err != nil {
		return err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(within))
	if _, err := c.Write([]byte("P")); err != nil {
		return err
	}
	_, err = io.ReadFull(c, make([]byte, 1))
	return err
}

func waitAnswered(t *testing.T, entry string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		err := ask(entry, time.Second)
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the tunnel never carried traffic: %v", err)
		}
		time.Sleep(200 * time.Millisecond)
	}
}
