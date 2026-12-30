// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';

/**
 * The attribute chips under one post, found in a container that holds the post (the post
 * itself, or a column that holds only it).
 */
export class PostAttributeChips {
    readonly container: Locator;

    constructor(container: Locator) {
        this.container = container;
    }

    get chips() {
        return this.container.getByTestId('post-attributes-chips');
    }

    get optionChip() {
        return this.chips.getByTestId('select-property');
    }

    get textChip() {
        return this.chips.getByTestId('text-property');
    }

    get userChip() {
        return this.chips.getByTestId('user-property');
    }

    get multiuserChip() {
        return this.chips.getByTestId('multiuser-property');
    }

    /** The second avatar of a multiuser chip, whose ring takes the theme's background. */
    avatarRing(index: number) {
        return this.chips.locator('.PostAttributeChip__avatars .Avatar').nth(index);
    }
}

/**
 * The parts of one attribute chip, in the composer or under a post.
 */
export class PostAttributeChip {
    readonly container: Locator;

    constructor(container: Locator) {
        this.container = container;
    }

    get images() {
        return this.container.locator('img');
    }

    get usersMore() {
        return this.container.locator('.PostAttributeChip__usersMore');
    }

    get userName() {
        return this.container.locator('.PostAttributeChip__userName');
    }

    /** The chip's own box, inside the element that carries its test id. */
    get inner() {
        return this.container.locator('.PostAttributeChip');
    }

    avatarRing(index: number) {
        return this.container.locator('.PostAttributeChip__avatars .Avatar').nth(index);
    }
}

/**
 * The attribute chips a composer has staged, and the picker that stages them. Scoped to one
 * composer (centre, thread sidebar or the edit box): several can be on screen at once and carry
 * the same test ids. Locators are keyed by the machine name of the field.
 */
export class PostAttributesComposer {
    readonly container: Locator;

    constructor(container: Locator) {
        this.container = container;
    }

    private get page() {
        return this.container.page();
    }

    /** The row that holds every staged chip and the inline add control. */
    get chips() {
        return this.container.getByTestId('post-attributes-composer');
    }

    /** Every staged chip, in the order they were picked. */
    get stagedChips() {
        return this.chips.locator('[data-testid^="post-attribute-chip-"]');
    }

    chip(name: string) {
        return this.container.getByTestId(`post-attribute-chip-${name}`);
    }

    /** The text input inside a staged chip (text, user and multiuser fields). */
    chipInput(name: string) {
        return this.chip(name).locator('input');
    }

    rest(name: string) {
        return this.container.getByTestId(`post-attribute-rest-${name}`);
    }

    trigger(name: string) {
        return this.container.getByTestId(`post-attribute-trigger-${name}`);
    }

    input(name: string) {
        return this.container.getByTestId(`post-attribute-input-${name}`);
    }

    remove(name: string) {
        return this.container.getByTestId(`post-attribute-remove-${name}`);
    }

    /** The remove button inside a staged chip, as opposed to one elsewhere in the composer. */
    chipRemove(name: string) {
        return this.chip(name).getByTestId(`post-attribute-remove-${name}`);
    }

    /** The value shown by a staged text chip at rest. */
    restTextChip(name: string) {
        return this.rest(name).getByTestId('text-property');
    }

    /** The value shown by a staged select, rank or multiselect chip. */
    triggerOptionChip(name: string) {
        return this.trigger(name).getByTestId('select-property');
    }

    /** The value shown by a staged user chip at rest. */
    restUserChip(name: string) {
        return this.rest(name).getByTestId('user-property');
    }

    /** The staged multiuser chip's value element. */
    multiuserChip(name: string) {
        return this.chip(name).getByTestId('multiuser-property');
    }

    /**
     * The picker's trigger. In the action row it is invisible, over the composer's + button,
     * so it is only there or not: the `Add attributes` row in the + menu is what a person
     * uses. The `+ Add` control that follows the chips shares this test id.
     */
    get plus() {
        return this.container.getByTestId('post-attributes-composer-add');
    }

    /** The `+ Add` control that follows the staged chips. */
    get inlineAdd() {
        return this.container.getByTestId('post-attributes-add');
    }

    /** The `Add attributes` row of the composer's + menu, once that menu is open. */
    get addAttributesRow() {
        return this.page.getByRole('menuitem', {name: /^Add attributes/});
    }

    /** The "Add" button the composer renders but hides, so only its count matters. */
    get hiddenAddButton() {
        return this.container.getByRole('button', {name: 'Add', exact: true, includeHidden: true});
    }

    /** A staged user or multiuser chip's combobox, named by the field's name. */
    combobox(name: string) {
        return this.container.getByRole('combobox', {name});
    }

    /**
     * Opens the + menu if it is closed, and chooses `Add attributes`, which opens the
     * picker from the + button.
     */
    async openPicker() {
        const plus = this.container.getByTestId('agent-composer-menu-button');
        if ((await plus.getAttribute('aria-expanded')) !== 'true') {
            await plus.click();
        }
        await this.addAttributesRow.click();
    }

    /**
     * Stages a field by opening the picker from the + menu's `Add attributes` row and
     * choosing it from the picker. A select field's value menu opens by itself afterwards, and a
     * text or user field's control takes focus.
     */
    async stage(name: string) {
        await this.openPicker();
        await this.pickerItem(name).click();
    }

    /** The picker menu is portalled out of the composer, so it is found from the page. */
    pickerItem(name: string) {
        return this.page.getByTestId(`post-attribute-add-${name}`);
    }

    /** The test ids of the staged chips, in DOM order. */
    async stagedChipTestIds(): Promise<Array<string | null>> {
        return this.stagedChips.evaluateAll((chips) => chips.map((chip) => chip.getAttribute('data-testid')));
    }

    /** True when the inline add control sits after every staged chip. */
    async inlineAddFollowsEveryChip(): Promise<boolean> {
        return this.chips.evaluate((element) => {
            const add = element.querySelector('[data-testid="post-attributes-add"]');
            const chips = Array.from(element.querySelectorAll('[data-testid^="post-attribute-chip-"]'));
            return (
                Boolean(add) &&
                chips.every((chip) => chip.compareDocumentPosition(add!) & Node.DOCUMENT_POSITION_FOLLOWING)
            );
        });
    }

    // The send controls the staged attributes disable.
    get sendOptionsButton() {
        return this.container.locator('#button_send_post_options');
    }

    get sendOptionsBlocked() {
        return this.container.locator('.send_post_options_blocked');
    }

    get burnOnReadButton() {
        return this.container.locator('#burnOnReadButton');
    }

    get burnOnReadBlocked() {
        return this.container.getByTestId('burn-on-read-blocked');
    }
}

/**
 * The post attributes surfaces that are not tied to one composer or post: the picker's menus
 * and search, the value menus and the pickers' options, which are all portalled to the page.
 */
export default class PostAttributes {
    readonly page: Page;

    constructor(page: Page) {
        this.page = page;
    }

    composer(scope: Locator) {
        return new PostAttributesComposer(scope);
    }

    onPost(container: Locator) {
        return new PostAttributeChips(container);
    }

    chip(container: Locator) {
        return new PostAttributeChip(container);
    }

    pickerItem(name: string) {
        return this.page.getByTestId(`post-attribute-add-${name}`);
    }

    /** The inline add control of the edit modal, which is on the page rather than in a composer. */
    get modalInlineAdd() {
        return this.page.getByTestId('post-attributes-add');
    }

    get pickerSearch() {
        return this.page.getByTestId('post-attributes-composer-add-search');
    }

    get pickerNoResults() {
        return this.page.getByTestId('post-attributes-composer-add-no-results');
    }

    /** The menu popover that holds a picker or value menu, found by what it contains. */
    menuPaper() {
        return this.page.locator('.MuiPaper-root').filter({has: this.page.getByRole('menu')});
    }

    menuPaperWith(content: Locator) {
        return this.page.locator('.MuiPaper-root').filter({has: content});
    }

    get menu() {
        return this.page.getByRole('menu');
    }

    get menuItems() {
        return this.page.getByRole('menuitem');
    }

    /** The user multi-selector's dropdown. */
    get userMenu() {
        return this.page.locator('.UserMultiSelector__menu');
    }

    get userOptions() {
        return this.page.getByRole('option');
    }

    /** A person offered in a user or multiuser chip's dropdown. */
    userOption(username: string) {
        return this.page.getByRole('option', {name: new RegExp(username)});
    }

    /**
     * An option in the value menu a select, rank or multiselect chip has open. The role
     * differs by type: a multiselect's items are checkboxes and the others radios.
     */
    valueOption(name: string, {multi = false}: {multi?: boolean} = {}) {
        return this.page.getByRole(multi ? 'menuitemcheckbox' : 'menuitemradio', {name, exact: true});
    }

    async chooseOption(name: string, options: {multi?: boolean} = {}) {
        await this.valueOption(name, options).click();
    }

    /** The tooltip a chip or control opens, named by its text. */
    tooltip(name: string | RegExp) {
        return this.page.getByRole('tooltip', {name});
    }

    /** Closes the open picker or value menu. */
    async dismissMenu() {
        await this.page.keyboard.press('Escape');
    }

    /** A post whose sending failed: its "Retry" link. */
    retryLink(post: Locator) {
        return post.locator('a.post-retry');
    }

    /** A post that is still sending: its "Cancel" link. */
    cancelLink(post: Locator) {
        return post.locator('a.post-cancel');
    }

    /** The first image a post shows from an uploaded file. */
    fileImage(post: Locator) {
        return post.locator('img[src*="/api/v4/files/"]').first();
    }
}
