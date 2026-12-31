// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

const {ctx, openDialog} = require('./context');

// ---------------------------------------------------------------------------
// Refresh-nav demo: single dialog slot that morphs between board and detail.
// ---------------------------------------------------------------------------

// Mutable in-memory mission state shared across all refresh-nav requests.
const refreshNavMissions = [
    {
        id: 'M-1',
        name: 'Operation Falcon',
        status: 'active',
        tasks: [
            {id: 'rn_t1', name: 'Secure perimeter', done: false},
            {id: 'rn_t2', name: 'Establish comms', done: true},
            {id: 'rn_t3', name: 'Deploy assets', done: false},
        ],
    },
    {
        id: 'M-2',
        name: 'Operation Raven',
        status: 'standby',
        tasks: [
            {id: 'rn_t4', name: 'Brief team', done: false},
            {id: 'rn_t5', name: 'Check equipment', done: false},
        ],
    },
];

// Snapshots of the demo data, restored by /dialog/reset so specs start from a known
// state even after manual demo runs against the same webhook server.
const initialRefreshNavMissions = JSON.stringify(refreshNavMissions);

function buildRefreshNavBoardIntro() {
    let intro = '| Mission | Name | Status | Progress |\n|---|---|---|---|\n';
    for (const m of refreshNavMissions) {
        const done = m.tasks.filter((t) => t.done).length;
        intro += `| **${m.id}** | ${m.name} | ${m.status} | ${done}/${m.tasks.length} |\n`;
    }
    intro += '\nChoose a mission below to view and update its tasks.';
    return intro;
}

function buildRefreshNavBoardForm() {
    return {
        callback_id: 'refresh_nav_board',
        title: 'Mission Board',
        introduction_text: buildRefreshNavBoardIntro(),
        submit_label: 'Close',
        notify_on_cancel: true,
        source_url: `${ctx.webhookBaseUrl}/refresh_nav_source`,
        elements: [
            {
                display_name: 'Mission',
                name: 'mission_id',
                type: 'radio',
                refresh: true,

                // Optional so the board's "Close" submit passes validation with no selection.
                optional: true,
                options: refreshNavMissions.map((m) => {
                    const done = m.tasks.filter((t) => t.done).length;
                    return {text: `${m.id} — ${m.name} (${done}/${m.tasks.length})`, value: m.id};
                }),
            },
        ],
    };
}

function onRefreshNavDialogRequest(req, res) {
    const {body} = req;
    if (body.trigger_id) {
        const dialog = {
            trigger_id: body.trigger_id,
            url: `${ctx.webhookBaseUrl}/dialog_submit`,
            dialog: buildRefreshNavBoardForm(),
        };
        openDialog(dialog);
    }
    res.setHeader('Content-Type', 'application/json');
    return res.json({text: 'Mission board opened!'});
}

function onRefreshNavSource(req, res) {
    const {body} = req;
    const submission = body.submission || {};
    const missionId = submission.mission_id;
    const navMission = refreshNavMissions.find((m) => m.id === missionId);

    res.setHeader('Content-Type', 'application/json');

    if (!navMission) {
        // No selection yet — return the board unchanged
        return res.json({type: 'form', form: buildRefreshNavBoardForm()});
    }

    const done = navMission.tasks.filter((t) => t.done).length;

    // The SourceURL refresh replaces the form visually but does NOT update Redux
    // dialog state (callback_id, state, url stay as the original board dialog).
    // Task values accumulate alongside mission_id in accumulatedValues, so the
    // submit handler can detect which mission was being viewed via mission_id.
    return res.json({
        type: 'form',
        form: {
            title: `${navMission.id} — ${navMission.name}`,
            introduction_text: `**Status:** ${navMission.status} · **Progress:** ${done}/${navMission.tasks.length} tasks complete\n\nCheck off completed tasks:`,
            submit_label: 'Save & Return to Board',
            notify_on_cancel: true,
            elements: navMission.tasks.map((t) => ({
                display_name: t.name,
                name: t.id,
                type: 'bool',
                default: t.done ? 'true' : 'false',
                optional: true,
            })),
        },
    });
}

function register(server) {
    server.post('/dialog/refresh_nav', onRefreshNavDialogRequest);
    server.post('/refresh_nav_source', onRefreshNavSource);
}

module.exports = {register, buildRefreshNavBoardForm, initialRefreshNavMissions, refreshNavMissions};
