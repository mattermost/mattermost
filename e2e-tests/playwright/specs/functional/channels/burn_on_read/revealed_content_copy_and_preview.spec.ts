// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';

import {BOR_TAG, setupBorTest, createSecondUser} from './support';

const fileName = 'sample_text_file.txt';
const fileText = 'Lorem dolore adipisicing occaecat';
const codeText = 'export API_KEY=secret';

async function postBorWithCodeAndFile(pw: PlaywrightExtended, durationSeconds?: number) {
    const {
        user: sender,
        userClient,
        team,
        adminClient,
    } = await setupBorTest(pw, {
        durationSeconds,
        maxTTLSeconds: 86400,
    });
    const receiver = await createSecondUser(pw, adminClient, team);
    const dm = await adminClient.createDirectChannel([sender.id, receiver.id]);

    const post = await userClient.createTestPost(
        {
            channel_id: dm.id,
            message: `Deploy notes ${pw.random.id()}\n\`\`\`bash\n${codeText}\n\`\`\``,
            type: 'burn_on_read',
        },
        [fileName],
    );

    return {sender, receiver, team, adminClient, postId: post.id};
}

async function revealLastPost(page: ChannelsPage) {
    const post = await page.getLastPost();
    await post.concealedPlaceholder.clickToReveal();
    await post.concealedPlaceholder.waitForReveal();
    await expect(post.body).toContainText(codeText);
    return post;
}

function getFilePreview(page: Page) {
    return page.getByRole('dialog').filter({hasText: fileName});
}

test.describe('Burn-on-Read revealed content copy buttons and preview', () => {
    test(
        'MM-73038_1 recipient gets no copy buttons on revealed code blocks or text attachments',
        {tag: [BOR_TAG]},
        async ({pw}) => {
            const {sender, receiver, team} = await postBorWithCodeAndFile(pw);

            // # Sender opens the DM
            const {channelsPage: senderPage} = await pw.testBrowser.login(sender);
            await senderPage.goto(team.name, `@${receiver.username}`);
            await senderPage.toBeVisible();

            // * Sender still gets the copy button on their own code block
            const senderPost = await senderPage.getLastPost();
            const senderCodeBlock = senderPost.body.locator('.post-code');
            await senderCodeBlock.hover();
            await expect(senderCodeBlock.getByRole('button', {name: 'Copy code'})).toBeVisible();

            // # Receiver reveals the message
            const {channelsPage: receiverPage, page} = await pw.testBrowser.login(receiver);
            await receiverPage.goto(team.name, `@${sender.username}`);
            await receiverPage.toBeVisible();
            const receiverPost = await revealLastPost(receiverPage);

            // * The revealed code block has no copy button
            const receiverCodeBlock = receiverPost.body.locator('.post-code');
            await receiverCodeBlock.hover();
            await expect(receiverCodeBlock.getByText('Bash')).toBeVisible();
            await expect(receiverCodeBlock.getByRole('button', {name: 'Copy code'})).toHaveCount(0);

            // # Receiver opens the text attachment
            await receiverPost.getFileAttachmentThumbnail(fileName).click();
            const preview = getFilePreview(page);

            // * The preview shows the file without a copy button
            await expect(preview).toContainText(fileText);
            await expect(preview.getByRole('link', {name: 'Download'})).toBeVisible();
            await expect(preview.getByRole('button', {name: /^Copy (text|code)$/})).toHaveCount(0);
        },
    );

    test(
        'MM-73038_2 attachment preview closes when the revealed post expires',
        {tag: [BOR_TAG]},
        async ({pw}, testInfo) => {
            testInfo.setTimeout(120000);
            const durationSeconds = 10;
            const {sender, receiver, team, adminClient, postId} = await postBorWithCodeAndFile(pw, durationSeconds);

            // # Receiver opens the DM
            const {channelsPage: receiverPage, page} = await pw.testBrowser.login(receiver);
            await receiverPage.goto(team.name, `@${sender.username}`);
            await receiverPage.toBeVisible();

            // # Re-apply the short duration: the server sets the timer at reveal time
            await adminClient.patchConfig({ServiceSettings: {BurnOnReadDurationSeconds: durationSeconds}});
            await pw.waitUntil(async () => {
                const cfg = await adminClient.getConfig();
                return cfg.ServiceSettings.BurnOnReadDurationSeconds === durationSeconds;
            });

            // # Receiver reveals the message and opens its attachment
            const receiverPost = await revealLastPost(receiverPage);
            await expect(receiverPost.burnOnReadTimerChip.container).toBeVisible({timeout: 15000});
            await receiverPost.getFileAttachmentThumbnail(fileName).click();
            const preview = getFilePreview(page);
            await expect(preview).toContainText(fileText);

            // * Once the timer runs out, the post and its preview are both gone
            await expect(page.locator(`[id="post_${postId}"]`)).toHaveCount(0, {timeout: 30000});
            await expect(preview).toHaveCount(0);
            await expect(page.getByText(fileText)).toHaveCount(0);
        },
    );
});
