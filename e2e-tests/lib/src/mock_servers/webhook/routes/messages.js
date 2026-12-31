// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

function postSlackCompatibleMessageResponse(req, res) {
    const {spoiler, skipSlackParsing} = req.body.context;

    res.setHeader('Content-Type', 'application/json');
    return res.json({
        ephemeral_text: spoiler,
        skip_slack_parsing: skipSlackParsing,
    });
}

/**
 * Mattermost mm_blocks external actions POST the same integration envelope as legacy message buttons.
 * @see model.PostActionIntegrationResponse
 */
function postMmBlocksIntegration(req, res) {
    const userName = req.body && req.body.user_name ? req.body.user_name : 'unknown';

    res.setHeader('Content-Type', 'application/json');
    return res.status(200).json({
        ephemeral_text: `Playwright mm_blocks integration OK (user: ${userName}).`,
        skip_slack_parsing: true,
    });
}

/**
 * Returns a PostActionIntegrationResponse update so the interactive post is edited in-place
 * (persisted webhook post or ephemeral mm_blocks post).
 */
function postMmBlocksIntegrationUpdate(req, res) {
    res.setHeader('Content-Type', 'application/json');
    return res.status(200).json({
        update: {
            message: 'E2E mm_blocks post updated (message field).',
            props: {
                mm_blocks: [
                    {
                        type: 'text',
                        text: 'PLAYWRIGHT_MM_BLOCKS_UPDATED',
                    },
                ],
            },
        },
        skip_slack_parsing: true,
    });
}

/** Echoes URL query parameters Mattermost merged onto the integration request (action query + block query). */
function postMmBlocksIntegrationEchoQuery(req, res) {
    const entries = Object.keys(req.query || {})
        .sort()
        .map((k) => `${k}=${String(req.query[k])}`);
    const summary = entries.join('&');

    res.setHeader('Content-Type', 'application/json');
    return res.status(200).json({
        ephemeral_text: `Playwright mm_blocks query OK (${summary})`,
        skip_slack_parsing: true,
    });
}

/** Echoes `context.test_marker` from the Mattermost integration POST body for mm_blocks external actions. */
function postMmBlocksIntegrationEchoContext(req, res) {
    const ctx = (req.body && req.body.context) || {};
    const marker = typeof ctx.test_marker === 'string' ? ctx.test_marker : JSON.stringify(ctx.test_marker ?? null);

    res.setHeader('Content-Type', 'application/json');
    return res.status(200).json({
        ephemeral_text: `Playwright mm_blocks context OK (test_marker: ${marker}).`,
        skip_slack_parsing: true,
    });
}

/** Echoes `context.selected_option` from the Mattermost integration POST for mm_blocks static_select. */
function postMmBlocksIntegrationStaticSelect(req, res) {
    const selected = req.body && req.body.context && req.body.context.selected_option;
    const label = typeof selected === 'string' ? selected : JSON.stringify(selected ?? null);

    res.setHeader('Content-Type', 'application/json');
    return res.status(200).json({
        ephemeral_text: `Playwright mm_blocks static_select OK (selected_option: ${label}).`,
        skip_slack_parsing: true,
    });
}

function postMessageMenus(req, res) {
    let responseData = {};
    const {body} = req;
    if (body && body.context.action === 'do_something') {
        responseData = {
            ephemeral_text: `Ephemeral | ${body.type} ${body.data_source} option: ${body.context.selected_option}`,
        };
    }

    res.setHeader('Content-Type', 'application/json');
    return res.json(responseData);
}

/**
 * @route "POST /send_message_to_channel?type={messageType}&channel_id={channelId}"
 * @query type - message type of empty string for regular message if not provided (default), "system_message", etc
 * @query channel_id - channel where to send the message
 */
function postSendMessageToChannel(req, res) {
    const channelId = req.query.channel_id;
    const response = {
        response_type: 'in_channel',
        text: 'Extra response 2',
        channel_id: channelId,
        extra_responses: [
            {
                response_type: 'in_channel',
                text: 'Hello World',
                channel_id: channelId,
            },
        ],
    };

    if (req.query.type) {
        response.type = req.query.type;
    }

    res.json(response);
}

const responseTypes = ['in_channel', 'comment'];

function getWebhookResponse(body, {responseType, username, iconUrl}) {
    const payload = Object.entries(body)
        .map(([key, value]) => `- ${key}: "${value}"`)
        .join('\n');

    return `
\`\`\`
#### Outgoing Webhook Payload
${payload}
#### Webhook override to Mattermost instance
- response_type: "${responseType}"
- type: ""
- username: "${username}"
- icon_url: "${iconUrl}"
\`\`\`
`;
}

/**
 * @route "POST /post_outgoing_webhook?override_username={username}&override_icon_url={iconUrl}&response_type={comment}"
 * @query override_username - the user name that overrides the user name defined by the outgoing webhook
 * @query override_icon_url - the user icon url that overrides the user icon url defined by the outgoing webhook
 * @query response_type - "in_channel" (default) or "comment"
 */
function postOutgoingWebhook(req, res) {
    const {body, query} = req;
    if (!body) {
        res.status(404).send({error: 'Invalid data'});
    }

    const responseType = query.response_type || responseTypes[0];
    const username = query.override_username || '';
    const iconUrl = query.override_icon_url || '';

    const response = {
        text: getWebhookResponse(body, {responseType, username, iconUrl}),
        username,
        icon_url: iconUrl,
        type: '',
        response_type: responseType,
    };
    res.status(200).send(response);
}

function register(server) {
    server.post('/message_menus', postMessageMenus);
    server.post('/slack_compatible_message_response', postSlackCompatibleMessageResponse);
    server.post('/mm_blocks_integration', postMmBlocksIntegration);
    server.post('/mm_blocks_integration_update', postMmBlocksIntegrationUpdate);
    server.post('/mm_blocks_integration_static_select', postMmBlocksIntegrationStaticSelect);
    server.post('/mm_blocks_integration_echo_query', postMmBlocksIntegrationEchoQuery);
    server.post('/mm_blocks_integration_echo_context', postMmBlocksIntegrationEchoContext);
    server.post('/send_message_to_channel', postSendMessageToChannel);
    server.post('/post_outgoing_webhook', postOutgoingWebhook);
}

module.exports = {register};
