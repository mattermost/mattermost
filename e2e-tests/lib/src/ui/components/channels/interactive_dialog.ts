// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

import DateTimePicker from '../date_time_picker';

import InteractiveDialogField from './interactive_dialog_field';

/**
 * The interactive dialog (apps form) modal, `#appsModal` (`webapp/channels/src/components/apps_form`). Only the top
 * dialog of a stack carries the `appsModal*` ids, so `top` matches the visible one when dialogs are stacked.
 * Locators that live outside the modal (react-select menus, the date picker, the backdrops)
 * are portaled to the body and are found through the page.
 */
export default class InteractiveDialog {
    readonly page: Page;
    readonly container: Locator;

    /** The whole dialog as one field, for the controls found by name or value rather than by label. */
    readonly form: InteractiveDialogField;

    // Header
    readonly header;
    readonly title;
    readonly icon;
    readonly closeButton;
    readonly introduction;
    readonly introductionTableWrapper;

    // Body and footer
    readonly body;
    readonly footer;
    readonly formGroups;
    readonly bodyFormGroups;
    readonly submitButton;
    readonly cancelButton;
    readonly fileUploads;
    readonly comboboxes;
    readonly singleValues;
    readonly invalidInputs;

    // Stacked dialogs
    readonly modals;
    readonly anyDialog;
    readonly anyTitle;
    readonly backdrops;
    readonly dialogBox;

    // Portaled select menu, date picker and time menu
    readonly selectMenu;
    readonly selectOptions;
    readonly focusedSelectOption;
    readonly dateTimePicker: DateTimePicker;

    // Grid
    readonly grid;
    readonly gridTable;
    readonly gridSectionTitle;
    readonly gridHeaders;
    readonly gridRows;
    readonly gridScroll;
    readonly gridCaption;
    readonly gridCellLabels;

    constructor(page: Page, container?: Locator) {
        this.page = page;
        this.container = container ?? page.locator('#appsModal');
        this.form = new InteractiveDialogField(this.container);

        this.header = this.container.locator('.modal-header');
        this.title = this.container.locator('#appsModalLabel');
        this.icon = this.container.locator('#appsModalIconUrl');
        this.closeButton = this.header.getByRole('button', {name: 'Close'}).first();
        this.introduction = this.container.locator('.AppsFormHeader');
        this.introductionTableWrapper = this.introduction.locator('.table-responsive');

        this.body = this.container.locator('.modal-body');
        this.footer = this.container.locator('.modal-footer');
        this.formGroups = this.body.locator('> .form-group');
        this.bodyFormGroups = this.body.locator('.form-group');
        this.submitButton = this.container.locator('#appsModalSubmit');
        this.cancelButton = this.container.locator('#appsModalCancel');
        this.fileUploads = this.container.locator('.apps-form-file-upload');
        this.comboboxes = this.container.getByRole('combobox');
        this.singleValues = this.container.locator('.react-select__single-value');
        this.invalidInputs = this.container.locator('input:invalid');

        this.modals = page.locator('.apps-form-modal');
        this.anyDialog = page.locator('[id="appsModal"]');
        this.anyTitle = page.locator('[id="appsModalLabel"]');
        this.backdrops = page.locator('.modal-backdrop');
        this.dialogBox = page.locator('.modal-dialog.apps-form-modal-dialog');

        this.selectMenu = page.locator('.react-select__menu');
        this.selectOptions = page.locator('.react-select__option');
        this.focusedSelectOption = page.locator('.react-select__option--is-focused');
        this.dateTimePicker = new DateTimePicker(page, this.container);

        this.grid = this.container.locator('.apps-form-grid');
        this.gridTable = this.grid.locator('table');
        this.gridSectionTitle = this.container.locator('.apps-form-collapsible-section__title');
        this.gridHeaders = this.gridTable.locator('thead th');
        this.gridRows = this.grid.locator('tbody tr');
        this.gridScroll = this.container.locator('.apps-form-grid__scroll');
        this.gridCaption = this.gridTable.locator('caption');
        this.gridCellLabels = this.grid.locator('tbody .form-group > label');
    }

    /** The visible dialog when several are stacked (hidden parents drop the `appsModal` ids). */
    get top() {
        return new InteractiveDialog(this.page, this.page.locator('[id="appsModal"]:visible'));
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    async toBeClosed() {
        await expect(this.container).toHaveCount(0);
    }

    // Actions

    async submit() {
        await this.submitButton.click();
    }

    async cancel() {
        await this.cancelButton.click();
    }

    /** Closes the dialog through its header close button and waits for it to go away. */
    async close() {
        await this.closeButton.click();
        await expect(this.container).not.toBeVisible();
    }

    /** Sends a key to the focused element (e.g. the open select). */
    async pressKey(key: string) {
        await this.page.keyboard.press(key);
    }

    /** Types text into the focused element. */
    async typeText(text: string) {
        await this.page.keyboard.type(text);
    }

    introductionText(text: string) {
        return this.introduction.getByText(text);
    }

    // Fields

    fieldAt(index: number) {
        return new InteractiveDialogField(this.formGroups.nth(index));
    }

    /** The `.form-group` whose text contains the given label. */
    field(labelText: string) {
        return new InteractiveDialogField(this.container.locator('.form-group').filter({hasText: labelText}));
    }

    /** A field found by the `data-testid` of its element (checkbox group and matrix, radio, bool). */
    fieldByTestId(testId: string) {
        return new InteractiveDialogField(this.container.getByTestId(testId));
    }

    fieldHelpTextByTestId(testId: string) {
        return this.container.getByTestId(`${testId}help-text`);
    }

    fileUploadAt(index: number) {
        return new InteractiveDialogField(this.fileUploads.nth(index));
    }

    /** The `.checkbox` wrapper that contains the native input with this name. */
    checkboxContaining(name: string) {
        return this.container.locator('.checkbox').filter({has: this.page.locator(`#${name}`)});
    }

    fileInput(name: string) {
        return this.container.locator(`input#${name}`);
    }

    inputWithPlaceholder(placeholder: string) {
        return this.container.getByPlaceholder(placeholder);
    }

    radioByName(name: string) {
        return this.container.getByRole('radio', {name});
    }

    checkboxByName(name: string) {
        return this.container.getByRole('checkbox', {name});
    }

    combobox(index: number) {
        return this.comboboxes.nth(index);
    }

    /** A submit button rendered for one option of a `submit_buttons` select. */
    submitOptionButton(value: string) {
        return this.container.locator(`#appsModalSubmit${value}`);
    }

    // Body content

    /** A label in the body, e.g. to verify which step of a multi-step form is shown. */
    bodyLabel(text: string | RegExp) {
        return this.body.locator('label', {hasText: text});
    }

    bodyText(text: string, options?: {exact?: boolean}) {
        return this.body.getByText(text, options);
    }

    bodyButton(name: string) {
        return this.body.getByRole('button', {name});
    }

    text(text: string | RegExp, options?: {exact?: boolean}) {
        return this.container.getByText(text, options);
    }

    cell(name: string) {
        return this.body.getByRole('cell', {name});
    }

    /** Text anywhere on the page, to verify content of another dialog of the stack is gone. */
    anyText(text: string) {
        return this.page.getByText(text);
    }

    footerButton(name: string) {
        return this.footer.getByRole('button', {name});
    }

    button(name: string) {
        return this.container.getByRole('button', {name});
    }

    labelWithText(text: string) {
        return this.container.locator('label', {hasText: text});
    }

    // Stacked dialogs

    /** Title element (`#appsModalLabel`) of the dialog that has this title. */
    titleWithText(text: string) {
        return this.page.locator('[id="appsModalLabel"]').filter({hasText: text});
    }

    /** The `.modal-title` of any mounted dialog, hidden or not. */
    modalTitle(text: string) {
        return this.page.locator('.apps-form-modal .modal-title').filter({hasText: text});
    }

    submitButtonOfModalTitled(title: string) {
        return this.modals.filter({has: this.titleWithText(title)}).locator('#appsModalSubmit');
    }

    async visibleBackdropCount() {
        return this.backdrops.evaluateAll((els) => els.filter((el) => getComputedStyle(el).display !== 'none').length);
    }

    /** True when nothing makes the page itself wider than the window. */
    async hasNoHorizontalPageOverflow() {
        return this.page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth);
    }

    // Action buttons (`action_button` elements and grid button cells)

    actionButtonRow(text: string) {
        return this.container.locator('.apps-form-action-button').filter({hasText: text});
    }

    /** The button of the action button row whose text contains this. */
    actionButtonOfRow(text: string) {
        return this.actionButtonRow(text).getByRole('button');
    }

    actionButtonDescription(text: string) {
        return this.actionButtonRow(text).locator('.apps-form-action-button__description');
    }

    // Selects (the options are portaled)

    selectOptionWithText(text: string | RegExp) {
        return this.selectOptions.filter({hasText: text});
    }

    /** The option whose text is exactly this (matched on the text node inside the option). */
    selectOptionExactText(text: string) {
        return this.selectOptions.getByText(text, {exact: true});
    }

    selectOptionByName(name: string, exact = false) {
        return this.page.getByRole('option', {name, exact});
    }

    async openSelectOfField(labelText: string) {
        await this.field(labelText).selectInput.click();
    }

    /** Opens the select of the field with this label and picks an option from the portaled menu. */
    async pickSelectOption(labelText: string, optionText: string) {
        await this.openSelectOfField(labelText);
        await this.selectOptionByName(optionText, true).click();
    }

    // Date and time

    /**
     * Opens the date picker of a date or datetime field.
     * @param labelText label of the field
     * @param inDateTimePart open the date part of a datetime field rather than a plain date field
     */
    async openDatePicker(labelText: string, inDateTimePart = false) {
        const field = this.field(labelText);
        await (inDateTimePart ? field.dateTimePicker.dateInput : field.dateInput).click();
        await expect(this.dateTimePicker.datePicker).toBeVisible();
    }

    async openTimeMenu(labelText: string) {
        await this.field(labelText).dateTimePicker.openTimeMenu();
    }

    // Grid

    gridRow(index: number) {
        return this.gridRows.nth(index);
    }

    gridRowCells(index: number) {
        return this.gridRow(index).locator('th, td');
    }

    gridRowHeader(index: number) {
        return this.gridRow(index).locator('th[scope="row"]');
    }

    gridRowHeaderInput(index: number) {
        return this.gridRowHeader(index).locator('input');
    }

    gridRowHeaderScreenReaderText(index: number) {
        return this.gridRowHeader(index).locator('.sr-only');
    }

    /** The input of a data cell (not the row header) of a grid row. */
    gridCellInput(rowIndex: number, cellIndex = 0) {
        return this.gridRow(rowIndex).locator('td input').nth(cellIndex);
    }

    gridFirstDataCell(rowIndex: number) {
        return this.gridRow(rowIndex).locator('td').first();
    }

    gridRowButton(rowIndex: number) {
        return this.gridRow(rowIndex).locator('td').last().getByRole('button');
    }

    gridRowText(rowIndex: number, text: string) {
        return this.gridRow(rowIndex).getByText(text);
    }
}
