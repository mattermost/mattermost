// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {LoginPage, VerifyEmailPage, expect, extractEmailLink, getRecentEmail, test} from '@mattermost/playwright-lib';

import {loginStatus, openUsersPage} from './helpers';

type SystemConsolePage = Awaited<ReturnType<typeof openUsersPage>>['systemConsolePage'];

/**
 * Searches for the user by email, opens Update email and submits the new address.
 * When `errorMsg` is set, verifies it is shown and closes the modal instead of expecting success.
 */
async function resetUserEmail(systemConsolePage: SystemConsolePage, oldEmail: string, newEmail: string, errorMsg = '') {
    const {users} = systemConsolePage;
    await users.searchUsers(oldEmail);
    await expect(users.usersTable.getRowByIndex(0).emailCell).toContainText(oldEmail);

    const actionMenu = await users.usersTable.getRowByIndex(0).openActionMenu();
    await actionMenu.clickUpdateEmail();

    const modal = users.updateEmailModal;
    await modal.toBeVisible();
    if (newEmail) {
        await modal.fillEmail(newEmail);
    }

    if (errorMsg) {
        await modal.updateButton.click();
        await expect(modal.text(errorMsg)).toBeVisible();
        await modal.close();
    } else {
        await modal.update();
    }
}

/**
 * @objective Verify the Users list can be paged forward and backward
 */
test(
    'MM-T924 Users - Page through users list',
    {tag: ['@system_console', '@email_verification_required']},
    async ({pw}) => {
        const {adminClient, systemConsolePage} = await openUsersPage(pw);
        const {users} = systemConsolePage;

        // # Make sure there are enough users to span several pages
        const minimumNumberOfUsers = 60;
        const stats = await adminClient.getTotalUsersStats();
        await Promise.all(
            Array.from({length: Math.max(0, minimumNumberOfUsers - stats.total_users_count)}, () =>
                pw.createNewUserProfile(adminClient),
            ),
        );

        // # Reload the Users list
        await systemConsolePage.reload();
        await users.toBeVisible();
        await expect(users.nextPageButton).toBeEnabled();
        const firstPageInfo = (await users.getPaginationInfo()).trim();

        // # Go to the next page
        await users.goToNextPage();

        // * Verify the count at the top changes
        await expect(users.paginationInfo).not.toHaveText(firstPageInfo);

        // # Page backward
        await expect(users.previousPageButton).toBeEnabled();
        await users.goToPreviousPage();

        // * Verify the count returns to the first page
        await expect(users.paginationInfo).toHaveText(firstPageInfo);
    },
);

/**
 * @objective Verify invalid, blank and already used email addresses are rejected when a system admin updates a
 * user's email with email verification on
 */
test(
    'MM-T928 Users - Change a user email address',
    {tag: ['@system_console', '@email_verification_required']},
    async ({pw}) => {
        const {adminClient, adminUser, testUser, systemConsolePage} = await openUsersPage(pw);

        // # Require email verification
        await adminClient.patchConfig({EmailSettings: {RequireEmailVerification: true}});

        // * Verify a blank email address is rejected
        await resetUserEmail(systemConsolePage, testUser.email, '', 'Please enter a valid email address');

        // * Verify an invalid email address is rejected
        await resetUserEmail(
            systemConsolePage,
            testUser.email,
            'user-1(at)sample.mattermost.com',
            'Please enter a valid email address',
        );

        // * Verify an email address already in use is rejected
        await resetUserEmail(
            systemConsolePage,
            testUser.email,
            adminUser.email,
            'An account with that email already exists.',
        );
    },
);

/**
 * @objective Verify a system admin can change a user's email address with email verification off, the user is
 * notified, and only the new address (and username) can then be used to log in
 */
test(
    'MM-T929 Users - Change a user email address, with verification off',
    {tag: ['@system_console', '@email_verification_required']},
    async ({pw}) => {
        const {adminClient, testUser, systemConsolePage} = await openUsersPage(pw);
        const newEmail = `new_${testUser.username}@sample.mattermost.com`;

        // # Turn email verification off
        await adminClient.patchConfig({EmailSettings: {RequireEmailVerification: false}});

        // # The system admin changes the user's email address
        const started = new Date();
        await resetUserEmail(systemConsolePage, testUser.email, newEmail);

        // * Verify the new email address shows in the user's row immediately
        await systemConsolePage.users.searchUsers(newEmail);
        await expect(systemConsolePage.users.usersTable.getRowByIndex(0).emailCell).toHaveText(newEmail);

        // * Verify the old address receives an email saying the address changed to the new one
        const mail = await getRecentEmail(testUser.email, {receivedAfter: started});
        expect(mail.subject).toContain('Your email address has changed');
        expect(mail.body.text).toContain(newEmail);

        // * Verify the user cannot log in with the old email address
        expect(await loginStatus(testUser.email, testUser.password)).toBe(401);

        // * Verify the user can log in with the username and with the new email address
        expect(await loginStatus(testUser.username, testUser.password)).toBe(200);
        expect(await loginStatus(newEmail, testUser.password)).toBe(200);
    },
);

/**
 * @objective Verify that changing a user's email address with email verification on requires the user to verify the
 * new address before it takes effect
 */
test(
    'MM-T930 Users - Change a user email address, with verification on',
    {tag: ['@system_console', '@email_verification_required']},
    async ({pw}) => {
        const {adminClient, testUser, systemConsolePage} = await openUsersPage(pw);
        const newEmail = `new_${testUser.username}@sample.mattermost.com`;

        // # Require email verification
        await adminClient.patchConfig({EmailSettings: {RequireEmailVerification: true}});

        // # The system admin changes the user's email address
        const started = new Date();
        await resetUserEmail(systemConsolePage, testUser.email, newEmail);

        // # Log in as the user with the old email address and password
        const {page: userPage} = await pw.testBrowser.newPage();
        const userLoginPage = new LoginPage(userPage);
        await userLoginPage.goto();
        await userLoginPage.submitCredentials(testUser.email, testUser.password);

        // * Verify logging in with the old email works but requires email verification
        await expect(userPage).toHaveURL(/should_verify_email/);

        // # Verify the new email address through the link in the verification email
        const mail = await getRecentEmail(newEmail, {receivedAfter: started});
        expect(mail.subject).toContain('Email Verification');
        await new VerifyEmailPage(userPage).gotoVerificationLink(extractEmailLink(mail, '/do_verify_email'));

        // * Verify the email is verified and the login page is prefilled with the new address
        await expect(userLoginPage.emailVerifiedMessage).toBeVisible();
        await expect(userLoginPage.loginInput).toHaveValue(newEmail);

        // * Verify logging in with the new email address works
        expect(await loginStatus(newEmail, testUser.password)).toBe(200);
    },
);

/**
 * @objective Verify the Update email option is available for a user who was switched from GitLab sign-in to
 * email/password
 */
test(
    'MM-T931 Users - Update email is offered once a user is switched from another sign-in method',
    {tag: ['@system_console', '@email_verification_required']},
    async ({pw}) => {
        const {adminClient, testUser, systemConsolePage} = await openUsersPage(pw);
        const {users} = systemConsolePage;

        // # Enable GitLab sign-in and move a new user onto it
        await adminClient.patchConfig({GitLabSettings: {Enable: true}});
        const gitlabUser = await pw.createNewUserProfile(adminClient);
        await adminClient.updateUserAuth(gitlabUser.id, {
            auth_data: gitlabUser.email,
            auth_service: 'gitlab',
        });

        // # Search for the user and open the actions menu
        await users.searchUsers(gitlabUser.email);
        await expect(users.usersTable.getRowByIndex(0).emailCell).toContainText(gitlabUser.email);
        const actionMenu = await users.usersTable.getRowByIndex(0).openActionMenu();

        // * Verify Switch to Email/Password is available, and Update email is not
        await expect(actionMenu.getMenuItem('Switch to Email/Password')).toBeVisible();
        await expect(actionMenu.getMenuItem('Update email')).toHaveCount(0);
        await actionMenu.clickMenuItem('Switch to Email/Password');

        // # Set a new password
        await users.resetPasswordModal.toBeVisible();
        await users.resetPasswordModal.fillPassword('new' + testUser.password);
        await users.resetPasswordModal.reset();

        // * Verify the Update email option is now available
        const actionMenuAfter = await users.usersTable.getRowByIndex(0).openActionMenu();
        await expect(actionMenuAfter.getMenuItem('Update email')).toBeVisible();
    },
);

/**
 * @objective Verify a user whose sessions were revoked is automatically logged out and sent to the login page
 */
test(
    'MM-T941 Users - Revoke all sessions for unreachable users',
    {tag: ['@system_console', '@email_verification_required']},
    async ({pw}) => {
        const {adminClient, user, team} = await pw.initSetup();

        // # Log in as the user and visit the test team
        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Revoke all sessions for the user
        await adminClient.revokeAllSessionsForUser(user.id);

        // # Visit the default page
        await channelsPage.goto();

        // * Verify the user is automatically logged out and redirected to the login page
        await expect(page).toHaveURL(/\/login/);
    },
);

/**
 * @objective Verify an invalid user URL in the System Console redirects to the default page
 */
test(
    'Users - cannot navigate to invalid URL',
    {tag: ['@system_console', '@email_verification_required']},
    async ({pw}) => {
        const {adminUser} = await pw.initSetup();
        const {page, systemConsolePage} = await pw.testBrowser.login(adminUser);

        // # Visit an invalid user URL
        await systemConsolePage.openUserUrl('invalid');

        // * Verify the user is redirected to the default page
        await expect(page).toHaveURL(/\/admin_console\/about\/license/);
    },
);
