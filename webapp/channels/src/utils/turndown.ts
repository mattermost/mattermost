// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {gfm} from '@guyplusplus/turndown-plugin-gfm';
import TurndownService from 'turndown';

import {MARKDOWN_SOURCE_ATTRIBUTE} from 'utils/constants';
import {getLanguageFromDisplayName} from 'utils/syntax_highlighting';

/**
 * Editors such as Google Docs wrap their content in a <b> or <i> which styles the emphasis away again. Without
 * this, pasting from them would turn the whole paste into bold or italic text.
 */
export function isEmphasisReset(node: HTMLElement): boolean {
    const {style} = node;

    switch (node.nodeName) {
        case 'B':
        case 'STRONG':
            return style.fontWeight === 'normal' || style.fontWeight === '400';
        case 'I':
        case 'EM':
            return style.fontStyle === 'normal';
        default:
            return false;
    }
}

// CommonMark: the opening fence must be longer than any run of backticks in the code.
function codeBlockFence(code: string): string {
    const length = (code.match(/`+/g) ?? []).reduce((max, run) => Math.max(max, run.length + 1), 3);

    return '`'.repeat(length);
}

const turndownService = new TurndownService({
    emDelimiter: '*',
    headingStyle: 'atx',
    bulletListMarker: '-',
    codeBlockStyle: 'fenced',

    // Keeps the line breaks of code that isn't wrapped in a <pre>, as is the case for Mattermost's code blocks.
    preformattedCode: true,
}).remove('style');

turndownService.use(gfm);

// Rules added below take precedence over the built-in and plugin rules.

// The GFM plugin uses a single tilde, which Mattermost doesn't render as strikethrough.
turndownService.addRule('strikethrough', {
    filter: (node) => ['DEL', 'S', 'STRIKE'].includes(node.nodeName),
    replacement: (content) => `~~${content}~~`,
});

turndownService.addRule('emphasisReset', {
    filter: isEmphasisReset,
    replacement: (content) => content,
});

// Code that wraps is laid out as one row per source line with no line break between them, so the rows are rejoined
function getCodeText(block: HTMLElement) {
    const rows = block.querySelectorAll('.post-code__line');
    if (rows.length) {
        return Array.from(rows, (row) => row.textContent).join('\n');
    }

    return block.querySelector('code')?.textContent ?? '';
}

// Mattermost renders code blocks alongside a copy button, a language label and a column of line numbers, none of
// which are part of the code itself.
turndownService.addRule('mattermostCodeBlock', {
    filter: (node) => node.nodeName === 'DIV' && node.classList.contains('post-code'),
    replacement: (content, node) => {
        const element = node as HTMLElement;
        const code = element.getAttribute(MARKDOWN_SOURCE_ATTRIBUTE) ?? getCodeText(element);

        // Only the block's own label counts: a code block rendered inside Markdown has one of its own. A quoted selection
        // carries the label as a direct child instead of inside the overlay.
        const ownChildren = Array.from(element.children);
        const overlay = ownChildren.find((child) => child.classList.contains('post-code__overlay'));
        const label = [...ownChildren, ...Array.from(overlay?.children ?? [])].find((child) => child.classList.contains('post-code__language'));
        const languageLabel = label?.textContent ?? '';
        const fence = codeBlockFence(code);

        return `\n\n${fence}${getLanguageFromDisplayName(languageLabel)}\n${code}\n${fence}\n\n`;
    },
});

// User mentions render the user's display name, but their markdown is written with the username.
turndownService.addRule('mattermostUserMention', {
    filter: (node) => node.nodeType === Node.ELEMENT_NODE && node.hasAttribute('data-mention'),
    replacement: (content, node) => `@${(node as HTMLElement).getAttribute('data-mention')}`,
});

// Channel links and hashtags render as links, but their markdown is written with the mention itself.
turndownService.addRule('mattermostMentionLink', {
    filter: (node) => node.nodeName === 'A' && node.classList.contains('mention-link'),
    replacement: (content, node) => {
        const channelName = (node as HTMLElement).getAttribute('data-channel-mention');

        return channelName ? `~${channelName}` : content;
    },
});

export default turndownService;
