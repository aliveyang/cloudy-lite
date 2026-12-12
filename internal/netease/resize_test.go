package netease

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResizedReplacesSize(t *testing.T) {
	if got, want := Resized("https://p1.music.126.net/a.jpg?param=400y400", 96), "https://p1.music.126.net/a.jpg?param=96y96"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	path := filepath.Join(t.TempDir(), "a.jpg")
	if err := os.WriteFile(path, []byte("cover"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, want := Resized(path+"\x00px=400", 96), path+"\x00px=96"; got != want {
		t.Fatalf("local: got %q, want %q", got, want)
	}
	if got, want := Resized("https://p1.music.126.net/a.jpg", 96), "https://p1.music.126.net/a.jpg?param=96y96"; got != want {
		t.Fatalf("unsized: got %q, want %q", got, want)
	}
}
