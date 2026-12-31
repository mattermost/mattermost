// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/* eslint-disable no-console */

const {createApp} = require('./http_server');
const dialogs = require('./routes/dialogs');
const grid = require('./routes/grid');
const messages = require('./routes/messages');
const mission = require('./routes/mission');
const oauth = require('./routes/oauth');
const preview = require('./routes/preview');
const refreshNav = require('./routes/refresh_nav');
const reset = require('./routes/reset');
const setup = require('./routes/setup');
const submitButtons = require('./routes/submit_buttons');

// PORT=0 picks a free port; the parent process learns it from the IPC message below.
const port = process.env.PORT === undefined || process.env.PORT === '' ? 3000 : Number(process.env.PORT);

const server = createApp();

process.title = process.argv[2];

dialogs.register(server);
grid.register(server);
messages.register(server);
mission.register(server);
oauth.register(server);
preview.register(server);
refreshNav.register(server);
reset.register(server);
setup.register(server);
submitButtons.register(server);

server.listen(port, () => {
    const {port: listeningPort} = server.address();
    console.log(`Webhook test server listening on port ${listeningPort}!`);
    if (process.send) {
        process.send({type: 'listening', port: listeningPort});
    }
});
