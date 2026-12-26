// Client.mjs — JS companion for Std:Http.Client
import { arrayToList, err, listToArray, ok } from "./rex_prelude.mjs";

// answered gets the status, the headers and the body, or why there is no answer. That is "" if there was no time left.
export function start(method, url, headers, body, timeout, answered) {
    ask(method, url, headers, body, timeout).then(ok, (e) => err(e.name === "TimeoutError" ? "" : reason(e))).then(answered);
}

async function ask(method, url, headers, body, timeout) {
    const response = await fetch(url, {
        method,
        headers: listToArray(headers).map(([name, value]) => [name, toBytes(value)]),
        // As bytes, since fetch adds a Content-Type to a text
        body: body === "" ? undefined : new TextEncoder().encode(body),
        signal: AbortSignal.timeout(timeout),
    });
    const text = await response.text();
    // The body is unpacked by now, so what these say is about something else. Go leaves them out too
    const packed = response.headers.has("content-encoding") ? ["content-encoding", "content-length"] : [];
    const received = [...response.headers].filter(([name]) => !packed.includes(name)).map(([name, value]) => [name, fromBytes(value)]);
    return [response.status, arrayToList(received), text];
}

// For fetch, each character of a header is a byte. Here it is a text in UTF-8, as in Go.
function toBytes(text) {
    return /^[\x00-\x7f]*$/.test(text) ? text : String.fromCharCode(...new TextEncoder().encode(text));
}

function fromBytes(bytes) {
    return /^[\x00-\x7f]*$/.test(bytes) ? bytes : new TextDecoder().decode(Uint8Array.from(bytes, (c) => c.charCodeAt(0)));
}

// Node.js has the reason in the cause. A browser says none, so that a page learns nothing about other servers.
function reason(e) {
    return e.cause?.message || e.cause?.code || e.message || "the request failed";
}
