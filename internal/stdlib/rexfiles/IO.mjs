// IO.mjs — JS companion for Std:IO (browser target). write and writeLine are in the runtime of
// the compiler (javascript.go), so that a program which only prints needs no second file.

export function readLine(_prompt) {
    return "";
}

export function readFile(_path) {
    return { $tag: "Err", _0: "readFile not available in browser" };
}

export function writeFile(_path, _content) {
    return { $tag: "Err", _0: "writeFile not available in browser" };
}

export function appendFile(_path, _content) {
    return { $tag: "Err", _0: "appendFile not available in browser" };
}

export function fileExists(_path) {
    return false;
}

export function listDir(_path) {
    return { $tag: "Err", _0: "listDir not available in browser" };
}
