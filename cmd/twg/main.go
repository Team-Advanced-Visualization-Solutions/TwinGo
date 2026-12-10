// Command twg is the TwinGo two-panel terminal file manager.
package main

import (
	"flag"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/a-silaev/twingo/internal/i18n"
	"github.com/a-silaev/twingo/internal/ui"
)

func main() {
	langFlag := flag.String("lang", string(i18n.Ru), "UI language: ru or en")
	flag.Parse()
	lang, ok := i18n.Parse(*langFlag)
	if !ok {
		fmt.Fprintf(os.Stderr, "twg: unsupported language %q (supported: ru, en)\n", *langFlag)
		os.Exit(1)
	}

	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "twg: cannot determine working directory: %v\n", err)
		os.Exit(1)
	}

	// Alt screen is requested from within the model's View (tea.View.AltScreen).
	// TrueColor is forced so the Norton Commander palette renders identically
	// in any terminal, including over SSH.
	p := tea.NewProgram(ui.NewModel(dir, i18n.T(lang)), tea.WithColorProfile(colorprofile.TrueColor))
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "twg: %v\n", err)
		os.Exit(1)
	}
}
