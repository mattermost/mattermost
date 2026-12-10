// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {InitialLoadingScreenClass} from './initial_loading_screen_class';

jest.mock('@mattermost/shared/utils/user_agent', () => ({
    isDesktopApp: jest.fn(() => false),
}));

describe('InitialLoadingScreenClass', () => {
    function addLoadingScreen() {
        document.body.innerHTML = `
            <div id="initialPageLoadingScreen" class="LoadingScreen">
                <div id="initialPageLoadingAnimation" class="LoadingAnimation"></div>
            </div>
        `;
    }

    beforeEach(() => {
        jest.useFakeTimers();
    });

    afterEach(() => {
        jest.useRealTimers();
        jest.restoreAllMocks();
        document.body.innerHTML = '';
    });

    test('should start and hide the loading screen when the body is already parsed', () => {
        addLoadingScreen();

        const screen = new InitialLoadingScreenClass();
        expect(document.getElementById('initialPageLoadingScreen')!.className).toBe('LoadingScreen');
        expect(document.getElementById('initialPageLoadingAnimation')!.className).toContain('LoadingAnimation--loading');

        screen.hide();
        jest.runAllTimers();

        expect(document.getElementById('initialPageLoadingScreen')!.className).toBe('LoadingScreen LoadingScreen--loaded');
    });

    test('should find the loading screen once the body is parsed when created before it', () => {
        jest.spyOn(document, 'readyState', 'get').mockReturnValue('loading');

        const screen = new InitialLoadingScreenClass();

        addLoadingScreen();
        document.dispatchEvent(new Event('DOMContentLoaded'));

        expect(document.getElementById('initialPageLoadingAnimation')!.className).toContain('LoadingAnimation--loading');

        screen.hide();
        jest.runAllTimers();

        expect(document.getElementById('initialPageLoadingScreen')!.className).toBe('LoadingScreen LoadingScreen--loaded');
    });
});
