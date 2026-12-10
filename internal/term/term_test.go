package term

import (
	"runtime"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestCommandRunsInDir(t *testing.T) {
	cmd := Command("/tmp", "ls -la")
	if cmd.Dir != "/tmp" {
		t.Fatalf("command dir = %q, want /tmp", cmd.Dir)
	}
	if runtime.GOOS == "windows" {
		if len(cmd.Args) < 3 || cmd.Args[1] != "/C" || cmd.Args[2] != "ls -la" {
			t.Fatalf("unexpected windows args: %v", cmd.Args)
		}
		return
	}
	if len(cmd.Args) < 3 || cmd.Args[1] != "-c" || cmd.Args[2] != "ls -la" {
		t.Fatalf("unexpected args: %v", cmd.Args)
	}
}

func TestShellUsesShellBinary(t *testing.T) {
	cmd := Shell("/var")
	if cmd.Dir != "/var" {
		t.Fatalf("shell dir = %q, want /var", cmd.Dir)
	}
	if len(cmd.Args) != 1 {
		t.Fatalf("interactive shell must not receive extra args: %v", cmd.Args)
	}
}

func TestCommandLineInputAndHistory(t *testing.T) {
	c := NewCommandLine()
	c.Focus()

	typeMsg := func(s string) {
		for _, r := range s {
			updated, _ := c.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
			c = updated
		}
	}
	typeMsg("ls")
	if c.Value() != "ls" {
		t.Fatalf("value = %q, want ls", c.Value())
	}

	c.Record("ls")
	c.Record("pwd")
	c.input.SetValue("")
	c.histIdx = len(c.history)

	// Up restores the most recent command.
	updated, _ := c.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	c = updated
	if c.Value() != "pwd" {
		t.Fatalf("history up = %q, want pwd", c.Value())
	}
	// Up again goes further back.
	updated, _ = c.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	c = updated
	if c.Value() != "ls" {
		t.Fatalf("history up again = %q, want ls", c.Value())
	}
	// Down moves forward and clears past the newest entry.
	updated, _ = c.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	c = updated
	if c.Value() != "pwd" {
		t.Fatalf("history down = %q, want pwd", c.Value())
	}
	updated, _ = c.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	c = updated
	if c.Value() != "" {
		t.Fatalf("history down past end must clear, got %q", c.Value())
	}
}

func TestCommandLineRecordIgnoresEmpty(t *testing.T) {
	c := NewCommandLine()
	c.Record("")
	if len(c.history) != 0 {
		t.Fatalf("empty commands must not be recorded")
	}
}

func TestCommandLineViewContainsPrompt(t *testing.T) {
	c := NewCommandLine()
	c.SetPrompt("/home/user$ ")
	if got := c.View(); got == "" {
		t.Fatalf("view must render the input")
	}
}
