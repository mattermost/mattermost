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

function cssBlock(css: string, startIndex: number): string {
    const blockStart = css.indexOf('{', startIndex);
    expect(blockStart).not.toBe(-1);

    let depth = 0;
    for (let index = blockStart; index < css.length; index += 1) {
        if (css[index] === '{') {
            depth += 1;
        } else if (css[index] === '}') {
            depth -= 1;
            if (depth === 0) {
                return css.slice(startIndex, index + 1);
            }
        }
    }

    throw new Error('Unclosed CSS block');
}

describe('channel switcher styles', () => {
    test('anchors the modal with a consistent top inset', () => {
        const rule = cssRule(compileChannelSwitcher(), '.modal .channel-switcher.modal-dialog.GenericModal');

        expect(rule).toContain('height: auto');
        expect(rule).toContain('align-items: flex-start');
        expect(rule).toContain('margin-top: max(0px, min(max(24px, 15vh)');
    });

    test('keeps the suggestion box within a viewport-clamped height range', () => {
        const rule = cssRule(compileChannelSwitcher(), '.modal .channel-switcher__suggestion-box');

        expect(rule).toContain('min-height: clamp(104px');
        expect(rule).toContain('max-height: clamp(112px');
    });

    test('caps the scrollable results without a fixed viewport height', () => {
        const rule = cssRule(compileChannelSwitcher(), '.modal .channel-switcher__suggestion-box .suggestion-list__content');

        expect(rule).toContain('max-height: clamp(40px, 70vh - 185px, 592px)');
        expect(rule).toContain('overflow: auto');
    });

    test('keeps suggestion list content in the modal layout flow with rounded bottom corners', () => {
        const rule = cssRule(compileChannelSwitcher(), '.modal .channel-switcher__suggestion-box .suggestion-list__content');

        expect(rule).toContain('position: relative');
        expect(rule).toContain('border-radius: 0 0 11px 11px');
    });

    test('uses the first result row instead of a section label on very short viewports', () => {
        const css = compileChannelSwitcher();
        const mediaStart = css.indexOf('@media screen and (min-height: 240px) and (max-height: 367px)');
        expect(mediaStart).not.toBe(-1);

        const mediaBlock = cssBlock(css, mediaStart);
        expect(mediaBlock).toContain('max-height: none');
        expect(mediaBlock).toContain('min-height: 40px');

        const selector = '.modal .channel-switcher__suggestion-box .suggestion-list__divider:first-child';
        const rule = cssRule(mediaBlock, `${selector} {`);
        expect(rule).toContain('display: none');
    });
});
