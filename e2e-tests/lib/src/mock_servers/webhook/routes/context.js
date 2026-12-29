// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/* eslint-disable no-console */

const {request} = require('../http_client');
const postMessageAs = require('../utils/post_message_as');

// Base URLs and the admin credential sent by POST /setup, readable by any endpoint.
// Dialog and callback URLs are dereferenced by the Mattermost server, so they use the address it can reach
// (the Docker host name under Testcontainers); OAuth redirects and dynamic select lookups come from the browser.
const ctx = {
    baseUrl: undefined,
    webhookBaseUrl: undefined,
    oauthWebhookBaseUrl: undefined,
    adminUsername: undefined,
    adminPassword: undefined,
};

async function openDialog(dialog) {
    // Callers invoke this fire-and-forget (no await/catch), so any rejection here
    // would become an unhandled rejection and crash the whole webhook process.
    // Guard against a missing ctx.baseUrl (set by /setup) and swallow request errors.
    if (!ctx.baseUrl) {
        console.error('openDialog called before /setup ran — ctx.baseUrl is not set; skipping dialog open');
        return;
    }

    try {
        await request({
            method: 'post',
            url: `${ctx.baseUrl}/api/v4/actions/dialogs/open`,
            data: dialog,
        });
    } catch (err) {
        const status = err.response && err.response.status;
        const body = err.response && err.response.data;
        console.error(
            'openDialog request failed:',
            status || err.code || err.message,
            body ? JSON.stringify(body) : '',
        );
    }
}

async function handleDialogOpen(req, res, getDialog, successText) {
    const {body} = req;
    if (!body.trigger_id) {
        res.setHeader('Content-Type', 'application/json');
        return res.status(400).json({text: 'Missing trigger_id'});
    }

    try {
        const dialog = getDialog(body.trigger_id, ctx.webhookBaseUrl);
        console.log(JSON.stringify(dialog, null, 2));
        await openDialog(dialog);
        res.setHeader('Content-Type', 'application/json');
        return res.json({text: successText});
    } catch (err) {
        console.error('Failed to open dialog:', err.message);
        res.setHeader('Content-Type', 'application/json');
        return res.status(500).json({text: `Failed to open dialog: ${err.message}`});
    }
}

// Convenient way to send response in a channel by using sysadmin account
function sendSysadminResponse(message, channelId) {
    postMessageAs({
        sender: {
            username: ctx.adminUsername,
            password: ctx.adminPassword,
        },
        message,
        channelId,
        baseUrl: ctx.baseUrl,
    }).catch((err) => {
        // Fire-and-forget: a failed post must not become an unhandled rejection that kills the process.
        console.error('sendSysadminResponse failed:', err.message);
    });
}

module.exports = {ctx, openDialog, handleDialogOpen, sendSysadminResponse};
