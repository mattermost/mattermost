// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext} from 'tests/react_testing_utils';

import FindingText, {splitFindingText} from './finding_text';
import type {FindingTextSegment} from './finding_text';

const text = (t: string): FindingTextSegment => ({kind: 'text', text: t});
const code = (t: string): FindingTextSegment => ({kind: 'code', text: t});
const url = (t: string): FindingTextSegment => ({kind: 'url', text: t});

describe('components/admin_console/health_dashboard/finding_text', () => {
    // Keep in step with TestSplitText in server/platform/shared/healthcheck/report/text_test.go.
    test.each<[string, FindingTextSegment[]]>([
        ['', []],
        ['plain text', [text('plain text')]],
        ['Set `ClusterSettings.Enable` to false.', [text('Set '), code('ClusterSettings.Enable'), text(' to false.')]],
        ['`a` and `b`', [code('a'), text(' and '), code('b')]],
        ['run `mmctl config set ClusterSettings.Enable false`', [text('run '), code('mmctl config set ClusterSettings.Enable false')]],

        ['a lone ` backtick', [text('a lone ` backtick')]],
        ['`a` then a lone `', [code('a'), text(' then a lone `')]],
        ['empty `` span', [text('empty `` span')]],
        ['no span `across\nlines`', [text('no span `across\nlines`')]],
        ['no span `across\r\nlines`', [text('no span `across\r\nlines`')]],

        ['see https://docs.mattermost.com/a_b.html.', [text('see '), url('https://docs.mattermost.com/a_b.html'), text('.')]],
        ['(http://push.example.com:8066/x?y=1&z=2), then', [text('('), url('http://push.example.com:8066/x?y=1&z=2'), text('), then')]],
        ['see https://docs.example.com/guide_(Linux).', [text('see '), url('https://docs.example.com/guide_(Linux)'), text('.')]],
        ['(see https://docs.example.com/guide_(Linux))', [text('(see '), url('https://docs.example.com/guide_(Linux)'), text(')')]],
        ['listening on http://[::1]:8065.', [text('listening on '), url('http://[::1]:8065'), text('.')]],
        ['at http://[::1]', [text('at '), url('http://[::1]')]],
        ['uses http://, not https://.', [text('uses http://, not https://.')]],
        ['https://a.example.com and https://b.example.com', [url('https://a.example.com'), text(' and '), url('https://b.example.com')]],
        ['見る https://example.com/x。', [text('見る '), url('https://example.com/x'), text('。')]],
        ['ftp://example.com and mailto:a@example.com', [text('ftp://example.com and mailto:a@example.com')]],
        ['set `https://push.mattermost.com` here', [text('set '), code('https://push.mattermost.com'), text(' here')]],
        ['<a href="https://x.example.com">', [text('<a href="'), url('https://x.example.com'), text('">')]],
    ])('splitFindingText(%j)', (input, expected) => {
        expect(splitFindingText(input)).toEqual(expected);
    });

    test('renders only text, code and link nodes, whatever markup the text contains', () => {
        const hostile = '<b>bold</b> **bold** [link](javascript:alert(1)) <script>alert(1)</script> `<i>code</i>` see https://example.com/a. # heading';
        const {container} = renderWithContext(
            <p>
                <FindingText text={hostile} />
            </p>,
        );
        const root = container.firstElementChild!;

        expect(root.textContent).toBe(
            '<b>bold</b> **bold** [link](javascript:alert(1)) <script>alert(1)</script> <i>code</i> see https://example.com/a. # heading',
        );
        expect(Array.from(root.querySelectorAll('*'), (el) => el.tagName)).toEqual(['CODE', 'A']);
        expect(root.querySelector('code')).toHaveTextContent(/^<i>code<\/i>$/);
        expect(root.querySelector('a')).toHaveAttribute('href', 'https://example.com/a');
    });

    test('renders URLs as text when links are off', () => {
        const {container} = renderWithContext(
            <p>
                <FindingText
                    text='Set `SiteURL` to https://chat.example.com.'
                    links={false}
                />
            </p>,
        );
        const root = container.firstElementChild!;

        expect(root.textContent).toBe('Set SiteURL to https://chat.example.com.');
        expect(Array.from(root.querySelectorAll('*'), (el) => el.tagName)).toEqual(['CODE']);
    });
});
