// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {JSONContent} from '@tiptap/core';
import {Editor} from '@tiptap/core';
import Link from '@tiptap/extension-link';
import {Markdown} from '@tiptap/markdown';
import StarterKit from '@tiptap/starter-kit';

import {isRedundantLinkText, parseMarkdownContent, serializeToMarkdown, stripRedundantLinkMarks} from './wysiwyg_markdown';

const paragraph = (...content: JSONContent[]): JSONContent => ({
    type: 'doc',
    content: [{type: 'paragraph', content}],
});

const linkText = (text: string, href: string): JSONContent => ({
    type: 'text',
    text,
    marks: [{type: 'link', attrs: {href}}],
});

describe('isRedundantLinkText', () => {
    it.each([
        ['https://mmtest.atlassian.net/', 'https://mmtest.atlassian.net/'],
        ['www.example.com', 'http://www.example.com'],
        ['example.com', 'https://example.com'],
        ['user@example.com', 'mailto:user@example.com'],
    ])('treats %s -> %s as redundant', (text, href) => {
        expect(isRedundantLinkText(text, href)).toBe(true);
    });

    it.each([
        ['Mattermost', 'https://mattermost.com'],
        ['https://example.com', 'https://example.com/other'],
        ['', 'https://example.com'],
        ['https://example.com', ''],
    ])('keeps %s -> %s', (text, href) => {
        expect(isRedundantLinkText(text, href)).toBe(false);
    });
});

describe('stripRedundantLinkMarks', () => {
    it('drops the mark when the text is the URL', () => {
        const stripped = stripRedundantLinkMarks(paragraph(linkText('https://example.com', 'https://example.com')));

        expect(stripped).toEqual(paragraph({type: 'text', text: 'https://example.com', marks: undefined}));
    });

    it('keeps the mark when the text is a label', () => {
        const doc = paragraph(linkText('Mattermost', 'https://mattermost.com'));

        expect(stripRedundantLinkMarks(doc)).toEqual(doc);
    });

    it('keeps other marks on the same text node', () => {
        const stripped = stripRedundantLinkMarks(paragraph({
            type: 'text',
            text: 'https://example.com',
            marks: [{type: 'bold'}, {type: 'link', attrs: {href: 'https://example.com'}}],
        }));

        expect(stripped).toEqual(paragraph({
            type: 'text',
            text: 'https://example.com',
            marks: [{type: 'bold'}],
        }));
    });

    it('compares the whole run when a link spans several text nodes', () => {
        const href = 'https://example.com/a_b';
        const stripped = stripRedundantLinkMarks(paragraph(
            linkText('https://example.com', href),
            linkText('/a_b', href),
        ));

        expect(stripped).toEqual(paragraph(
            {type: 'text', text: 'https://example.com', marks: undefined},
            {type: 'text', text: '/a_b', marks: undefined},
        ));
    });

    it('recurses into nested content', () => {
        const stripped = stripRedundantLinkMarks({
            type: 'doc',
            content: [{
                type: 'bulletList',
                content: [{
                    type: 'listItem',
                    content: [{
                        type: 'paragraph',
                        content: [linkText('https://example.com', 'https://example.com')],
                    }],
                }],
            }],
        });

        const listItemParagraph = stripped.content?.[0].content?.[0].content?.[0];
        expect(listItemParagraph?.content?.[0].marks).toBeUndefined();
    });
});

describe('serializeToMarkdown', () => {
    let editor: Editor;

    beforeEach(() => {
        editor = new Editor({
            extensions: [
                StarterKit.configure({link: false}),
                Link.configure({openOnClick: false, autolink: true, linkOnPaste: true}),
                Markdown.configure({markedOptions: {gfm: true}}),
            ],
            content: '',
            contentType: 'markdown',
        });
    });

    afterEach(() => {
        editor.destroy();
    });

    it('serializes an autolinked URL as a bare URL', () => {
        editor.commands.setContent(paragraph(linkText('https://mmtest.atlassian.net/', 'https://mmtest.atlassian.net/')));

        expect(serializeToMarkdown(editor)).toBe('https://mmtest.atlassian.net/');
    });

    it('keeps a slash command intact', () => {
        editor.commands.setContent(paragraph(
            {type: 'text', text: '/jira instance install cloud-oauth '},
            linkText('https://mmtest.atlassian.net/', 'https://mmtest.atlassian.net/'),
        ));

        expect(serializeToMarkdown(editor)).toBe('/jira instance install cloud-oauth https://mmtest.atlassian.net/');
    });

    it('still serializes labelled links as markdown', () => {
        editor.commands.setContent(paragraph(linkText('Mattermost', 'https://mattermost.com')));

        expect(serializeToMarkdown(editor)).toBe('[Mattermost](https://mattermost.com)');
    });

    it('keeps a final paragraph that is a typed non-breaking space entity', () => {
        editor.commands.setContent({type: 'doc',
            content: [
                {type: 'paragraph', content: [{type: 'text', text: 'hello'}]},
                {type: 'paragraph', content: [{type: 'text', text: '&nbsp;'}]},
            ]});

        expect(serializeToMarkdown(editor)).toBe('hello\n\n&nbsp;');
    });

    it.each([
        ['at the end', 'hello\n\n&nbsp;'],
        ['in the middle', 'a\n\n&nbsp;\n\nb'],
        ['alone', '&nbsp;'],
    ])('keeps a typed non-breaking space entity paragraph %s when editing', (_, markdown) => {
        editor.commands.setContent(parseMarkdownContent(editor, markdown)!);

        expect(serializeToMarkdown(editor)).toBe(markdown);
    });

    it('saves no empty paragraph marker for a run of empty paragraphs', () => {
        editor.commands.setContent({type: 'doc',
            content: [
                {type: 'paragraph', content: [{type: 'text', text: 'a'}]},
                {type: 'paragraph'},
                {type: 'paragraph'},
                {type: 'paragraph'},
                {type: 'paragraph', content: [{type: 'text', text: 'b'}]},
            ]});

        expect(serializeToMarkdown(editor)).toBe('a\n\n\n\nb');
    });

    it('keeps typed non-breaking space entities in the editor markdown API', () => {
        editor.commands.setContent(paragraph({type: 'text', text: 'use &nbsp; here'}));

        expect(editor.getMarkdown()).toBe('use &nbsp; here');
    });

    it.each([
        ['an unclosed code fence', '``` - [ ] example'],
        ['a tilde fence', '~~~'],
        ['a typed labelled link', '[Docs](https://docs.mattermost.com)'],
        ['a typed task marker', '- [x] *beta*'],
        ['inline markdown syntax', 'a * b _c_ `code` ~~gone~~ \\n'],
        ['angle brackets and ampersands', 'Return a List<Invoice> & skip drafts'],
        ['an HTML tag', '/code <div class="total">Price & tax</div>'],
        ['a lone non-breaking space entity', '&nbsp;'],
        ['a non-breaking space entity in text', 'use &nbsp; here'],
        ['private use characters next to an entity', '\uE000nbsp; \uE000\uE000&nbsp; \uE000'],
    ])('leaves %s in typed text unescaped', (_, text) => {
        editor.commands.setContent(paragraph({type: 'text', text}));

        expect(serializeToMarkdown(editor)).toBe(text);
    });
});

describe('markdown parsing', () => {
    let editor: Editor;

    beforeEach(() => {
        editor = new Editor({
            extensions: [StarterKit, Markdown.configure({markedOptions: {gfm: true}})],
        });
    });

    afterEach(() => {
        editor.destroy();
    });

    const roundTrip = (markdown: string) => {
        editor.commands.setContent(parseMarkdownContent(editor, markdown)!);
        return serializeToMarkdown(editor);
    };

    it('keeps the inline content of blocks after an ordered list', () => {
        expect(roundTrip('1. first\n\n## Heading\n\nhello *world*\n\n- item ++under++')).toBe('1. first\n\n## Heading\n\nhello *world*\n\n- item ++under++');
    });

    it.each([
        'Use <tenant> in the URL',
        'Price & tax',
        'Write &amp; to show an ampersand entity',
    ])('keeps %s unchanged when editing', (markdown) => {
        expect(roundTrip(markdown)).toBe(markdown);
    });

    it('keeps an entity inside a same-line ordered list', () => {
        expect(roundTrip('1. 2. &amp;')).toBe('1. 2. &amp;');
    });

    it.each([
        'Please name the file \\*final\\* and set the rating to 4\\*.',
        'Please keep \\# 12 and \\`code\\` as plain text.',
        'Escaped \\*\\*not bold\\*\\* end',
        'Version 1\\.2',
    ])('keeps backslash escapes in %s when editing', (markdown) => {
        expect(roundTrip(markdown)).toBe(markdown);
    });

    it.each([
        'Please wrap the price in <span class="total">$40</span> on the checkout page.',
        'Wrap it in <div class="box">content</div> here',
        'Put <style>p{}</style> in head then save',
        'Literal tag <b>html</b> end',
        '<div class="box">content</div>',
    ])('keeps HTML tag text in %s when editing', (markdown) => {
        expect(roundTrip(markdown)).toBe(markdown);
    });

    it('keeps task list markers as text', () => {
        expect(roundTrip('- [ ] todo\n- [x] *done*')).toBe('- [ ] todo\n- [x] *done*');
    });

    it('keeps task list markers in loose lists', () => {
        expect(roundTrip('- [ ] todo\n\n- [x] done')).toContain('- [x] done');
    });

    it('produces valid content for nested task lists', () => {
        const content = parseMarkdownContent(editor, '- Task List\n  - [ ] To-do item');

        expect(() => editor.schema.nodeFromJSON(content!).check()).not.toThrow();
        expect(roundTrip('- Task List\n  - [ ] To-do item')).toContain('- [ ] To-do item');
    });
});

