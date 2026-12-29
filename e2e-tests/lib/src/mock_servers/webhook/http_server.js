// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/* eslint-disable no-console */

// A minimal express-style app on node:http, with just what server.js uses: exact-path routes,
// req.body (JSON and urlencoded, {} otherwise), req.query, req.originalUrl and the res.status/json/send/redirect helpers.
// Handler errors and rejected promises become a 500, and unknown routes a 404, like express does.

const http = require('http');

const MAX_BODY_BYTES = 10 * 1024 * 1024;

function createApp() {
    const routes = new Map();

    const server = http.createServer(async (req, res) => {
        const url = new URL(req.url, 'http://localhost');
        decorateResponse(res);

        const handler = routes.get(`${req.method} ${url.pathname}`);
        if (!handler) {
            res.status(404).send(`Cannot ${req.method} ${url.pathname}`);
            return;
        }

        try {
            req.originalUrl = req.url;
            req.query = parseQuery(url.searchParams);
            req.body = await readBody(req);
            await handler(req, res);
        } catch (err) {
            console.error(`Error handling ${req.method} ${url.pathname}:`, err);
            if (res.headersSent) {
                res.end();
            } else {
                res.status(err.statusCode || 500).send(err.statusCode ? err.message : 'Internal Server Error');
            }
        }
    });

    const app = {
        listen: (port, callback) => server.listen(port, callback),
        address: () => server.address(),
    };
    for (const method of ['get', 'post', 'put', 'delete']) {
        app[method] = (path, handler) => routes.set(`${method.toUpperCase()} ${path}`, handler);
    }
    return app;
}

function parseQuery(searchParams) {
    const query = {};
    for (const key of new Set(searchParams.keys())) {
        const values = searchParams.getAll(key);
        query[key] = values.length > 1 ? values : values[0];
    }
    return query;
}

async function readBody(req) {
    const chunks = [];
    let size = 0;
    for await (const chunk of req) {
        size += chunk.length;
        if (size > MAX_BODY_BYTES) {
            throw Object.assign(new Error('request entity too large'), {statusCode: 413});
        }
        chunks.push(chunk);
    }

    const type = (req.headers['content-type'] || '').split(';')[0].trim().toLowerCase();
    const raw = Buffer.concat(chunks).toString('utf8');
    if (type === 'application/json' || type.endsWith('+json')) {
        if (!raw.trim()) {
            return {};
        }
        try {
            return JSON.parse(raw);
        } catch (err) {
            throw Object.assign(new Error(`Invalid JSON body: ${err.message}`), {statusCode: 400});
        }
    }
    if (type === 'application/x-www-form-urlencoded') {
        return parseQuery(new URLSearchParams(raw));
    }
    return {};
}

function decorateResponse(res) {
    res.status = (code) => {
        res.statusCode = code;
        return res;
    };

    const end = (body, contentType) => {
        if (!res.hasHeader('Content-Type')) {
            res.setHeader('Content-Type', contentType);
        }
        res.setHeader('Content-Length', Buffer.byteLength(body));
        res.end(body);
        return res;
    };

    res.json = (obj) => end(JSON.stringify(obj), 'application/json; charset=utf-8');
    res.send = (body) => {
        if (Buffer.isBuffer(body)) {
            return end(body, 'application/octet-stream');
        }
        if (typeof body === 'object' && body !== null) {
            return res.json(body);
        }
        return end(String(body ?? ''), 'text/html; charset=utf-8');
    };
    res.redirect = (location) => {
        res.statusCode = 302;
        res.setHeader('Location', location);
        return end(`Found. Redirecting to ${location}`, 'text/plain; charset=utf-8');
    };
}

module.exports = {createApp};
