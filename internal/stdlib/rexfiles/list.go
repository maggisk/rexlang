//go:build ignore

package main

// Std_List_sortWith sorts a list by a function of Rex. Elements of which none comes before the other
// keep their order.
func Std_List_sortWith(cmpFn any, lst *RexList) *RexList {
	var items []any
	for l := lst; l != nil; l = l.Tail {
		items = append(items, l.Head)
	}
	rexMergeSort(cmpFn.(func(any) any), items, make([]any, len(items)))
	var result *RexList
	for i := len(items) - 1; i >= 0; i-- {
		result = &RexList{Head: items[i], Tail: result}
	}
	return result
}

// rexMergeSort sorts items. space is as long, and what is in there does not matter.
//
// The function takes its arguments one by one, so comparing one element with several others is
// faster than comparing pairs. That is why the steps are as they are.
func rexMergeSort(cmpFn func(any) any, items, space []any) {
	isBefore := func(item any) func(any) bool {
		compare := cmpFn(item).(func(any) any)
		return func(other any) bool {
			_, less := compare(other).(Rex_Ordering_LT)
			return less
		}
	}
	if len(items) <= 8 {
		for i := 1; i < len(items); i++ {
			item, before, j := items[i], isBefore(items[i]), i
			for ; j > 0 && before(items[j-1]); j-- {
				items[j] = items[j-1]
			}
			items[j] = item
		}
		return
	}
	half := len(items) / 2
	rexMergeSort(cmpFn, items[:half], space[:half])
	rexMergeSort(cmpFn, items[half:], space[half:])
	if !isBefore(items[half])(items[half-1]) {
		return // all of the second half belongs after the first one
	}
	left := append(space[:0], items[:half]...)
	to, l := 0, 0
	for r := half; r < len(items) && l < len(left); r++ {
		for before := isBefore(items[r]); l < len(left) && !before(left[l]); l++ {
			items[to] = left[l]
			to++
		}
		items[to] = items[r]
		to++
	}
	_ = append(items[:to], left[l:]...) // there is room for exactly these
}
