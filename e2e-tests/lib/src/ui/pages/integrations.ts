// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';
import {expect} from '@playwright/test';

import BotAccounts from '@/ui/components/integrations/bot_accounts';
import IntegrationConfirmation from '@/ui/components/integrations/integration_confirmation';
import IntegrationForm from '@/ui/components/integrations/integration_form';
import IntegrationsHome from '@/ui/components/integrations/integrations_home';
import IntegrationsList from '@/ui/components/integrations/integrations_list';
import type {IntegrationSection} from '@/ui/components/integrations/integrations_sidebar';
import IntegrationsSidebar, {integrationSections} from '@/ui/components/integrations/integrations_sidebar';
import OAuthAppItem from '@/ui/components/integrations/oauth_app_item';

/**
 * The team Integrations area (`/<team>/integrations/...`): incoming and outgoing webhooks, slash commands,
 * OAuth 2.0 applications and bot accounts.
 */
export default class IntegrationsPage {
    readonly page: Page;

    readonly sidebar: IntegrationsSidebar;
    readonly home: IntegrationsHome;
    readonly list: IntegrationsList;
    readonly form: IntegrationForm;
    readonly confirmation: IntegrationConfirmation;
    readonly bots: BotAccounts;

    constructor(page: Page) {
        this.page = page;

        this.sidebar = new IntegrationsSidebar(page);
        this.home = new IntegrationsHome(page);
        this.list = new IntegrationsList(page);
        this.form = new IntegrationForm(page);
        this.confirmation = new IntegrationConfirmation(page);
        this.bots = new BotAccounts(page);
    }

    /** Opens the Integrations home page of a team. */
    async goto(teamName: string) {
        await this.page.goto(`/${teamName}/integrations`);
    }

    /** Opens the installed list of an integration kind. */
    async gotoSection(teamName: string, section: IntegrationSection) {
        await this.page.goto(`/${teamName}/integrations/${integrationSections[section].path}`);
    }

    /** Opens the installed slash commands list (`/commands/installed`). */
    async gotoInstalledCommands(teamName: string) {
        await this.page.goto(`/${teamName}/integrations/commands/installed`);
    }

    /** Opens the add form of an integration kind. */
    async gotoAdd(teamName: string, section: IntegrationSection) {
        await this.page.goto(`/${teamName}/integrations/${integrationSections[section].path}/add`);
    }

    /** Opens the edit form of an incoming webhook. */
    async gotoEditIncomingWebhook(teamName: string, hookId: string) {
        await this.page.goto(`/${teamName}/integrations/incoming_webhooks/edit?id=${hookId}`);
    }

    async reload() {
        await this.page.reload();
    }

    /**
     * Removes the webpack dev-server error overlay, which can sit above the page and intercept clicks.
     */
    async dismissWebpackOverlay() {
        await this.page
            .locator('#webpack-dev-server-client-overlay')
            .evaluateAll((nodes) => {
                nodes.forEach((node) => node.remove());
            })
            .catch(() => null);
    }

    /** An OAuth 2.0 application of the installed list, found by its client id (or other text). */
    oauthApp(text: string): OAuthAppItem {
        return new OAuthAppItem(this.page.locator('.item-details').filter({hasText: text}));
    }

    /** Every OAuth 2.0 application of the installed list. */
    get oauthApps() {
        return this.page.locator('.item-details');
    }

    /** The Integrations home heading shown in the backstage header. */
    get headerTitle() {
        return this.list.header.getByText('Integrations');
    }

    async toBeVisible() {
        await expect(this.sidebar.container).toBeVisible();
    }
}
