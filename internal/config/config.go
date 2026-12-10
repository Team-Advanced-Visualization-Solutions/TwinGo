// Package config holds the TwinGo visual configuration: the classic Norton
// Commander color palette used by the UI layer.
package config

// Palette is the Norton Commander color scheme. Colors are standard ANSI
// indices (not hex) so the scheme renders identically in every terminal,
// including over SSH where truecolor may be unavailable.
type Palette struct {
	Background    string // blue panel / window background (ANSI 4)
	BorderActive  string // bright cyan borders of the active panel and modals (ANSI 14)
	BorderIdle    string // bright blue borders of the inactive panel (ANSI 12)
	DirColor      string // bright white, bold directories (ANSI 15)
	FileColor     string // light grey regular files (ANSI 7)
	ExeColor      string // bright green executables (ANSI 10)
	ArchiveColor  string // bright magenta archives (ANSI 13)
	SelectedText  string // bright yellow selected entries (ANSI 11)
	SelectedBg    string // blue background under selected entries (ANSI 4)
	CursorBg      string // cyan cursor row background (ANSI 6)
	CursorText    string // black cursor row text (ANSI 0)
	TitleActiveBg string // cyan background of the active panel title (ANSI 6)
	TitleActiveFg string // black active panel title text (ANSI 0)
	FnKeyFg       string // light grey function-key numbers (ANSI 7)
	FnKeyBg       string // black background under numbers (ANSI 0)
	FnLabelFg     string // black function-key labels (ANSI 0)
	FnLabelBg     string // cyan background under labels (ANSI 6)
	ErrorColor    string // bright red status errors (ANSI 9)
}

// DefaultPalette returns the classic Norton Commander palette using
// standard ANSI color indices.
func DefaultPalette() Palette {
	return Palette{
		Background:    "4",
		BorderActive:  "14",
		BorderIdle:    "12",
		DirColor:      "15",
		FileColor:     "7",
		ExeColor:      "10",
		ArchiveColor:  "13",
		SelectedText:  "11",
		SelectedBg:    "4",
		CursorBg:      "6",
		CursorText:    "0",
		TitleActiveBg: "6",
		TitleActiveFg: "0",
		FnKeyFg:       "7",
		FnKeyBg:       "0",
		FnLabelFg:     "0",
		FnLabelBg:     "6",
		ErrorColor:    "9",
	}
}
