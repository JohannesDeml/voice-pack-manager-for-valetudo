package sounds

import "testing"

func TestLookup(t *testing.T) {
	got := Lookup("clean_finish.wav")
	if got != (Info{Title: "Cleaning finished", Category: "cleaning", Known: true}) {
		t.Errorf("clean_finish.wav: %+v", got)
	}
	if got := Lookup("START.WAV"); got.Title != "Cleaning started" {
		t.Errorf("case-insensitive lookup: %+v", got)
	}
	if got := Lookup("my_new-sound.wav"); got != (Info{Title: "My new sound", Category: "other"}) {
		t.Errorf("unknown name: %+v", got)
	}
}

// Every known sound must be in a declared category.
func TestCategories(t *testing.T) {
	ids := map[string]bool{}
	for _, c := range Categories {
		ids[c.ID] = true
	}
	for name, e := range known {
		if !ids[e.category] {
			t.Errorf("%s: unknown category %q", name, e.category)
		}
	}
}

// The German pack has 88 sounds; all of them should be known.
func TestCoversRealPack(t *testing.T) {
	if n := len(Names()); n != 88 {
		t.Errorf("%d known sounds, want 88", n)
	}
}
