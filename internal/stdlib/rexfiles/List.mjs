// List.mjs — JS companion for Std:List
//
// The cells that Std:List sorts are an array.

export function cellsOf(list) {
    const cells = [];
    for (; list !== null; list = list.tail) cells.push(list.head);
    return cells;
}

export function listOf(cells) {
    let list = null;
    for (let i = cells.length - 1; i >= 0; i--) list = { $tag: "Cons", head: cells[i], tail: list };
    return list;
}

export function get(cells, i) {
    return cells[i];
}

export function set(cells, i, item) {
    cells[i] = item;
}
