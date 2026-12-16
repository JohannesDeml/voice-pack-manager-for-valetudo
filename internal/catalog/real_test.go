package catalog

import (
	"context"
	"os"
	"testing"
)

// TestRealCatalog fetches the real catalog when VPM_REAL_CATALOG=1.
func TestRealCatalog(t *testing.T) {
	if os.Getenv("VPM_REAL_CATALOG") == "" {
		t.Skip("set VPM_REAL_CATALOG=1 to fetch the real catalog")
	}
	c := &Client{CacheDir: t.TempDir()}
	list, err := c.List(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range list.Entries {
		t.Logf("%5d v%d %-3s %-16s %s / %s", e.ID, e.Version, e.Language, e.Slug, e.Title, e.Subtitle)
		if e.Downloadable() {
			n++
		}
	}
	if n < 5 {
		t.Fatalf("only %d downloadable packs", n)
	}
	de, err := c.Entry(context.Background(), 103)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Download(context.Background(), de); err != nil {
		t.Fatal(err)
	}
}
