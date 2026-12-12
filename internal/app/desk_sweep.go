package app

// The desktop lyrics light the line sung in steps, cut across the character
// being sung rather than painted with a shader.

// deskSweepBands is how many steps the edge between what is sung and what
// is not takes, across sweepFeather ems: each a copy of the line, cut to
// it, in a color between the two.
const deskSweepBands = 3

// sweepEdge is how wide the soft edge of a lit run is: a fraction of the
// type size, kept within the room around it.
func sweepEdge(size, room float32) float32 {
	if room <= 0 {
		return 0
	}
	return min(size*0.6, room*0.5)
}

// deskBand keys a step of a lit edge.
type deskBand int
