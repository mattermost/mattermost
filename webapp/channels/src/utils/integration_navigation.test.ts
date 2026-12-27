// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {applyIntegrationGotoLocation} from './integration_navigation';

const mockPush = jest.fn();
let mockSiteURL = 'https://mattermost.example.com';

jest.mock('utils/browser_history', () => ({
    getHistory: () => ({push: mockPush}),
}));

jest.mock('utils/url', () => ({
    getSiteURL: () => mockSiteURL,
    isUrlSafe: (url: string) => !/^(javascript|vbscript|data):/i.test(url),
}));

describe('applyIntegrationGotoLocation', () => {
    const openSpy = jest.spyOn(window, 'open').mockImplementation(() => null);

    beforeEach(() => {
        openSpy.mockClear();
        mockPush.mockClear();
        mockSiteURL = 'https://mattermost.example.com';
    });

    afterAll(() => {
        openSpy.mockRestore();
    });

    it('opens external urls with noopener and noreferrer', () => {
        applyIntegrationGotoLocation('https://external.example.com/path');
        expect(openSpy).toHaveBeenCalledWith(
            'https://external.example.com/path',
            '_blank',
            'noopener,noreferrer',
        );
        expect(mockPush).not.toHaveBeenCalled();
    });

    it('navigates in-app for relative paths and same-site urls', () => {
        applyIntegrationGotoLocation('/team/channels/town-square');
        applyIntegrationGotoLocation('https://mattermost.example.com/team/channels/off-topic');
        applyIntegrationGotoLocation('https://mattermost.example.com');

        expect(mockPush).toHaveBeenNthCalledWith(1, '/team/channels/town-square');
        expect(mockPush).toHaveBeenNthCalledWith(2, '/team/channels/off-topic');
        expect(mockPush).toHaveBeenNthCalledWith(3, '/');
        expect(openSpy).not.toHaveBeenCalled();
    });

    it('opens external urls whose prefix matches siteURL in a new tab instead of pushing to history', () => {
        const externalUrls = [
            'https://mattermost.example.com.evil.com/login',
            'https://mattermost.example.com:8443/app',
            'https://mattermost.example.com@evil.com/phish',
            'https://mattermost.example.com//evil.com/phish',
            'https://mattermost.example.com/\\evil.com/phish',
            '//evil.com/phish',
            '/\\evil.com/phish',
            '/\t/evil.com/phish',
            '/\n/evil.com/phish',
        ];

        for (const url of externalUrls) {
            applyIntegrationGotoLocation(url);
            expect(openSpy).toHaveBeenCalledWith(url, '_blank', 'noopener,noreferrer');
        }
        expect(mockPush).not.toHaveBeenCalled();
    });

    it('does not treat sibling subpaths as same-site when siteURL has a subpath', () => {
        mockSiteURL = 'https://example.com/chat';

        applyIntegrationGotoLocation('https://example.com/chat-docs/guide');
        expect(openSpy).toHaveBeenCalledWith(
            'https://example.com/chat-docs/guide',
            '_blank',
            'noopener,noreferrer',
        );
        expect(mockPush).not.toHaveBeenCalled();

        applyIntegrationGotoLocation('https://example.com/chat/team/channels/general');
        expect(mockPush).toHaveBeenCalledWith('/team/channels/general');
    });

    it('ignores undefined and unsafe urls', () => {
        applyIntegrationGotoLocation(undefined);
        applyIntegrationGotoLocation('javascript:alert(1)');

        expect(mockPush).not.toHaveBeenCalled();
        expect(openSpy).not.toHaveBeenCalled();
    });
});
