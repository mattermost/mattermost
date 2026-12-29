// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

const {request} = require('../http_client');
const {createOAuthClient} = require('../oauth_client');

const {ctx} = require('./context');

let client;

let authedUser;

function postSendOauthCredentials(req, res) {
    const {appID, appSecret} = req.body;
    client = createOAuthClient({
        clientId: appID,
        clientSecret: appSecret,
        authorizationUri: `${ctx.baseUrl}/oauth/authorize`,
        accessTokenUri: `${ctx.baseUrl}/oauth/access_token`,
        redirectUri: `${ctx.oauthWebhookBaseUrl}/complete_oauth`,
    });
    return res.status(200).send('OK');
}

function getStartOAuth(req, res) {
    return res.redirect(client.getAuthorizationUri());
}

function getCompleteOauth(req, res) {
    client
        .getToken(req.originalUrl)
        .then((user) => {
            authedUser = user;
            return res.status(200).send('OK');
        })
        .catch((reason) => {
            // An Error's message is not enumerable, so send the fields the callers read
            const {status, code, message, body} = reason;
            return res.status(status).send({status, code, message, body});
        });
}

async function postOAuthMessage(req, res) {
    const {channelId, message, rootId, createAt} = req.body;
    const apiUrl = `${ctx.baseUrl}/api/v4/posts`;
    try {
        await request({
            url: apiUrl,
            headers: {
                'Content-Type': 'application/json',
                'X-Requested-With': 'XMLHttpRequest',
                Authorization: 'Bearer ' + authedUser.accessToken,
            },
            method: 'post',
            data: {
                channel_id: channelId,
                message,
                type: '',
                create_at: createAt,
                root_id: rootId,
            },
        });
    } catch {
        // Do nothing
    }
    return res.status(200).send('OK');
}

function register(server) {
    server.post('/send_oauth_credentials', postSendOauthCredentials);
    server.get('/start_oauth', getStartOAuth);
    server.get('/complete_oauth', getCompleteOauth);
    server.post('/post_oauth_message', postOAuthMessage);
}

module.exports = {register};
