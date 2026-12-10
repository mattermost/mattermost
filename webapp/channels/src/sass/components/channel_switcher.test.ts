// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {compile} from 'sass';

describe('channel switcher styles', () => {
    test('keeps suggestion list content in the modal layout flow', () => {
        const {css} = compile(`${__dirname}/_channel-switcher.scss`, {
            loadPaths: [`${__dirname}/..`],
        });

        const selector = '.modal .channel-switcher__suggestion-box .suggestion-list__content';
        const ruleStart = css.indexOf(selector);
        expect(ruleStart).not.toBe(-1);

        const rule = css.slice(ruleStart, css.indexOf('}', ruleStart));
        expect(rule).toContain('position: relative');
    });
});
