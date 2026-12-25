package treeparse

/*
#include <stdint.h>
int treeparse_on_stack(size_t stack, uintptr_t call);
*/
import "C"

import (
	"fmt"
	"runtime/cgo"
)

// A level of the parser's recursion takes 128 bytes of stack where it was
// measured, and there is at most one per byte of text: 256 leaves it double.
// Address space is what a stack costs; memory is taken as it is used.
//
// On Windows the runtime takes no thread of more than 64 MB for its own, which
// a callback makes it. 60 are 490,000 levels, about one for every byte of the
// largest file the graph takes in.
const (
	stackPerByte = 256
	minStack     = 8 << 20
	maxStack     = 60 << 20
)

// stackFor is the stack for a text of n bytes.
func stackFor(n int) int {
	return min(max(minStack, n*stackPerByte), maxStack)
}

// onStack runs fn on a thread with a stack of that size and waits for it. C
// code called from fn runs on that stack: the thread's own is what a callback
// into Go leaves for it. The stacks of the runtime's threads are 2 MB on
// Windows and whatever the system's limit says elsewhere.
func onStack(stack int, fn func()) error {
	h := cgo.NewHandle(fn)
	defer h.Delete()
	if code := C.treeparse_on_stack(C.size_t(stack), C.uintptr_t(h)); code != 0 {
		return fmt.Errorf("treeparse: no thread to parse on (error %d)", int(code))
	}
	return nil
}

//export treeparseCall
func treeparseCall(h C.uintptr_t) {
	cgo.Handle(h).Value().(func())()
}
