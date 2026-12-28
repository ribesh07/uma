//go:build !windows

package ui

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestCleanLineRemovesControlCodes(t *testing.T) {
	if got := cleanLine("\x1b[31mred\x1b[0m\ta\x07\r\n"); got != "red    a" {
		t.Errorf("got %q", got)
	}
}

func TestLogViewReadsBothStreamsAndEnds(t *testing.T) {
	l, cmd := OpenLogs("x", func(ctx context.Context) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", "echo out; echo err >&2; printf last")
	}, 80, 20)
	for cmd != nil {
		cmd = l.Update(cmd())
	}
	if got := strings.Join(l.lines, ","); got != "out,err,last" || !l.ended {
		t.Errorf("lines = %q, ended = %v", got, l.ended)
	}
}

func TestCloseStopsTheCommand(t *testing.T) {
	l, _ := OpenLogs("x", func(ctx context.Context) *exec.Cmd {
		return exec.CommandContext(ctx, "sleep", "60")
	}, 80, 20)
	l.Close()
	select {
	case <-l.feed: // closed when the reader is done
	case <-time.After(5 * time.Second):
		t.Error("the command is still running")
	}
}
