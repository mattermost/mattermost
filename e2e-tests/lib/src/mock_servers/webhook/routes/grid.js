// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

const gridUtils = require('../utils/webhook_grid_utils');

const {ctx, handleDialogOpen, sendSysadminResponse} = require('./context');

function onGridDialogRequest(req, res) {
    return handleDialogOpen(req, res, gridUtils.getGridDialog, 'Grid dialog triggered via slash command!');
}

// onGridDialogSource is both the refresh target and the submit target for the
// grid dialog. Because every cell is an ordinary element, there is no bespoke
// grid payload to decode: cell values arrive in body.submission like any other
// field, and errors go back in the ordinary errors map keyed by cell name.
function onGridDialogSource(req, res) {
    const {body} = req;

    res.setHeader('Content-Type', 'application/json');

    if (body.cancelled) {
        return res.json({});
    }

    // The cell values round trip as ordinary fields, so folding them back onto
    // the rows is all it takes to keep half-finished input on screen. The width
    // selector folds back the same way, which is why a refresh for any other
    // reason keeps the width the user picked.
    let state = gridUtils.gridApplySubmission(gridUtils.gridDecodeState(body.state), body.submission);

    if (body.type === 'refresh') {
        if (body.submission && body.submission.selected_field === gridUtils.GRID_ADD_ROW_FIELD) {
            state = gridUtils.gridAddRow(state);
        }

        return res.json({type: 'form', form: gridUtils.getGridForm(ctx.webhookBaseUrl, state)});
    }

    const errors = gridUtils.gridValidate(state);
    if (Object.keys(errors).length > 0) {
        // Returning only errors keeps the modal open with the user's values.
        return res.json({errors});
    }

    const message = `Grid submitted: ${JSON.stringify(state.rows)}`;
    sendSysadminResponse(message, body.channel_id);
    return res.json({text: message});
}

function register(server) {
    server.post('/dialog/grid', onGridDialogRequest);
    server.post('/dialog/grid_source', onGridDialogSource);
}

module.exports = {register};
