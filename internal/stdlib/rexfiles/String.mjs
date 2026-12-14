// String.mjs — JS companion for Std:String
//
// A String of Rex is a list of code points. A JavaScript string is a list of units, and what is above U+FFFF has two of them, which
// are called a surrogate pair. Most strings have none, and then every unit is a code point. Half a pair on its own, which
// only other JavaScript code can make, counts as a code point too.

const nothing = { $tag: "Nothing" };
const just = (value) => ({ $tag: "Just", _0: value });

function listOf(items) {
    let list = null;
    for (let i = items.length - 1; i >= 0; i--) list = { $tag: "Cons", head: items[i], tail: list };
    return list;
}

function arrayOf(list) {
    const items = [];
    for (; list !== null; list = list.tail) items.push(list.head);
    return items;
}

const pair = /[\ud800-\udbff][\udc00-\udfff]/;

const isPair = (s, i) => (s.charCodeAt(i) & 0xfc00) === 0xd800 && (s.charCodeAt(i + 1) & 0xfc00) === 0xdc00;

// count returns how many code points a string has.
function count(s) {
    let n = s.length;
    if (pair.test(s)) {
        for (let i = 0; i < s.length; i++) {
            if (isPair(s, i)) { n--; i++; }
        }
    }
    return n;
}

// place returns where the code point with a number starts. Below 0 that is the start, and beyond the last one the end. It only looks at what is
// before that, so walking through a text with take 1 and drop 1 is fast.
function place(s, number) {
    if (number <= 0) return 0;
    if (number >= s.length) return s.length;
    if (!pair.test(s.slice(0, number + 1))) return number;
    let i = 0;
    for (; number > 0 && i < s.length; number--) i += isPair(s, i) ? 2 : 1;
    return i;
}

const pointAt = (s, i) => isPair(s, i) ? s.slice(i, i + 2) : s[i];

const points = (s) => pair.test(s) ? [...s] : s.split("");

// What Unicode calls White_Space. JavaScript's own trim and \s differ from it in U+0085 and U+FEFF.
const isSpace = (c) => c === 32 || c >= 9 && c <= 13 || c >= 0x85 &&
    (c === 0x85 || c === 0xa0 || c === 0x1680 || c >= 0x2000 && c <= 0x200a || c === 0x2028 || c === 0x2029 || c === 0x202f || c === 0x205f || c === 0x3000);
const spaces = /[\t-\r \x85\xa0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+/;

export function length(s) {
    return count(s);
}

// Each code point becomes the one that Unicode has for it, as in Go. JavaScript also makes several of one, SS of ß, and then
// looks at what comes after a Σ.
export function toUpper(s) {
    return /^[\0-\x7f]*$/.test(s) ? s.toUpperCase() : mapPoints(s, upper);
}

export function toLower(s) {
    return /^[\0-\x7f]*$/.test(s) ? s.toLowerCase() : mapPoints(s, lower);
}

function mapPoints(s, f) {
    let result = "";
    for (const c of s) result += f(c);
    return result;
}

const isOne = (s) => s.length === (isPair(s, 0) ? 2 : 1);

function upper(c) {
    const large = c.toUpperCase();
    if (isOne(large)) return large;
    // For some Greek letters with an iota below there is one for both
    const n = c.charCodeAt(0);
    if (n >= 0x1f80 && n <= 0x1faf && (n & 8) === 0) return String.fromCharCode(n + 8);
    if (n === 0x1fb3 || n === 0x1fc3 || n === 0x1ff3) return String.fromCharCode(n + 9);
    return c;
}

function lower(c) {
    const small = c.toLowerCase();
    return isOne(small) ? small : c === "\u0130" ? "i" : c;
}

function firstNoSpace(s) {
    let i = 0;
    while (i < s.length && isSpace(s.charCodeAt(i))) i++;
    return i;
}

function afterLastNoSpace(s, from) {
    let i = s.length;
    while (i > from && isSpace(s.charCodeAt(i - 1))) i--;
    return i;
}

export function trim(s) {
    const from = firstNoSpace(s);
    return s.slice(from, afterLastNoSpace(s, from));
}

export function trimLeft(s) {
    return s.slice(firstNoSpace(s));
}

export function trimRight(s) {
    return s.slice(0, afterLastNoSpace(s, 0));
}

export function split(sep, s) {
    return listOf(sep === "" ? points(s) : s.split(sep));
}

export function join(sep, lst) {
    return arrayOf(lst).join(sep);
}

export function contains(sub, s) {
    return s.includes(sub);
}

export function startsWith(pfx, s) {
    return s.startsWith(pfx);
}

export function endsWith(sfx, s) {
    return s.endsWith(sfx);
}

export function charAt(number, s) {
    const i = number < 0 ? s.length : place(s, number);
    return i < s.length ? just(pointAt(s, i)) : nothing;
}

export function substring(start, end, s) {
    return s.slice(place(s, start), Math.max(place(s, start), place(s, end)));
}

export function indexOf(sub, s) {
    const i = s.indexOf(sub);
    return i >= 0 ? just(count(s.slice(0, i))) : nothing;
}

export function replace(from, to, s) {
    if (from === "") return to + points(s).map((c) => c + to).join("");
    return s.split(from).join(to);
}

export function take(n, s) {
    return s.slice(0, place(s, n));
}

export function drop(n, s) {
    return s.slice(place(s, n));
}

export function repeat(n, s) {
    return n <= 0 ? "" : s.repeat(n);
}

// padding returns what a text needs to have a width.
function padding(width, pad, s) {
    return pad === "" ? "" : repeat(width - count(s), pointAt(pad, 0));
}

export function padLeft(width, pad, s) {
    return padding(width, pad, s) + s;
}

export function padRight(width, pad, s) {
    return s + padding(width, pad, s);
}

export function words(s) {
    return listOf(s.split(spaces).filter((word) => word !== ""));
}

export function lines(s) {
    const parts = s.split(/\r?\n/);
    if (parts[parts.length - 1] === "") parts.pop();
    return listOf(parts);
}

export function charCode(s) {
    return s === "" ? nothing : just(s.codePointAt(0));
}

export function fromCharCode(n) {
    if (n < 0 || n > 0x10FFFF || n >= 0xD800 && n <= 0xDFFF) return nothing;
    return just(String.fromCodePoint(n));
}

// An Int is exact up to 2^53. The number above that becomes 2^53 too, so there only the text can tell.
const largest = "9007199254740992";

export function parseInt(s) {
    const text = trim(s);
    if (!/^[+-]?[0-9]+$/.test(text)) return nothing;
    const n = Number(text);
    if (!Number.isSafeInteger(n) && text.replace(/^[+-]?0*/, "") !== largest) return nothing;
    return just(n);
}

export function parseFloat(s) {
    const text = trim(s);
    if (!/^[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)([eE][+-]?[0-9]+)?$/.test(text)) return nothing;
    const n = Number(text);
    return Number.isFinite(n) ? just(n) : nothing;
}

export function reverse(s) {
    return points(s).reverse().join("");
}

export function toList(s) {
    return listOf(points(s));
}

export function fromList(lst) {
    return arrayOf(lst).join("");
}
