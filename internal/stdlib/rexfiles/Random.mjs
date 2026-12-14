// Random.mjs — JS companion for Std:Random

// The same range as in random.go: from 1 to 2^31 - 2.
export function systemSeed() {
    return Math.floor(Math.random() * 2147483646) + 1;
}
