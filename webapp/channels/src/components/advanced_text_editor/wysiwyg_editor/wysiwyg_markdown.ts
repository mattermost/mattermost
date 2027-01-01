// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Editor, JSONContent} from '@tiptap/core';
import {MarkdownManager} from '@tiptap/markdown';

type MarkedToken = {type: string; raw: string; text?: string; tokens?: MarkedToken[]};

type MarkdownManagerInternals = {
    lexer: {lex: (markdown: string) => MarkedToken[]};
    instance: {
        Lexer: new (options: unknown) => MarkdownManagerInternals['lexer'];
        defaults: unknown;
        walkTokens: (tokens: MarkedToken[], callback: (token: MarkedToken) => void) => unknown;
    };
    parseTokens: (tokens: MarkedToken[]) => JSONContent[];
};

// The editor has no task list node, so `[ ]` / `[x]` stay as text and still post as checkboxes.
const keepTaskMarkerAsText = (token: MarkedToken) => {
    const tokens = token.tokens;
    if (tokens?.[0]?.type !== 'checkbox') {
        return;
    }

    const [checkbox, next] = tokens;
    const marker = {type: 'text', raw: checkbox.raw, text: checkbox.raw};
    if (next?.tokens) {
        tokens.shift();
        next.tokens.unshift(marker);
    } else {
        tokens[0] = marker;
    }
};

// The editor has no nodes for backslash escapes or raw HTML: the parser drops the
// backslash and turns tags into formatting or nothing. Read both back as the text that
// was posted, so editing a message saves it unchanged.
const keepSourceAsText = (token: MarkedToken & {block?: boolean}) => {
    if (token.type === 'escape') {
        token.text = token.raw;
    } else if (token.type === 'html' && token.block) {
        const text = token.raw.trimEnd();
        Object.assign(token, {type: 'paragraph', text, tokens: [{type: 'text', raw: text, text}]});
    } else if (token.type === 'html') {
        Object.assign(token, {type: 'text', text: token.raw});
    }
};

// The parser decodes HTML entities in text, and the serializer writes text unchanged, so a
// typed `&amp;` would come back as `&`. Encoding `&` first makes the decode a no-op and
// keeps the message as written.
// A paragraph whose only text is `&nbsp;` would read as the serializer's empty paragraph
// marker, which serializeToMarkdown never saves, so it must be text the user typed: give it
// the encoded raw too, so the paragraph keeps it.
const keepEntitiesAsText = (token: MarkedToken) => {
    if (token.type === 'text' && token.text) {
        token.text = token.text.replace(/&/g, '&amp;');
        if (token.raw === '&nbsp;') {
            token.raw = token.text;
        }
    }
};

// Extension tokenizers (ordered lists, underline) run on the manager's lexer, so the
// document must be lexed by that same lexer or later blocks lose their inline content.
MarkdownManager.prototype.parse = function parse(markdown: string): JSONContent {
    const manager = this as unknown as MarkdownManagerInternals;
    manager.lexer = new manager.instance.Lexer(manager.instance.defaults);
    const tokens = manager.lexer.lex(markdown);
    manager.instance.walkTokens(tokens, (token) => {
        keepTaskMarkerAsText(token);
        keepSourceAsText(token);
        keepEntitiesAsText(token);
    });
    return {type: 'doc', content: manager.parseTokens(tokens)};
};

// Text typed into a paragraph is markdown source: `[label](url)`, an unclosed ``` that
// keeps Enter from sending, `- [ ]` task markers, `<` and `&`. The serializer's backslash
// escaping and HTML entity encoding would post those characters literally, so text is
// written out unchanged, as in markdown editing.
(MarkdownManager.prototype as unknown as {encodeTextForMarkdown: (text: string) => string}).encodeTextForMarkdown = (text) => text;

// Typed `&nbsp;` is held as a placeholder while serializeToMarkdown removes the
// serializer's own empty paragraph markers, then restored.
const holdTypedNbsp = (node: JSONContent, placeholder: string): JSONContent => ({
    ...node,
    ...(node.text ? {text: node.text.replaceAll('&nbsp;', placeholder)} : {}),
    ...(node.content ? {content: node.content.map((child) => holdTypedNbsp(child, placeholder))} : {}),
});

export const isRedundantLinkText = (text: string, href: string): boolean => {
    if (!text || !href) {
        return false;
    }

    return text === href ||
        href === `mailto:${text}` ||
        href === `http://${text}` ||
        href === `https://${text}`;
};

const getLinkHref = (node?: JSONContent): string | undefined => {
    if (node?.type !== 'text') {
        return undefined;
    }

    const href = node.marks?.find((mark) => mark.type === 'link')?.attrs?.href;
    return typeof href === 'string' ? href : undefined;
};

const withoutLinkMark = (node: JSONContent): JSONContent => {
    const marks = node.marks?.filter((mark) => mark.type !== 'link');
    return {...node, marks: marks?.length ? marks : undefined};
};

export const stripRedundantLinkMarks = (node: JSONContent): JSONContent => {
    const content = node.content;
    if (!Array.isArray(content) || content.length === 0) {
        return node;
    }

    const next: JSONContent[] = [];
    for (let i = 0; i < content.length; i++) {
        const href = getLinkHref(content[i]);
        if (!href) {
            next.push(stripRedundantLinkMarks(content[i]));
            continue;
        }

        let end = i;
        let text = '';
        while (end < content.length && getLinkHref(content[end]) === href) {
            text += content[end].text ?? '';
            end++;
        }

        const run = content.slice(i, end);
        next.push(...(isRedundantLinkText(text, href) ? run.map(withoutLinkMark) : run));
        i = end - 1;
    }

    return {...node, content: next};
};

// The Markdown parser can put inline nodes, such as an image on a line of its own, directly in a
// node that only holds blocks, like a blockquote, which the schema then rejects. Wraps each run of
// them in a paragraph.
const wrapInlineChildren = (editor: Editor, node: JSONContent): JSONContent => {
    const type = node.type ? editor.schema.nodes[node.type] : undefined;
    if (!node.content || !type || type.isTextblock || type.isInline) {
        return node;
    }

    const content: JSONContent[] = [];
    let inlineRun: JSONContent[] = [];
    for (const child of node.content) {
        const childType = child.type ? editor.schema.nodes[child.type] : undefined;
        if (childType?.isInline) {
            inlineRun.push(child);
            continue;
        }
        if (inlineRun.length) {
            content.push({type: 'paragraph', content: inlineRun});
            inlineRun = [];
        }
        content.push(wrapInlineChildren(editor, child));
    }
    if (inlineRun.length) {
        content.push({type: 'paragraph', content: inlineRun});
    }

    return {...node, content};
};

export const parseMarkdownContent = (editor: Editor, markdown: string): JSONContent | undefined => {
    const doc = editor.markdown?.parse(markdown);
    if (!doc?.content) {
        return undefined;
    }

    return {
        ...doc,
        content: doc.content.map((node) => {
            const type = node.type ? editor.schema.nodes[node.type] : undefined;
            return type?.isInline ? {type: 'paragraph', content: [node]} : wrapInlineChildren(editor, node);
        }),
    };
};

export const insertMarkdown = (editor: Editor, markdown: string): boolean => {
    try {
        const content = parseMarkdownContent(editor, markdown);
        return Boolean(content) && editor.commands.insertContent(content!);
    } catch {
        return false;
    }
};

export const plainTextContent = (text: string): JSONContent[] => text.split(/\r?\n/).map((line) => ({
    type: 'paragraph',
    content: line ? [{type: 'text', text: line}] : [],
}));

export const serializeToMarkdown = (editor: Editor): string => {
    const doc = stripRedundantLinkMarks(editor.getJSON());

    // Grow the placeholder until it cannot already occur in the document.
    const docText = JSON.stringify(doc);
    let hold = '\uE000';
    while (docText.includes(hold)) {
        hold += '\uE000';
    }
    const placeholder = `${hold}nbsp;`;

    const markdown = editor.markdown ?
        editor.markdown.serialize(holdTypedNbsp(doc, placeholder)) :
        editor.getMarkdown();

    // Strip &nbsp; artifacts the @tiptap/markdown serializer leaves around
    // empty paragraphs at doc start/end.
    return markdown.trimEnd().
        replace(/\n\n&nbsp;(?=\n)/g, '').
        replace(/\n\n&nbsp;$/g, '').
        replace(/^&nbsp;$/, '').
        replaceAll(placeholder, '&nbsp;');
};
