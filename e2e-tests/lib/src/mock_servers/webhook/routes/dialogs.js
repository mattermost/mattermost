// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/* eslint-disable no-console */

const webhookUtils = require('../utils/webhook_utils');

const {ctx, openDialog, handleDialogOpen, sendSysadminResponse} = require('./context');
const {mission} = require('./mission');
const {buildRefreshNavBoardForm, refreshNavMissions} = require('./refresh_nav');
const {getSubmitButtonsForm} = require('./submit_buttons');

function getWideTableDialog(triggerId, webhookUrl) {
    const dialog = webhookUtils.getFullDialog(triggerId, webhookUrl);
    dialog.dialog.introduction_text = [
        'Dialog introduction',
        '',
        '| One | Two | Three | Four | Five | Six |',
        '| --- | --- | --- | --- | --- | --- |',
        ...Array.from(
            {length: 30},
            (_, i) =>
                `| Row ${i} | ${'Long cell text '.repeat(8)} | Data | ${'Long cell text '.repeat(8)} | Data | Last |`,
        ),
    ].join('\n');
    return dialog;
}

function onDialogRequest(req, res) {
    const getDialog = req.body.text?.trim() === 'wide_table' ? getWideTableDialog : webhookUtils.getFullDialog;
    return handleDialogOpen(req, res, getDialog, 'Full dialog triggered via slash command!');
}

function onSimpleDialogRequest(req, res) {
    return handleDialogOpen(req, res, webhookUtils.getSimpleDialog, 'Simple dialog triggered via slash command!');
}

function onBasicDialogRequest(req, res) {
    return handleDialogOpen(req, res, webhookUtils.getBasicDialog, 'Basic dialog triggered via slash command!');
}

function onUserAndChannelDialogRequest(req, res) {
    return handleDialogOpen(
        req,
        res,
        webhookUtils.getUserAndChannelDialog,
        'Simple dialog triggered via slash command!',
    );
}

function onBooleanDialogRequest(req, res) {
    return handleDialogOpen(req, res, webhookUtils.getBooleanDialog, 'Simple dialog triggered via slash command!');
}

function onCheckboxGroupDialogRequest(req, res) {
    return handleDialogOpen(
        req,
        res,
        webhookUtils.getCheckboxGroupDialog,
        'Checkbox dialog feature demo triggered via slash command!',
    );
}

function onMultiSelectDialogRequest(req, res) {
    const {body} = req;
    if (!body.trigger_id) {
        res.setHeader('Content-Type', 'application/json');
        return res.status(400).json({text: 'Missing trigger_id'});
    }

    const includeDefaults = req.query.includeDefaults === 'true' || req.query.includeDefaults === true;
    return handleDialogOpen(
        req,
        res,
        (triggerId, webhookUrl) => webhookUtils.getMultiSelectDialog(triggerId, webhookUrl, includeDefaults),
        'Multiselect dialog triggered via slash command!',
    );
}

function onDynamicSelectDialogRequest(req, res) {
    return handleDialogOpen(
        req,
        res,
        // The webapp only looks up options at localhost, https or /plugins/ URLs, so the lookup URL is host-reachable
        (triggerId, baseUrl) => webhookUtils.getDynamicSelectDialog(triggerId, baseUrl, ctx.oauthWebhookBaseUrl),
        'Dynamic select dialog triggered via slash command!',
    );
}

function onFileUploadDialogRequest(req, res) {
    return handleDialogOpen(
        req,
        res,
        webhookUtils.getFileUploadDialog,
        'File upload dialog triggered via slash command!',
    );
}

function onDynamicSelectSource(req, res) {
    const {body} = req;

    // Simulate dynamic options based on search text
    const searchText = (body.submission.query || '').toLowerCase();

    const allOptions = [
        {text: 'Backend Engineer', value: 'backend_eng'},
        {text: 'Frontend Engineer', value: 'frontend_eng'},
        {text: 'Full Stack Engineer', value: 'fullstack_eng'},
        {text: 'DevOps Engineer', value: 'devops_eng'},
        {text: 'QA Engineer', value: 'qa_eng'},
        {text: 'Product Manager', value: 'product_mgr'},
        {text: 'Engineering Manager', value: 'eng_mgr'},
        {text: 'Senior Backend Engineer', value: 'sr_backend_eng'},
        {text: 'Senior Frontend Engineer', value: 'sr_frontend_eng'},
        {text: 'Principal Engineer', value: 'principal_eng'},
        {text: 'Staff Engineer', value: 'staff_eng'},
        {text: 'Technical Lead', value: 'tech_lead'},
    ];

    // Filter options based on search text
    const filteredOptions = searchText
        ? allOptions.filter(
              (option) =>
                  option.text.toLowerCase().includes(searchText) || option.value.toLowerCase().includes(searchText),
          )
        : allOptions.slice(0, 6); // Limit to first 6 if no search

    res.setHeader('Content-Type', 'application/json');
    return res.json({
        items: filteredOptions,
    });
}

async function onDateTimeDialogRequest(req, res) {
    const {body} = req;
    if (!body.trigger_id) {
        res.setHeader('Content-Type', 'application/json');
        return res.status(400).json({text: 'Missing trigger_id'});
    }

    try {
        let dialog;
        const command = body.text ? body.text.trim() : '';

        switch (command) {
            case 'basic':
                dialog = webhookUtils.getBasicDateDialog(body.trigger_id, ctx.webhookBaseUrl);
                break;
            case 'mindate':
                dialog = webhookUtils.getMinDateConstraintDialog(body.trigger_id, ctx.webhookBaseUrl);
                break;
            case 'interval':
                dialog = webhookUtils.getCustomIntervalDialog(body.trigger_id, ctx.webhookBaseUrl);
                break;
            case 'relative':
                dialog = webhookUtils.getRelativeDateDialog(body.trigger_id, ctx.webhookBaseUrl);
                break;
            case 'timezone-manual':
                dialog = webhookUtils.getTimezoneManualDialog(body.trigger_id, ctx.webhookBaseUrl);
                break;
            default:
                dialog = webhookUtils.getBasicDateTimeDialog(body.trigger_id, ctx.webhookBaseUrl);
                break;
        }
        console.log('Opening DateTime dialog', dialog.dialog.title);
        await openDialog(dialog);
        res.setHeader('Content-Type', 'application/json');
        return res.json({text: 'DateTime dialog triggered via slash command!'});
    } catch (err) {
        console.error('Failed to open dialog:', err.message);
        res.setHeader('Content-Type', 'application/json');
        return res.status(500).json({text: `Failed to open dialog: ${err.message}`});
    }
}

function onDateTimeDialogSubmit(req, res) {
    console.log('DateTime dialog submit handler called!');
    const {body} = req;

    res.setHeader('Content-Type', 'application/json');

    // Log the submitted datetime values for debugging
    console.log('DateTime dialog submission:', JSON.stringify(body, null, 2));

    // Extract datetime values from submission
    const submission = body.submission || {};
    const eventDate = submission.event_date;
    const meetingTime = submission.meeting_time;
    const relativeDate = submission.relative_date;
    const relativeDateTime = submission.relative_datetime;

    // Create a success message with the submitted values
    let message = 'Form submitted successfully! ';
    if (eventDate || meetingTime || relativeDate || relativeDateTime) {
        message += 'Submitted values: ';
        if (eventDate) {
            message += `Event Date: ${eventDate}, `;
        }
        if (meetingTime) {
            message += `Meeting Time: ${meetingTime}, `;
        }
        if (relativeDate) {
            message += `Relative Date: ${relativeDate}, `;
        }
        if (relativeDateTime) {
            message += `Relative DateTime: ${relativeDateTime}, `;
        }
        message = message.slice(0, -2); // Remove trailing comma and space
    }

    // Send success response that will appear as a post in the channel
    sendSysadminResponse(message, body.channel_id);
    return res.json({text: message});
}

function onDialogSubmit(req, res) {
    const {body} = req;

    res.setHeader('Content-Type', 'application/json');

    let message;
    if (body.cancelled) {
        message = 'Dialog cancelled';
        console.log('[WEBHOOK] Dialog cancelled');
        sendSysadminResponse(message, body.channel_id);
        return res.json({text: message});
    }

    // Check if this is a multistep submission
    if (body.callback_id === 'multistep_callback') {
        const currentState = body.state || '';

        // Determine next step based on current state
        if (currentState === 'step1') {
            // Move to step 2
            const nextForm = webhookUtils.getMultistepStep2Dialog(null, ctx.webhookBaseUrl);
            return res.json({
                type: 'form',
                form: nextForm,
            });
        } else if (currentState === 'step2') {
            // Move to step 3
            const nextForm = webhookUtils.getMultistepStep3Dialog(null, ctx.webhookBaseUrl);
            return res.json({
                type: 'form',
                form: nextForm,
            });
        }

        // Final step - complete the multistep
        const submission = body.submission || {};
        message = `Multistep completed successfully! Final step values: ${JSON.stringify(submission, null, 2)}`;
        sendSysadminResponse(message, body.channel_id);
        return res.json({text: message});
    }

    // Mission demo: submitting closes the current dialog and returns to the one
    // beneath it. The schedule dialog also saves its task checkboxes first.
    if (body.callback_id === 'mission_schedule') {
        // state carries the sortie id; each task is a bool field keyed by its index.
        const sortie = mission.sorties.find((s) => s.id === body.state);
        const submission = body.submission || {};
        if (sortie) {
            sortie.schedule.forEach((t, i) => {
                const value = submission[`task_${i}`];
                if (value !== undefined) {
                    t.done = value === true || value === 'true';
                }
            });
        }
        return res.json({});
    }
    if (body.callback_id && body.callback_id.startsWith('mission_')) {
        return res.json({});
    }

    // Submit-buttons demo: "add" keeps the dialog open with an updated note count
    // (state carries the count); any other button closes the dialog.
    if (body.callback_id === 'submit_buttons_demo') {
        const submission = body.submission || {};
        if (submission.action === 'add') {
            const count = (parseInt(body.state, 10) || 0) + 1;
            return res.json({type: 'form', form: getSubmitButtonsForm(count, submission.note)});
        }
        return res.json({});
    }

    // Refresh-nav: after a SourceURL refresh the Redux dialog state retains
    // callback_id 'refresh_nav_board'. If mission_id is in the submission the
    // user submitted the detail task-list view — save the tasks and return a
    // fresh board. If mission_id is absent the user clicked "Close" on the
    // board itself — let the dialog close normally.
    if (body.callback_id === 'refresh_nav_board') {
        const submission = body.submission || {};
        const missionId = submission.mission_id;
        if (missionId) {
            const navMission = refreshNavMissions.find((m) => m.id === missionId);
            if (navMission) {
                for (const task of navMission.tasks) {
                    if (task.id in submission) {
                        task.done = submission[task.id] === true || submission[task.id] === 'true';
                    }
                }
            }
            return res.json({type: 'form', form: buildRefreshNavBoardForm()});
        }

        // No mission selected — board "Close" clicked, fall through to normal close.
    }

    // Check if this is a field refresh dialog submission
    if (body.callback_id === 'field_refresh_callback') {
        const submission = body.submission || {};
        message = `Field refresh dialog submitted successfully! Values: ${JSON.stringify(submission, null, 2)}`;
        sendSysadminResponse(message, body.channel_id);
        return res.json({text: message});
    }

    // Regular dialog submission
    // Format submission data for the channel message
    const formatSubmissionValue = (value) => {
        if (Array.isArray(value)) {
            return JSON.stringify(value);
        }
        if (value && typeof value === 'object') {
            return JSON.stringify(value);
        }
        return String(value);
    };

    const sanitize = (str) => String(str).replace(/[<>&"']/g, (ch) => `&#${ch.charCodeAt(0)};`);
    const submissionData = Object.entries(body.submission || {})
        .map(([key, value]) => `**${sanitize(key)}**: ${sanitize(formatSubmissionValue(value))}`)
        .join('\n');

    message = `Dialog submitted successfully!\n\n**Submission Data:**\n${submissionData}`;

    sendSysadminResponse(message, body.channel_id);
    return res.json({text: message});
}

function onFieldRefreshDialogRequest(req, res) {
    return handleDialogOpen(
        req,
        res,
        webhookUtils.getFieldRefreshDialog,
        'Field refresh dialog triggered via slash command!',
    );
}

function onMultistepDialogRequest(req, res) {
    return handleDialogOpen(
        req,
        res,
        webhookUtils.getMultistepStep1Dialog,
        'Multistep dialog triggered via slash command!',
    );
}

// ---------------------------------------------------------------------------

function onActionButtonDialogRequest(req, res) {
    const {body} = req;
    if (body.trigger_id) {
        const dialog = webhookUtils.getActionButtonParentDialog(body.trigger_id, ctx.webhookBaseUrl);
        openDialog(dialog);
    }

    res.setHeader('Content-Type', 'application/json');
    return res.json({text: 'Action button dialog triggered!'});
}

async function onOpenChildDialog(req, res) {
    const {body} = req;

    // context.source identifies which action button on the parent dialog was
    // pressed; it is forwarded by the server in the PostActionIntegrationRequest.
    const source = (body.context && body.context.source) || 'Unknown';
    console.log('onOpenChildDialog called with trigger_id:', body.trigger_id, 'source:', source);
    if (body.trigger_id) {
        const childDialog = webhookUtils.getActionButtonChildDialog(body.trigger_id, ctx.webhookBaseUrl, source);

        // Await the dialog open before responding. The server's /execute call
        // (DoActionRequest) waits for this response, so awaiting here ensures the
        // child's WS open_dialog event is published before the browser's
        // executeDialogAction promise resolves — removing the render race in tests.
        await openDialog(childDialog);
    }

    res.setHeader('Content-Type', 'application/json');
    return res.json({});
}

function onFieldRefreshSource(req, res) {
    const {body} = req;
    const submission = body.submission || {};
    const projectType = submission.project_type;
    const projectName = submission.project_name || '';

    res.setHeader('Content-Type', 'application/json');

    // Return updated form based on project type selection
    const elements = [
        {
            display_name: 'Project Name',
            name: 'project_name',
            type: 'text',
            placeholder: 'Enter project name',
            default: projectName,
            optional: false,
        },
        {
            display_name: 'Project Type',
            name: 'project_type',
            type: 'select',
            refresh: true,
            placeholder: 'Select project type...',
            default: projectType,
            options: [
                {text: 'Web Application', value: 'web'},
                {text: 'Mobile App', value: 'mobile'},
                {text: 'API Service', value: 'api'},
            ],
        },
    ];

    // Add different fields based on project type
    if (projectType === 'web') {
        elements.push({
            display_name: 'Framework',
            name: 'framework',
            type: 'select',
            placeholder: 'Select framework...',
            options: [
                {text: 'React', value: 'react'},
                {text: 'Vue', value: 'vue'},
                {text: 'Angular', value: 'angular'},
            ],
        });
    } else if (projectType === 'mobile') {
        elements.push({
            display_name: 'Platform',
            name: 'platform',
            type: 'select',
            placeholder: 'Select platform...',
            options: [
                {text: 'iOS', value: 'ios'},
                {text: 'Android', value: 'android'},
                {text: 'React Native', value: 'react-native'},
            ],
        });
    } else if (projectType === 'api') {
        elements.push({
            display_name: 'Language',
            name: 'language',
            type: 'select',
            placeholder: 'Select language...',
            options: [
                {text: 'Go', value: 'go'},
                {text: 'Node.js', value: 'nodejs'},
                {text: 'Python', value: 'python'},
            ],
        });
    }

    return res.json({
        type: 'form',
        form: {
            title: 'Field Refresh Demo',
            introduction_text: 'Enter project name then select type to see different fields',
            submit_label: 'Submit',
            elements,
        },
    });
}

function register(server) {
    server.post('/dialog_request', onDialogRequest);
    server.post('/simple_dialog_request', onSimpleDialogRequest);
    server.post('/basic_dialog_request', onBasicDialogRequest);
    server.post('/user_and_channel_dialog_request', onUserAndChannelDialogRequest);
    server.post('/dialog_submit', onDialogSubmit);
    server.post('/boolean_dialog_request', onBooleanDialogRequest);
    server.post('/checkbox_group_dialog_request', onCheckboxGroupDialogRequest);
    server.post('/multiselect_dialog_request', onMultiSelectDialogRequest);
    server.post('/dynamic_select_dialog_request', onDynamicSelectDialogRequest);
    server.post('/file_upload_dialog_request', onFileUploadDialogRequest);
    server.post('/dynamic_select_source', onDynamicSelectSource);
    server.post('/dialog/field-refresh', onFieldRefreshDialogRequest);
    server.post('/dialog/multistep', onMultistepDialogRequest);
    server.post('/dialog/action_button_request', onActionButtonDialogRequest);
    server.post('/dialog/open_child', onOpenChildDialog);
    server.post('/field_refresh_source', onFieldRefreshSource);
    server.post('/datetime_dialog_request', onDateTimeDialogRequest);
    server.post('/datetime_dialog_submit', onDateTimeDialogSubmit);
}

module.exports = {register};
