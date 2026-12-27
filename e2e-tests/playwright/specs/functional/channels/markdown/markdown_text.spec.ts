// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import fs from 'node:fs';
import path from 'node:path';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPost, PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * @objective Verify a basic Markdown heading and paragraph render in a post.
 */
test('Markdown - basic', {tag: '@markdown'}, async ({pw}) => {
    // # Post the basic Markdown message
    const post = await postMarkdown(pw, fixture('markdown_basic.md'));

    // * Verify the heading and paragraph
    await expect(post.body.locator('h1.markdown__heading')).toHaveText('Basic Markdown Testing');
    await expect(post.body.locator('p')).toContainText(
        'Tests for text style, code blocks, in-line code and images, lines, block quotes, and headings.',
    );
});

/**
 * @objective Verify Markdown emphasis renders, and broken emphasis markers stay plain text.
 */
test('Markdown - text style', {tag: '@markdown'}, async ({pw}) => {
    // # Post the text-style Markdown message
    const post = await postMarkdown(pw, fixture('markdown_text_style.md'));

    // * Verify emphasis inside the styled section
    const styled = post.body.locator('p').first();
    await expect(post.body.locator('h3.markdown__heading')).toHaveText('Text Style');
    await expect(styled.locator('strong').first()).toHaveText('The following text should render as:');
    await expect(styled.locator('em').filter({hasText: 'Italics'}).first()).toBeVisible();
    await expect(styled.locator('em').filter({hasText: 'Ita_lics'})).toBeVisible();
    await expect(styled.locator('strong').filter({hasText: 'Bold'}).first()).toBeVisible();
    await expect(styled.locator('del')).toHaveText('Strikethrough');

    // * Verify a mixed sentence keeps each emphasis, and broken markers are not emphasis
    const mixed = post.body.locator('p').nth(1);
    await expect(mixed.locator('strong').first()).toHaveText('bold');
    await expect(mixed.locator('em').getByText('italic', {exact: true})).toBeVisible();
    await expect(mixed.locator('del')).toHaveText('strikethrough');
    const plain = post.body.locator('p').last();
    await expect(plain).toContainText('Normal Text_');
    await expect(plain).toContainText('_Normal Text');
    await expect(plain).toContainText('_Normal Text*');
    await expect(plain.locator('em')).toHaveCount(0);
});

/**
 * @objective Verify a single newline stays in the paragraph and a blank line starts a new paragraph.
 */
test('Markdown - carriage return', {tag: '@markdown'}, async ({pw}) => {
    // # Post the carriage-return Markdown message
    const post = await postMarkdown(pw, fixture('markdown_carriage_return.md'));

    // * Verify blank lines split paragraphs and a single newline does not
    await expect(post.body.locator('h3.markdown__heading')).toHaveText('Carriage Return');
    const paragraphs = post.body.locator('p');
    await expect(paragraphs).toHaveCount(3);
    await expect(paragraphs.nth(0)).toHaveText('Line #1 followed by one blank line');
    await expect(paragraphs.nth(1)).toHaveText('Line #2 followed by one blank line');
    await expect(paragraphs.nth(2)).toContainText('Line #3 followed by Line #4');
    await expect(paragraphs.nth(2)).toContainText('Line #4');
    await expect(paragraphs.nth(2).locator('br')).toHaveCount(0);
});

/**
 * @objective Verify a fenced code block renders as code.
 */
test('Markdown - code block', {tag: '@markdown'}, async ({pw}) => {
    // # Post the code-block Markdown message
    const post = await postMarkdown(pw, fixture('markdown_code_block.md'));

    // * Verify the fenced text is a code block
    await expect(post.body.locator('h3.markdown__heading')).toHaveText('Code Blocks');
    const code = post.body.locator('.post-code code');
    await expect(code).toBeVisible();
    await expect(code).toContainText('This text should render in a code block');
});

/**
 * @objective Verify Markdown inside a fenced code block is shown literally.
 */
test('Markdown - should not render inside the code block', {tag: '@markdown'}, async ({pw}) => {
    // # Post Markdown that is entirely inside a code fence
    const post = await postMarkdown(pw, fixture('markdown_not_in_code_block.md'));

    // * Verify the fence shows the source and does not render it
    await expect(post.body.locator('strong')).toHaveText('The following markdown should not render:');
    const code = post.body.locator('.post-code code');
    await expect(code).toContainText('_Italics_');
    await expect(code).toContainText('**Bold**');
    await expect(code).toContainText('# Heading 1');
    await expect(code).toContainText('> Block Quote');
    await expect(code.locator('em, strong, h1, blockquote, a')).toHaveCount(0);
    await expect(post.body.locator('h1, h2, blockquote')).toHaveCount(0);
});

/**
 * @objective Verify URLs inside a code block are not auto-linked and do not generate a preview.
 */
test('Markdown - should not auto-link or generate previews', {tag: '@markdown'}, async ({pw}) => {
    // # Post URLs inside a code fence
    const post = await postMarkdown(pw, fixture('markdown_not_autolink.md'));

    // * Verify the URLs stay literal code with no link and no preview
    await expect(post.body.locator('strong')).toContainText('should not auto-link or generate previews');
    const code = post.body.locator('.post-code code');
    await expect(code).toContainText('http://i.giphy.com/xNrM4cGJ8u3ao.gif');
    await expect(code).toContainText('https://en.wikipedia.org/wiki/Dolphin');
    await expect(post.body.locator('a')).toHaveCount(0);
    await expect(post.body.getByTestId('link-preview')).toHaveCount(0);
});

/**
 * @objective Verify a blank line inside a code block is kept between the two lines.
 */
test('Markdown - should appear as a carriage return separating two lines of text', {tag: '@markdown'}, async ({pw}) => {
    // # Post a code block with a blank line in it
    const post = await postMarkdown(pw, fixture('markdown_carriage_return_two_lines.md'));

    // * Verify the blank line separates the two lines inside the code block
    const code = post.body.locator('.post-code code');
    await expect(code).toContainText('Line #1 followed by a blank line');
    await expect(code).toContainText('Line #2 following a blank line');
    expect(await code.innerText()).toMatch(/Line #1 followed by a blank line\n\s*\n\s*Line #2 following a blank line/);
});

/**
 * @objective Verify inline code renders as code and does not apply the Markdown inside it.
 */
test('Markdown - in-line code', {tag: '@markdown'}, async ({pw}) => {
    // # Post the inline-code Markdown message
    const post = await postMarkdown(pw, fixture('markdown_inline_code.md'));

    // * Verify inline code, including Markdown and URLs that must not render
    await expect(post.body.locator('h3.markdown__heading')).toHaveText('In-line Code');
    await expect(post.body.locator('code').filter({hasText: 'monospace'})).toBeVisible();
    const italics = post.body.locator('code').filter({hasText: '_Italics_'}).first();
    await expect(italics).toBeVisible();
    await expect(italics.locator('em')).toHaveCount(0);
    await expect(post.body.locator('code').filter({hasText: 'http://i.giphy.com/xNrM4cGJ8u3ao.gif'})).toBeVisible();
    await expect(post.body.getByTestId('link-preview')).toHaveCount(0);

    // * Verify a code span that was written across lines stays on one line
    const sentence = post.body.locator('p').filter({hasText: 'should appear on one line'});
    await expect(sentence).toHaveCount(1);
    await expect(sentence.locator('code')).toHaveText('in-line code');
    await expect(sentence.locator('br')).toHaveCount(0);
});

/**
 * @objective Verify thematic breaks render between the surrounding paragraphs.
 */
test('Markdown - lines', {tag: '@markdown'}, async ({pw}) => {
    // # Post the horizontal-rule Markdown message
    const post = await postMarkdown(pw, fixture('markdown_lines.md'));

    // * Verify three rules with text between them
    await expect(post.body.locator('h3.markdown__heading')).toHaveText('Lines');
    await expect(post.body.locator('hr')).toHaveCount(3);
    await expect(post.body).toContainText('Text above line');
    await expect(post.body).toContainText('Text between lines');
    await expect(post.body).toContainText('Text below line');
});

/**
 * @objective Verify Markdown headings render from level 1 through level 6.
 */
test('Markdown - headings', {tag: '@markdown'}, async ({pw}) => {
    // # Post the headings Markdown message
    const post = await postMarkdown(pw, fixture('markdown_headings.md'));

    // * Verify each heading level
    await expect(post.body.locator('h3.markdown__heading').first()).toHaveText('Headings');
    await expect(post.body.locator('h1.markdown__heading')).toHaveText('Heading 1 font size');
    await expect(post.body.locator('h2.markdown__heading')).toHaveText('Heading 2 font size');
    await expect(post.body.locator('h3.markdown__heading').nth(1)).toHaveText('Heading 3 font size');
    await expect(post.body.locator('h4.markdown__heading')).toHaveText('Heading 4 font size');
    await expect(post.body.locator('h5.markdown__heading')).toHaveText('Heading 5 font size');
    await expect(post.body.locator('h6.markdown__heading')).toHaveText('Heading 6 font size');
});

/**
 * @objective Verify escaped backslashes render as literal characters.
 */
test('Markdown - escape characters', {tag: '@markdown'}, async ({pw}) => {
    // # Post the escaped-character Markdown message
    const post = await postMarkdown(pw, fixture('markdown_escape_characters.md'));

    // * Verify the path matches its raw code, and the first backslash of the second example is escaped
    await expect(post.body.locator('h3.markdown__heading')).toHaveText('Escaped Characters');
    const rawPath = (await post.body.locator('code').nth(0).innerText()).trim();
    const rawCall = (await post.body.locator('code').nth(1).innerText()).trim();
    const outsideCode = await textOutsideCode(post);
    expect(outsideCode).toContain(rawPath);
    expect(outsideCode).toContain(rawCall.slice(1));
    expect(outsideCode).not.toContain(rawCall);
    await expect(post.body.locator('code').filter({hasText: 'Show More'})).toBeVisible();
});

/**
 * @objective Verify block quotes render, including two quotes separated by a paragraph.
 */
test('Markdown - block quotes 1', {tag: '@markdown'}, async ({pw}) => {
    // # Post the first block-quote Markdown message
    const post = await postMarkdown(pw, fixture('markdown_block_quotes_1.md'));

    // * Verify the quotes and the paragraph between them
    await expect(post.body.locator('h3.markdown__heading')).toHaveText('Block Quotes');
    const quotes = post.body.locator('blockquote');
    await expect(quotes).toHaveCount(3);
    await expect(quotes.nth(0)).toContainText('This text should render in a block quote.');
    await expect(quotes.nth(1)).toContainText('Block quote 1');
    await expect(post.body.locator('p').filter({hasText: 'Text between block quotes'})).toBeVisible();
    await expect(quotes.nth(2)).toContainText('Block quote 2');
});

/**
 * @objective Verify emphasis and emoji render inside a block quote.
 */
test('Markdown - block quotes 2', {tag: '@markdown'}, async ({pw}) => {
    // # Post the second block-quote Markdown message
    const post = await postMarkdown(pw, fixture('markdown_block_quotes_2.md'));

    // * Verify the quote contains a heading, emphasis, and emoji
    await expect(post.body.locator('h3.markdown__heading')).toHaveText('Block Quotes');
    const quote = post.body.locator('blockquote');
    await expect(quote.locator('h4.markdown__heading')).toHaveText('Heading 4');
    await expect(quote.locator('em').filter({hasText: 'Italics'}).first()).toBeVisible();
    await expect(quote.locator('strong').filter({hasText: /^Bold$/})).toBeVisible();
    await expect(quote.locator('del')).toHaveText('Strikethrough');
    await expect(quote.locator('[data-emoticon="slightly_smiling_face"]').first()).toBeVisible();
    await expect(quote.locator('[data-emoticon="wink"]')).toBeVisible();
    await expect(quote.locator('[data-emoticon="scream"]')).toBeVisible();
    await expect(quote.locator('[data-emoticon="bamboo"]')).toBeVisible();
    await expect(quote.locator('[data-emoticon="gift_heart"]')).toBeVisible();
    await expect(quote.locator('[data-emoticon="dolls"]')).toBeVisible();
});

function fixture(name: string) {
    return fs.readFileSync(path.resolve(process.cwd(), '../cypress/tests/fixtures/markdown', name), 'utf8');
}

async function postMarkdown(pw: PlaywrightExtended, message: string) {
    const {user, userClient, team} = await pw.initSetup();
    const offTopic = await userClient.getChannelByName(team.id, 'off-topic');
    await userClient.createPost({channel_id: offTopic.id, message});

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    return channelsPage.getLastPost();
}

async function textOutsideCode(post: ChannelsPost) {
    return post.body.evaluate((root) => {
        const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
        const parts: string[] = [];
        let node = walker.nextNode();
        while (node) {
            if (!node.parentElement?.closest('code')) {
                parts.push(node.textContent || '');
            }
            node = walker.nextNode();
        }
        return parts.join('');
    });
}
