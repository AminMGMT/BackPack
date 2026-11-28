package manage

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/backpack/backpack/internal/helpers"
)

// The coordinator tells the kharej which helpers Iran waits for, takes the
// archive the kharej sends, and hands it to whatever installs it; a request
// without the token gets nothing.
func TestTheCoordinatorTakesAHelperFromTheKharej(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	coord, err := startCTCoordinator(port, "the-token")
	if err != nil {
		t.Fatal(err)
	}
	defer coord.close()
	link := ConnTestLink{Host: "127.0.0.1", Coord: port, Tok: "the-token"}

	if reply, err := ctAskContext(context.Background(), link.Host, link.Coord, "helpers the-token"); err != nil || reply != "helpers" {
		t.Fatalf("nothing waits, yet: %q %v", reply, err)
	}
	var got []byte
	coord.mu.Lock()
	coord.helperNeeds = func() []string { return []string{"xray/arm64"} }
	coord.helperPut = func(tool, archive string) error {
		if tool != "xray" {
			return errors.New("wrong tool")
		}
		got, _ = os.ReadFile(archive)
		return nil
	}
	coord.mu.Unlock()
	if reply, _ := ctAskContext(context.Background(), link.Host, link.Coord, "helpers the-token"); reply != "helpers xray/arm64" {
		t.Fatalf("needs: %q", reply)
	}
	if reply, _ := ctAskContext(context.Background(), link.Host, link.Coord, "helpers wrong-token"); reply != "" {
		t.Fatalf("a wrong token was answered: %q", reply)
	}

	body := bytes.Repeat([]byte("pinned release "), 50000) // larger than any buffer on the way
	archive := filepath.Join(t.TempDir(), "a")
	if err := os.WriteFile(archive, body, 0600); err != nil {
		t.Fatal(err)
	}
	if err := ctPutHelper(context.Background(), link, "xray", archive); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("Iran received %d bytes, the kharej sent %d", len(got), len(body))
	}
	bad := link
	bad.Tok = "wrong-token"
	if err := ctPutHelper(context.Background(), bad, "xray", archive); err == nil {
		t.Fatal("an archive without the token was taken")
	}
}

// A case whose helper never came is skipped, saying why on both counts.
func TestACaseWhoseHelperNeverCameSaysWhy(t *testing.T) {
	s := &ConnTestIran{coord: &ctCoordinator{}}
	c := &connTestCase{kind: "reverse", tr: "xhttp"}
	s.awaitHelper("xray", errors.New("GitHub is unreachable"), c, func(string) string { return "" })
	if needs := s.helperNeeds(); len(needs) != 1 || needs[0] != "xray/"+helpers.Arch() {
		t.Fatalf("needs %v", needs)
	}
	s.settlePending()
	if !strings.Contains(c.skip, "GitHub is unreachable") || !strings.Contains(c.skip, "kharej did not send it") {
		t.Fatalf("skip reason %q", c.skip)
	}
}

// An Iran server without any helper — it cannot reach GitHub — still tests
// Naive, XHTTP and Vision: the kharej fetches the pinned releases for Iran's
// architecture and hands them over, and every one of the three passes.
func TestAnIranWithoutHelpersGetsThemFromTheKharej(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the engine; skipped under -short")
	}
	root := os.Getenv("BP_CONNTEST_HELPERS_ROOT")
	helperAt := func(tool string) string { return filepath.Join(root, tool) }
	if root == "" {
		if os.Getenv("BP_CONNTEST_HELPERS") != "1" {
			t.Skip("needs the pinned helpers: set BP_CONNTEST_HELPERS=1 or BP_CONNTEST_HELPERS_ROOT")
		}
		helperAt = managedHelperPath
	}
	bin := filepath.Join(t.TempDir(), "backpack")
	build := exec.Command("go", "build", "-o", bin, "../..")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		t.Fatalf("building the engine: %v", err)
	}
	defer func(binary func() (string, error), helper func(string) (string, error), soak int, reverse, direct []string,
		fetch func(string, string, []helpers.Source, string, func(string)) error, install func(string, string, func(string)) (string, error)) {
		connTestBinary, connTestHelperBinary, connTestSoak, connTestReverse, connTestDirect = binary, helper, soak, reverse, direct
		ctFetchHelper, ctInstallHelperArchive = fetch, install
	}(connTestBinary, connTestHelperBinary, connTestSoak, connTestReverse, connTestDirect, ctFetchHelper, ctInstallHelperArchive)
	connTestBinary = func() (string, error) { return bin, nil }
	connTestReverse, connTestDirect, connTestSoak = []string{"naive", "xhttp", "vision"}, nil, 4
	speedStagesUpTo16(t)

	// Iran finds nothing while it sets the test up; the kharej has its own.
	var mu sync.Mutex
	iranSide := true
	connTestHelperBinary = func(tool string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		if iranSide {
			return "", fmt.Errorf("the %s helper is not installed, and this server could not install it: GitHub is unreachable", tool)
		}
		return helperAt(tool), nil
	}
	var sent []string
	ctFetchHelper = func(tool, arch string, _ []helpers.Source, dest string, _ func(string)) error {
		if arch != helpers.Arch() {
			return fmt.Errorf("fetched %s for %s, Iran is %s", tool, arch, helpers.Arch())
		}
		return os.WriteFile(dest, []byte("pinned "+tool), 0600)
	}
	ctInstallHelperArchive = func(tool, archive string, _ func(string)) (string, error) {
		body, err := os.ReadFile(archive)
		if err != nil || string(body) != "pinned "+tool {
			return "", fmt.Errorf("Iran received %q", body)
		}
		mu.Lock()
		sent = append(sent, tool)
		mu.Unlock()
		return helperAt(tool), nil
	}

	cover := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	cover.EnableHTTP2 = true
	cover.TLS = &tls.Config{MinVersion: tls.VersionTLS13}
	cover.StartTLS()
	defer cover.Close()
	_, coverPort, _ := net.SplitHostPort(cover.Listener.Addr().String())

	iran, link, err := StartConnTestIran(ConnTestOptions{Host: "127.0.0.1", VisionTarget: "localhost:" + coverPort})
	if err != nil {
		t.Fatal(err)
	}
	defer iran.Close()
	mu.Lock()
	iranSide = false
	mu.Unlock()
	for _, c := range iran.cases {
		if c.skip != "" {
			t.Fatalf("%s was skipped before the kharej could send its helper: %s", c.tr, c.skip)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	var out bytes.Buffer
	var kharejErr error
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _, kharejErr = RunConnTestKharej(ctx, link, &out, nil)
	}()
	select {
	case <-iran.Joined():
	case <-ctx.Done():
		t.Fatal("the kharej never checked in")
	}
	results := iran.Run(ctx, nil)
	wg.Wait()
	if kharejErr != nil {
		t.Fatalf("the kharej side: %v\n%s", kharejErr, out.String())
	}
	mu.Lock()
	got := strings.Join(sent, ",")
	mu.Unlock()
	if got != "sing-box,xray" && got != "xray,sing-box" {
		t.Fatalf("the kharej sent %q, want sing-box and xray once each\n%s", got, out.String())
	}
	if len(results) != 3 {
		t.Fatalf("%d results: %+v", len(results), results)
	}
	for _, r := range results {
		if r.Status != ctOK {
			t.Errorf("%+v\n%s", r, out.String())
		}
	}
	_, _ = io.Copy(io.Discard, &out)
}
