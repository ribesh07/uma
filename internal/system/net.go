package system

import (
	"fmt"
	"net"
	"os/exec"
	"runtime"
	"strconv"
)

// FreePort returns the first free local port, starting at want
func FreePort(want int) (int, error) {
	for port := want; port < want+100 && port <= 65535; port++ {
		l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err == nil {
			l.Close()
			return port, nil
		}
	}
	return 0, fmt.Errorf("no free port near %d", want)
}

// OpenURL opens a link in the default browser
func OpenURL(url string) error {
	name, args := "xdg-open", []string{url}
	switch runtime.GOOS {
	case "darwin":
		name = "open"
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", url}
	}
	cmd := exec.Command(name, args...)
	Detach(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("open this link yourself: %s", url)
	}
	// collect the process when it ends
	go func() { _ = cmd.Wait() }()
	return nil
}
