// Package config holds the TwinGo visual configuration: the classic Norton
// Commander color palette used by the UI layer.
package config

// Palette is the Norton Commander color scheme expressed as lipgloss colors.
type Palette struct {
	Background    string // deep blue panel / window background (#0000AA)
	BorderActive  string // light cyan borders of the active panel and modals (#55FFFF)
	BorderIdle    string // muted grey-blue borders of the inactive panel (#AAAAAA)
	DirColor      string // bright white, bold directories (#FFFFFF)
	FileColor     string // light grey regular files (#AAAAAA)
	ExeColor      string // bright green executables (#55FF55)
	ArchiveColor  string // bright magenta archives (#FF55FF)
	SelectedText  string // bright yellow selected entries (#FFFF55)
	SelectedBg    string // blue background under selected entries (#0000AA)
	CursorBg      string // cyan cursor row background (#00AAAA)
	CursorText    string // black cursor row text (#000000)
	TitleActiveBg string // cyan background of the active panel title (#00AAAA)
	TitleActiveFg string // black active panel title text (#000000)
	FnKeyFg       string // white/grey function-key numbers (#AAAAAA)
	FnKeyBg       string // black background under numbers (#000000)
	FnLabelFg     string // black function-key labels (#000000)
	FnLabelBg     string // cyan background under labels (#00AAAA)
	ErrorColor    string // bright red status errors (#FF5555)
}

// DefaultPalette returns the classic Norton Commander palette.
func DefaultPalette() Palette {
	return Palette{
		Background:    "#0000AA",
		BorderActive:  "#55FFFF",
		BorderIdle:    "#AAAAAA",
		DirColor:      "#FFFFFF",
		FileColor:     "#AAAAAA",
		ExeColor:      "#55FF55",
		ArchiveColor:  "#FF55FF",
		SelectedText:  "#FFFF55",
		SelectedBg:    "#0000AA",
		CursorBg:      "#00AAAA",
		CursorText:    "#000000",
		TitleActiveBg: "#00AAAA",
		TitleActiveFg: "#000000",
		FnKeyFg:       "#AAAAAA",
		FnKeyBg:       "#000000",
		FnLabelFg:     "#000000",
		FnLabelBg:     "#00AAAA",
		ErrorColor:    "#FF5555",
	}
}
