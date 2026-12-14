// Json.mjs — JS companion for Std:Json
//
// JSON.parse does the work where it can, because it is much faster. The parser here does the rest: errors, and what JSON.parse does in another
// way. It has the same structure and the same messages as the one in json.go. A random test compares them.

const mostLevels = 500; // a decoder that uses itself can take as many in JavaScript

class Problem {
    constructor(text) { this.text = text; }
}

const simple = { '"': '"', "\\": "\\", "/": "/", b: "\b", f: "\f", n: "\n", r: "\r", t: "\t" };

const ordinary = /[^"\\\0-\x1f]*/y; // what a string has that needs no second look

class Reader {
    constructor(text) {
        this.text = text;
        this.at = 0; // where it is
        this.depth = 0; // how many lists and objects are around that
    }

    // fail says what is wrong at a place.
    fail(at, problem) {
        const before = this.text.slice(0, at), line = before.split("\n").length;
        const column = [...before.slice(before.lastIndexOf("\n") + 1)].length + 1;
        throw new Problem(`line ${line}, column ${column}: ${problem}`);
    }

    expected(what) {
        const found = this.at < this.text.length ? "found " + this.found() : "the text ends here";
        this.fail(this.at, "expected " + what + ", but " + found);
    }

    // found shows what is at this place: a word or number, or else one code point.
    found() {
        const word = this.word();
        if (word !== "") return "'" + shortened(word) + "'";
        const c = this.text.codePointAt(this.at);
        if (c <= 0x20 || c >= 0x7f && c <= 0xa0 || c >= 0x2000 && c <= 0x206f || c === 0xfeff) return "U+" + hexOf(c).toUpperCase();
        return "'" + String.fromCodePoint(c) + "'";
    }

    // word returns the letters and digits from here on.
    word() {
        const letters = /[0-9a-zA-Z_]*/y;
        letters.lastIndex = this.at;
        return letters.exec(this.text)[0];
    }

    space() {
        for (;; this.at++) {
            const c = this.text.charCodeAt(this.at);
            if (c !== 0x20 && c !== 0x0a && c !== 0x0d && c !== 0x09) return;
        }
    }

    // is returns whether a character comes next, and goes on after it.
    is(c) {
        if (this.text.charCodeAt(this.at) !== c) return false;
        this.at++;
        return true;
    }

    enter() {
        if (this.depth === mostLevels) this.fail(this.at, `there are more than ${mostLevels} lists and objects inside each other`);
        this.depth++;
        this.at++;
        this.space();
    }

    value() {
        this.space();
        const c = this.text.charCodeAt(this.at);
        if (c === 0x22) return { $tag: "JStr", _0: this.str() };
        if (c === 0x2d || c >= 0x30 && c <= 0x39) return { $tag: "JNum", _0: this.number() };
        if (c === 0x7b) return this.object();
        if (c === 0x5b) return this.list();
        const word = this.word();
        if (word === "true" || word === "false") {
            this.at += word.length;
            return { $tag: "JBool", _0: word === "true" };
        }
        if (word === "null") {
            this.at += word.length;
            return { $tag: "JNull" };
        }
        this.expected("a value");
    }

    list() {
        this.enter();
        let items = null, last = null;
        if (!this.is(0x5d)) {
            for (;;) {
                const cell = { $tag: "Cons", head: this.value(), tail: null };
                if (last === null) items = cell; else last.tail = cell;
                last = cell;
                this.space();
                if (this.is(0x2c)) continue;
                if (this.is(0x5d)) break;
                this.expected("',' or ']'");
            }
        }
        this.depth--;
        return { $tag: "JArr", _0: items };
    }

    object() {
        this.enter();
        let pairs = null, last = null;
        if (!this.is(0x7d)) {
            let what = "a key in double quotes or '}'";
            let size = 0;
            let known = null; // for a large object
            for (;;) {
                this.space();
                if (this.text.charCodeAt(this.at) !== 0x22) this.expected(what);
                what = "a key in double quotes";
                const key = this.str();
                this.space();
                if (!this.is(0x3a)) this.expected("':'");
                const pair = [key, this.value()];

                // If a key is there twice, the last value counts, at the place of the first one
                let same = pairs;
                if (known !== null) same = known.get(key) ?? null;
                else while (same !== null && same.head[0] !== key) same = same.tail;
                if (same !== null) {
                    same.head = pair;
                } else {
                    const cell = { $tag: "Cons", head: pair, tail: null };
                    if (last === null) pairs = cell; else last.tail = cell;
                    last = cell;
                    if (++size, known !== null) {
                        known.set(key, cell);
                    } else if (size === 16) {
                        known = new Map();
                        for (let p = pairs; p !== null; p = p.tail) known.set(p.head[0], p);
                    }
                }

                this.space();
                if (this.is(0x2c)) continue;
                if (this.is(0x7d)) break;
                this.expected("',' or '}'");
            }
        }
        this.depth--;
        return { $tag: "JObj", _0: pairs };
    }

    digits() {
        const start = this.at;
        for (;; this.at++) {
            const c = this.text.charCodeAt(this.at);
            if (!(c >= 0x30 && c <= 0x39)) break;
        }
        if (this.at === start) this.expected("a digit");
    }

    number() {
        const start = this.at;
        this.is(0x2d);
        if (!this.is(0x30)) this.digits();
        if (this.is(0x2e)) this.digits();
        if (this.is(0x65) || this.is(0x45)) {
            if (!this.is(0x2b)) this.is(0x2d);
            this.digits();
        }
        const text = this.text.slice(start, this.at), n = Number(text);
        if (!Number.isFinite(n)) this.fail(start, "the number " + shortened(text) + " is too large for a Float");
        return n;
    }

    // str reads a string. Most have nothing to change, and then this is a part of the text.
    str() {
        const start = this.at++;
        ordinary.lastIndex = this.at;
        ordinary.test(this.text);
        let result = "", from = this.at;
        for (this.at = ordinary.lastIndex;; this.at++) {
            const c = this.text.charCodeAt(this.at);
            if (c === 0x22) break;
            if (c === 0x5c) {
                result += this.text.slice(from, this.at++);
                result += this.escape();
                from = this.at--;
            } else if (c < 0x20) {
                this.fail(this.at, `a string cannot have U+${hexOf(c).toUpperCase()} in it. Write \\u${hexOf(c)}`);
            } else if (this.at >= this.text.length) {
                this.fail(start, "this string has no end");
            }
        }
        const rest = this.text.slice(from, this.at++);
        return result === "" ? rest : result + rest;
    }

    // escape reads what comes after a backslash.
    escape() {
        const c = this.text[this.at];
        if (c !== undefined && Object.hasOwn(simple, c)) {
            this.at++;
            return simple[c];
        }
        if (c === "u") {
            this.at++;
            const first = this.hex();
            if (first < 0xd800 || first > 0xdfff) return String.fromCharCode(first);
            const at = this.at;
            if (first < 0xdc00) {
                if (this.is(0x5c) && this.is(0x75)) {
                    const second = this.hex();
                    if (second >= 0xdc00 && second <= 0xdfff) return String.fromCharCode(first, second);
                }
                this.at = at;
            }
            return "\ufffd"; // half a pair
        }
        this.expected('one of " \\ / b f n r t u after the backslash');
    }

    hex() {
        let n = 0;
        for (let i = 0; i < 4; i++) {
            const digit = "0123456789abcdef0123456789ABCDEF".indexOf(this.text[this.at] ?? "-");
            if (digit < 0) this.expected("4 hexadecimal digits after \\u");
            n = n << 4 | digit & 15;
            this.at++;
        }
        return n;
    }
}

const hexOf = (c) => c.toString(16).padStart(4, "0");

const shortened = (text) => text.length > 20 ? text.slice(0, 20) + "..." : text;

// viaJS lets JSON.parse do the work. It returns null if that fails, or could say something else than the parser here: half a pair stays one in
// JavaScript, keys such as "1" come first wherever they were, a number that is too large is infinite, and what is in a value that another
// one with the same key replaces is not there any more.
function viaJS(s) {
    if (/\\u[dD][89a-fA-F]/.test(s) || /^\s*\{\s*"[0-9]/.test(s)) return null;
    let value;
    try { value = JSON.parse(s); } catch { return null; }
    let keys = 0, isSure = true;
    const convert = (v, level) => {
        if (typeof v === "string") return { $tag: "JStr", _0: v };
        if (typeof v === "number") {
            if (!Number.isFinite(v)) isSure = false;
            return { $tag: "JNum", _0: v };
        }
        if (typeof v === "boolean") return { $tag: "JBool", _0: v };
        if (v === null) return { $tag: "JNull" };
        if (level === mostLevels) isSure = false;
        if (!isSure) return null;
        let list = null;
        if (Array.isArray(v)) {
            for (let i = v.length - 1; i >= 0; i--) list = { $tag: "Cons", head: convert(v[i], level + 1), tail: list };
            return { $tag: "JArr", _0: list };
        }
        const names = Object.keys(v);
        if (names.length > 0 && /^[0-9]/.test(names[0])) isSure = false;
        keys += names.length;
        for (let i = names.length - 1; i >= 0; i--) list = { $tag: "Cons", head: [names[i], convert(v[names[i]], level + 1)], tail: list };
        return { $tag: "JObj", _0: list };
    };
    const json = convert(value, 0);
    return isSure && keys === keysIn(s) ? json : null;
}

// keysIn returns how many keys a right JSON text has: each " that ends a string and has a : after it. What is in front of such a " nearly always
// says that it is an end. If not, the strings before it do, but only those since the last place that is known not to be in a string.
function keysIn(s) {
    let n = 0, outside = 0;
    for (let i = s.indexOf(":"); i >= 0; i = s.indexOf(":", i + 1)) {
        let quote = i - 1;
        while (s.charCodeAt(quote) <= 0x20) quote--;
        if (s.charCodeAt(quote) !== 0x22) continue;
        const before = s[quote - 1];
        if (before === "\\" || before === "," || before === ":" || before === "[" || before === "{" || !(before > " ")) {
            while (outside <= quote) { // from one string to the next
                const start = s.indexOf('"', outside);
                if (start >= quote) break;
                outside = endOfString(s, start);
            }
            if (outside !== quote + 1) continue; // it starts one, or it is in one after a backslash
        }
        n++;
        outside = i + 1;
    }
    return n;
}

// endOfString returns the place after a string that starts somewhere.
function endOfString(s, start) {
    let end = start;
    for (;;) {
        end = s.indexOf('"', end + 1);
        let backslashes = 0;
        while (s[end - 1 - backslashes] === "\\") backslashes++;
        if (backslashes % 2 === 0) return end + 1;
    }
}

export function jsonParse(s) {
    const json = viaJS(s);
    if (json !== null) return { $tag: "Ok", _0: json };
    const r = new Reader(s);
    try {
        const json = r.value();
        r.space();
        if (r.at < s.length) r.expected("the end of the text");
        return { $tag: "Ok", _0: json };
    } catch (e) {
        if (e instanceof Problem) return { $tag: "Err", _0: e.text };
        throw e;
    }
}

// quote returns a string as JSON has it.
export function quote(s) {
    if (!/["\\\0-\x1f]/.test(s)) return '"' + s + '"';
    return '"' + s.replace(/["\\\0-\x1f]/g, (c) => {
        switch (c) {
            case "\n": return "\\n";
            case "\r": return "\\r";
            case "\t": return "\\t";
            case '"': case "\\": return "\\" + c;
        }
        return "\\u" + hexOf(c.charCodeAt(0));
    }) + '"';
}
