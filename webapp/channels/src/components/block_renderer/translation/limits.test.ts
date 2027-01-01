// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {MmBlock} from '@mattermost/types/mm_blocks';

import {applyBlockTranslationLimits, ATTACHMENT_TRANSLATION_LIMITS, BLOCK_TRANSLATION_LIMITS} from './limits';

const NOTICE = 'Part of this message is too long to display.';
const NOTICE_BLOCK: MmBlock = {type: 'text', text: NOTICE, is_subtle: true};
const MAX_TEXT = BLOCK_TRANSLATION_LIMITS.maxMarkdownText;

function countBlocks(blocks: MmBlock[]): number {
    let count = 0;
    const walk = (list: MmBlock[]) => {
        for (const block of list) {
            count++;
            switch (block.type) {
            case 'container':
                walk(block.content);
                break;
            case 'column':
                walk(block.items);
                break;
            case 'column_set':
                for (const col of block.columns) {
                    count++;
                    walk(col.items);
                }
                break;
            case 'collapsible':
                walk(block.header);
                walk(block.content);
                break;
            default:
                break;
            }
        }
    };
    walk(blocks);
    return count;
}

function countMarkdownText(blocks: MmBlock[]): number {
    let total = 0;
    const walk = (list: MmBlock[]) => {
        for (const block of list) {
            switch (block.type) {
            case 'text':
            case 'button':
                total += block.text.length;
                break;
            case 'fields':
                for (const field of block.fields) {
                    total += field.label.length + field.value.length;
                }
                break;
            case 'container':
                walk(block.content);
                break;
            case 'column':
                walk(block.items);
                break;
            case 'column_set':
                walk(block.columns);
                break;
            case 'collapsible':
                walk(block.header);
                walk(block.content);
                break;
            default:
                break;
            }
        }
    };
    walk(blocks);
    return total;
}

function withoutNotice(blocks: MmBlock[]): MmBlock[] {
    expect(blocks[blocks.length - 1]).toEqual(NOTICE_BLOCK);
    expect(blocks.filter((block) => block.type === 'text' && block.text === NOTICE)).toHaveLength(1);
    return blocks.slice(0, -1);
}

describe('applyBlockTranslationLimits', () => {
    it('truncates deeply nested mm_blocks and adds the notice', () => {
        let inner: MmBlock = {type: 'text', text: 'leaf'};
        for (let i = 0; i < BLOCK_TRANSLATION_LIMITS.maxDepth + 5; i++) {
            inner = {type: 'container', content: [inner]};
        }
        expect(applyBlockTranslationLimits([inner], NOTICE)).toEqual([NOTICE_BLOCK]);
    });

    it('truncates total mm_blocks count and adds the notice', () => {
        const blocks = Array.from({length: BLOCK_TRANSLATION_LIMITS.maxTotalBlocks + 10}, (_, i) => ({
            type: 'text' as const,
            text: `line ${i}`,
        }));
        const limited = withoutNotice(applyBlockTranslationLimits(blocks, NOTICE));
        expect(limited).toHaveLength(BLOCK_TRANSLATION_LIMITS.maxTotalBlocks);
        expect(countBlocks(limited)).toBe(BLOCK_TRANSLATION_LIMITS.maxTotalBlocks);
    });

    it('returns blocks unchanged without a notice when they fit exactly', () => {
        const blocks: MmBlock[] = [
            {type: 'text', text: 'a'.repeat(MAX_TEXT - 10)},
            {type: 'fields', fields: [{label: 'Label', value: 'Value'}]},
            {
                type: 'static_select',
                action_id: 'pick',
                placeholder: 'Choose an option',
                options: [{text: 'One', value: '1'}],
            },
        ];
        const limited = applyBlockTranslationLimits(blocks, NOTICE);

        expect(limited).toEqual(blocks);
        expect(countMarkdownText(limited)).toBe(MAX_TEXT);
    });

    it('cuts text at the last line break, ends it with an ellipsis and adds one notice', () => {
        const lines = Array.from({length: 400}, (_, i) => `line ${i}: `.padEnd(50, 'x'));
        const text = [...lines, 'END-MARKER'].join('\n');
        const limited = withoutNotice(applyBlockTranslationLimits([
            {type: 'container', content: [{type: 'text', text}]},
            {type: 'container', content: [{type: 'text', text: 'SECOND-ATTACHMENT'}]},
        ], NOTICE));

        expect(limited).toHaveLength(1);
        const cut = (limited[0] as {content: Array<{text: string}>}).content[0].text;
        expect(cut.endsWith('x…')).toBe(true);
        expect(cut).not.toContain('END-MARKER');
        expect(text.startsWith(cut.slice(0, -1) + '\n')).toBe(true);
        expect(cut.length).toBeLessThanOrEqual(MAX_TEXT);
    });

    it('cuts a single line with no line break at the limit', () => {
        const text = 'x'.repeat(MAX_TEXT + 500);
        const limited = withoutNotice(applyBlockTranslationLimits([{type: 'text', text}], NOTICE));

        expect(limited).toEqual([{type: 'text', text: 'x'.repeat(MAX_TEXT - 1) + '…'}]);
        expect(countMarkdownText(limited)).toBe(MAX_TEXT);
    });

    it('drops every text block after the cut point', () => {
        const first = 'a'.repeat(MAX_TEXT - 100);
        const limited = withoutNotice(applyBlockTranslationLimits([
            {type: 'text', text: first},
            {type: 'text', text: 'b'.repeat(200)},
            {type: 'text', text: 'short'},
        ], NOTICE));

        expect(limited).toEqual([
            {type: 'text', text: first},
            {type: 'text', text: 'b'.repeat(99) + '…'},
        ]);
    });

    it('drops text blocks once the budget is exhausted exactly', () => {
        const limited = withoutNotice(applyBlockTranslationLimits([
            {type: 'text', text: 'a'.repeat(MAX_TEXT)},
            {type: 'text', text: 'more'},
        ], NOTICE));

        expect(limited).toEqual([{type: 'text', text: 'a'.repeat(MAX_TEXT)}]);
    });

    it('counts button label text toward maxMarkdownText', () => {
        const label = 'Go'.repeat(8100);
        const limited = withoutNotice(applyBlockTranslationLimits([
            {type: 'button', text: label, action_id: 'go'},
            {type: 'text', text: 'overflow'},
        ], NOTICE));

        expect(limited).toEqual([{type: 'button', text: label.slice(0, MAX_TEXT - 1) + '…', action_id: 'go'}]);
    });

    it('counts and truncates field labels and values', () => {
        const value = 'v'.repeat(MAX_TEXT * 2);
        const limited = withoutNotice(applyBlockTranslationLimits([
            {
                type: 'fields',
                fields: [
                    {label: 'Status', value: 'Failed', tone: 'danger'},
                    {label: 'Log', value},
                    {label: 'Dropped', value: 'after the cut'},
                ],
            },
            {type: 'text', text: 'after the fields'},
        ], NOTICE));

        const remaining = MAX_TEXT - 'StatusFailedLog'.length;
        expect(limited).toEqual([{
            type: 'fields',
            fields: [
                {label: 'Status', value: 'Failed', tone: 'danger'},
                {label: 'Log', value: 'v'.repeat(remaining - 1) + '…'},
            ],
        }]);
        expect(countMarkdownText(limited)).toBe(MAX_TEXT);
    });

    it('drops a fields block when no field fits', () => {
        const limited = withoutNotice(applyBlockTranslationLimits([
            {type: 'text', text: 'a'.repeat(MAX_TEXT)},
            {type: 'fields', fields: [{label: 'Label', value: 'Value'}]},
        ], NOTICE));

        expect(limited).toEqual([{type: 'text', text: 'a'.repeat(MAX_TEXT)}]);
    });

    it('applies the limits it is given', () => {
        const text = 'x'.repeat(MAX_TEXT * 2);
        expect(applyBlockTranslationLimits([{type: 'text', text}], NOTICE, ATTACHMENT_TRANSLATION_LIMITS)).toEqual([{type: 'text', text}]);
    });
});
