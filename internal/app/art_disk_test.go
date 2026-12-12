package app

import (
	"os"
	"testing"
	"time"
)

// A cover read again soon is not touched: the cache's least recently used
// order is coarse enough without a metadata write on every hit.
func TestArtDiskReadKeepsRecentMtime(t *testing.T) {
	dir := t.TempDir()
	d := &artDisk{dir: dir, limit: 1 << 20, size: -1}
	url := "https://example.test/cover.jpg"
	d.write(url, []byte("cover"))
	p := d.path(dir, url)

	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	if _, ok := d.read(url); !ok {
		t.Fatal("cover not read")
	}
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(old) {
		t.Fatalf("a recent hit moved ModTime from %v to %v", old, info.ModTime())
	}

	veryOld := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(p, veryOld, veryOld); err != nil {
		t.Fatal(err)
	}
	if _, ok := d.read(url); !ok {
		t.Fatal("cover not read")
	}
	info, err = os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(info.ModTime()) > time.Minute {
		t.Fatalf("an old hit left ModTime at %v", info.ModTime())
	}
}
