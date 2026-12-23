package cli

import (
	"errors"
	"testing"
)

// A Check decides "installed" once Bin is found: bash on PATH is not enough
// when it is macOS's 3.2.
func TestInstalledHonoursCheck(t *testing.T) {
	prevLook, prevRun := lookPath, runCheck
	t.Cleanup(func() { lookPath, runCheck = prevLook, prevRun })
	tbl := map[string]Tool{"bash": {Bin: "bash", Check: []string{"bash", "-c", "true"}}}

	found := true
	lookPath = func(string) (string, error) {
		if found {
			return "/bin/bash", nil
		}
		return "", errors.New("not found")
	}
	ran := 0
	pass := false
	runCheck = func([]string) bool { ran++; return pass }

	if installed(tbl, "bash") {
		t.Error("bash with a failing Check counted as installed")
	}
	pass = true
	if !installed(tbl, "bash") {
		t.Error("bash with a passing Check counted as missing")
	}
	found, ran = false, 0
	if installed(tbl, "bash") || ran != 0 {
		t.Errorf("missing bash: installed or Check ran (%d times)", ran)
	}
}

// A tool with no install method here used to print a tick and count as
// "already there": a success for something that is neither.
func TestAToolWithNoMethodIsNotAlreadyThere(t *testing.T) {
	prev := lookPath
	t.Cleanup(func() { lookPath = prev })
	lookPath = func(string) (string, error) { return "", errors.New("not found") }
	tbl := map[string]Tool{
		"maconly": {Bin: "maconly", Methods: map[string]string{"brew": "true"}},
		"child":   {Bin: "child", Methods: map[string]string{"apt": "touch " + t.TempDir() + "/ran"}, Needs: []string{"maconly"}},
	}
	steps, err := buildPlan(tbl, []string{"child"}, "debian")
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 2 || !steps[0].NoWay || steps[1].NoWay {
		t.Fatalf("steps %+v", steps)
	}
	if err := runPlan(tbl, steps, "debian"); err == nil || err.Error() != "2 install(s) failed" {
		t.Errorf("err = %v, want both counted: the tool, and what needed it", err)
	}

	lookPath = func(string) (string, error) { return "/bin/x", nil }
	steps, _ = buildPlan(tbl, []string{"maconly"}, "debian")
	if steps[0].NoWay || steps[0].Skip != "already installed" {
		t.Errorf("installed some other way is still installed: %+v", steps[0])
	}
}
