// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// A small axios-like request helper on the global fetch. Resolves to {status, headers, data}; headers are
// lower-cased (set-cookie is an array) and data is parsed JSON for JSON responses, text otherwise.
// Rejects non-2xx responses with an Error whose .response has the same shape, as axios does.

async function request({url, method = 'get', headers = {}, data}) {
    const init = {method: method.toUpperCase(), headers: {...headers}};
    if (data !== undefined) {
        if (
            typeof data === 'string' ||
            data instanceof FormData ||
            data instanceof Blob ||
            data instanceof URLSearchParams
        ) {
            init.body = data;
        } else {
            init.body = JSON.stringify(data);
            if (!Object.keys(init.headers).some((name) => name.toLowerCase() === 'content-type')) {
                init.headers['Content-Type'] = 'application/json';
            }
        }
    }

    const res = await fetch(url, init);

    const responseHeaders = Object.fromEntries(res.headers.entries());
    responseHeaders['set-cookie'] = res.headers.getSetCookie();
    const text = await res.text();
    const isJson = (responseHeaders['content-type'] || '').includes('json');
    const response = {status: res.status, headers: responseHeaders, data: isJson && text ? JSON.parse(text) : text};

    if (!res.ok) {
        throw Object.assign(new Error(`Request failed with status code ${res.status}`), {response});
    }
    return response;
}

module.exports = {request};
