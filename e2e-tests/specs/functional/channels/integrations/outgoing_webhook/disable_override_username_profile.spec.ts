// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';
import type {UserProfile} from '@mattermost/types/users';

import {
    expect,
    getAdminClient,
    setupFileServer,
    test,
    outgoingWebhookCallbackUrl,
    disableCollapsedThreads,
} from '@mattermost/playwright-lib';
import type {ChannelsPage, IntegrationsPage, PlaywrightExtended} from '@mattermost/playwright-lib';

const triggerWord = 'text';
const messageWithTriggerWord = 'text with some more text';
let overrideIconUrl: string;
setupFileServer().then((serverUrl) => {
    overrideIconUrl = `${serverUrl}/mattermost-icon.png`;
});
const defaultUsername = 'webhook';
const overriddenUsername = 'user-overridden';
const payloadText = 'Outgoing Webhook Payload';

let originalOverrides = {username: false, icon: false};

test.beforeEach(async () => {
    const {adminClient} = await getAdminClient();
    const config = await adminClient.getConfig();
    originalOverrides = {
        username: config.ServiceSettings.EnablePostUsernameOverride,
        icon: config.ServiceSettings.EnablePostIconOverride,
    };
    await adminClient.patchConfig({
        ServiceSettings: {EnablePostUsernameOverride: false, EnablePostIconOverride: false},
    });
});

test.afterEach(async () => {
    const {adminClient} = await getAdminClient();
    await adminClient.patchConfig({
        ServiceSettings: {
            EnablePostUsernameOverride: originalOverrides.username,
            EnablePostIconOverride: originalOverrides.icon,
        },
    });
});

async function setOverrides(
    adminClient: Awaited<ReturnType<typeof getAdminClient>>['adminClient'],
    username: boolean,
    icon: boolean,
) {
    await adminClient.patchConfig({
        ServiceSettings: {EnablePostUsernameOverride: username, EnablePostIconOverride: icon},
    });
}

type WebhookForm = {
    callbackUrl?: string;
    channelName?: string;
    noChannel?: boolean;
    triggerWord?: string;
    clearUsername?: boolean;
    username?: string;
    iconUrl?: string;
};

async function createWebhookViaUI(integrationsPage: IntegrationsPage, teamName: string, form: WebhookForm) {
    const {page, list, form: backstageForm, confirmation} = integrationsPage;

    // # Go to the add outgoing webhook page
    await integrationsPage.gotoSection(teamName, 'outgoingWebhooks');
    await list.add('outgoingWebhooks');
    await expect(page).toHaveURL(new RegExp(`${teamName}/integrations/outgoing_webhooks/add`));

    // # Enter the webhook details and save
    await backstageForm.displayName.fill('Webhook Title');
    await backstageForm.description.fill('Webhook Description');
    if (form.clearUsername) {
        // The username is pre-filled from the title; clear it to keep the default username
        await backstageForm.username.fill('');
    }
    if (form.triggerWord) {
        await backstageForm.triggerWords.fill(form.triggerWord);
    }
    if (form.channelName) {
        await backstageForm.channelSelect.selectOption({label: form.channelName});
    }
    await backstageForm.callbackUrls.fill(form.callbackUrl ?? '');
    await backstageForm.saveWebhook.click();

    // * The webhook is created
    await confirmation.done();
    await expect(page).toHaveURL(new RegExp(`${teamName}/integrations/outgoing_webhooks`));
}

async function editWebhookViaUI(
    integrationsPage: IntegrationsPage,
    teamName: string,
    form: WebhookForm & {withConfirmation?: boolean},
) {
    const {page, list, form: backstageForm} = integrationsPage;

    // # Open the webhook for editing
    await integrationsPage.gotoSection(teamName, 'outgoingWebhooks');
    await list.editLink.click();
    await expect(page).toHaveURL(new RegExp(`${teamName}/integrations/outgoing_webhooks/edit`));

    // # Change the details and save
    if (form.username) {
        await backstageForm.username.fill(form.username);
    }
    if (form.iconUrl) {
        await backstageForm.webhookIconUrl.fill(form.iconUrl);
    }
    if (form.noChannel) {
        await backstageForm.channelSelect.selectOption({index: 0});
    }
    if (form.callbackUrl) {
        // The confirmation only appears when the callback URLs changed, so mark the URL as edited in that case
        const separator = form.callbackUrl.includes('?') ? '&' : '?';
        await backstageForm.callbackUrls.fill(
            form.withConfirmation ? `${form.callbackUrl}${separator}edited=1` : form.callbackUrl,
        );
    }
    await backstageForm.saveWebhook.click();

    if (form.withConfirmation) {
        await backstageForm.confirmModal.confirmButton.click();
    }

    // * Saving redirects back to the list
    await expect(page).toHaveURL(new RegExp(`${teamName}/integrations/outgoing_webhooks$`));
}

async function postMessageInChannel(
    pw: PlaywrightExtended,
    user: UserProfile,
    teamName: string,
    channelName: string,
    message: string,
) {
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(teamName, channelName);
    await channelsPage.toBeVisible();
    await channelsPage.centerView.postMessage(message);
    await channelsPage.centerView.waitUntilLastPostContains(payloadText);
    return {channelsPage, page};
}

async function verifyProfileNameAndIcon(
    channelsPage: ChannelsPage,
    page: Page,
    {
        username,
        defaultIcon,
        overriddenIconUrl,
        userId,
    }: {
        username: string;
        defaultIcon?: boolean;
        overriddenIconUrl?: string;
        userId?: string;
    },
) {
    const lastPost = await channelsPage.getLastPost();

    // * The username is shown
    await expect(lastPost.markdown.authorButton(username)).toBeVisible();

    const icon = lastPost.markdown.authorProfileImage;

    // * The overridden profile icon uses the configured URL
    if (overriddenIconUrl) {
        await expect(icon).toHaveAttribute('src', overriddenIconUrl);
    }

    // * The default webhook icon is shown
    if (defaultIcon) {
        // The webapp serves the bundled default icon as a hashed static file, not the creator's profile image, and its
        // bytes depend on the build's image optimizer, so check where it is served from instead of the exact bytes
        await expect(icon).toHaveAttribute('src', /^\/static\/files\/[\w-]+\.jpg$/);
        const response = await page.request.get((await icon.getAttribute('src'))!);
        expect(response.status()).toBe(200);
        expect(response.headers()['content-type']).toBe('image/jpeg');
    }

    // * The creator's profile icon is shown
    if (userId) {
        await expect(icon).toHaveAttribute('src', new RegExp(`/api/v4/users/${userId}/image\\?_=`));
    }
}

async function setup(pw: PlaywrightExtended) {
    const {adminClient, adminUser, team, user, offTopicUrl, townSquareUrl} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient);
    await adminClient.addToTeam(team.id, otherUser.id);
    const channel = await adminClient.getChannelByName(team.id, 'town-square');
    const adminSession = await pw.testBrowser.login(adminUser!);
    return {
        adminClient,
        adminUser: adminUser!,
        team,
        user,
        otherUser,
        channel,
        adminSession,
        offTopicUrl,
        townSquareUrl,
    };
}

test.describe('Outgoing webhook', () => {
    test.beforeEach(async ({pw, request}) => {
        await pw.requireWebhook(request);
    });

    /**
     * @objective Verify a webhook triggered by any message in a channel posts with the default username and icon when overrides are enabled but unset.
     */
    test(
        'MM-T584 default username and profile pic Trigger = posting anything in the specified channel',
        {tag: '@integrations'},
        async ({pw}) => {
            const {adminClient, team, user, otherUser, channel, adminSession} = await setup(pw);

            // # Enable username and icon overrides
            await setOverrides(adminClient, true, true);

            // # Create an outgoing webhook for the channel with no trigger word and the default username
            await createWebhookViaUI(adminSession.integrationsPage, team.name, {
                callbackUrl: outgoingWebhookCallbackUrl(),
                channelName: channel.display_name,
                clearUsername: true,
            });

            // # Post as the test user
            const first = await postMessageInChannel(pw, user, team.name, channel.name, `${Date.now()}`);

            // * Default profile name and icon are used
            await verifyProfileNameAndIcon(first.channelsPage, first.page, {
                username: defaultUsername,
                defaultIcon: true,
            });

            // # Post as another user
            const second = await postMessageInChannel(pw, otherUser, team.name, channel.name, `${Date.now()}`);

            // * Default profile name and icon are used
            await verifyProfileNameAndIcon(second.channelsPage, second.page, {
                username: defaultUsername,
                defaultIcon: true,
            });
        },
    );

    /**
     * @objective Verify a trigger-word webhook in any channel posts with the creator's username and an overridden icon when only icon override is enabled.
     */
    test(
        'MM-T2035 default username and overridden profile pic (using command) Trigger = posting a trigger word in any channel',
        {tag: '@integrations'},
        async ({pw}) => {
            const {adminClient, adminUser, team, user, channel, adminSession} = await setup(pw);

            // # Create an outgoing webhook for the channel with a trigger word
            await createWebhookViaUI(adminSession.integrationsPage, team.name, {
                callbackUrl: outgoingWebhookCallbackUrl(),
                triggerWord,
                channelName: channel.display_name,
            });

            // # Enable the icon override only
            await setOverrides(adminClient, false, true);

            // # Edit the webhook to set an icon URL and apply to any channel
            await editWebhookViaUI(adminSession.integrationsPage, team.name, {
                iconUrl: overrideIconUrl,
                noChannel: true,
            });

            // # Post the trigger word in the test channel
            const first = await postMessageInChannel(pw, user, team.name, channel.name, messageWithTriggerWord);

            // * Creator's username and overridden icon are used
            await verifyProfileNameAndIcon(first.channelsPage, first.page, {
                username: adminUser.username,
                overriddenIconUrl: overrideIconUrl,
            });

            // # Post the trigger word in off-topic
            const second = await postMessageInChannel(pw, user, team.name, 'off-topic', messageWithTriggerWord);

            // * Creator's username and overridden icon are used
            await verifyProfileNameAndIcon(second.channelsPage, second.page, {
                username: adminUser.username,
                overriddenIconUrl: overrideIconUrl,
            });
        },
    );

    /**
     * @objective Verify a webhook with username and icon set in the Mattermost UI posts with the overridden username and icon.
     */
    test('MM-T2036 overridden username and profile pic (using Mattermost UI)', {tag: '@integrations'}, async ({pw}) => {
        const {adminClient, team, user, adminSession} = await setup(pw);

        // # Create an outgoing webhook with a trigger word
        await createWebhookViaUI(adminSession.integrationsPage, team.name, {
            callbackUrl: outgoingWebhookCallbackUrl(),
            triggerWord,
        });

        // # Enable username and icon overrides
        await setOverrides(adminClient, true, true);

        // # Edit the webhook to set a username and icon URL
        await editWebhookViaUI(adminSession.integrationsPage, team.name, {
            username: overriddenUsername,
            iconUrl: overrideIconUrl,
        });

        // # Post the trigger word in off-topic
        const {channelsPage, page} = await postMessageInChannel(
            pw,
            user,
            team.name,
            'off-topic',
            messageWithTriggerWord,
        );

        // * The overridden username and icon are used
        await verifyProfileNameAndIcon(channelsPage, page, {
            username: overriddenUsername,
            overriddenIconUrl: overrideIconUrl,
        });
    });

    /**
     * @objective Verify an outgoing webhook response can override the username and icon.
     */
    test(
        'MM-T2037 Outgoing Webhooks - overridden username and profile pic from webhook',
        {tag: '@integrations'},
        async ({pw}) => {
            const usernameFromWebhook = 'user_from_webhook';
            const callbackUrl = outgoingWebhookCallbackUrl({
                override_username: usernameFromWebhook,
                override_icon_url: overrideIconUrl,
            });
            const {adminClient, team, user, otherUser, channel, adminSession} = await setup(pw);

            // # Create an outgoing webhook whose callback overrides the username and icon
            await createWebhookViaUI(adminSession.integrationsPage, team.name, {callbackUrl, triggerWord});

            // # Enable username and icon overrides
            await setOverrides(adminClient, true, true);

            // # Edit the webhook, confirming the save
            await editWebhookViaUI(adminSession.integrationsPage, team.name, {callbackUrl, withConfirmation: true});

            // # Post the trigger word in off-topic
            const first = await postMessageInChannel(pw, user, team.name, 'off-topic', messageWithTriggerWord);

            // * The username and icon from the webhook are used
            await verifyProfileNameAndIcon(first.channelsPage, first.page, {
                username: usernameFromWebhook,
                overriddenIconUrl: overrideIconUrl,
            });

            // # Post the trigger word in the test channel as another user
            const second = await postMessageInChannel(pw, otherUser, team.name, channel.name, messageWithTriggerWord);

            // * The username and icon from the webhook are used
            await verifyProfileNameAndIcon(second.channelsPage, second.page, {
                username: usernameFromWebhook,
                overriddenIconUrl: overrideIconUrl,
            });
        },
    );

    /**
     * @objective Verify an outgoing webhook can respond as a comment (reply) to the triggering post.
     */
    test('MM-T2038 Bot posts as a comment/reply', {tag: '@integrations'}, async ({pw}) => {
        const callbackUrl = outgoingWebhookCallbackUrl({response_type: 'comment'});
        const {adminClient, team, user, adminSession} = await setup(pw);
        await disableCollapsedThreads(adminClient);

        // # Create an outgoing webhook responding with a comment
        await createWebhookViaUI(adminSession.integrationsPage, team.name, {callbackUrl, triggerWord});

        // # Edit the webhook, confirming the save
        await editWebhookViaUI(adminSession.integrationsPage, team.name, {callbackUrl, withConfirmation: true});

        // # Post the trigger word in off-topic
        const {channelsPage} = await postMessageInChannel(pw, user, team.name, 'off-topic', messageWithTriggerWord);

        // * The bot response is a comment
        const lastPost = await channelsPage.getLastPost();
        await expect(lastPost.container).toContainText('comment');
    });

    /**
     * @objective Verify a user can reply to an outgoing webhook post and the reply is labelled as a comment on the creator's message.
     */
    test('MM-T2039 Outgoing Webhooks - Reply to bot post', {tag: '@integrations'}, async ({pw}) => {
        const {adminClient, adminUser, team, user, adminSession} = await setup(pw);
        await disableCollapsedThreads(adminClient);

        // # Create an outgoing webhook with a trigger word
        await createWebhookViaUI(adminSession.integrationsPage, team.name, {
            callbackUrl: outgoingWebhookCallbackUrl(),
            triggerWord,
        });

        // # Trigger the webhook in off-topic and post another message
        const {channelsPage} = await postMessageInChannel(pw, user, team.name, 'off-topic', messageWithTriggerWord);
        await channelsPage.centerView.postMessage('some text');

        // # Reply to the webhook post in the RHS
        const webhookPost = await channelsPage.centerView.getPostByText(payloadText);
        await webhookPost.reply();
        await channelsPage.sidebarRight.toBeVisible();
        await channelsPage.sidebarRight.postMessage('A reply to the webhook post');

        // * The reply is shown as a comment on the creator's message
        const lastPost = await channelsPage.getLastPost();
        await expect(lastPost.container).toContainText(`Commented on ${adminUser.username}'s message:`);
        await expect(lastPost.container).toContainText(payloadText);
    });

    /**
     * @objective Verify disabling username and icon overrides in System Console posts as the creator with their own profile image.
     */
    test(
        'MM-T2040 Disable overriding username and profile pic in System Console',
        {tag: '@integrations'},
        async ({pw}) => {
            const {adminClient, adminUser, team, user, adminSession} = await setup(pw);

            // # Create an outgoing webhook with a trigger word
            await createWebhookViaUI(adminSession.integrationsPage, team.name, {
                callbackUrl: outgoingWebhookCallbackUrl(),
                triggerWord,
            });

            // # Enable then disable username and icon overrides
            await setOverrides(adminClient, true, true);
            await setOverrides(adminClient, false, false);

            // # Post the trigger word in off-topic
            const {channelsPage, page} = await postMessageInChannel(
                pw,
                user,
                team.name,
                'off-topic',
                messageWithTriggerWord,
            );

            // * The creator's username and profile image are used
            await verifyProfileNameAndIcon(channelsPage, page, {username: adminUser.username, userId: adminUser.id});
        },
    );
});
