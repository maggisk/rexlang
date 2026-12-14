// DateTime.mjs — JS companion for Std:DateTime

export function dateTimeNow() {
    return Date.now();
}

// getTimezoneOffset has no seconds, which local times had until about 1900.
export function dateTimeUtcOffset(ms) {
    const local = new Date(ms);
    if (Number.isNaN(local.getTime())) return 0;
    const utc = new Date(0);
    utc.setUTCFullYear(local.getFullYear(), local.getMonth(), local.getDate());
    utc.setUTCHours(local.getHours(), local.getMinutes(), local.getSeconds(), local.getMilliseconds());
    return (utc.getTime() - local.getTime()) / 1000;
}
