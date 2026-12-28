package docker

import "testing"

func TestParseContainersPutsRunningFirst(t *testing.T) {
	out := `{"ID":"1","Names":"old","State":"exited","Status":"Exited (0)"}
{"ID":"2","Names":"web","State":"running","Status":"Up 2 minutes","Ports":"127.0.0.1:80->80/tcp"}
`
	got, err := parseContainers(out)
	if err != nil || len(got) != 2 || got[0].Name != "web" || got[1].Name != "old" {
		t.Errorf("got %+v, %v", got, err)
	}
	if none, err := parseContainers(""); err != nil || len(none) != 0 {
		t.Errorf("empty output: %v, %v", none, err)
	}
}
