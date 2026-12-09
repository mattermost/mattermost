// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/* global globalThis */

const {TestEnvironment} = require('jest-environment-jsdom');

// jsdom doesn't implement fetch, so expose Node's built-in one, which nock intercepts, along with the globals that
// nock and fetch need and jsdom is missing.
const nodeGlobals = [
    'Headers',
    'Response',
    'ReadableStream',
    'TransformStream',
    'WritableStream',
    'TextDecoder',
    'TextEncoder',
];

// Node's fetch only accepts its own AbortSignal, so follow jsdom's signals with a Node one.
function toNodeSignal(signal) {
    if (!signal || signal instanceof AbortSignal) {
        return signal;
    }

    const controller = new AbortController();
    if (signal.aborted) {
        controller.abort(signal.reason);
    } else {
        signal.addEventListener('abort', () => controller.abort(signal.reason), {once: true});
    }

    return controller.signal;
}

function toNodeInit(init) {
    if (!init?.signal) {
        return init;
    }

    return {...init, signal: toNodeSignal(init.signal)};
}

class JSDOMRequest extends Request {
    constructor(input, init) {
        super(input, toNodeInit(init));
    }
}

class JSDOMWithFetchEnvironment extends TestEnvironment {
    constructor(...args) {
        super(...args);

        for (const globalName of nodeGlobals) {
            this.global[globalName] = globalThis[globalName];
        }

        this.global.Request = JSDOMRequest;
        this.global.fetch = (input, init) => fetch(input, toNodeInit(init));
    }
}

module.exports = JSDOMWithFetchEnvironment;
