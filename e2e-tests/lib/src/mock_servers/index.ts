// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Mock servers: small Node servers the test process starts on the host, which the Mattermost server (in its container)
// or the browser calls. Each one lives in its own folder as a plain server.js plus an index.ts that starts it through
// forkMockServer().
export {hostServerHost} from './host';
export {setupFileServer} from './file_server';
export {setupLibreTranslateMockServer} from './libretranslate';
export {
    configureWebhookServer,
    isWebhookServerReachable,
    outgoingWebhookCallbackUrl,
    postIncomingWebhook,
    requireWebhook,
    sendIncomingWebhook,
    sendMessageToChannelUrl,
    setupWebhookServer,
} from './webhook';
