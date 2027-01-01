// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {applyIntegrationGotoLocation} from './integration_navigation';

const mockPush = jest.fn();
let mockSiteURL = 'https://mattermost.example.com';

jest.mock('utils/browser_history', () => ({
    getHistory: () => ({push: mockPush}),
}));

const UNSAFE_SCHEME_RE = /^(javascript|vbscript|data):/i;

jest.mock('utils/url', () => ({
    getSiteURL: () => mockSiteURL,
    isUrlSafe: (url: string) => !UNSAFE_SCHEME_RE.test(url),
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
        applyIntegrationGotoLocation('https://mattermost.example.com?tab=1');
        applyIntegrationGotoLocation('https://mattermost.example.com#section');

        expect(mockPush).toHaveBeenNthCalledWith(1, '/team/channels/town-square');
        expect(mockPush).toHaveBeenNthCalledWith(2, '/team/channels/off-topic');
        expect(mockPush).toHaveBeenNthCalledWith(3, '/');
        expect(mockPush).toHaveBeenNthCalledWith(4, '/?tab=1');
        expect(mockPush).toHaveBeenNthCalledWith(5, '/#section');
        expect(openSpy).not.toHaveBeenCalled();
    });

    it('opens external urls whose prefix matches siteURL in a new tab instead of pushing to history', () => {
        const externalUrls = [
            'https://mattermost.example.com.evil.com/login',
            'https://mattermost.example.com:8443/app',
            'https://mattermost.example.com@evil.com/phish',
            'https://user:pass@mattermost.example.com/team',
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

    it('does not treat sibling or dot-traversal subpaths as same-site when siteURL has a subpath', () => {
        mockSiteURL = 'https://example.com/chat';

        const escapedSubpathUrls = [
            'https://example.com/chat-docs/guide',
            'https://example.com/chat/../other',
            'https://example.com/chat/..\\other',
            'https://example.com/chat/.\t./other',
            'https://example.com/chat/.\n./other',
            'https://example.com/chat/..%5Cother',
            'https://example.com/chat/%5C../other',
            'https://example.com/chat/%2e%2e/other',
            'https://example.com/chat/%2e%2e%2fother',
            'https://example.com/chat/%2e%2e%5cother',
            'https://example.com/chat/%2e%09%2e/other',
            'https://example.com/chat/.%09./other',
            'https://example.com/chat//evil.com/phish',
        ];
        for (const url of escapedSubpathUrls) {
            applyIntegrationGotoLocation(url);
            expect(openSpy).toHaveBeenCalledWith(url, '_blank', 'noopener,noreferrer');
        }
        expect(mockPush).not.toHaveBeenCalled();

        applyIntegrationGotoLocation('https://example.com/chat/team/channels/general');
        applyIntegrationGotoLocation('https://example.com/chat/sub/../page');
        applyIntegrationGotoLocation('https://example.com/chat?tab=2');
        applyIntegrationGotoLocation('https://example.com/chat#bottom');
        expect(mockPush).toHaveBeenNthCalledWith(1, '/team/channels/general');
        expect(mockPush).toHaveBeenNthCalledWith(2, '/page');
        expect(mockPush).toHaveBeenNthCalledWith(3, '/?tab=2');
        expect(mockPush).toHaveBeenNthCalledWith(4, '/#bottom');
    });

    it('ignores undefined and unsafe urls', () => {
        applyIntegrationGotoLocation(undefined);
        applyIntegrationGotoLocation(['javascript', ':alert(1)'].join(''));

        expect(mockPush).not.toHaveBeenCalled();
        expect(openSpy).not.toHaveBeenCalled();
    });
});
