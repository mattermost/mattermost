// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

import {getDayPickerDayCell, goToDisplayedMonth} from './day_picker';

/**
 * The date and time inputs (`.dateTime`) shared by the custom status, do-not-disturb and interactive dialog date
 * time fields, together with the calendar and the time menu they open. The calendar and the time menu render in a
 * portal, so they are found through the page rather than within `container`.
 */
export default class DateTimePicker {
    readonly dateInput: Locator;
    readonly datePicker: Locator;
    readonly selectedDay: Locator;
    readonly timeButton: Locator;
    readonly timeValue: Locator;
    readonly timeMenu: Locator;
    readonly timeOptions: Locator;

    /**
     * @param page the page, to find the portaled calendar and time menu
     * @param container the modal or field the date and time inputs live in
     */
    constructor(page: Page, container: Locator) {
        this.dateInput = container.locator('.dateTime__date .date-time-input').first();
        this.datePicker = page.locator('.rdp');
        this.selectedDay = this.datePicker.locator('.rdp-day_selected');
        this.timeButton = container.locator('.dateTime__time button[data-testid="time_button"]');
        this.timeValue = container.locator('.dateTime__time .date-time-input__value');
        this.timeMenu = page.locator('[id="expiryTimeMenu"]');
        this.timeOptions = page.locator('[id^="time_option_"]');
    }

    /** The selected day of the open calendar with the given day of month. */
    selectedDayWithDate(dayOfMonth: number): Locator {
        return this.selectedDay.filter({hasText: new RegExp(`^\\s*${dayOfMonth}\\s*$`)});
    }

    /** Opens the calendar through the date input. */
    async openDatePicker() {
        await this.dateInput.click();
        await expect(this.datePicker).toBeVisible();
    }

    /** Pages the open calendar to the month of the given date. */
    async showMonthOf(date: Date) {
        await goToDisplayedMonth(this.datePicker, date);
    }

    /** The cell of the given date's day in the open calendar. */
    dayCell(date: Date): Locator {
        return getDayPickerDayCell(this.datePicker, date.getDate());
    }

    /** Pages the open calendar to the date's month and clicks its day. */
    async selectDate(date: Date) {
        await this.showMonthOf(date);
        await this.dayCell(date).click();
    }

    /** Opens the calendar and picks the day `daysAhead` days from today; returns the picked date. */
    async pickDateAhead(daysAhead: number) {
        const today = new Date();
        const date = new Date(today.getFullYear(), today.getMonth(), today.getDate() + daysAhead);
        await this.openDatePicker();
        await this.selectDate(date);
        return date;
    }

    /** Opens the time menu through the time button. */
    async openTimeMenu() {
        await this.timeButton.click();
        await expect(this.timeMenu).toBeVisible();
    }

    /** Opens the time menu and clicks the last time of the list. */
    async pickLastTime() {
        await this.openTimeMenu();
        await this.timeOptions.last().click();
    }
}
