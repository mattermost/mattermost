// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {getBookmarkDomain} from './utils';

describe('components/space_view/utils', () => {
    test.each([
        ['https://www.example.com/docs/page?x=1', 'example.com'],
        ['https://docs.example.com/page', 'docs.example.com'],
        ['!https://example.org/page', 'example.org'],
        ['/team/channels/town-square', 'site.test'],
        ['http://', 'http://'],
    ])('getBookmarkDomain(%s) is %s', (linkUrl, expected) => {
        expect(getBookmarkDomain(linkUrl, 'https://site.test')).toBe(expected);
    });
});
