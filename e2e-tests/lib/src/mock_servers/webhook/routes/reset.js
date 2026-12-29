// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

const {initialMissionSorties, mission} = require('./mission');
const {initialRefreshNavMissions, refreshNavMissions} = require('./refresh_nav');

function onResetDialogDemoData(req, res) {
    refreshNavMissions.splice(0, refreshNavMissions.length, ...JSON.parse(initialRefreshNavMissions));
    mission.sorties = JSON.parse(initialMissionSorties);
    res.json({});
}

function register(server) {
    server.post('/dialog/reset', onResetDialogDemoData);
}

module.exports = {register};
