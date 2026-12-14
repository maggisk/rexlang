// Math.mjs — JS companion for Std:Math

export function toFloat(n) {
    return n + 0; // an Int can be -0, which would show as -0.0
}

// toInt makes an Int of a whole number. Those of Go go up to 2^63, and what is larger becomes the largest one.
function toInt(n) {
    if (n >= -9223372036854775808 && n <= 9223372036854775808) return n;
    return n > 0 ? 9223372036854775808 : n < 0 ? -9223372036854775808 : 0;
}

// Math.round goes up from -2.5.
export function round(n) {
    const whole = Math.trunc(n);
    return toInt(Math.abs(n - whole) >= 0.5 ? whole + Math.sign(n) : whole);
}

export function floor(n) {
    return toInt(Math.floor(n));
}

export function ceiling(n) {
    return toInt(Math.ceil(n));
}

export function truncate(n) {
    return toInt(Math.trunc(n));
}

export function sqrt(n) {
    return Math.sqrt(n);
}

// The same as in Go and in C: 1 to the power of anything is 1, also of NaN, and so is -1 to the power of infinity.
export function pow(base, exp) {
    if (base === 1 || base === -1 && Math.abs(exp) === Infinity) return 1;
    return Math.pow(base, exp);
}

export function sin(n) {
    return Math.sin(n);
}

export function cos(n) {
    return Math.cos(n);
}

export function tan(n) {
    return Math.tan(n);
}

export function asin(n) {
    return Math.asin(n);
}

export function acos(n) {
    return Math.acos(n);
}

export function atan(n) {
    return Math.atan(n);
}

export function atan2(y, x) {
    return Math.atan2(y, x);
}

export function log(n) {
    return Math.log(n);
}

export function exp(n) {
    return Math.exp(n);
}

export const pi = Math.PI;

export const e = Math.E;
