// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import AccessHistoryModal from './access_history_modal';
import ActiveSessionsModal from './active_sessions_modal';

export type ProfileSection = 'name' | 'username' | 'picture' | 'email' | 'password' | 'nickname' | 'position' | 'mfa';

export type ProfileFieldError =
    'username' | 'primaryEmail' | 'confirmEmail' | 'currentPassword' | 'newPassword' | 'confirmPassword';

export default class ProfileModal {
    readonly container: Locator;

    readonly profileSettingsButton;
    readonly securityButton;

    readonly profileSettingsTab;
    readonly securityTab;

    readonly closeButton;
    readonly saveButton;
    readonly cancelButton;
    readonly managedByAdminMessage;

    readonly firstNameInput;
    readonly lastNameInput;
    readonly usernameInput;
    readonly sectionHeadings;

    readonly pictureFileInput;
    readonly pictureSaveButton;
    readonly pictureRemoveButton;
    readonly pictureSelectButton;
    readonly profileImage;
    readonly profileImageRemoveMarker;

    readonly profileSettingsTabControl;
    readonly securityTabControl;
    readonly settingGroups;
    readonly mfaActionButton;
    readonly cancelSettingButton;
    readonly settingListLink;

    readonly primaryEmailInput;
    readonly confirmEmailInput;
    readonly currentPasswordInput;
    readonly domainRestrictionError;

    readonly accountSettingsModal;
    readonly notificationSettingsTitle;
    readonly settingsTitle;
    readonly settingsHelpText;
    readonly serverError;
    readonly pictureCancelButton;
    readonly newPasswordInput;
    readonly confirmPasswordInput;
    readonly viewAccessHistoryLink;
    readonly viewActiveSessionsLink;
    readonly accessHistoryModal;
    readonly activeSessionsModal;

    constructor(container: Locator) {
        this.container = container;

        this.profileSettingsButton = container.locator('#profileButton');
        this.securityButton = container.locator('#securityButton');

        this.profileSettingsTab = new ProfileSettingsTab(container.getByRole('tabpanel', {name: 'Profile Settings'}));
        this.securityTab = new SecurityTab(container.getByRole('tabpanel', {name: 'Security'}));

        // Scoped to the modal header: an open settings panel also has a Cancel button named "Close" in its aria tree
        this.closeButton = container.locator('.GenericModal__close');
        this.saveButton = container.getByRole('button', {name: 'Save'});
        // getByTestId, not getByRole('button', {name: 'Cancel'}): a custom profile attribute whose
        // display name contains "Cancel" gives its own Edit button an accessible name like "Cancel
        // X Edit" (title + button text via aria-labelledby), which getByRole's substring name match
        // would also pick up alongside the real Cancel button.
        this.cancelButton = container.getByTestId('cancelButton');
        this.managedByAdminMessage = container.getByText(
            'This field is managed by your System Admin. Contact them to request a change.',
        );

        this.firstNameInput = container.getByRole('textbox', {name: 'First Name'});
        this.lastNameInput = container.getByRole('textbox', {name: 'Last Name'});
        this.usernameInput = container.getByRole('textbox', {name: 'Username'});
        this.sectionHeadings = this.profileSettingsTab.container.getByTestId('section-min').getByRole('heading');

        this.pictureFileInput = container.getByTestId('uploadPicture');
        this.pictureSaveButton = container.getByTestId('saveSettingPicture');
        this.pictureRemoveButton = container.getByTestId('removeSettingPicture');
        this.pictureSelectButton = container.getByTestId('inputSettingPictureButton');
        this.profileImage = container.locator('.profile-img');
        this.profileImageRemoveMarker = container.locator('.profile-img__remove');

        this.profileSettingsTabControl = container.getByRole('tab', {name: 'profile settings'});
        this.securityTabControl = container.getByRole('tab', {name: 'security'});
        this.settingGroups = container.locator('.setting-list-item .form-group');
        this.mfaActionButton = container.locator('.setting-list').getByRole('button', {name: /Add|Remove/i});
        this.cancelSettingButton = container.locator('#cancelSetting');
        this.settingListLink = container.locator('.setting-list').getByRole('link');

        this.primaryEmailInput = container.locator('#primaryEmail');
        this.confirmEmailInput = container.locator('#confirmEmail');
        this.currentPasswordInput = container.locator('#currentPassword');
        this.domainRestrictionError = container.getByText(
            'The email you provided does not belong to an accepted domain. Please contact your administrator or sign up with a different email.',
        );

        this.accountSettingsModal = container.page().locator('#accountSettingsModal');
        this.notificationSettingsTitle = container.page().locator('#notificationSettingsTitle');
        this.settingsTitle = container.locator('#generalSettingsTitle');
        this.settingsHelpText = container.locator('#extraInfo');
        this.serverError = container.locator('#serverError');
        this.pictureCancelButton = container.getByTestId('cancelSettingPicture');
        this.newPasswordInput = container.locator('#newPassword');
        this.confirmPasswordInput = container.locator('#confirmPassword');
        this.viewAccessHistoryLink = container.getByText('View Access History');
        this.viewActiveSessionsLink = container.getByText('View and Log Out of Active Sessions');
        this.accessHistoryModal = new AccessHistoryModal(container.page().locator('#accessHistoryModal'));
        this.activeSessionsModal = new ActiveSessionsModal(container.page().locator('#activityLogModal'));
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    /** The validation error element of a settings field, e.g. `#error_username`. */
    fieldError(field: ProfileFieldError) {
        return this.container.locator(`#error_${field}`);
    }

    /** Any text shown in the modal. */
    text(text: string) {
        return this.container.getByText(text);
    }

    /** The description text of a collapsed settings section, e.g. `#nameDesc`. */
    sectionDescription(section: ProfileSection) {
        return this.container.locator(`#${section}Desc`);
    }

    /** The collapsed section heading of a profile settings field (e.g. "Nickname", "Position"). */
    sectionHeading(name: string) {
        return this.profileSettingsTab.container.getByRole('heading', {name});
    }

    /** The text input of an expanded profile settings field (e.g. "Nickname", "Position"). */
    sectionTextbox(name: string) {
        return this.container.getByRole('textbox', {name});
    }

    /** The link inside the help text of an expanded section. */
    helpTextLink(name: string) {
        return this.settingsHelpText.getByText(name);
    }

    async openAccessHistory() {
        await this.viewAccessHistoryLink.click();
        await this.accessHistoryModal.toBeVisible();
        return this.accessHistoryModal;
    }

    async openActiveSessions() {
        await this.viewActiveSessionsLink.click();
        await this.activeSessionsModal.toBeVisible();
        return this.activeSessionsModal;
    }

    /**
     * The input of a settings form group, if the group has one.
     */
    groupInput(group: Locator) {
        return group.locator('input');
    }

    /**
     * The visible label of a settings form group.
     */
    groupLabel(group: Locator) {
        return group.locator('.control-label');
    }

    async openProfileSettingsTab() {
        await expect(this.profileSettingsButton).toBeVisible();
        await this.profileSettingsButton.click();

        await this.profileSettingsTab.toBeVisible();

        return this.profileSettingsTab;
    }

    async openSecurityTab() {
        await expect(this.securityButton).toBeVisible();
        await this.securityButton.click();

        await this.securityTab.toBeVisible();

        return this.securityTab;
    }

    async closeModal() {
        await this.closeButton.click();
        await expect(this.container).not.toBeVisible();
    }

    getSectionEditButton(section: ProfileSection) {
        return this.container.locator(`#${section}Edit`);
    }

    async openSection(section: ProfileSection) {
        const editButton = this.getSectionEditButton(section);
        await expect(editButton).toBeVisible();
        await editButton.click();
    }

    async closeSection() {
        await expect(this.cancelButton).toBeVisible();
        await this.cancelButton.click();
    }

    getAttributeSection(label: string) {
        return this.profileSettingsTab.container.getByTestId('section-min').filter({hasText: label});
    }

    getAttributeValue(label: string, value: string) {
        return this.getAttributeSection(label).getByText(value, {exact: true});
    }

    async editAttribute(label: string) {
        await this.getAttributeSection(label)
            .getByRole('button', {name: `${label} Edit`, exact: true})
            .click();
        await expect(this.getAttributeInput(label)).toBeVisible();
    }

    getAttributeInput(label: string) {
        return this.profileSettingsTab.container.getByRole('textbox', {name: label, exact: true});
    }

    /**
     * Opens the "Profile Picture" section, uploads `filePath` directly to the file input
     * (a real <input type="file">, no OS file-chooser dialog involved), and saves.
     */
    async uploadProfilePhoto(filePath: string) {
        await this.openSection('picture');

        await this.pictureFileInput.setInputFiles(filePath);
        await expect(this.pictureSaveButton).toBeEnabled();
        await this.pictureSaveButton.click();

        await expect(this.getSectionEditButton('picture')).toBeVisible();
    }

    async changeEmail(email: string, password: string) {
        await this.openSection('email');
        await this.primaryEmailInput.fill(email);
        await this.confirmEmailInput.fill(email);
        await this.currentPasswordInput.fill(password);
        await this.saveButton.click();
    }
}

class ProfileSettingsTab {
    readonly container: Locator;

    constructor(container: Locator) {
        this.container = container;
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }
}

class SecurityTab {
    readonly container: Locator;
    readonly mfaHeading: Locator;
    readonly editMfaButton: Locator;
    readonly addMfaOption: Locator;
    readonly removeMfaOption: Locator;
    readonly signInHeading: Locator;
    readonly switchToOpenId: Locator;
    readonly switchToSaml: Locator;
    readonly switchToLdap: Locator;
    readonly switchToEmail: Locator;
    readonly editSignInMethod: Locator;
    readonly editAuthorizedApps: Locator;

    constructor(container: Locator) {
        this.container = container;
        this.editAuthorizedApps = container.locator('#appsEdit');
        this.mfaHeading = container.getByText('Multi-factor Authentication', {exact: true});
        this.editMfaButton = container.locator('#mfaEdit');
        this.addMfaOption = container.getByText('Add MFA to Account');
        this.removeMfaOption = container.getByText('Remove MFA from Account');
        this.signInHeading = container.getByText('Sign-in Method', {exact: true});
        this.editSignInMethod = container.locator('#signinEdit');
        this.switchToOpenId = container.getByRole('link', {name: 'Switch to Using OpenID SSO'});
        this.switchToSaml = container.getByRole('link', {name: 'Switch to Using SAML SSO'});
        this.switchToLdap = container.getByRole('link', {name: 'Switch to Using AD/LDAP'});
        this.switchToEmail = container.getByRole('link', {name: 'Switch to Using Email and Password'});
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    /** Opens Multi-factor Authentication > Edit and picks "Add MFA to Account", which leads to the MFA setup page. */
    async clickAddMfa() {
        await this.editMfaButton.click();
        await this.addMfaOption.click();
    }

    /** Opens Multi-factor Authentication > Edit and picks "Remove MFA from Account". */
    async clickRemoveMfa() {
        await this.editMfaButton.click();
        await this.removeMfaOption.click();
    }

    /** An OAuth 2.0 application listed under the authorized applications (click it to deauthorize). */
    authorizedApp(appId: string): Locator {
        return this.container.locator(`[data-app="${appId}"]`);
    }

    async openSignInMethod() {
        await this.editSignInMethod.click();
    }

    async clickSwitchToOpenId() {
        await this.openSignInMethod();
        await this.switchToOpenId.click();
    }

    async clickSwitchToLdap() {
        await this.openSignInMethod();
        await this.switchToLdap.click();
    }

    async clickSwitchToEmail() {
        await this.openSignInMethod();
        await this.switchToEmail.click();
    }
}
