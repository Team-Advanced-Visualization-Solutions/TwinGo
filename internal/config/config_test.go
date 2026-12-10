package config

import "testing"

func TestDefaultPaletteUsesNortonCommanderColors(t *testing.T) {
	p := DefaultPalette()
	checks := map[string]string{
		"Background":    "4",
		"BorderActive":  "14",
		"BorderIdle":    "12",
		"DirColor":      "15",
		"FileColor":     "7",
		"ExeColor":      "10",
		"ArchiveColor":  "13",
		"SelectedText":  "11",
		"CursorBg":      "6",
		"CursorText":    "0",
		"TitleActiveBg": "6",
		"FnKeyBg":       "0",
		"FnLabelBg":     "6",
	}
	for name, want := range checks {
		got := map[string]string{
			"Background":    p.Background,
			"BorderActive":  p.BorderActive,
			"BorderIdle":    p.BorderIdle,
			"DirColor":      p.DirColor,
			"FileColor":     p.FileColor,
			"ExeColor":      p.ExeColor,
			"ArchiveColor":  p.ArchiveColor,
			"SelectedText":  p.SelectedText,
			"CursorBg":      p.CursorBg,
			"CursorText":    p.CursorText,
			"TitleActiveBg": p.TitleActiveBg,
			"FnKeyBg":       p.FnKeyBg,
			"FnLabelBg":     p.FnLabelBg,
		}[name]
		if got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}
