// Bitwise.mjs — JS companion for Std:Bitwise
//
// JavaScript's own operators only know 32 bits. These compute with 64 like those of Go, and the result is the number nearest
// to that of Go. So it is exact as long as all numbers are within ±2^53. high(n) has the upper 32 bits of a number, and n | 0
// the lower ones, also of a negative one.

const two32 = 4294967296;
const high = (n) => Math.floor(n / two32);
const join = (upper, lower) => upper * two32 + (lower >>> 0);

// The first line of each is only there because it is faster: both numbers fit into 32 bits. Shifted numbers of Std:Random do not.
export function bitAnd(a, b) {
    if ((a | 0) === a && (b | 0) === b) return a & b;
    return join(high(a) & high(b), a & b);
}

export function bitOr(a, b) {
    if ((a | 0) === a && (b | 0) === b) return a | b;
    return join(high(a) | high(b), a | b);
}

export function bitXor(a, b) {
    if ((a | 0) === a && (b | 0) === b) return a ^ b;
    return join(high(a) ^ high(b), a ^ b);
}

export function bitNot(a) {
    return -1 - a;
}

const powers = Array.from({ length: 64 }, (_, n) => 2 ** n);

// A count below 0 or above 63 shifts everything out.
export function shiftLeft(a, n) {
    if (n < 0 || n > 63) return 0;
    const result = a * powers[n];
    return Math.abs(result) < powers[63] ? result : join(high(result) | 0, result);
}

export function shiftRight(a, n) {
    return Math.floor(n < 0 || n > 63 ? Math.sign(a) / two32 : a / powers[n]);
}
