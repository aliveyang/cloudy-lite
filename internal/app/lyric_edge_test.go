package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A line fades at the pane's edges and shows whole in the middle.
func TestLyricEdgeFadesAtPaneEdges(t *testing.T) {
	view := ui.Rect{X: 0, Y: 100, W: 600, H: 500}
	const line = float32(56)
	mid := ui.Rect{X: 0, Y: view.Y + view.H/2 - line/2, W: 400, H: line}
	if e := lineEdge(mid, view); e != 1 {
		t.Errorf("a line in the middle shows at %.3f", e)
	}
	for _, y := range []float32{view.Y - line, view.Y + view.H} {
		b := ui.Rect{X: 0, Y: y, W: 400, H: line}
		if e := lineEdge(b, view); e > 0.001 {
			t.Errorf("a line outside the pane shows at %.3f", e)
		}
	}
}
