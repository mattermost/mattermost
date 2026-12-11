// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {measureAndReport} from 'utils/performance_telemetry';

import {InitialLoadingScreenClass} from './initial_loading_screen_class';

jest.mock('utils/performance_telemetry', () => ({
    ...jest.requireActual('utils/performance_telemetry'),
    measureAndReport: jest.fn(),
}));

describe('InitialLoadingScreenClass', () => {
    beforeEach(() => {
        document.body.innerHTML = '<div id="initialPageLoadingScreen"><div id="initialPageLoadingAnimation"></div></div>';
    });

    test('reports the splash screen once when two pages both stop it', () => {
        const screen = new InitialLoadingScreenClass();

        screen.stop('root');
        screen.stop('passkey_enrollment');

        expect(measureAndReport).toHaveBeenCalledTimes(1);
    });
});
