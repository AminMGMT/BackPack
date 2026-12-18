package manage

import (
	"errors"
	"reflect"
	"testing"
)

// fakeHost replaces the seams so nothing touches the machine running the test.
func fakeHost(t *testing.T, linux, root, on bool) *struct{ applied, enabled, restored int } {
	t.Helper()
	calls := &struct{ applied, enabled, restored int }{}
	oa, oe, or, oo, oroot, ol := tuningApply, tuningEnable, tuningRestore, tuningOn, tuningRoot, tuningLinux
	t.Cleanup(func() {
		tuningApply, tuningEnable, tuningRestore, tuningOn, tuningRoot, tuningLinux = oa, oe, or, oo, oroot, ol
	})
	tuningApply = func(logf func(string), reserve []int) { calls.applied++; logf("bbr"); logf("fq") }
	tuningEnable = func(extra []int) (string, error) { calls.enabled++; return "80,443", nil }
	tuningRestore = func() error { calls.restored++; return nil }
	tuningOn = func() bool { return on }
	tuningRoot = func() bool { return root }
	tuningLinux = func() bool { return linux }
	return calls
}

func TestTuningActsOnlyOnALinuxHostAsRoot(t *testing.T) {
	for _, tc := range []struct {
		name        string
		linux, root bool
	}{{"not linux", false, true}, {"not root", true, false}} {
		calls := fakeHost(t, tc.linux, tc.root, false)
		if _, err := ApplyOptimizations(); err == nil {
			t.Errorf("%s: optimize ran", tc.name)
		}
		if _, err := EnableHighConcurrency(); err == nil {
			t.Errorf("%s: high concurrency ran", tc.name)
		}
		if err := RestoreHighConcurrency(); err == nil {
			t.Errorf("%s: restore ran", tc.name)
		}
		if *calls != (struct{ applied, enabled, restored int }{}) {
			t.Errorf("%s: touched the host: %+v", tc.name, *calls)
		}
	}
}

func TestTuningReturnsWhatItDid(t *testing.T) {
	calls := fakeHost(t, true, true, false)
	lines, err := ApplyOptimizations()
	if err != nil || !reflect.DeepEqual(lines, []string{"bbr", "fq"}) || calls.applied != 1 {
		t.Fatalf("optimize = %v %v %+v", lines, err, calls)
	}
	reserved, err := EnableHighConcurrency()
	if err != nil || reserved != "80,443" || calls.enabled != 1 {
		t.Fatalf("enable = %q %v", reserved, err)
	}
	if err := RestoreHighConcurrency(); err != nil || calls.restored != 1 {
		t.Fatalf("restore = %v", err)
	}
}

func TestTuningReportsAFailureAsItself(t *testing.T) {
	fakeHost(t, true, true, false)
	tuningEnable = func([]int) (string, error) { return "", errors.New("sysctl refused") }
	if _, err := EnableHighConcurrency(); err == nil || err.Error() != "high-concurrency tuning failed: sysctl refused" {
		t.Errorf("err = %v", err)
	}
	tuningRestore = func() error { return errors.New("no snapshot") }
	if err := RestoreHighConcurrency(); err == nil || err.Error() != "restore failed: no snapshot" {
		t.Errorf("err = %v", err)
	}
}

func TestCurrentTuningReadsTheState(t *testing.T) {
	fakeHost(t, true, true, true)
	st := CurrentTuning()
	if !st.Linux || !st.Root || !st.HighConcurrency || st.HighConcurrencyRange == "" {
		t.Errorf("state = %+v", st)
	}
}
