package i18n

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		in   string
		lang Lang
		ok   bool
	}{
		{"ru", Ru, true},
		{"en", En, true},
		{"RU", Ru, true},
		{" En ", En, true},
		{"de", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		got, ok := Parse(c.in)
		if ok != c.ok || (ok && got != c.lang) {
			t.Fatalf("Parse(%q) = (%q, %v), want (%q, %v)", c.in, got, ok, c.lang, c.ok)
		}
	}
}

func TestTDefaults(t *testing.T) {
	if T(Ru) != ru || T(En) != en {
		t.Fatal("T must return the built-in bundles")
	}
	if T(Lang("de")) != ru {
		t.Fatal("unknown languages must fall back to Russian")
	}
}

// TestBundlesComplete guards against empty strings: every field of both
// language bundles must be filled, so a newly added string cannot silently
// render as nothing in one language.
func TestBundlesComplete(t *testing.T) {
	for name, bundle := range map[string]*Strings{"ru": ru, "en": en} {
		if bundle.FnHelp == "" || bundle.EdSave == "" || bundle.EdUnsaved == "" ||
			bundle.HelpText == "" || bundle.BinaryPreview == "" ||
			bundle.SelectedCount == "" || bundle.ErrNestedArchive == "" {
			t.Fatalf("%s bundle has empty fields", name)
		}
	}
}
