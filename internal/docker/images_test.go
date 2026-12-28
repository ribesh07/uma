package docker

import "testing"

func TestRegistry(t *testing.T) {
	for image, want := range map[string]string{
		"app": Hub, "me/app:1.0": Hub, "docker.io/me/app": Hub,
		"ghcr.io/me/app": "ghcr.io", "localhost/app": "localhost", "localhost:5000/app:2": "localhost:5000",
	} {
		if got := Registry(image); got != want {
			t.Errorf("Registry(%q) = %q, want %q", image, got, want)
		}
	}
}

func TestSplitTag(t *testing.T) {
	for image, want := range map[string][2]string{
		"app": {"app", ""}, "me/app:1.0": {"me/app", "1.0"},
		"localhost:5000/app": {"localhost:5000/app", ""}, "localhost:5000/app:2": {"localhost:5000/app", "2"},
	} {
		if name, tag := SplitTag(image); name != want[0] || tag != want[1] {
			t.Errorf("SplitTag(%q) = %q, %q", image, name, tag)
		}
	}
}

func TestWithOwner(t *testing.T) {
	if got := WithOwner("app:1", "me"); got != "me/app:1" {
		t.Errorf("got %q", got)
	}
	if got := WithOwner("team/app:1", "me"); got != "team/app:1" {
		t.Errorf("got %q", got)
	}
}
