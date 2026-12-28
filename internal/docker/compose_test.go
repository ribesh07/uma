package docker

import (
	"slices"
	"testing"
)

func TestParseProjects(t *testing.T) {
	got, err := parseProjects(`[{"Name":"shop","Status":"exited(1), running(2)","ConfigFiles":"/a/compose.yml,/a/dev.yml"},{"Name":"old","Status":"exited(3)","ConfigFiles":""}]`)
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if !got[0].Running() || got[0].Dir() != "/a" || len(got[0].Files) != 2 {
		t.Errorf("shop = %+v", got[0])
	}
	if got[1].Running() || got[1].Dir() != "" {
		t.Errorf("old = %+v", got[1])
	}
	if none, err := parseProjects("[]"); err != nil || len(none) != 0 {
		t.Errorf("empty list: %v, %v", none, err)
	}
}

func TestUpNeedsItsComposeFile(t *testing.T) {
	if _, err := (Project{Name: "x", Files: []string{"/no/such/file.yml"}}).UpArgs(); err == nil {
		t.Error("a missing compose file was accepted")
	}
}

func TestDownNeverTouchesVolumes(t *testing.T) {
	args := Project{Name: "x"}.Args("down")
	if slices.Contains(args, "-v") || slices.Contains(args, "--volumes") {
		t.Errorf("down deletes volumes: %v", args)
	}
}
