//go:build ignore

package main

// The cells that Std:List sorts are a slice.

func Std_List_cellsOf(lst *RexList) any {
	n := 0
	for l := lst; l != nil; l = l.Tail {
		n++
	}
	cells := make([]any, 0, n)
	for ; lst != nil; lst = lst.Tail {
		cells = append(cells, lst.Head)
	}
	return cells
}

func Std_List_listOf(cells any) *RexList {
	items := cells.([]any)
	var lst *RexList
	for i := len(items) - 1; i >= 0; i-- {
		lst = &RexList{Head: items[i], Tail: lst}
	}
	return lst
}

func Std_List_get(cells any, i int64) any       { return cells.([]any)[i] }
func Std_List_set(cells any, i int64, item any) { cells.([]any)[i] = item }
