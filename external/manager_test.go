package external

import (
	"slices"
	"strings"
	"testing"
)

func TestServicesAreComplete(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range All {
		if seen[s.ID] || s.Image == "" || len(s.Ports) == 0 {
			t.Errorf("%s is listed twice or incomplete", s.ID)
		}
		seen[s.ID] = true
		if !s.Web && !strings.Contains(s.Connect, "%d") {
			t.Errorf("%s has no address", s.ID)
		}
	}
}

func TestPortsOnlyListenLocally(t *testing.T) {
	for _, s := range All {
		args, err := runArgs(s)
		if err != nil {
			t.Fatal(err)
		}
		for i, arg := range args {
			if arg == "--publish" && !strings.HasPrefix(args[i+1], "127.0.0.1:") {
				t.Errorf("%s listens on %s", s.ID, args[i+1])
			}
		}
		if !slices.Contains(args, label+"=true") {
			t.Errorf("%s has no uma label", s.ID)
		}
	}
}

func TestOwnVolume(t *testing.T) {
	for labels, want := range map[string]bool{
		`{"dev.uma.managed":"true"}`: true, `null`: true, `{}`: true,
		`{"com.docker.compose.project":"shop"}`: false, ``: false,
	} {
		if got := ownVolume(labels); got != want {
			t.Errorf("ownVolume(%q) = %v", labels, got)
		}
	}
}
