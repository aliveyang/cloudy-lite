package app

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Sampling a translucent cover must give the same colors with or without
// the decoder's allocation-free pixel accessor.
func TestShrinkSamePixels(t *testing.T) {
	img := image.NewNRGBA(image.Rect(4, 7, 185, 199))
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: uint8(x + y), A: uint8(x * y)})
		}
	}
	if !bytes.Equal(shrink(img, 24).Pix, shrink(struct{ image.Image }{img}, 24).Pix) {
		t.Fatal("cover samples differ")
	}
}

// A local cover already small enough stays byte-for-byte intact, and a
// larger one still scales to the requested size, keeping its proportions.
func TestLocalThumbnailSize(t *testing.T) {
	var data bytes.Buffer
	if err := jpeg.Encode(&data, image.NewRGBA(image.Rect(0, 0, 150, 210)), nil); err != nil {
		t.Fatal(err)
	}
	if got := thumbnail(data.Bytes(), 210); !bytes.Equal(got, data.Bytes()) {
		t.Fatal("re-encoded a cover that already fits")
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(thumbnail(data.Bytes(), 105)))
	if err != nil || cfg.Width != 75 || cfg.Height != 105 {
		t.Fatalf("resized cover: %+v, %v", cfg, err)
	}
}

// Tint uses the cover bytes already fetched when the small copy is not
// cached, rather than making another network request.
func TestCoverTintNeverFetchesSmallCover(t *testing.T) {
	var full bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			img.Set(x, y, color.NRGBA{R: 200, G: 40, B: 40, A: 255})
		}
	}
	if err := jpeg.Encode(&full, img, nil); err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write(full.Bytes())
	}))
	defer srv.Close()
	old := http.DefaultTransport
	http.DefaultTransport = srv.Client().Transport
	defer func() { http.DefaultTransport = old }()

	for _, param := range []string{"400y400", "96y96"} {
		before := hits.Load()
		tint := coverTint(nil, srv.URL+"/cover.jpg?param="+param, full.Bytes())
		if n := hits.Load() - before; n != 0 {
			t.Errorf("%s: fetched the small cover %d times", param, n)
		}
		if tint == (ui.Color{}) {
			t.Errorf("%s: no tint from the full cover", param)
		}
	}
}

// An animated WebP cover, as some playlists have, shows its first frame,
// in the bitmap too, which decodes its data again once it drops its pixels.
func TestAnimatedWebPCover(t *testing.T) {
	b, err := os.ReadFile("testdata/animated.webp")
	if err != nil {
		t.Fatal(err)
	}
	bmp, err := decodeBitmap(b)
	if err != nil {
		t.Fatal(err)
	}
	img, err := decodeImage(b)
	if err != nil {
		t.Fatal(err)
	}
	if r := img.Bounds(); r.Dx() != 24 || r.Dy() != 24 {
		t.Errorf("first frame is %v, want 24×24", r)
	}
	if w, h := bmp.Size(); w != 24 || h != 24 {
		t.Errorf("bitmap is %d×%d, want 24×24", w, h)
	}
}

// A large cover that is still loading shows the cached small copy instead
// of a blank box, keeping the first frame's upload small.
func TestCoverBitmapUsesCachedSmallFallback(t *testing.T) {
	a := newTestApp()
	url := "https://example.com/cover.jpg"
	small := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1, 1)))
	a.art.art[netease.Sized(url, 96)] = &artwork{bmp: small, size: 1}
	a.art.art[netease.Sized(url, 400)] = &artwork{size: 1}
	var got *ui.Bitmap
	tt := ui.NewTester(func(c *ui.Context) {
		got = a.coverBitmap(ui.Box(c), true, url, 400, 96)
	}, 100, 100)
	tt.Frame()
	if got != small {
		t.Fatal("a loading large cover did not fall back to the cached small one")
	}
}

// Once the covers take more than the limit, those asked for least
// recently go, so that a long session does not keep every cover it
// showed; one asked for again stays, however long ago it loaded.
func TestArtCacheDropsLeastRecentCovers(t *testing.T) {
	now := time.Unix(1e9, 0)
	c := newArtCache(func(func()) {})
	c.now, c.limit = func() time.Time { return now }, 100
	for _, key := range []string{"first", "second", "third"} {
		c.add(key, &artwork{used: now, size: 30})
		now = now.Add(time.Minute)
	}
	c.get("first", false)
	c.add("fourth", &artwork{used: now, size: 30})
	if _, ok := c.art["second"]; ok {
		t.Error("kept the cover asked for least recently over the limit")
	}
	for _, key := range []string{"first", "fourth"} {
		if _, ok := c.art[key]; !ok {
			t.Errorf("dropped %q, asked for last", key)
		}
	}
}

// Covers stay under the limit however long since they showed. They went
// after 5 minutes not asked for: going back to a page after a while on
// others, or to the window after a while away, loaded them again.
func TestArtCacheKeepsCoversUnderLimit(t *testing.T) {
	now := time.Unix(1e9, 0)
	c := newArtCache(func(func()) {})
	c.now = func() time.Time { return now }
	page := &artwork{used: now, size: 100 << 10}
	c.add("page", page)
	for range 60 {
		now = now.Add(time.Minute)
		c.get("other", false)
	}
	if c.get("page", false) != page {
		t.Error("dropped a cover not asked for in an hour, under the limit")
	}
}

// A cover dropped while something still holds it comes back as it was.
// It loaded again: Now Playing's cover went while other pages showed,
// though Now Playing still held it, and flashed in once it opened again.
func TestArtCacheKeepsHeldCovers(t *testing.T) {
	now := time.Unix(1e9, 0)
	c := newArtCache(func(func()) {})
	c.now, c.limit = func() time.Time { return now }, 60
	held := &artwork{used: now, size: 30}
	c.add("now playing", held)
	for _, key := range []string{"other", "another"} {
		now = now.Add(time.Minute)
		c.add(key, &artwork{used: now, size: 30})
	}
	if _, ok := c.art["now playing"]; ok {
		t.Fatal("kept a cover over the limit")
	}
	if got := c.get("now playing", false); got != held {
		t.Error("loaded again a cover something still held")
	}
	runtime.KeepAlive(held)
}
