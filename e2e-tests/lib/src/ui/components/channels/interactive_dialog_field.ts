// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import DateTimePicker from '../date_time_picker';

/**
 * One field (`.form-group`, or the file upload block) of an interactive dialog (apps form): its label, help and
 * error texts and the controls of every element type the dialog can render (text, select, multiselect, boolean,
 * checkbox group and matrix, radio, date/datetime, file upload and preview).
 */
export default class InteractiveDialogField {
    readonly container: Locator;

    // Common parts
    readonly label;
    readonly controlLabel;
    readonly helpText;
    readonly errorText;

    // Select / multiselect (react-select)
    readonly selectInput;
    readonly singleValue;
    readonly multiValues;
    readonly selectPlaceholder;

    // Boolean, checkbox group, radio
    readonly checkbox;
    readonly checkboxInput;
    readonly checkboxText;
    readonly checkboxes;
    readonly rawCheckboxInputs;
    readonly choiceRows;
    readonly choiceLabels;
    readonly choiceText;
    readonly radios;
    readonly radioInputs;
    readonly checkedRadioInputs;
    readonly radioOptionLabels;
    readonly radioClearControl;

    // Checkbox matrix
    readonly matrixTable;
    readonly matrixBodyRows;
    readonly matrixHeaderCells;
    readonly matrixRowHeaders;

    // Date and datetime
    readonly dateInput;
    readonly dateValue;
    readonly dateTimeInput;
    readonly dateTimeRoot;
    readonly dateTimeDatePart;
    readonly dateTimeTimePart;
    readonly dateTimePicker: DateTimePicker;
    readonly manualTimeInput;

    // File upload and preview
    readonly filePreviews;
    readonly previewImages;
    readonly previewCanvases;
    readonly previewFileCard;

    constructor(container: Locator) {
        this.container = container;

        this.label = container.locator('label').first();
        this.controlLabel = container.locator('label.control-label');
        this.helpText = container.locator('.help-text');
        this.errorText = container.locator('div.error-text');

        this.selectInput = container.locator("[id^='MultiInput_']");
        this.singleValue = container.locator('.react-select__single-value');
        this.multiValues = container.locator('.react-select__multi-value');
        this.selectPlaceholder = container.locator('.react-select__placeholder');

        this.checkbox = container.locator('.checkbox');
        this.checkboxInput = this.checkbox.getByRole('checkbox');
        this.checkboxText = this.checkbox.locator('span');
        this.checkboxes = container.getByRole('checkbox');
        this.rawCheckboxInputs = container.locator('input[type="checkbox"]');
        this.choiceRows = container.locator('.checkbox');
        this.choiceLabels = container.locator('.checkbox label');
        this.choiceText = container.locator('.inline-choice-setting__text');
        this.radios = container.getByRole('radio');
        this.radioInputs = container.locator('input[type="radio"]');
        this.checkedRadioInputs = container.locator('input[type="radio"]:checked');
        this.radioOptionLabels = container.locator('.inline-choice-setting__options label');
        this.radioClearControl = container.locator('.radio-setting__clear');

        this.matrixTable = container.locator('table.checkbox-matrix');
        this.matrixBodyRows = this.matrixTable.locator('tbody tr');
        this.matrixHeaderCells = this.matrixTable.locator('thead th');
        this.matrixRowHeaders = this.matrixTable.locator('tbody th[scope="row"]');

        this.dateInput = container.locator('.date-time-input').first();
        this.dateValue = container.locator('.date-time-input__value');
        this.dateTimeInput = container.locator('.apps-form-datetime-input');
        this.dateTimeRoot = this.dateTimeInput.locator('.dateTime');
        this.dateTimeDatePart = this.dateTimeInput.locator('.dateTime__date');
        this.dateTimeTimePart = this.dateTimeInput.locator('.dateTime__time');
        this.dateTimePicker = new DateTimePicker(container.page(), container);
        this.manualTimeInput = container.locator('input#time_input');

        this.filePreviews = container.locator('.post-image__details');
        this.previewImages = container.locator('img');
        this.previewCanvases = container.locator('canvas');
        this.previewFileCard = container.locator('.post-image__column');
    }

    /** Text input of the element with this name (`#name`). */
    input(name: string) {
        return this.container.locator(`#${name}`);
    }

    /** Radio input with this value. */
    radioByValue(value: string) {
        return this.container.locator(`input[type="radio"][value="${value}"]`);
    }

    /** Checkbox or radio input of a matrix cell, by its aria-label ("<row>, <column>"). */
    matrixInput(ariaLabel: string) {
        return this.container.locator(`input[aria-label="${ariaLabel}"]`);
    }

    matrixRowCheckboxes(rowIndex: number) {
        return this.matrixBodyRows.nth(rowIndex).getByRole('checkbox');
    }

    matrixRowRadios(rowIndex: number) {
        return this.matrixBodyRows.nth(rowIndex).getByRole('radio');
    }

    matrixRowHeaderWithText(text: string) {
        return this.matrixRowHeaders.filter({hasText: text});
    }

    /** The label, label text and native checkbox of the nth choice of a checkbox group. */
    choiceParts(index: number) {
        const label = this.choiceLabels.nth(index);
        return {
            label,
            text: label.locator('.inline-choice-setting__text'),
            checkboxInput: label.locator('input[type="checkbox"]'),
        };
    }

    multiValue(text: string) {
        return this.multiValues.filter({hasText: text});
    }

    private removeButtonOf(value: Locator) {
        return value.locator('.react-select__multi-value__remove');
    }

    async removeMultiValueAt(index: number) {
        await this.removeButtonOf(this.multiValues.nth(index)).click();
    }

    async removeMultiValue(text: string) {
        await this.removeButtonOf(this.multiValue(text)).click();
    }

    async openSelect() {
        await this.selectInput.click();
    }

    /** The text input of the select (the react-select search input). */
    get selectSearchInput() {
        return this.selectInput.locator('input');
    }

    /** The "Times in <zone>" indicator of a timezone-aware datetime field. */
    timezoneIndicator(text: string) {
        return this.container.getByText(text);
    }

    // File upload

    fileChooseButton(name: string) {
        return this.container.getByRole('button', {name, exact: true});
    }

    // Preview element

    /** The keyboard-focusable viewer/button of a preview, labelled "Open <file name>". */
    previewViewer(fileName: string) {
        return this.container.getByRole('button', {name: `Open ${fileName}`});
    }

    previewUnavailableButton() {
        return this.container.getByRole('button', {name: 'Preview unavailable'});
    }

    previewImage(name: string) {
        return this.container.getByRole('img', {name});
    }

    helpTextWith(text: string) {
        return this.helpText.filter({hasText: text});
    }

    /** True once the canvas of a PDF preview page has been drawn (an undrawn canvas keeps the 300x150 default). */
    async isCanvasDrawn(canvas: Locator) {
        return canvas.evaluate((el: HTMLCanvasElement) => !(el.width === 300 && el.height === 150));
    }
}
