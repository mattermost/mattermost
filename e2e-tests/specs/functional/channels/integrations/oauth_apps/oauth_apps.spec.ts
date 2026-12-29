// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {OAuthApp} from '@mattermost/types/integrations';
import type {APIRequestContext, Page} from '@playwright/test';

import {expect, test, testConfig, restoreConfigSectionsAfterEach} from '@mattermost/playwright-lib';
import type {PlaywrightClient4, PlaywrightExtended} from '@mattermost/playwright-lib';

const tags = ['@enterprise', '@integrations', '@oauth'];
const FAKE_SECRET = '***************';

restoreConfigSectionsAfterEach(['ServiceSettings']);

/**
 * Skips unless the webhook test server is up, points it at the server under test, and enables
 * the OAuth 2.0 service provider with the "manage OAuth applications" permission for every user.
 */
async function setupOAuth(pw: PlaywrightExtended, request: APIRequestContext) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    await pw.requireWebhook(request);

    const {adminClient, adminUser, user, userClient, team} = await pw.initSetup();
    await adminClient.patchConfig({ServiceSettings: {EnableOAuthServiceProvider: true}});

    // # Let every user manage OAuth applications (roles are reset before the next test)
    const systemUserRole = await adminClient.getRoleByName('system_user');
    await adminClient.patchRole(systemUserRole.id, {
        permissions: [...new Set([...systemUserRole.permissions, 'manage_oauth'])],
    });

    // # Create a second team member
    const otherUser = await pw.createNewUserProfile(adminClient);
    await adminClient.addToTeam(team.id, otherUser.id);

    return {adminClient, adminUser, user, userClient, otherUser, team};
}

async function createOAuthApp(userClient: PlaywrightClient4, name: string): Promise<OAuthApp> {
    return userClient.createOAuthApp({
        name,
        description: name,
        homepage: 'https://www.test.com/',
        callback_urls: [`${testConfig.webhookBaseUrl}/complete_oauth`],
    });
}

async function webhookPost(path: string, data: Record<string, unknown>) {
    const response = await fetch(`${testConfig.webhookBaseUrl}${path}`, {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify(data),
    });
    if (!response.ok) {
        throw new Error(`Webhook POST ${path} failed: ${response.status} ${await response.text()}`);
    }
}

function sendOAuthCredentials(app: OAuthApp, secret = app.client_secret) {
    return webhookPost('/send_oauth_credentials', {appID: app.id, appSecret: secret});
}

/** Starts the OAuth handshake from the webhook server and allows the application. */
async function startOAuthHandshake(page: Page) {
    // The webhook server redirects to the authorize URL on the server's internal (container network) address,
    // which the browser cannot resolve in CI, so rewrite it to the address the browser uses.
    const response = await page.request.get(`${testConfig.webhookBaseUrl}/start_oauth`, {maxRedirects: 0});
    const location = response.headers().location;
    expect(location).toBeTruthy();
    await page.goto(location.replace(testConfig.internalBaseURL, testConfig.baseURL));
    await page.getByRole('button', {name: 'Allow'}).click();
}

async function connectApp(page: Page, app: OAuthApp) {
    await sendOAuthCredentials(app);
    await startOAuthHandshake(page);
    await expect(page.getByText('OK', {exact: true})).toBeVisible();
}

/** Posts through the webhook server, which uses the access token it obtained for the application. */
function postWithOAuthCredentials(channelId: string, message: string) {
    return webhookPost('/post_oauth_message', {channelId, message});
}

async function expectNoPostWithMessage(userClient: PlaywrightClient4, channelId: string, message: string) {
    const posts = await userClient.getPosts(channelId);
    expect(Object.values(posts.posts).some((post) => post.message === message)).toBe(false);
}

function appItem(page: Page, clientId: string) {
    return page.locator('.item-details').filter({hasText: clientId});
}

/**
 * @objective Verify the OAuth 2.0 application form does not offer the "Is Trusted" option to a regular user.
 *
 * @precondition
 * A licensed server and the webhook test server sidecar.
 */
test('MM-T646 OAuth 2.0 trusted', {tag: tags}, async ({pw, request}) => {
    const {user, team} = await setupOAuth(pw, request);
    const {page} = await pw.testBrowser.login(user);

    // # Open the OAuth 2.0 applications page and click Add
    await page.goto(`/${team.name}/integrations/oauth2-apps`);
    await page.locator('#addOauthApp').click();

    // * Verify "Is Trusted" is not offered and the Display Name field is shown
    await expect(page.getByText('Is Trusted')).toHaveCount(0);
    await expect(page.locator('div.backstage-form > form').getByText('Display Name', {exact: true})).toBeVisible();
});

/**
 * @objective Verify copy buttons are shown for the Client ID and Client Secret of an OAuth 2.0 application, and the
 * secret stays hidden in the list until revealed.
 *
 * @precondition
 * A licensed server and the webhook test server sidecar.
 */
test('MM-T647 Copy icon for OAuth 2.0 Applications', {tag: tags}, async ({pw, request}) => {
    const {user, team} = await setupOAuth(pw, request);
    const {page} = await pw.testBrowser.login(user);

    // # Open the OAuth 2.0 applications page, click Add and fill all fields
    await page.goto(`/${team.name}/integrations/oauth2-apps`);
    await page.locator('#addOauthApp').click();
    const randomApp = `Random${pw.random.id()}`;
    await page.locator('#name').fill(randomApp);
    await page.locator('#description').fill(randomApp);
    await page.locator('#homepage').fill('https://www.test.com/');
    await page.locator('#callbackUrls').fill('https://www.test.com/');

    // # Save
    await page.locator('#saveOauthApp').click();

    // * Verify copy buttons are shown for the Client ID and Client Secret
    await expect(page.getByTestId('copyText')).toHaveCount(2);

    // # Store the client ID and click Done
    const clientId = (await page.locator('p', {hasText: 'Client ID'}).locator('code').first().innerText()).trim();
    await page.locator('#doneButton').click();

    const item = appItem(page, clientId);
    const idRow = item.locator('.item-details__token').filter({hasText: 'Client ID'});
    const secretRow = item.locator('.item-details__token').filter({hasText: 'Client Secret'});

    // * Verify the Client ID has a copy button
    await expect(idRow.getByTestId('copyText')).toBeVisible();

    // * Verify the Client Secret is hidden and has no copy button
    await expect(secretRow).toContainText(FAKE_SECRET);
    await expect(secretRow.getByTestId('copyText')).toHaveCount(0);

    // # Show the secret
    await item.getByRole('button', {name: 'Show Secret'}).click();

    // * Verify the button now says Hide Secret, and the secret is revealed with a copy button
    await expect(item.getByRole('button', {name: 'Hide Secret'})).toBeVisible();
    await expect(item.getByRole('button', {name: 'Show Secret'})).toHaveCount(0);
    await expect(secretRow).not.toContainText(FAKE_SECRET);
    await expect(secretRow.getByTestId('copyText')).toBeVisible();
});

/**
 * @objective Verify an OAuth 2.0 application can be created from the UI and its credentials sent to the webhook test
 * server.
 *
 * @precondition
 * A licensed server and the webhook test server sidecar.
 */
test('MM-T648_1 OAuth 2.0 Application - Setup', {tag: tags}, async ({pw, request}) => {
    const {user, team} = await setupOAuth(pw, request);
    const {page} = await pw.testBrowser.login(user);
    const testApp = `Test${pw.random.id()}`;

    // # Open the OAuth 2.0 applications page, click Add and fill all fields
    await page.goto(`/${team.name}/integrations/oauth2-apps`);
    await page.locator('#addOauthApp').click();
    await page.locator('#name').fill(testApp);
    await page.locator('#description').fill(testApp);
    await page.locator('#homepage').fill('https://www.test.com/');
    await page.locator('#callbackUrls').fill(`${testConfig.webhookBaseUrl}/complete_oauth`);

    // # Save
    await page.locator('#saveOauthApp').click();

    // * Verify copy buttons are shown
    await expect(page.getByTestId('copyText')).toHaveCount(2);

    // # Store the client ID and secret, and send them to the webhook test server
    const credentials = page.locator('p', {hasText: 'Client ID'}).locator('code');
    const appID = (await credentials.nth(0).innerText()).trim();
    const appSecret = (await credentials.nth(1).innerText()).trim();
    await webhookPost('/send_oauth_credentials', {appID, appSecret});

    // # Click Done
    await page.locator('#doneButton').click();

    // * Verify the application is listed
    await expect(appItem(page, appID)).toBeVisible();
});

/**
 * @objective Verify an OAuth 2.0 application can exchange tokens with the server after the user allows it.
 *
 * @precondition
 * A licensed server and the webhook test server sidecar.
 */
test('MM-T648_2 OAuth 2.0 Application - Exchange tokens', {tag: tags}, async ({pw, request}) => {
    const {user, userClient} = await setupOAuth(pw, request);
    const app = await createOAuthApp(userClient, `Test${pw.random.id()}`);
    const {page} = await pw.testBrowser.login(user);

    // # Send the credentials, start the OAuth handshake and click Allow
    await sendOAuthCredentials(app);
    await startOAuthHandshake(page);

    // * Verify the exchange succeeded
    await expect(page.getByText('OK', {exact: true})).toBeVisible();
});

/**
 * @objective Verify a message can be posted using the OAuth 2.0 credentials of an authorized application.
 *
 * @precondition
 * A licensed server and the webhook test server sidecar.
 */
test('MM-T648_3 OAuth 2.0 Application - Post message using OAuth credentials', {tag: tags}, async ({pw, request}) => {
    const {user, userClient, team} = await setupOAuth(pw, request);
    const app = await createOAuthApp(userClient, `Test${pw.random.id()}`);
    const {page, channelsPage} = await pw.testBrowser.login(user);
    await connectApp(page, app);

    // # Visit a channel and post a message using the OAuth credentials
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    const channel = await userClient.getChannelByName(team.id, 'town-square');
    const message = `OAuth test 01 ${pw.random.id()}`;
    await postWithOAuthCredentials(channel.id, message);

    // * Verify the message is posted
    await expect(channelsPage.centerView.container.getByText(message, {exact: true})).toBeVisible();
});

/**
 * @objective Verify other users cannot see an OAuth 2.0 application, a system admin can edit it, and the edited
 * application keeps working.
 *
 * @precondition
 * A licensed server and the webhook test server sidecar.
 */
test('MM-T649 Edit Oauth 2.0 Application', {tag: tags}, async ({pw, request}) => {
    const {adminUser, user, userClient, otherUser, team} = await setupOAuth(pw, request);
    const testApp = `Test${pw.random.id()}`;
    const app = await createOAuthApp(userClient, testApp);

    // # Authorize the application as the creator
    const creator = await pw.testBrowser.login(user);
    await connectApp(creator.page, app);

    // # Open the OAuth 2.0 applications page as another user
    const other = await pw.testBrowser.login(otherUser);
    await other.page.goto(`/${team.name}/integrations/oauth2-apps`);

    // * Verify the other user does not see the application
    await expect(other.page.locator('.item-details')).toHaveCount(0);

    // # Open the OAuth 2.0 applications page as the system admin
    const admin = await pw.testBrowser.login(adminUser);
    await admin.page.goto(`/${team.name}/integrations/oauth2-apps`);

    // * Verify the system admin sees the application and its Edit link
    const item = appItem(admin.page, app.id);
    await expect(item).toBeVisible();
    await expect(item.locator('.item-details__token').first()).toContainText(app.id);

    // # Edit the description
    await item.getByRole('link', {name: 'Edit'}).click();
    await admin.page.locator('#description').fill(`${testApp}Edited`);
    await admin.page.locator('#saveOauthApp').click();

    // * Verify the description was edited
    await expect(appItem(admin.page, app.id).getByText(`${testApp}Edited`)).toBeVisible();

    // # Post a message using the OAuth credentials
    await creator.channelsPage.goto(team.name, 'town-square');
    await creator.channelsPage.toBeVisible();
    const channel = await userClient.getChannelByName(team.id, 'town-square');
    const message = `OAuth test 02 ${pw.random.id()}`;
    await postWithOAuthCredentials(channel.id, message);

    // * Verify the message is posted
    await expect(creator.channelsPage.centerView.container.getByText(message, {exact: true})).toBeVisible();
});

/**
 * @objective Verify deauthorizing an OAuth 2.0 application from Profile > Security stops it from posting.
 *
 * @precondition
 * A licensed server and the webhook test server sidecar.
 */
test('MM-T650 Deauthorize OAuth 2.0 Application', {tag: tags}, async ({pw, request}) => {
    const {user, userClient, team} = await setupOAuth(pw, request);
    const app = await createOAuthApp(userClient, `Test${pw.random.id()}`);
    const {page, channelsPage} = await pw.testBrowser.login(user);
    await connectApp(page, app);

    // # Open the OAuth 2.0 application settings in Profile > Security
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    const profileModal = await channelsPage.openProfileModal();
    await profileModal.openSecurityTab();
    await page.locator('#appsEdit').click();

    // # Click the application to deauthorize it
    const appEntry = page.locator(`[data-app="${app.id}"]`);
    await expect(appEntry).toBeVisible();
    await appEntry.click();

    // * Verify the application is no longer listed
    await expect(appEntry).toHaveCount(0);

    // # Close the modal and post a message using the OAuth credentials
    await profileModal.closeModal();
    const channel = await userClient.getChannelByName(team.id, 'town-square');
    const message = `OAuth test 03 ${pw.random.id()}`;
    await postWithOAuthCredentials(channel.id, message);

    // * Verify the message is not posted
    await expect(channelsPage.centerView.container.getByText(message)).toHaveCount(0);
    await expectNoPostWithMessage(userClient, channel.id, message);
});

/**
 * @objective Verify a deauthorized OAuth 2.0 application can be connected again.
 *
 * @precondition
 * A licensed server and the webhook test server sidecar.
 */
test('MM-T651_1 Reconnect OAuth 2.0 Application - Connect application', {tag: tags}, async ({pw, request}) => {
    const {user, userClient} = await setupOAuth(pw, request);
    const app = await createOAuthApp(userClient, `Test${pw.random.id()}`);
    const {page} = await pw.testBrowser.login(user);

    // # Authorize, then deauthorize the application
    await connectApp(page, app);
    await userClient.deauthorizeOAuthApp(app.id);

    // # Start the OAuth handshake again and click Allow
    await startOAuthHandshake(page);

    // * Verify the exchange succeeded
    await expect(page.getByText('OK', {exact: true})).toBeVisible();
});

/**
 * @objective Verify a message can be posted using the OAuth 2.0 credentials of a reconnected application.
 *
 * @precondition
 * A licensed server and the webhook test server sidecar.
 */
test(
    'MM-T651_2 Reconnect OAuth 2.0 Application - Post message using OAuth credentials',
    {tag: tags},
    async ({pw, request}) => {
        const {user, userClient, team} = await setupOAuth(pw, request);
        const app = await createOAuthApp(userClient, `Test${pw.random.id()}`);
        const {page, channelsPage} = await pw.testBrowser.login(user);

        // # Authorize, deauthorize and reconnect the application
        await connectApp(page, app);
        await userClient.deauthorizeOAuthApp(app.id);
        await startOAuthHandshake(page);
        await expect(page.getByText('OK', {exact: true})).toBeVisible();

        // # Visit a channel and post a message using the OAuth credentials
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const channel = await userClient.getChannelByName(team.id, 'town-square');
        const message = `OAuth test 04 ${pw.random.id()}`;
        await postWithOAuthCredentials(channel.id, message);

        // * Verify the message is posted
        await expect(channelsPage.centerView.container.getByText(message, {exact: true})).toBeVisible();
    },
);

/**
 * @objective Verify regenerating the secret of an OAuth 2.0 application gives a new secret and an authorized
 * application keeps working.
 *
 * @precondition
 * A licensed server and the webhook test server sidecar.
 */
test('MM-T652 Regenerate Secret', {tag: tags}, async ({pw, request}) => {
    const {user, userClient, team} = await setupOAuth(pw, request);
    const app = await createOAuthApp(userClient, `Test${pw.random.id()}`);
    const {page, channelsPage} = await pw.testBrowser.login(user);
    await connectApp(page, app);

    // # Open the OAuth 2.0 applications page and regenerate the secret
    await page.goto(`/${team.name}/integrations/oauth2-apps`);
    const item = appItem(page, app.id);
    await item.getByRole('button', {name: 'Regenerate Secret'}).click();

    // * Verify the secret differs from the previous one
    const secret = item.locator('.item-details__token').filter({hasText: 'Client Secret'}).locator('strong');
    await expect(secret).not.toHaveText(app.client_secret);
    await expect(secret).not.toHaveText(FAKE_SECRET);

    // # Visit a channel and post a message using the OAuth credentials
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    const channel = await userClient.getChannelByName(team.id, 'town-square');
    const message = `OAuth test 05 ${pw.random.id()}`;
    await postWithOAuthCredentials(channel.id, message);

    // * Verify the message is posted
    await expect(channelsPage.centerView.container.getByText(message, {exact: true})).toBeVisible();
});

/**
 * @objective Verify connecting an OAuth 2.0 application with an incorrect secret fails.
 *
 * @precondition
 * A licensed server and the webhook test server sidecar.
 */
test('MM-T653 Unsuccessful reconnect with incorrect secret', {tag: tags}, async ({pw, request}) => {
    const {userClient, otherUser} = await setupOAuth(pw, request);
    const app = await createOAuthApp(userClient, `Test${pw.random.id()}`);
    const {page} = await pw.testBrowser.login(otherUser);

    // # Send an outdated secret to the webhook test server and start the OAuth handshake
    await sendOAuthCredentials(app, 'outdated-secret');
    await startOAuthHandshake(page);

    // * Verify the exchange failed
    await expect(page.getByText('Invalid client credentials.')).toBeVisible();
});

/**
 * @objective Verify an OAuth 2.0 application connects again once the updated secret is sent.
 *
 * @precondition
 * A licensed server and the webhook test server sidecar.
 */
test('MM-T654 Successful reconnect with updated secret', {tag: tags}, async ({pw, request}) => {
    const {adminUser, userClient} = await setupOAuth(pw, request);
    const app = await createOAuthApp(userClient, `Test${pw.random.id()}`);
    const {page} = await pw.testBrowser.login(adminUser);

    // # Send the current credentials to the webhook test server and start the OAuth handshake
    await sendOAuthCredentials(app);
    await startOAuthHandshake(page);

    // * Verify the exchange succeeded
    await expect(page.getByText('OK', {exact: true})).toBeVisible();
});

/**
 * @objective Verify deleting an OAuth 2.0 application stops it from posting.
 *
 * @precondition
 * A licensed server and the webhook test server sidecar.
 */
test('MM-T655 Delete OAuth 2.0 Application', {tag: tags}, async ({pw, request}) => {
    const {user, userClient, team} = await setupOAuth(pw, request);
    const app = await createOAuthApp(userClient, `Test${pw.random.id()}`);
    const {page, channelsPage} = await pw.testBrowser.login(user);
    await connectApp(page, app);

    // # Open the OAuth 2.0 applications page and delete the application
    await page.goto(`/${team.name}/integrations/oauth2-apps`);
    await appItem(page, app.id).getByText('Delete', {exact: true}).click();
    await page.getByRole('button', {name: 'Yes, delete it'}).click();
    await expect(appItem(page, app.id)).toHaveCount(0);

    // # Go back to the channel and post a message using the OAuth credentials
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    const channel = await userClient.getChannelByName(team.id, 'town-square');
    const message = `OAuth test 06 ${pw.random.id()}`;
    await postWithOAuthCredentials(channel.id, message);

    // * Verify the message is not posted
    await expect(channelsPage.centerView.container.getByText(message)).toHaveCount(0);
    await expectNoPostWithMessage(userClient, channel.id, message);
});
