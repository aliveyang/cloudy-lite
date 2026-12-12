package player

import (
	"testing"

	"netease-music-mygo/internal/netease"
)

// Lite caps the system media cover at 400px, whatever size was asked for.
func TestCoverURLFollowsCoverSize(t *testing.T) {
	defer CoverSize.Store(CoverSize.Load())
	tr := netease.Track{Album: netease.Album{PicURL: "http://p1.music.126.net/x/1.jpg"}}
	for _, c := range []struct {
		n    int32
		want string
	}{
		{600, "https://p1.music.126.net/x/1.jpg?param=400y400"},
		{1080, "https://p1.music.126.net/x/1.jpg?param=400y400"},
		{0, "https://p1.music.126.net/x/1.jpg"},
	} {
		CoverSize.Store(c.n)
		if got := coverURL(tr); got != c.want {
			t.Errorf("CoverSize %d: %s, want %s", c.n, got, c.want)
		}
	}
}
