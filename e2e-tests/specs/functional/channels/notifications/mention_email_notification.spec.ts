// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, extractEmailLink, getRecentEmail, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify an offline user receives a correctly formatted email when another user mentions them, and the email's permalink opens the post.
 *
 * @precondition
 * - Email notifications are enabled on the server and delivered to Inbucket
 */
test('MM-T4062 Post a message that mentions a user', {tag: '@notifications'}, async ({pw}) => {
    const {adminClient, team, user: sender} = await pw.initSetup();
    const siteName = (await adminClient.getConfig()).TeamSettings.SiteName;
    const receiver = await pw.createNewUserProfile(adminClient, {prefix: 'receiver'});
    await adminClient.addToTeam(team.id, receiver.id);

    // # Log in as the sender and post a message mentioning the offline receiver
    const {channelsPage} = await pw.testBrowser.login(sender);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const started = new Date();
    const message = `Hello @${receiver.username} `;
    await channelsPage.postMessage(message);
    const postId = await (await channelsPage.getLastPost()).getId();

    // * The receiver gets an email with the correct subject and body
    const email = await getRecentEmail(receiver.email, {receivedAfter: started});
    expect(email.subject).toContain(`[${siteName}] Notification in ${team.display_name}`);
    expect(email.body.text).toContain(`@${sender.username} mentioned you in a message`);
    expect(email.body.text).toContain(
        `While you were away, @${sender.username} mentioned you in the Off-Topic channel.`,
    );
    expect(email.body.text).toContain(message.trim());
    expect(email.body.text).toContain(`Login to ${siteName}`);

    // * The permalink in the email points to the posted message
    const permalink = extractEmailLink(email, `/landing#/${team.name}/pl/`);
    const permalinkPostId = permalink.split('/').pop();
    expect(permalinkPostId).toBe(postId);

    // # The receiver visits the permalink and continues in the browser
    const {page} = await pw.testBrowser.login(receiver);
    await page.goto(permalink);
    await page.getByText('View in Browser').click();

    // * The message is shown
    await expect(page.locator(`#postMessageText_${permalinkPostId}`)).toHaveText(message.trim());
});
