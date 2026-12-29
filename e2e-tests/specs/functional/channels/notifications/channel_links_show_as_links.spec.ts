// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, extractEmailLink, getRecentEmail, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify channel links in a mention email notification are rendered as links to the channel, and the email's permalink opens the post.
 *
 * @precondition
 * - Email notifications are enabled on the server and delivered to Inbucket
 */
test('MM-T506 Channel links show as links in notification emails', {tag: '@notifications'}, async ({pw}) => {
    const {adminClient, team, user: sender} = await pw.initSetup();
    const siteName = (await adminClient.getConfig()).TeamSettings.SiteName;

    // # Create a channel and an offline receiver who gets email notifications immediately
    const channel = await adminClient.createPublicChannel(team.id, 'Linked Channel');
    const receiver = await pw.createNewUserProfile(adminClient, {prefix: 'receiver'});
    await adminClient.addToTeam(team.id, receiver.id);
    await adminClient.addToChannel(receiver.id, channel.id);
    await adminClient.addToChannel(sender.id, channel.id);
    await adminClient.patchUser({id: receiver.id, notify_props: {...receiver.notify_props, email: 'true'}});

    // # Log in as the sender, visit the channel and post a message with a channel link and a mention
    const {channelsPage} = await pw.testBrowser.login(sender);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    const started = new Date();
    await channelsPage.postMessage(`This is a message in ~${channel.name} channel for @${receiver.username} `);
    const postId = await (await channelsPage.getLastPost()).getId();

    // * The receiver gets an email with the correct subject
    const email = await getRecentEmail(receiver.email, {receivedAfter: started});
    expect(email.subject).toContain(`[${siteName}] Notification in ${team.display_name}`);

    // * The channel name in the email body is followed by a link to the channel
    expect(email.body.text).toContain(`@${sender.username} mentioned you in a message`);
    expect(email.body.text).toMatch(
        new RegExp(
            `This is a message in ~${channel.name} \\( \\S+/landing#/${team.name}/channels/${channel.name} \\) channel for @${receiver.username}`,
        ),
    );

    // * The permalink in the email points to the posted message
    const permalink = extractEmailLink(email, `/landing#/${team.name}/pl/`);
    const permalinkPostId = permalink.split('/').pop();
    expect(permalinkPostId).toBe(postId);

    // # The receiver visits the permalink and continues in the browser
    const {page} = await pw.testBrowser.login(receiver);
    await page.goto(permalink);
    await page.getByText('View in Browser').click();

    // * The message shows the channel display name
    await expect(page.locator(`#postMessageText_${permalinkPostId}`)).toHaveText(
        `This is a message in ~${channel.display_name} channel for @${receiver.username}`,
    );
});
