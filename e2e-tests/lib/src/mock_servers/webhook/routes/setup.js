// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/* eslint-disable no-console */

const {ctx} = require('./context');

function ping(req, res) {
    return res.json({
        message: "I'm alive!",
        endpoints: [
            'GET /',
            'POST /setup',
            'POST /message_menus',
            'POST /dialog_request',
            'POST /simple_dialog_request',
            'POST /basic_dialog_request',
            'POST /user_and_channel_dialog_request',
            'POST /dialog_submit',
            'POST /boolean_dialog_request',
            'POST /checkbox_group_dialog_request',
            'POST /multiselect_dialog_request',
            'POST /dynamic_select_dialog_request',
            'POST /file_upload_dialog_request',
            'POST /dynamic_select_source',
            'POST /dialog/field-refresh',
            'POST /dialog/multistep',
            'POST /dialog/action_button_request',
            'POST /dialog/open_child',
            'POST /dialog/grid',
            'POST /dialog/grid_source',
            'POST /dialog/mission',
            'POST /dialog/mission/cargo',
            'POST /dialog/mission/cargo_source',
            'POST /dialog/mission/schedule',
            'POST /dialog/submit_buttons',
            'POST /dialog/preview',
            'POST /field_refresh_source',
            'POST /dialog/refresh_nav',
            'POST /refresh_nav_source',
            'POST /datetime_dialog_request',
            'POST /datetime_dialog_submit',
            'POST /slack_compatible_message_response',
            'POST /mm_blocks_integration',
            'POST /mm_blocks_integration_update',
            'POST /mm_blocks_integration_static_select',
            'POST /mm_blocks_integration_echo_query',
            'POST /mm_blocks_integration_echo_context',
            'POST /send_message_to_channel',
            'POST /post_outgoing_webhook',
            'POST /send_oauth_credentials',
            'GET /start_oauth',
            'GET /complete_oauth',
            'POST /post_oauth_message',
        ],
    });
}

function doSetup(req, res) {
    ctx.baseUrl = req.body.baseUrl;
    // Dialog/callback URLs are dereferenced by the Mattermost server, so they use the address it can reach
    // (the Docker host name under Testcontainers); OAuth redirects and dynamic select lookups come from the browser.
    ctx.webhookBaseUrl = req.body.webhookInternalUrl || req.body.webhookBaseUrl;
    ctx.oauthWebhookBaseUrl = req.body.webhookBaseUrl;
    ctx.adminUsername = req.body.adminUsername;
    ctx.adminPassword = req.body.adminPassword;

    console.log(`Webhook server configured: baseUrl=${ctx.baseUrl}, webhookBaseUrl=${ctx.webhookBaseUrl}`);

    return res.status(201).send('Successfully setup the new base URLs and credential.');
}

function register(server) {
    server.get('/', ping);
    server.post('/setup', doSetup);
}

module.exports = {register};
