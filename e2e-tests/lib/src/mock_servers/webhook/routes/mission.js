// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

const {ctx, openDialog} = require('./context');

// ---------------------------------------------------------------------------
// Mission demo: dialogs within dialogs.
// Mission (slash command) → Cargo (action button) → Sortie schedule (action button per sortie)
// ---------------------------------------------------------------------------

const mission = {
    id: 'M-1',
    name: 'Operation Falcon',
    commander: 'Col. Reyes',
    status: 'Active',
    start: '2026-10-06',
    end: '2026-10-09',
    sorties: [
        {
            id: 'S-101',
            origin: 'KADW',
            destination: 'ETAR',
            aircraft: 'C-17',
            cargo: [
                {item: 'Medical supplies', pallets: 6, weight: 18000},
                {item: 'Generators', pallets: 4, weight: 22000},
                {item: 'Rations', pallets: 2, weight: 5000},
            ],
            schedule: [
                {time: '0600Z', task: 'Load cargo', done: true},
                {time: '0730Z', task: 'Fuel aircraft', done: true},
                {time: '0830Z', task: 'Depart KADW', done: false},
                {time: '1645Z', task: 'Arrive ETAR / offload', done: false},
            ],
        },
        {
            id: 'S-102',
            origin: 'ETAR',
            destination: 'OKAS',
            aircraft: 'C-130J',
            cargo: [
                {item: 'Vehicle parts', pallets: 5, weight: 14000},
                {item: 'Water', pallets: 3, weight: 9000},
            ],
            schedule: [
                {time: '0500Z', task: 'Customs inspection', done: true},
                {time: '0630Z', task: 'Load cargo', done: false},
                {time: '0900Z', task: 'Depart ETAR', done: false},
                {time: '1930Z', task: 'Arrive OKAS / offload', done: false},
            ],
        },
        {
            id: 'S-103',
            origin: 'OKAS',
            destination: 'KADW',
            aircraft: 'C-17',
            cargo: [{item: 'Return equipment', pallets: 3, weight: 7500}],
            schedule: [
                {time: '1000Z', task: 'Load cargo', done: false},
                {time: '1200Z', task: 'Depart OKAS', done: false},
                {time: '0300Z', task: 'Arrive KADW', done: false},
            ],
        },
    ],
};

const initialMissionSorties = JSON.stringify(mission.sorties);

function getMissionDialog(triggerId) {
    const pallets = mission.sorties.reduce((sum, s) => sum + s.cargo.reduce((n, c) => n + c.pallets, 0), 0);
    return {
        trigger_id: triggerId,
        url: `${ctx.webhookBaseUrl}/dialog_submit`,
        dialog: {
            callback_id: 'mission_overview',
            title: `${mission.id} — ${mission.name}`,
            introduction_text: [
                `| **Commander** | ${mission.commander} |`,
                '|---|---|',
                `| **Status** | ${mission.status} |`,
                `| **Window** | ${mission.start} → ${mission.end} |`,
                `| **Sorties** | ${mission.sorties.length} |`,
                `| **Total cargo** | ${pallets} pallets |`,
            ].join('\n'),
            submit_label: 'Close',
            notify_on_cancel: true,
            elements: [
                {
                    display_name: 'Cargo',
                    name: 'open_cargo',
                    type: 'action_button',
                    action_button: {
                        url: `${ctx.webhookBaseUrl}/dialog/mission/cargo`,
                        context: {mission_id: mission.id},
                    },
                },
            ],
        },
    };
}

function getMissionCargoDialog(triggerId) {
    return {
        trigger_id: triggerId,
        url: `${ctx.webhookBaseUrl}/dialog_submit`,
        dialog: buildMissionCargoForm(),
    };
}

// refresh_on_return calls source_url when a stacked schedule dialog closes, so the
// rows pick up task progress saved in the schedule. A sortie whose tasks are all
// done drops out of the readiness matrix, removing a row the user may have ticked.
function buildMissionCargoForm() {
    const pendingSorties = mission.sorties.filter((s) => s.schedule.some((t) => !t.done));
    return {
        callback_id: 'mission_cargo',
        title: `Cargo by Sortie — ${mission.id}`,
        introduction_text: 'Select a sortie to view its schedule.',
        submit_label: 'Close',
        notify_on_cancel: true,
        source_url: `${ctx.webhookBaseUrl}/dialog/mission/cargo_source`,
        refresh_on_return: true,
        elements: [
            {
                display_name: 'Notes',
                name: 'dispatcher_notes',
                type: 'text',
                placeholder: 'Typed values are kept when the schedule closes',
                optional: true,
            },

            // A matrix needs at least one row, so it is left out once every sortie is done.
            ...(pendingSorties.length
                ? [
                      {
                          display_name: 'Readiness checks',
                          name: 'readiness_checks',
                          type: 'checkbox_matrix',
                          help_text: 'Pending sorties only. Completing every task in a schedule removes that sortie.',
                          optional: true,
                          matrix_config: {
                              row_selection: 'multiple',
                              rows: pendingSorties.map((s) => ({text: s.id, value: s.id})),
                              columns: [
                                  {text: 'Fuel', value: 'fuel'},
                                  {text: 'Customs', value: 'customs'},
                                  {text: 'Hazmat', value: 'hazmat'},
                              ],
                          },
                      },
                  ]
                : []),

            // Each sortie is an action button whose help_text renders as the row
            // summary to the left of a short "Schedule" button.
            ...mission.sorties.map((s) => ({
                display_name: 'Schedule',
                help_text: getSortieRowLabel(s),
                name: `schedule_${s.id}`,
                type: 'action_button',
                action_button: {
                    url: `${ctx.webhookBaseUrl}/dialog/mission/schedule`,
                    context: {sortie_id: s.id},
                },
            })),
        ],
    };
}

function onMissionCargoSource(req, res) {
    res.setHeader('Content-Type', 'application/json');
    return res.json({type: 'form', form: buildMissionCargoForm()});
}

function getSortieRowLabel(sortie) {
    const pallets = sortie.cargo.reduce((n, c) => n + c.pallets, 0);
    const weight = sortie.cargo.reduce((n, c) => n + c.weight, 0);
    const items = sortie.cargo.map((c) => c.item).join(', ');
    const done = sortie.schedule.filter((t) => t.done).length;
    return `${sortie.id} · ${sortie.origin} → ${sortie.destination} · ${sortie.aircraft} · ${pallets} pallets · ${weight.toLocaleString('en-US')} lb · tasks ${done}/${sortie.schedule.length} · ${items}`;
}

function getMissionScheduleDialog(triggerId, sortie) {
    const done = sortie.schedule.filter((t) => t.done).length;
    return {
        trigger_id: triggerId,
        url: `${ctx.webhookBaseUrl}/dialog_submit`,
        dialog: {
            callback_id: 'mission_schedule',
            title: `${sortie.id} Schedule — ${sortie.destination}`,
            introduction_text: `**Route:** ${sortie.origin} → ${sortie.destination} · **Aircraft:** ${sortie.aircraft} · **Progress:** ${done}/${sortie.schedule.length}`,
            submit_label: 'Save',
            notify_on_cancel: true,
            state: sortie.id,
            elements: sortie.schedule.map((t, i) => ({
                display_name: t.time,
                name: `task_${i}`,
                type: 'bool',
                placeholder: t.task,
                default: t.done ? 'true' : 'false',
                optional: true,
            })),
        },
    };
}

function onMissionDialogRequest(req, res) {
    const {body} = req;
    if (body.trigger_id) {
        openDialog(getMissionDialog(body.trigger_id));
    }

    res.setHeader('Content-Type', 'application/json');
    return res.json({text: 'Mission dialog opened!'});
}

async function onMissionCargoDialog(req, res) {
    const {body} = req;
    if (body.trigger_id) {
        // Await so the WS open_dialog event is published before the action
        // button's request resolves (see onOpenChildDialog).
        await openDialog(getMissionCargoDialog(body.trigger_id));
    }

    res.setHeader('Content-Type', 'application/json');
    return res.json({});
}

async function onMissionScheduleDialog(req, res) {
    const {body} = req;
    const sortieId = body.context && body.context.sortie_id;
    const sortie = mission.sorties.find((s) => s.id === sortieId);

    res.setHeader('Content-Type', 'application/json');
    if (!sortie) {
        return res.status(400).json({error: {message: `Unknown sortie: ${sortieId}`}});
    }

    if (body.trigger_id) {
        await openDialog(getMissionScheduleDialog(body.trigger_id, sortie));
    }
    return res.json({});
}

function register(server) {
    server.post('/dialog/mission', onMissionDialogRequest);
    server.post('/dialog/mission/cargo', onMissionCargoDialog);
    server.post('/dialog/mission/cargo_source', onMissionCargoSource);
    server.post('/dialog/mission/schedule', onMissionScheduleDialog);
}

module.exports = {register, initialMissionSorties, mission};
