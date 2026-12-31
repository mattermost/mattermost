// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Request, Response} from '@playwright/test';
import {expect} from '@playwright/test';

import ChannelsWithoutValueModal from './channels_without_value_modal';
import GlobalAttributeExternalSource from './global_attribute_external_source';
import GlobalAttributeGraph from './global_attribute_graph';
import NotifyChannelAdminsModal from './notify_channel_admins_modal';

import {menuRadioItem, saveSettingButton} from '@/ui/components/system_console/base_components';

export const GLOBAL_ATTRIBUTES_PATH = '/admin_console/system_attributes/manage_attributes';
export const ATTRIBUTE_DETAILS_PATH = `${GLOBAL_ATTRIBUTES_PATH}/attribute_details`;
export const CLASSIFICATION_ATTRIBUTE_PATH = `${GLOBAL_ATTRIBUTES_PATH}/classification`;

export type AppliesToResource = 'user' | 'channel' | 'post';

// Menu labels of the Applies to card's "Add resource" picker.
export type AppliesToResourceLabel = 'Users' | 'Channels' | 'Posts';

export type ChannelDisplayLocation = 'display_label_header' | 'display_banner_top';

// Menu labels of the listing's source filter, in the order the menu offers them.
export type ListingSourceFilter = 'All' | 'Managed here' | 'AD/LDAP' | 'SAML' | 'OpenID Connect' | 'Plugin';

// Menu labels of the listing's resource type filter, in the order the menu offers them.
export type ListingResourceTypeFilter = 'All' | 'Users' | 'Channels' | 'Posts';

// Test ids of the listing's search, filters and empty states.
export const LISTING_TEST_IDS = {
    search: 'global-attributes-search',
    sourceFilter: 'global-attributes-source-filter',
    resourceTypeFilter: 'global-attributes-resource-type-filter',
    clearFilters: 'global-attributes-clear-filters',
    empty: 'global-attributes-empty',
    emptySearch: 'global-attributes-empty-search',
} as const;

const LISTING_SEARCH_ROUTE = '/api/v4/properties/groups/access_control/attributes/search';

// Body of a listing search request; a filter left at "All" is omitted.
type ListingSearchBody = {term?: string; source?: string; resource_type?: string};

const LISTING_SOURCE_VALUES: Partial<Record<ListingSourceFilter, string>> = {
    'Managed here': 'managed',
    'AD/LDAP': 'ldap',
    SAML: 'saml',
    'OpenID Connect': 'openid',
    Plugin: 'plugin',
};

const LISTING_RESOURCE_TYPE_VALUES: Partial<Record<ListingResourceTypeFilter, string>> = {
    Users: 'user',
    Channels: 'channel',
    Posts: 'post',
};

// The switch is a visually hidden checkbox under its <label>, which takes the
// pointer, so the click goes to the label.
async function clickToggle(toggle: Locator) {
    const id = await toggle.getAttribute('id');
    if (!id) {
        throw new Error('clickToggle: the switch has no id, so its label cannot be found');
    }
    await toggle.page().locator(`label[for="${id}"]`).click();
}

async function setToggle(toggle: Locator, on: boolean) {
    if ((await toggle.isChecked()) !== on) {
        await clickToggle(toggle);
    }
    await expect(toggle).toBeChecked({checked: on});
}

/**
 * The channel settings themselves — required, display locations, change policy.
 * Two pages host them, each with its own chrome around this body.
 */
function isPropertyWrite(request: Request): boolean {
    return !['GET', 'HEAD', 'OPTIONS'].includes(request.method()) && request.url().includes('/api/v4/properties/');
}

class ChannelResourceSettings {
    readonly container: Locator;

    constructor(container: Locator) {
        this.container = container;
    }

    get requiredToggle() {
        return this.container.getByTestId('channelsResourceRequired-button');
    }

    get changePolicyButton() {
        return this.container.getByTestId('channelsResourceChangePolicyButton');
    }

    location(location: ChannelDisplayLocation) {
        return this.container.getByTestId(`channelsResourceLocation-${location}`);
    }

    /**
     * The missing-values banner. Not shown at all while every
     * active channel already has a value for this attribute.
     */
    get missingValuesBanner() {
        return this.container.getByTestId('channelsMissingValuesBanner');
    }

    get notifyChannelAdminsButton() {
        return this.missingValuesBanner.getByRole('button', {name: 'Notify all channel admins'});
    }

    get viewChannelListButton() {
        return this.missingValuesBanner.getByRole('button', {name: 'View channel list'});
    }

    /**
     * Clicks Required. Blocked while any active channel lacks a
     * value: the toggle stays off and the missing-values banner is what
     * explains why. Callers that expect the block should assert on
     * `missingValuesBanner`/`requiredToggle` themselves rather than calling
     * this — `setRequired(true)` is for the happy path only.
     */
    async setRequired(required: boolean) {
        await setToggle(this.requiredToggle, required);
    }

    /**
     * Clicks Required once without asserting the outcome, for tests that expect
     * the click to be refused or that flip it back and forth before saving.
     */
    async clickRequired() {
        await clickToggle(this.requiredToggle);
    }

    /**
     * Opens the "Channels without a value" modal via the banner's secondary
     * button. Present in both create and edit mode.
     */
    async openChannelsWithoutValueModal(): Promise<ChannelsWithoutValueModal> {
        await this.viewChannelListButton.click();
        const modal = new ChannelsWithoutValueModal(this.container.page().getByTestId('channelsWithoutValueModal'));
        await modal.toBeVisible();
        return modal;
    }

    /**
     * Opens the "Notify all channel admins?" confirmation via the banner's
     * primary button. Only present in edit mode (the linked field has no ID
     * yet in create mode, so there is nothing to notify admins about).
     */
    async openNotifyChannelAdminsModal(): Promise<NotifyChannelAdminsModal> {
        await this.notifyChannelAdminsButton.click();
        const modal = new NotifyChannelAdminsModal(this.container.page().getByTestId('notifyChannelAdminsModal'));
        await modal.toBeVisible();
        return modal;
    }

    /**
     * @param policy the menu label, e.g. 'Cannot be changed once set'
     */
    async setChangePolicy(policy: string) {
        await this.changePolicyButton.click();
        await menuRadioItem(this.container.page(), policy).click();
    }

    async setDisplayLocations(locations: ChannelDisplayLocation[]) {
        for (const location of locations) {
            await this.location(location).check();
        }
    }
}

/**
 * The Channels row of the Classification page's "Applies to" card.
 */
export class AppliesToChannels extends ChannelResourceSettings {
    get addResourceButton() {
        return this.container.getByTestId('appliesToAddResource');
    }

    get row() {
        return this.container.getByTestId('channelsResourceRow');
    }

    get summary() {
        return this.container.getByTestId('channelsResourceRowSummary');
    }

    async addResource() {
        await this.addResourceButton.click();
        await this.container.page().getByTestId('appliesToAddResource-channel').click();
        await expect(this.row).toBeVisible();
    }

    async removeResource() {
        await this.container.getByTestId('channelsResourceRowRemove').click();
    }
}

/**
 * The Channels row of the New attribute page's "Applies to" card, which offers
 * one row per resource type and starts collapsed.
 */
export class AttributeAppliesToChannels extends ChannelResourceSettings {
    get row() {
        return this.container.getByTestId('attributeAppliesToRow-channel');
    }

    get summary() {
        return this.container.getByTestId('attributeAppliesToRow-channel-summary');
    }

    async addResource() {
        await this.container.getByTestId('attributeAppliesToAddResourceButtonHeader').click();
        await this.container.page().getByRole('menuitem', {name: 'Channels', exact: true}).click();
        await expect(this.row).toBeVisible();

        // The settings live behind the row's own disclosure, so everything below
        // needs it open first.
        await this.row.getByTestId('attributeAppliesToRow-channel-toggle').click();
        await expect(this.container.getByTestId('channelsResourceSettings')).toBeVisible();
    }

    /**
     * Opens the disclosure for a Channels resource that already exists (e.g.
     * seeded via the API before navigating here), as opposed to `addResource()`,
     * which drives the "Add resource" menu for a brand-new one. The row always
     * starts collapsed on mount, regardless of whether the resource is new.
     */
    async expand() {
        await this.row.getByTestId('attributeAppliesToRow-channel-toggle').click();
        await expect(this.container.getByTestId('channelsResourceSettings')).toBeVisible();
    }

    async removeResource() {
        await this.row.getByTestId('attributeAppliesToRow-channel-remove').click();
    }
}

/**
 * The Global Attributes pages: the attribute list and the New attribute form.
 */
export default class GlobalAttributes {
    readonly container: Locator;
    readonly appliesToChannels: AppliesToChannels;
    readonly attributeAppliesToChannels: AttributeAppliesToChannels;
    readonly graph: GlobalAttributeGraph;
    readonly externalSource: GlobalAttributeExternalSource;

    constructor(container: Locator) {
        this.container = container;
        this.graph = new GlobalAttributeGraph(container);
        this.externalSource = new GlobalAttributeExternalSource(container);
        this.appliesToChannels = new AppliesToChannels(container);
        this.attributeAppliesToChannels = new AttributeAppliesToChannels(container);
    }

    private get page() {
        return this.container.page();
    }

    get newAttributeButton() {
        return this.page.getByTestId('newAttributeButton');
    }

    /**
     * Opens the listing without waiting for any of its content.
     */
    async goto() {
        await this.page.goto(GLOBAL_ATTRIBUTES_PATH);
    }

    /**
     * Opens the listing and starts a new attribute from its "New attribute" button.
     */
    async openNewAttributeForm() {
        await this.goto();
        await this.newAttributeButton.click();
    }

    /**
     * Opens the edit page of an existing attribute by URL.
     */
    async gotoEdit(fieldId: string) {
        await this.page.goto(`${ATTRIBUTE_DETAILS_PATH}/${fieldId}`);
    }

    /**
     * Listing Edit: opens the row's More-actions menu and picks Edit.
     */
    async editFromListing(fieldId: string) {
        await this.openRowActions(fieldId);
        await this.page.locator(`#global-attribute-actions-${fieldId}-edit`).click();
    }

    editHeading(displayName: string) {
        return this.page.getByRole('heading', {name: `Edit ${displayName} Attribute`});
    }

    get uniqueNameValue() {
        return this.page.getByTestId('attributeUniqueNameValue');
    }

    get uniqueNameError() {
        return this.page.getByTestId('attributeUniqueNameError');
    }

    /** The Edit / Done link next to the Unique name. */
    get nameEditLink() {
        return this.page.getByTestId('attributeNameEditLink');
    }

    get nameInput() {
        return this.page.getByTestId('attributeNameInput');
    }

    // Options editor (Select, Multiselect, Ranked)
    get optionsEditor() {
        return this.page.getByTestId('attributeOptionsValues');
    }

    get optionChipLabels() {
        return this.page.getByTestId('attributeOptionsValues__chipLabel');
    }

    get rankOptionsInput() {
        return this.page.getByTestId('attributeOptionsRankValues__addInput');
    }

    get rankChipLabels() {
        return this.page.getByTestId('attributeOptionsRankValues__chipLabel');
    }

    optionChipButton(index: number) {
        return this.page.getByTestId(`attribute-option-chip-${index}`);
    }

    get optionLabelInput() {
        return this.page.getByRole('textbox', {name: 'Option label'});
    }

    get uniqueValuesError() {
        return this.page.getByRole('alert').filter({hasText: 'Values must be unique.'});
    }

    get optionsRequiredError() {
        return this.page.getByTestId('attributeOptionsRequiredError');
    }

    get optionsRequiredText() {
        return this.page.getByText('At least one option is required');
    }

    get optionsNeedUsersError() {
        return this.page.getByTestId('attributeOptionsNeedUsersError');
    }

    get optionsHelp() {
        return this.page.getByTestId('attributeOptionsHelp');
    }

    get optionsSyncedHelp() {
        return this.page.getByTestId('attributeOptionsSyncedHelp');
    }

    /** Text anywhere on the page, for a value the form has just rendered or dropped. */
    pageText(text: string) {
        return this.page.getByText(text);
    }

    /**
     * Moves an option chip to a position through its popover's Rank submenu.
     * The submenu opens on hover and closes as soon as the pointer leaves the
     * "Rank" trigger, so the item is chosen with the keyboard.
     */
    async moveRankOption(label: string, position: number) {
        await this.rankChipLabels.filter({hasText: label}).click();
        await this.page.getByText('Rank', {exact: true}).hover();
        const option = this.page.getByRole('menuitemradio', {name: String(position)});
        await option.waitFor();
        await option.focus();
        await this.page.keyboard.press('Enter');
    }

    // Type menu
    typeOption(name: string) {
        return menuRadioItem(this.page, name);
    }

    get typeOptions() {
        return this.page.getByRole('menuitemradio');
    }

    get alert() {
        return this.page.getByRole('alert');
    }

    get dialog() {
        return this.page.getByRole('dialog');
    }

    get removeAndSaveButton() {
        return this.page.getByRole('button', {name: 'Remove and save', exact: true});
    }

    get dialogCancelButton() {
        return this.page.getByRole('button', {name: 'Cancel', exact: true});
    }

    // Applies to card
    get appliesToEmptyState() {
        return this.page.getByTestId('attributeAppliesToEmptyState');
    }

    get addResourceHeaderButton() {
        return this.page.getByTestId('attributeAppliesToAddResourceButtonHeader');
    }

    get addResourceInlineButton() {
        return this.page.getByTestId('attributeAppliesToAddResourceButtonInline');
    }

    get resourceMenuItems() {
        return this.page.getByRole('menuitem');
    }

    resourceMenuItem(label: AppliesToResourceLabel) {
        return this.page.getByRole('menuitem', {name: label});
    }

    appliesToRow(type: AppliesToResource) {
        return this.page.getByTestId(`attributeAppliesToRow-${type}`);
    }

    appliesToRowToggle(type: AppliesToResource) {
        return this.page.getByTestId(`attributeAppliesToRow-${type}-toggle`);
    }

    appliesToRowRemoveButton(type: AppliesToResource) {
        return this.page.getByTestId(`attributeAppliesToRow-${type}-remove`);
    }

    get appliesToUserBody() {
        return this.page.getByTestId('attributeAppliesToRow-user-body');
    }

    get userManagedBy() {
        return this.page.getByTestId('attributeAppliesToUserManagedBy');
    }

    /** The glyph of the Managed by indicator, first path of its icon. */
    get userManagedByIcon() {
        return this.userManagedBy.locator('svg path').first();
    }

    get userManagedByValue() {
        return this.userManagedBy.locator('.AttributeSelect__value');
    }

    get userManagedByChevron() {
        return this.userManagedBy.locator('.icon-chevron-down');
    }

    get notEditableNotice() {
        return this.page.getByText('Not editable in Mattermost.');
    }

    get userBodyNotEditableNotice() {
        return this.appliesToUserBody.getByText('Not editable in Mattermost.');
    }

    userProfileDisplay(value: string) {
        return this.page.getByTestId(`attributeAppliesToUserProfileDisplay-${value}`);
    }

    userWhoCanSet(value: string) {
        return this.page.getByTestId(`attributeAppliesToUserWhoCanSet-${value}`);
    }

    /**
     * Adds a resource row through the header's "Add resource" picker.
     */
    async addResource(label: AppliesToResourceLabel) {
        await this.addResourceHeaderButton.click();
        await this.resourceMenuItem(label).click();
    }

    /** Opens a Users row's disclosure, which holds its Profile display / Who can set settings. */
    async expandUsersRow() {
        await this.appliesToRowToggle('user').click();
    }

    /** Removes an applies-to row that is already open to its remove button. */
    async removeResourceRow(type: AppliesToResource) {
        await this.appliesToRowToggle(type).click();
        await this.appliesToRowRemoveButton(type).click();
    }

    // Listing rows
    /** The listing's Attribute cell whose text contains `text`. */
    attributeName(text: string) {
        return this.page.getByTestId('global-attribute-name').filter({hasText: text});
    }

    nameCell(label: string) {
        return this.rowByLabel(label).getByTestId('global-attribute-name');
    }

    typeCell(label: string) {
        return this.rowByLabel(label).getByTestId('global-attribute-type');
    }

    optionsCell(label: string) {
        return this.rowByLabel(label).getByTestId('global-attribute-options');
    }

    sourceCell(label: string) {
        return this.rowByLabel(label).getByTestId('global-attribute-source');
    }

    get displayNameInput() {
        return this.container.getByTestId('attributeDisplayNameInput');
    }

    get typeMenuButton() {
        return this.container.getByTestId('attributeTypeMenuButton');
    }

    get optionsInput() {
        return this.container.getByTestId('attributeOptionsValues__addInput');
    }

    get saveButton() {
        return saveSettingButton(this.container);
    }

    get saveError() {
        return this.container.getByTestId('attributeSaveError');
    }

    optionChip(name: string) {
        return this.container.getByTestId('attributeOptionsValues__chip').filter({
            has: this.container.page().getByTestId('attributeOptionsValues__chipLabel').getByText(name, {exact: true}),
        });
    }

    /**
     * Clicks an option's remove button. A saved option of an attribute applied to
     * channels is removed only once the server says no channel uses it, so assert
     * the outcome rather than assuming the chip is gone.
     */
    async removeOption(name: string) {
        await this.optionChip(name).getByRole('button', {name: 'Remove option'}).click();
    }

    async gotoListing() {
        await this.container.page().goto(GLOBAL_ATTRIBUTES_PATH);
        await expect(this.container.page().getByTestId(LISTING_TEST_IDS.search)).toBeVisible();
    }

    get searchInput() {
        return this.container.page().getByTestId(LISTING_TEST_IDS.search);
    }

    get sourceFilter() {
        return this.container.page().getByTestId(LISTING_TEST_IDS.sourceFilter);
    }

    get resourceTypeFilter() {
        return this.container.page().getByTestId(LISTING_TEST_IDS.resourceTypeFilter);
    }

    get clearFiltersButton() {
        return this.container.page().getByTestId(LISTING_TEST_IDS.clearFilters);
    }

    get emptyState() {
        return this.container.page().getByTestId(LISTING_TEST_IDS.empty);
    }

    get emptySearchState() {
        return this.container.page().getByTestId(LISTING_TEST_IDS.emptySearch);
    }

    /**
     * Every listing row currently rendered.
     */
    get rows() {
        const page = this.container.page();
        return page.locator('tr').filter({has: page.getByTestId('global-attribute-name')});
    }

    /**
     * The row whose Attribute cell shows `label` (the display name, or the
     * internal name when the field has none).
     */
    rowByLabel(label: string) {
        const page = this.container.page();
        return page.locator('tr').filter({
            has: page.getByTestId('global-attribute-name').filter({hasText: label}),
        });
    }

    /**
     * Runs `action`, then waits until the listing shows the answer to the request
     * `matches` accepts: the term is debounced client-side, and the page's first
     * listing request can still be in flight when `action` starts.
     */
    private async waitForListing(matches: (search: ListingSearchBody) => boolean, action: () => Promise<void>) {
        const isMatch = (response: Response) =>
            response.url().includes(LISTING_SEARCH_ROUTE) &&
            response.ok() &&
            matches(response.request().postDataJSON() ?? {});
        const [response] = await Promise.all([this.container.page().waitForResponse(isMatch), action()]);
        const {rows} = (await response.json()) as {rows: unknown[]};
        await expect(this.rows).toHaveCount(rows.length);
    }

    async search(term: string) {
        await this.waitForListing(
            (search) => search.term === (term.trim() || undefined),
            () => this.searchInput.fill(term),
        );
    }

    async clearSearch() {
        await this.waitForListing(
            (search) => search.term === undefined,
            () => this.searchInput.clear(),
        );
    }

    async selectSourceFilter(source: ListingSourceFilter) {
        await this.waitForListing(
            (search) => search.source === LISTING_SOURCE_VALUES[source],
            async () => {
                await this.sourceFilter.click();
                await menuRadioItem(this.container.page(), source).click();
            },
        );
    }

    async selectResourceTypeFilter(resourceType: ListingResourceTypeFilter) {
        await this.waitForListing(
            (search) => search.resource_type === LISTING_RESOURCE_TYPE_VALUES[resourceType],
            async () => {
                await this.resourceTypeFilter.click();
                await menuRadioItem(this.container.page(), resourceType).click();
            },
        );
    }

    async clearFilters() {
        await this.waitForListing(
            (search) => !search.term && !search.source && !search.resource_type,
            () => this.clearFiltersButton.click(),
        );
    }

    async gotoNewAttribute() {
        await this.container.page().goto(ATTRIBUTE_DETAILS_PATH);
        await expect(this.displayNameInput).toBeVisible();
    }

    /**
     * Create page seeded from an existing template (`?from=`). Waits for the
     * form to finish loading the source — the page shows a spinner until then.
     */
    async gotoCreateFrom(fromFieldId: string) {
        const params = new URLSearchParams({from: fromFieldId});
        await this.container.page().goto(`${ATTRIBUTE_DETAILS_PATH}?${params.toString()}`);
        await expect(this.displayNameInput).toBeVisible();
    }

    /**
     * Opens the listing row's More-actions menu for `fieldId`.
     */
    async openRowActions(fieldId: string) {
        await this.container.page().getByTestId(`global-attribute-actions-${fieldId}`).click();
    }

    /**
     * Listing Duplicate → create prefilled from the source template (`?from=`).
     */
    async duplicateFromListing(fieldId: string) {
        await this.openRowActions(fieldId);
        await this.container.page().locator(`#global-attribute-actions-${fieldId}-duplicate`).click();
        await expect(this.container.page()).toHaveURL(new RegExp(`attribute_details\\?from=${fieldId}`));
        await expect(this.displayNameInput).toBeVisible();
    }

    get optionChips() {
        return this.container.getByTestId('attributeOptionsValues__chip');
    }

    get appliesToUserRow() {
        return this.container.getByTestId('attributeAppliesToRow-user');
    }

    get appliesToChannelRow() {
        return this.container.getByTestId('attributeAppliesToRow-channel');
    }

    /**
     * Classification's own attribute page. Its definition is read-only; only the
     * Applies to card can be edited here.
     */
    async gotoClassificationAttribute() {
        await this.container.page().goto(CLASSIFICATION_ATTRIBUTE_PATH);
        await expect(this.container.getByTestId('classificationAttributeName')).toBeVisible();
    }

    get classificationLevels() {
        return this.container.getByTestId('classificationAttributeLevels');
    }

    get classificationMarkingsLink() {
        return this.container.getByTestId('classificationAttributeMarkingsLink');
    }

    /**
     * Saves without waiting for a redirect: the classification page stays put, unlike
     * the New attribute form which returns to the list.
     *
     * Waits for the property writes the click starts to finish. Save is disabled while they
     * are in flight too, so the disabled state alone passes before the server has applied
     * the change that the assertions after this read straight from the API.
     */
    async saveInPlace() {
        await expect(this.saveButton).toBeEnabled();

        const page = this.container.page();
        const pending = new Set<Request>();
        let sent = 0;
        let lastActivity = Date.now();
        const onRequest = (request: Request) => {
            if (isPropertyWrite(request)) {
                pending.add(request);
                sent++;
                lastActivity = Date.now();
            }
        };
        const onDone = (request: Request) => {
            if (pending.delete(request)) {
                lastActivity = Date.now();
            }
        };
        page.on('request', onRequest);
        page.on('requestfinished', onDone);
        page.on('requestfailed', onDone);

        try {
            await this.saveButton.click();

            // Quiet for a moment, so a write chained after another is not missed.
            await expect.poll(() => sent > 0 && pending.size === 0 && Date.now() - lastActivity > 150).toBe(true);
            await expect(this.saveButton).toBeDisabled();
        } finally {
            page.off('request', onRequest);
            page.off('requestfinished', onDone);
            page.off('requestfailed', onDone);
        }
    }

    async setDisplayName(displayName: string) {
        await this.displayNameInput.fill(displayName);
    }

    /**
     * @param type the menu label, e.g. 'Select'. Matched exactly, because
     * 'Select' is also a substring of 'Multiselect'.
     */
    async selectType(type: string) {
        await this.typeMenuButton.click();
        await menuRadioItem(this.container.page(), type).click();
    }

    async addOptions(options: string[]) {
        for (const option of options) {
            await this.optionsInput.fill(option);
            await this.optionsInput.press('Enter');
        }
    }

    async save() {
        await this.saveButton.click();
        await expect(this.container.page()).toHaveURL(/manage_attributes$/);
    }
}
