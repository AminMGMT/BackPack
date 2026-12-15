package testhistory

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func sample(at time.Time) Run {
	return Run{Version: 1, At: at, Side: "iran", Preset: "turbo", Complete: true, Paths: []Path{{
		Host: "203.0.113.5", Family: "IPv4", State: "done",
		Rows: []Measurement{{Kind: "reverse", Transport: "tcp", Status: "ok", Sent: 10, Received: 9, RTTms: 80, Download: 100, Upload: 50}},
	}}}
}

func TestCompareWeighsLossAndTakesTheMedian(t *testing.T) {
	runs := []Run{sample(time.Unix(1, 0)), sample(time.Unix(2, 0)), sample(time.Unix(3, 0))}
	runs[1].Paths[0].Rows[0].Download = 300
	runs[2].Paths[0].Rows[0].Status = "unstable"
	partial := sample(time.Unix(4, 0))
	partial.Complete = false
	got := Compare(append(runs, partial))
	if len(got) != 1 {
		t.Fatalf("groups = %d", len(got))
	}
	s := got[0]
	if s.Runs != 3 || s.Steady != 2 || s.Sent != 30 || s.Received != 27 || s.Download != 200 || s.SpeedSamples != 2 {
		t.Fatalf("summary = %+v", s)
	}
}

func TestStoreKeepsTheNewestAndSurvivesABadFile(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	for i := range Limit + 3 {
		if err := s.Save(sample(time.Unix(int64(i+1), 0))); err != nil {
			t.Fatal(err)
		}
	}
	runs, err := s.Load()
	if err != nil || len(runs) != Limit || runs[0].At.Unix() != Limit+3 {
		t.Fatalf("%d runs, newest %v, %v", len(runs), runs[0].At.Unix(), err)
	}
	bad := filepath.Join(s.Dir, "99990101T000000.000000000Z-0000000000000000.json")
	if err := os.WriteFile(bad, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	runs, err = s.Load()
	if err == nil || len(runs) != Limit-1 {
		t.Fatalf("a bad file must warn and leave the rest: %d, %v", len(runs), err)
	}
}

func TestStoreRefusesWhatIsNotAMeasurement(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	r := sample(time.Unix(1, 0))
	r.Paths[0].Rows[0].Transport = "backpack://link with a token"
	if err := s.Save(r); err == nil {
		t.Fatal("free text was saved")
	}
}
