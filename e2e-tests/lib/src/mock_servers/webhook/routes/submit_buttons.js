// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

const {ctx, openDialog} = require('./context');

// ---------------------------------------------------------------------------
// Submit-buttons demo: the `action` select is rendered as one submit button per
// option (submit_buttons), and the clicked option's value is submitted as `action`.
// ---------------------------------------------------------------------------

function getSubmitButtonsForm(count, lastNote) {
    let intro = `Notes added: ${count}`;
    if (lastNote) {
        intro += `\n\nLast note: ${lastNote}`;
    }
    return {
        callback_id: 'submit_buttons_demo',
        title: 'Submit Buttons Demo',
        introduction_text: intro,
        notify_on_cancel: true,
        state: String(count),
        submit_buttons: 'action',
        elements: [
            {
                display_name: 'Note',
                name: 'note',
                type: 'text',
                optional: true,
            },
            {
                display_name: 'Action',
                name: 'action',
                type: 'select',
                options: [
                    {text: 'Add Note', value: 'add'},
                    {text: 'Save & Close', value: 'save'},
                ],
            },
        ],
    };
}

function onSubmitButtonsDialogRequest(req, res) {
    const {body} = req;
    if (body.trigger_id) {
        openDialog({
            trigger_id: body.trigger_id,
            url: `${ctx.webhookBaseUrl}/dialog_submit`,
            dialog: getSubmitButtonsForm(0),
        });
    }

    res.setHeader('Content-Type', 'application/json');
    return res.json({text: 'Submit buttons dialog opened!'});
}

function register(server) {
    server.post('/dialog/submit_buttons', onSubmitButtonsDialogRequest);
}

module.exports = {register, getSubmitButtonsForm};
