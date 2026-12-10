// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {compile} from 'sass';

function compileChannelSwitcher(): string {
    return compile(`${__dirname}/_channel-switcher.scss`, {
        loadPaths: [`${__dirname}/..`],
    }).css;
}

function cssRule(css: string, selector: string): string {
    const ruleStart = css.indexOf(selector);
    expect(ruleStart).not.toBe(-1);

    return css.slice(ruleStart, css.indexOf('}', ruleStart));
}

describe('channel switcher styles', () => {
    test('anchors the modal with a consistent top inset', () => {
        const rule = cssRule(compileChannelSwitcher(), '.modal .channel-switcher.modal-dialog.GenericModal');

        expect(rule).toContain('margin-top: max(24px, 15vh)');
    });

    test('keeps the suggestion box within a viewport-clamped height range', () => {
        const rule = cssRule(compileChannelSwitcher(), '.modal .channel-switcher__suggestion-box');

        expect(rule).toContain('min-height: min(362px');
        expect(rule).toContain('max-height: min(664px');
    });

    test('keeps suggestion list content in the modal layout flow with rounded bottom corners', () => {
        const rule = cssRule(compileChannelSwitcher(), '.modal .channel-switcher__suggestion-box .suggestion-list__content');

        expect(rule).toContain('position: relative');
        expect(rule).toContain('border-radius: 0 0 11px 11px');
    });
});
