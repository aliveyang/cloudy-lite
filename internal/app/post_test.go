package app

import (
	"reflect"
	"testing"
)

// Functions posted together run in the order they arrived, and the batch
// draws once.
func TestFlushPostsRunsInOrder(t *testing.T) {
	a := newTestApp()
	var got []int
	a.postQ.fns = []func(){
		func() { got = append(got, 1) },
		func() { got = append(got, 2) },
	}
	a.postQ.scheduled = true
	a.flushPosts()
	if !reflect.DeepEqual(got, []int{1, 2}) {
		t.Fatalf("posts ran in %v, want [1 2]", got)
	}
	if a.postQ.fns != nil || a.postQ.scheduled {
		t.Fatal("the batch was not cleared")
	}
}
