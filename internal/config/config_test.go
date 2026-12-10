package config

import "testing"

func TestDefaultPaletteUsesNortonCommanderColors(t *testing.T) {
	p := DefaultPalette()
	checks := map[string]string{
		"Background":    "#0000AA",
		"BorderActive":  "#55FFFF",
		"BorderIdle":    "#AAAAAA",
		"DirColor":      "#FFFFFF",
		"FileColor":     "#AAAAAA",
		"ExeColor":      "#55FF55",
		"ArchiveColor":  "#FF55FF",
		"SelectedText":  "#FFFF55",
		"CursorBg":      "#00AAAA",
		"CursorText":    "#000000",
		"TitleActiveBg": "#00AAAA",
		"FnKeyBg":       "#000000",
		"FnLabelBg":     "#00AAAA",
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
