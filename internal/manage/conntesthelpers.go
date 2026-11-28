package manage

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/backpack/backpack/internal/helpers"
)

// The HTTPS carriers' helpers in the Connection Test.
//
// Each side installs its own helper when it is missing. An Iran server often
// cannot reach GitHub, though, and the kharej it is testing with can: so a
// managed case whose helper Iran could not install waits, and the kharej,
// before it starts its own ends, asks which helpers Iran lacks, fetches the
// pinned releases for Iran's architecture and hands them over the test's
// coordinator. Iran installs one only if it is the pinned release — the
// checksum is checked there — and then finishes the cases that waited for it.
//
//	helpers <token>                    → helpers [tool/arch ...]
//	helper-put <token> <tool> <size>   then <size> bytes  → ok | err <why>
//
// helper-put is TCP only; an older Iran answers neither, and an older kharej
// asks neither, so their waiting cases are skipped as before.

// How the kharej gets a release for Iran, and how Iran installs one it was
// sent: variables so a test can hand over an archive without GitHub or
// /usr/local/lib.
var (
	ctFetchHelper          = helpers.Fetch
	ctInstallHelperArchive = helpers.InstallArchive
)

// pendingManaged is a managed case waiting for its helper.
type pendingManaged struct {
	c      *connTestCase
	finish func(binary string) string
}

// connTestHelperWait is how long a server tries GitHub itself before it
// leaves the helper to the kharej: a blocked address otherwise holds the
// whole test for minutes.
const connTestHelperWait = 20 * time.Second

// awaitHelper holds c until tool arrives from the kharej. why is why this
// server could not install it, for the skipped row when nothing arrives.
func (s *ConnTestIran) awaitHelper(tool string, why error, c *connTestCase, finish func(string) string) {
	s.pendMu.Lock()
	defer s.pendMu.Unlock()
	if s.pending == nil {
		s.pending, s.pendWhy = map[string][]pendingManaged{}, map[string]string{}
	}
	s.pending[tool] = append(s.pending[tool], pendingManaged{c: c, finish: finish})
	s.pendWhy[tool] = why.Error()
	s.coord.mu.Lock()
	s.coord.helperNeeds = s.helperNeeds
	s.coord.helperPut = s.helperPut
	s.coord.mu.Unlock()
}

// helperNeeds is what this server waits for, as tool/arch.
func (s *ConnTestIran) helperNeeds() []string {
	s.pendMu.Lock()
	defer s.pendMu.Unlock()
	var out []string
	for tool, cases := range s.pending {
		if len(cases) > 0 {
			out = append(out, tool+"/"+helpers.Arch())
		}
	}
	sort.Strings(out)
	return out
}

// helperPut installs tool from the archive the kharej sent and finishes the
// cases that waited for it.
func (s *ConnTestIran) helperPut(tool, archive string) error {
	s.pendMu.Lock()
	defer s.pendMu.Unlock()
	cases := s.pending[tool]
	if len(cases) == 0 {
		return fmt.Errorf("no test is waiting for %s", tool)
	}
	binary, err := ctInstallHelperArchive(tool, archive, nil)
	if err != nil {
		s.pendWhy[tool] = "the kharej sent " + tool + ", but it could not be installed: " + err.Error()
		return err
	}
	for _, p := range cases {
		if why := p.finish(binary); why != "" {
			p.c.skip = why
		}
	}
	delete(s.pending, tool)
	return nil
}

// waitingForHelper reports whether c waits for a helper from the kharej.
func (s *ConnTestIran) waitingForHelper(c *connTestCase) bool {
	s.pendMu.Lock()
	defer s.pendMu.Unlock()
	for _, cases := range s.pending {
		for _, p := range cases {
			if p.c == c {
				return true
			}
		}
	}
	return false
}

// settlePending skips the cases whose helper never came, saying why.
func (s *ConnTestIran) settlePending() {
	s.pendMu.Lock()
	defer s.pendMu.Unlock()
	for tool, cases := range s.pending {
		for _, p := range cases {
			p.c.skip = s.pendWhy[tool] + " (and the kharej did not send it)"
		}
	}
	s.pending = nil
}

// serveHelperPut reads one archive the kharej sends and installs it. rest is
// what follows the request line on conn.
func (c *ctCoordinator) serveHelperPut(conn net.Conn, line string, rest io.Reader) string {
	f := strings.Fields(line)
	if len(f) != 4 || f[0] != "helper-put" || !c.tokenOK(f[1]) {
		return ""
	}
	size, err := strconv.ParseInt(f[3], 10, 64)
	if err != nil || size <= 0 || size > 256<<20 {
		return "err bad size"
	}
	c.mu.Lock()
	put := c.helperPut
	c.mu.Unlock()
	if put == nil {
		return "err nothing is waiting for a helper"
	}
	_ = conn.SetDeadline(time.Now().Add(10 * time.Minute))
	tmp, err := os.CreateTemp("", "backpack-helper-")
	if err != nil {
		return "err " + oneLine(err.Error())
	}
	defer os.Remove(tmp.Name())
	n, err := io.Copy(tmp, io.LimitReader(rest, size))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil || n != size {
		return fmt.Sprintf("err received %d of %d bytes", n, size)
	}
	if err := put(f[2], tmp.Name()); err != nil {
		return "err " + oneLine(err.Error())
	}
	return "ok"
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// ctSendHelpers is the kharej's part: it hands Iran the helpers Iran asked
// for, before the managed cases are started.
func ctSendHelpers(ctx context.Context, link ConnTestLink, dir string, out io.Writer) {
	managed := false
	for _, c := range link.Cases {
		managed = managed || managedTransport(c.Tr)
	}
	if !managed {
		return
	}
	reply, err := ctAskContext(ctx, link.Host, link.Coord, "helpers "+link.Tok)
	if err != nil || !strings.HasPrefix(reply, "helpers") {
		return // an older Iran, or one that needs nothing
	}
	for _, need := range strings.Fields(strings.TrimPrefix(reply, "helpers")) {
		tool, arch, ok := strings.Cut(need, "/")
		if !ok {
			continue
		}
		fmt.Fprintf(out, "The Iran server has no %s helper; sending the pinned release from here...\n", helperName(tool))
		archive := filepath.Join(dir, "helper-"+tool+"-"+arch)
		if err := ctFetchHelper(tool, arch, manageSources(), archive, nil); err != nil {
			fmt.Fprintf(out, "  Could not get it here either: %v\n", err)
			continue
		}
		if err := ctPutHelper(ctx, link, tool, archive); err != nil {
			fmt.Fprintf(out, "  Iran did not take it: %v\n", err)
			continue
		}
		fmt.Fprintf(out, "  Installed on the Iran server.\n")
	}
}

// ctPutHelper sends one archive to Iran's coordinator and waits until it is
// installed there.
func ctPutHelper(ctx context.Context, link ConnTestLink, tool, archive string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	conn, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "tcp",
		net.JoinHostPort(link.Host, strconv.Itoa(link.Coord)))
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Minute))
	if _, err := fmt.Fprintf(conn, "helper-put %s %s %d\n", link.Tok, tool, info.Size()); err != nil {
		return err
	}
	if _, err := io.Copy(conn, f); err != nil {
		return err
	}
	reply, err := bufio.NewReader(io.LimitReader(conn, 4096)).ReadString('\n')
	if err != nil {
		return fmt.Errorf("no answer from Iran: %w", err)
	}
	if reply = strings.TrimSpace(reply); reply != "ok" {
		return fmt.Errorf("%s", strings.TrimPrefix(reply, "err "))
	}
	return nil
}

// manageSources is how this server reaches GitHub, as Update does.
func manageSources() []helpers.Source {
	var via []helpers.Source
	for _, s := range sources(3 * time.Minute) {
		via = append(via, helpers.Source{Name: s.name, Client: s.client})
	}
	return via
}
