// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

export default class AccessSettings {
    readonly container: Locator;

    readonly allowedDomainsCheckbox;
    readonly allowedDomainsInput;
    readonly publicTeamButton;
    readonly privateTeamButton;
    readonly regenerateButton;
    readonly inviteCodeLabel;
    readonly inviteCodeHelpText;

    constructor(container: Locator) {
        this.container = container;

        this.allowedDomainsCheckbox = container.locator('input[name="showAllowedDomains"]');
        this.allowedDomainsInput = container.locator('#allowedDomains input');
        this.publicTeamButton = container.locator('#public-private-selector-button-O');
        this.privateTeamButton = container.locator('#public-private-selector-button-P');
        this.regenerateButton = container.locator('button[data-testid="regenerateButton"]');
        this.inviteCodeLabel = container.getByText('Invite Code', {exact: true});
        this.inviteCodeHelpText = container.getByText(
            'The Invite Code is part of the unique team invitation link which is sent to members you’re inviting to this team. Regenerating the code creates a new invitation link and invalidates the previous link.',
        );
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    async enableAllowedDomains() {
        const isChecked = await this.allowedDomainsCheckbox.isChecked();
        if (!isChecked) {
            await this.allowedDomainsCheckbox.check();
        }
    }

    async addDomain(domain: string) {
        await expect(this.allowedDomainsInput).toBeVisible();
        await this.allowedDomainsInput.fill(domain);
        await this.allowedDomainsInput.press('Enter');
    }

    async removeDomain(domain: string) {
        const removeButton = this.container.locator(`div[role="button"][aria-label*="Remove ${domain}"]`);
        await expect(removeButton).toBeVisible();
        await removeButton.click();
    }

    async setPublicTeam(isPublic: boolean) {
        const button = isPublic ? this.publicTeamButton : this.privateTeamButton;
        await expect(button).toBeVisible();
        await button.click();
    }

    async regenerateInviteId() {
        await expect(this.regenerateButton).toBeVisible();
        await this.regenerateButton.click();
    }
}
