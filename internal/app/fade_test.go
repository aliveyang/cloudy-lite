package app

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Lite shows a cover at once when it is ready, with no fade.
func TestArtFadesIn(t *testing.T) {
	var bmp *ui.Bitmap
	var in float32
	tt := ui.NewTester(func(c *ui.Context) { in = artIn(ui.Box(c).Size(40, 40), bmp) }, 100, 100)
	tt.Frame()
	if in != 0 {
		t.Fatalf("shown %v while loading", in)
	}
	bmp = ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 4, 4)))
	tt.Frame()
	if in != 1 {
		t.Errorf("shown %v once ready", in)
	}

	in = 0
	ready := ui.NewTester(func(c *ui.Context) { in = artIn(ui.Box(c).Size(40, 40), bmp) }, 100, 100)
	ready.Frame()
	if in != 1 {
		t.Errorf("a cover ready at once shown %v", in)
	}
}
