// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {GlobalState} from 'types/store';

import {makeGetAbsoluteChannelURL, makeGetAbsoluteTeamURL} from './urls';

describe('selectors/urls', () => {
    const state = {} as GlobalState;
    const originalBasename = window.basename;

    afterEach(() => {
        window.basename = originalBasename;
    });

    test('makeGetAbsoluteTeamURL prefixes the team name with the site URL and subpath', () => {
        window.basename = '/subpath';
        const getAbsoluteTeamURL = makeGetAbsoluteTeamURL();

        expect(getAbsoluteTeamURL(state, 'team-name')).toBe('http://localhost:8065/subpath/team-name');
    });

    test('makeGetAbsoluteChannelURL prefixes the relative channel URL with the site URL and subpath', () => {
        window.basename = '/subpath';
        const getAbsoluteChannelURL = makeGetAbsoluteChannelURL();

        expect(getAbsoluteChannelURL(state, '/team-name/channels/town-square')).toBe('http://localhost:8065/subpath/team-name/channels/town-square');
    });
});
