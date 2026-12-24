package amneziawg

import (
	"os"
	"strings"
	"testing"
)

// Version is what "backpack awg" prints as its engine. A dependency update
// changes go.mod alone, so the two are held together here.
func TestVersionMatchesTheModule(t *testing.T) {
	mod, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mod), "github.com/amnezia-vpn/amneziawg-go/v3 "+Version+"\n") {
		t.Fatalf("Version is %s, which is not the amneziawg-go version in go.mod", Version)
	}
}
