// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, type PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * @objective Verify a TypeScript fence is syntax highlighted.
 */
test('MM-T1734_1 Code highlighting - Markdown - typescript', {tag: '@messaging'}, async ({pw}) => {
    // # Code highlighting - Markdown - typescript
    // * Verify the outcome
    await expectHighlighted(pw, 'typescript', "const message: string = 'hello world';", '.hljs-keyword');
});

/**
 * @objective Verify a PostgreSQL fence is syntax highlighted.
 */
test('MM-T1734_2 Code highlighting - Markdown - postgres', {tag: '@messaging'}, async ({pw}) => {
    // # Code highlighting - Markdown - postgres
    // * Verify the outcome
    await expectHighlighted(pw, 'pgsql', 'SELECT id FROM users;', '.hljs-keyword');
});

/**
 * @objective Verify a LaTeX fence is shown as a highlighted code block.
 */
test('MM-T1734_3 Code highlighting - Markdown - latex', {tag: '@messaging'}, async ({pw}) => {
    // # Code highlighting - Markdown - latex
    const source = '\\documentclass{article}';
    const post = await postMarkdown(pw, ['```latex', source, '```'].join('\n'));

    // * Latex renders as a code block until KaTeX loads, then as rendered math
    const rendered = post.container.locator('.post-code, [data-testid="latex-enabled"], [data-testid="latex-error"]');
    await expect(rendered.first()).toBeVisible();
});

/**
 * @objective Verify a Python fence is syntax highlighted.
 */
test('MM-T1734_4 Code highlighting - Markdown - python', {tag: '@messaging'}, async ({pw}) => {
    // # Code highlighting - Markdown - python
    // * Verify the outcome
    await expectHighlighted(pw, 'python', 'def greet():\n    return True', '.hljs-keyword');
});

/**
 * @objective Verify a shell fence is syntax highlighted.
 */
test('MM-T1734_5 Code highlighting - Markdown - shell', {tag: '@messaging'}, async ({pw}) => {
    // # Code highlighting - Markdown - shell
    // * Verify the outcome
    await expectHighlighted(pw, 'sh', 'echo hello', '.hljs');
});

/**
 * @objective Verify basic markdown renders headings, emphasis, strikeout, inline code, and links.
 */
test('MM-T2241 Markdown basics', {tag: '@messaging'}, async ({pw}) => {
    // # Markdown basics
    const message = [
        '# Heading',
        '',
        '**bold** and _italic_ and ~~strike~~ and `code`',
        '',
        '[Example](https://example.com)',
    ].join('\n');
    const post = await postMarkdown(pw, message);

    // * Headings, emphasis, code, and the link render
    await expect(post.container.getByRole('heading', {name: 'Heading'})).toBeVisible();
    await expect(post.container.locator('strong')).toHaveText('bold');
    await expect(post.container.locator('em').first()).toHaveText('italic');
    await post.toHaveStrikethroughText('strike');
    await expect(post.container.locator('code', {hasText: 'code'})).toBeVisible();
    await expect(post.container.getByRole('link', {name: 'Example'})).toHaveAttribute('href', 'https://example.com');
});

/**
 * @objective Verify markdown bullet and numbered lists render as lists.
 */
test('MM-T2242 Markdown lists', {tag: '@messaging'}, async ({pw}) => {
    // # Markdown lists
    const post = await postMarkdown(pw, '- alpha\n- beta\n\n1. one\n2. two');

    // * Both list types render their items
    const messageText = post.container.locator('.post-message__text');
    await expect(messageText.getByRole('listitem').filter({hasText: 'alpha'})).toBeVisible();
    await expect(messageText.getByRole('listitem').filter({hasText: 'beta'})).toBeVisible();
    await expect(messageText.getByRole('listitem').filter({hasText: 'one'})).toBeVisible();
    await expect(messageText.getByRole('listitem').filter({hasText: 'two'})).toBeVisible();
});

/**
 * @objective Verify a markdown table renders a header and a body row.
 */
test('MM-T2244 Markdown tables', {tag: '@messaging'}, async ({pw}) => {
    // # Markdown tables
    const post = await postMarkdown(pw, '| h1 | h2 |\n| --- | --- |\n| a | b |');

    // * The table has the header and the cell text
    await expect(post.container.locator('table')).toBeVisible();
    await expect(post.container.locator('th')).toHaveText(['h1', 'h2']);
    await expect(post.container.locator('td')).toHaveText(['a', 'b']);
});

/**
 * @objective Verify a fenced JavaScript block is syntax highlighted.
 */
test('MM-T2246 Markdown code syntax', {tag: '@messaging'}, async ({pw}) => {
    // # Markdown code syntax
    // * Verify the outcome
    await expectHighlighted(pw, 'javascript', 'function greet() {\n    return true;\n}', '.hljs-keyword');
});

async function postMarkdown(pw: PlaywrightExtended, message: string) {
    const {user, team} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(message);
    return channelsPage.getLastPost();
}

async function expectHighlighted(pw: PlaywrightExtended, language: string, source: string, highlighted: string) {
    const post = await postMarkdown(pw, ['```' + language, source, '```'].join('\n'));

    // * The fence is a highlighted code block containing the source
    await expect(post.container.locator('.post-code')).toBeVisible();
    await expect(post.container.locator('.post-code')).toContainText(source.split('\n')[0]);
    await expect(post.container.locator(highlighted).first()).toBeVisible();
}
