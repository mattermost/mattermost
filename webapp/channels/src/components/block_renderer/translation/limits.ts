// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {MmBlock, MmColumnBlock, MmField} from '@mattermost/types/mm_blocks';

export type BlockTranslationLimits = {

    /** Maximum nesting depth for translated `MmBlock` trees (root blocks are depth 1). */
    maxDepth: number;

    /** Maximum total `MmBlock` nodes retained after translation (entire tree). */
    maxTotalBlocks: number;

    /** Maximum characters passed to Markdown components across all retained blocks. */
    maxMarkdownText: number;
};

export const BLOCK_TRANSLATION_LIMITS: BlockTranslationLimits = {
    maxDepth: 32,
    maxTotalBlocks: 100,
    maxMarkdownText: 16000,
};

/** Legacy `props.attachments` had no text cap before MM Blocks, so they get more room than native formats. */
export const ATTACHMENT_TRANSLATION_LIMITS: BlockTranslationLimits = {
    ...BLOCK_TRANSLATION_LIMITS,
    maxMarkdownText: 100000,
};

const TRUNCATION_SUFFIX = '…';

type LimitState = {
    limits: BlockTranslationLimits;
    blocks: number;
    markdownText: number;
    truncated: boolean;
};

/**
 * Truncates a translated `MmBlock` tree to `limits`.
 * Applied once after format-specific translation in {@link translatePostProps}.
 * When anything is cut, a subtle `truncatedNotice` text block is appended; it does not count toward the limits.
 */
export function applyBlockTranslationLimits(
    blocks: MmBlock[],
    truncatedNotice: string,
    limits: BlockTranslationLimits = BLOCK_TRANSLATION_LIMITS,
): MmBlock[] {
    const state: LimitState = {limits, blocks: 0, markdownText: 0, truncated: false};
    const limited = limitBlocks(blocks, 1, state);
    if (state.truncated) {
        limited.push({type: 'text', text: truncatedNotice, is_subtle: true});
    }
    return limited;
}

function limitMarkdownText(text: string, state: LimitState): string | null {
    const remaining = state.limits.maxMarkdownText - state.markdownText;
    if (text.length <= remaining) {
        state.markdownText += text.length;
        return text;
    }

    // Spend the rest of the budget so nothing after the cut point renders.
    state.truncated = true;
    state.markdownText = state.limits.maxMarkdownText;

    const kept = text.slice(0, Math.max(0, remaining - TRUNCATION_SUFFIX.length));
    const lastLineBreak = kept.lastIndexOf('\n');
    const truncated = (lastLineBreak > 0 ? kept.slice(0, lastLineBreak) : kept).trimEnd();
    return truncated ? truncated + TRUNCATION_SUFFIX : null;
}

function limitFields(fields: MmField[], state: LimitState): MmField[] {
    const out: MmField[] = [];
    for (const field of fields) {
        const label = limitMarkdownText(field.label, state);
        const value = label === null ? null : limitMarkdownText(field.value, state);
        if (label === null || value === null) {
            break;
        }
        out.push(label === field.label && value === field.value ? field : {...field, label, value});
    }
    return out;
}

function limitBlocks(blocks: MmBlock[], depth: number, state: LimitState): MmBlock[] {
    if (depth > state.limits.maxDepth) {
        if (blocks.length > 0) {
            state.truncated = true;
        }
        return [];
    }
    const out: MmBlock[] = [];
    for (const block of blocks) {
        if (state.blocks >= state.limits.maxTotalBlocks) {
            state.truncated = true;
            break;
        }
        const limited = limitBlock(block, depth, state);
        if (limited) {
            out.push(limited);
        }
    }
    return out;
}

function limitBlock(block: MmBlock, depth: number, state: LimitState): MmBlock | null {
    if (state.blocks >= state.limits.maxTotalBlocks) {
        state.truncated = true;
        return null;
    }
    state.blocks++;

    switch (block.type) {
    case 'text': {
        const text = limitMarkdownText(block.text, state);
        if (!text) {
            state.blocks--;
            return null;
        }
        return text === block.text ? block : {...block, text};
    }
    case 'button': {
        const text = limitMarkdownText(block.text, state);
        if (!text) {
            state.blocks--;
            return null;
        }
        return text === block.text ? block : {...block, text};
    }
    case 'fields': {
        const fields = limitFields(block.fields, state);
        if (fields.length === 0) {
            state.blocks--;
            return null;
        }
        const unchanged = fields.length === block.fields.length && fields.every((field, i) => field === block.fields[i]);
        return unchanged ? block : {...block, fields};
    }
    case 'container': {
        const content = limitBlocks(block.content, depth + 1, state);
        if (content.length === 0) {
            state.blocks--;
            return null;
        }
        return {...block, content};
    }
    case 'column': {
        const items = limitBlocks(block.items, depth + 1, state);
        if (items.length === 0) {
            state.blocks--;
            return null;
        }
        return {...block, items};
    }
    case 'column_set': {
        const columns: MmColumnBlock[] = limitBlocks(block.columns, depth + 1, state) as MmColumnBlock[];
        if (columns.length === 0) {
            state.blocks--;
            return null;
        }
        return {...block, columns};
    }
    case 'collapsible': {
        const header = limitBlocks(block.header, depth + 1, state);
        const content = limitBlocks(block.content, depth + 1, state);
        if (header.length === 0 || content.length === 0) {
            state.blocks--;
            return null;
        }
        return {...block, header, content};
    }
    default:
        return block;
    }
}
