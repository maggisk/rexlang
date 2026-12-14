// DateTime.mjs — JS companion for Std:DateTime

export function dateTimeNow() {
    return Date.now();
}

const last = 8640000000000000 - 86400000; // a day before the end of what a Date can be, because the local time can be beyond that

// getTimezoneOffset has no seconds, which local times had until about 1900.
export function dateTimeUtcOffset(ms) {
    if (Math.abs(ms) > last) return 0;
    const local = new Date(ms);
    const utc = new Date(0);
    utc.setUTCFullYear(local.getFullYear(), local.getMonth(), local.getDate());
    utc.setUTCHours(local.getHours(), local.getMinutes(), local.getSeconds(), local.getMilliseconds());
    return (utc.getTime() - local.getTime()) / 1000;
}
