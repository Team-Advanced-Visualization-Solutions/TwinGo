// Package term integrates shell capabilities into TwinGo: building commands
// for the bottom command line and the full-screen interactive shell
// (Ctrl+O), plus a reusable command-line model with history.
package term

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

// WaitMessage is printed after a terminal task finishes so the user can read
// the output before TwinGo is restored.
const WaitMessage = "Нажмите Enter для возврата в TwinGo..."

// ShellTask builds an exec.Cmd that runs the command string like a classic
// file-manager task: it echoes the prompt line "<dir>$ <cmd>", runs the
// command through an interactive shell in dir (stdin/stdout/stderr are the
// real terminal, so interactive utilities and colors work), then prints
// WaitMessage and waits for Enter before returning control to the TUI.
func ShellTask(dir, cmdline string) *exec.Cmd {
	prompt := dir + "$ " + cmdline
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		p := strings.ReplaceAll(prompt, "\"", "")
		w := strings.ReplaceAll(WaitMessage, "\"", "")
		script := fmt.Sprintf("echo \"%s\" & %s & echo \"%s\" & pause >nul", p, cmdline, w)
		sh := os.Getenv("COMSPEC")
		if sh == "" {
			sh = "cmd.exe"
		}
		cmd = exec.Command(sh, "/C", script)
	} else {
		script := fmt.Sprintf("printf '%%s\n' %s; %s; printf '%%s\n' %s; read -r _ || true",
			singleQuote(prompt), cmdline, singleQuote(WaitMessage))
		sh := os.Getenv("SHELL")
		if sh == "" {
			sh = "/bin/sh"
		}
		cmd = exec.Command(sh, "-c", script)
	}
	cmd.Dir = dir
	return cmd
}

// singleQuote quotes s as a POSIX shell single-quoted string.
func singleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Shell builds an exec.Cmd for the interactive user shell ($SHELL on Unix,
// %COMSPEC% or cmd.exe on Windows) started inside dir.
func Shell(dir string) *exec.Cmd {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		sh := os.Getenv("COMSPEC")
		if sh == "" {
			sh = "cmd.exe"
		}
		cmd = exec.Command(sh)
	} else {
		sh := os.Getenv("SHELL")
		if sh == "" {
			sh = "/bin/sh"
		}
		cmd = exec.Command(sh)
	}
	cmd.Dir = dir
	return cmd
}

// CommandLine is the bottom command-line model: a text input with command
// history navigation (Up/Down on an empty line).
type CommandLine struct {
	input   textinput.Model
	history []string
	histIdx int // index of the next history slot to restore
}

// NewCommandLine creates an empty command line with the default prompt.
func NewCommandLine() CommandLine {
	in := textinput.New()
	in.Prompt = "$ "
	return CommandLine{input: in}
}

// Value returns the current input content.
func (c CommandLine) Value() string { return c.input.Value() }

// Record appends a command to the history and resets the navigation index.
func (c *CommandLine) Record(cmd string) {
	if cmd == "" {
		return
	}
	c.history = append(c.history, cmd)
	c.histIdx = len(c.history)
}

// SetPrompt replaces the prompt prefix (used to show the current path).
func (c *CommandLine) SetPrompt(prompt string) { c.input.Prompt = prompt }

// Clear empties the input and resets the history navigation index.
func (c *CommandLine) Clear() {
	c.input.SetValue("")
	c.histIdx = len(c.history)
}

// SetWidth adapts the input to the terminal width.
func (c *CommandLine) SetWidth(w int) { c.input.SetWidth(w) }

// Focus and Blur toggle the input focus state.
func (c *CommandLine) Focus() tea.Cmd { return c.input.Focus() }

// Blur deactivates the input.
func (c *CommandLine) Blur() { c.input.Blur() }

// Update routes messages to the input, intercepting Up/Down for history
// navigation while the line is empty.
func (c CommandLine) Update(msg tea.Msg) (CommandLine, tea.Cmd) {
	if kp, ok := msg.(tea.KeyPressMsg); ok {
		switch kp.Keystroke() {
		case "up":
			// Up always recalls history (like shells), replacing the line.
			if c.histIdx > 0 {
				c.histIdx--
				c.input.SetValue(c.history[c.histIdx])
				c.input.CursorEnd()
				return c, nil
			}
		case "down":
			if c.histIdx < len(c.history) {
				c.histIdx++
				if c.histIdx >= len(c.history) {
					c.histIdx = len(c.history)
					c.input.SetValue("")
					return c, nil
				}
				c.input.SetValue(c.history[c.histIdx])
				c.input.CursorEnd()
				return c, nil
			}
		}
	}
	var cmd tea.Cmd
	c.input, cmd = c.input.Update(msg)
	return c, cmd
}

// View renders the command line input.
func (c CommandLine) View() string { return c.input.View() }
