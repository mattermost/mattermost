// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// The OAuth2 authorization code flow against Mattermost's OAuth provider: build the authorize URL, then
// exchange the code from the callback URL for an access token.

const {request} = require('./http_client');

function createOAuthClient({clientId, clientSecret, authorizationUri, accessTokenUri, redirectUri}) {
    return {
        getAuthorizationUri() {
            const params = new URLSearchParams({client_id: clientId, redirect_uri: redirectUri, response_type: 'code'});
            return `${authorizationUri}?${params}`;
        },

        // Rejects with an Error carrying the HTTP `status` to answer the callback with and, when the token endpoint refused
        // the exchange, its response `body`.
        async getToken(callbackUrl) {
            const query = new URL(callbackUrl, 'http://localhost').searchParams;
            const error = query.get('error');
            if (error) {
                throw Object.assign(new Error(query.get('error_description') || error), {status: 400, code: error});
            }
            const code = query.get('code');
            if (!code) {
                throw Object.assign(new Error('Missing code'), {status: 400});
            }

            try {
                const {data} = await request({
                    url: accessTokenUri,
                    method: 'post',
                    headers: {Accept: 'application/json', 'Content-Type': 'application/x-www-form-urlencoded'},
                    data: new URLSearchParams({
                        code,
                        grant_type: 'authorization_code',
                        redirect_uri: redirectUri,
                        client_id: clientId,
                        client_secret: clientSecret,
                    }),
                });
                return {accessToken: data.access_token, data};
            } catch (err) {
                throw Object.assign(new Error(err.message), {
                    status: err.response ? err.response.status : 500,
                    code: 'EAUTH',
                    body: err.response ? err.response.data : undefined,
                });
            }
        },
    };
}

module.exports = {createOAuthClient};
