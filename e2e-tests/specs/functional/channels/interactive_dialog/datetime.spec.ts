// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {APIRequestContext, Page} from '@playwright/test';

import {expect, getDayPickerDayCell, goToDisplayedMonth, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {appsModal, loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';

async function setupDateTimeDialog(pw: PlaywrightExtended, request: APIRequestContext) {
    const setup = await setupDialogCommand(pw, request, {
        trigger: 'datetime_dialog',
        requestPath: '/datetime_dialog_request',
        description: 'Test for datetime dialog',
        displayName: 'DateTime Dialog',
    });
    return setup;
}

async function openDateTimeDialog(
    pw: PlaywrightExtended,
    request: APIRequestContext,
    variant = '',
    opts: {use24Hour?: boolean} = {},
) {
    const {user, team, command, userClient} = await setupDateTimeDialog(pw, request);
    if (opts.use24Hour !== undefined) {
        await userClient.savePreferences(user.id, [
            {
                user_id: user.id,
                category: 'display_settings',
                name: 'use_military_time',
                value: String(opts.use24Hour),
            },
        ]);
    }
    const {channelsPage, page} = await loginAndOpenTeam(pw, user, team.name);
    await postSlashCommand(channelsPage, `/${command.trigger} ${variant}`);
    await expect(appsModal(page)).toBeVisible();
    return {channelsPage, page, command, user, team, userClient};
}

/** Re-opens the dialog on an already logged-in page. */
async function reopenDateTimeDialog(
    channelsPage: Parameters<typeof postSlashCommand>[0],
    page: Page,
    trigger: string,
    variant = '',
) {
    await postSlashCommand(channelsPage, `/${trigger} ${variant}`);
    await expect(appsModal(page)).toBeVisible();
}

const formGroup = (page: Page, name: string) => appsModal(page).locator('.form-group').filter({hasText: name});

// Offset from today (default 2 days) to avoid midnight boundary issues.
function getSelectableDate(daysFromToday = 2) {
    const now = new Date();
    return new Date(now.getFullYear(), now.getMonth(), now.getDate() + daysFromToday);
}

const datePicker = (page: Page) => page.locator('.rdp');

async function selectDateFromPicker(page: Page, date: Date) {
    await goToDisplayedMonth(datePicker(page), date);
    await getDayPickerDayCell(datePicker(page), date.getDate()).click();
}

async function openDatePicker(page: Page, groupName: string, selector = '.date-time-input') {
    await formGroup(page, groupName).locator(selector).first().click();
    await expect(datePicker(page)).toBeVisible();
}

async function openTimeMenu(page: Page, groupName: string) {
    await formGroup(page, groupName).locator('.dateTime__time button[data-testid="time_button"]').click();
    await expect(page.locator('[id="expiryTimeMenu"]')).toBeVisible();
}

const timeOptions = (page: Page) => page.locator('[id^="time_option_"]');

const isLondon = () => {
    const tz = new Intl.DateTimeFormat().resolvedOptions().timeZone;
    return tz === 'Europe/London' || tz === 'GMT' || tz.includes('London');
};

/**
 * @objective Verify the date field renders with its label and help text and a picked date appears in the field
 */
test('MM-T2530A - Date field UI and basic functionality', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {page} = await openDateTimeDialog(pw, request, 'basic');

    await expect(appsModal(page).locator('#appsModalLabel')).toContainText('DateTime Fields Test');

    // * Verify the Event Date form group
    const group = formGroup(page, 'Event Date');
    await expect(group).toBeVisible();
    await expect(group.locator('label')).toContainText('Event Date');
    await expect(group.locator('.help-text')).toContainText('Select the date for your event');
    await expect(group.locator('.date-time-input')).toBeVisible();

    // # Open date picker and select a date
    await openDatePicker(page, 'Event Date');
    await selectDateFromPicker(page, getSelectableDate());

    // * The selected date appears in the field
    await expect(group.locator('.date-time-input__value')).toBeVisible();
    await expect(group.locator('.date-time-input__value')).not.toBeEmpty();
});

/**
 * @objective Verify the datetime field renders date and time parts and allows picking both
 */
test('MM-T2530B - DateTime field UI and functionality', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {page} = await openDateTimeDialog(pw, request);

    // * Verify the Meeting Time datetime field
    const group = formGroup(page, 'Meeting Time');
    await expect(group).toBeVisible();
    await expect(group.locator('label')).toContainText('Meeting Time');
    await expect(group.locator('.help-text')).toContainText('Select the date and time for your meeting');
    await expect(group.locator('.apps-form-datetime-input')).toBeVisible();

    // * Verify datetime input structure
    const input = group.locator('.apps-form-datetime-input');
    await expect(input.locator('.dateTime')).toBeVisible();
    await expect(input.locator('.dateTime__date')).toBeVisible();
    await expect(input.locator('.dateTime__time')).toBeVisible();

    // # Open date picker and select date
    await openDatePicker(page, 'Meeting Time', '.dateTime__date .date-time-input');
    await selectDateFromPicker(page, getSelectableDate(3));

    // # Open time menu and select time
    await openTimeMenu(page, 'Meeting Time');
    await timeOptions(page).first().click();

    // * The time menu closes after choosing
    await expect(page.locator('[id="expiryTimeMenu"]')).toBeHidden();
});

/**
 * @objective Verify a date field with a min_date constraint disables past dates and allows future ones
 */
test(
    'MM-T2530C - Date field validation with min_date constraint',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {page} = await openDateTimeDialog(pw, request, 'mindate');

        // * Verify the Future Date Only field
        const group = formGroup(page, 'Future Date Only');
        await expect(group).toBeVisible();
        await expect(group.locator('label')).toContainText('Future Date Only');
        await expect(group.locator('.help-text')).toContainText('Must be today or later');

        // # Open the date picker for the constrained field
        await openDatePicker(page, 'Future Date Only');

        // * A past date is disabled (2 days ago to avoid the midnight boundary)
        const pastDate = getSelectableDate(-2);
        await goToDisplayedMonth(datePicker(page), pastDate);
        const pastCell = getDayPickerDayCell(datePicker(page), pastDate.getDate());
        await expect(pastCell).toHaveClass(/rdp-day_disabled/);
        await expect(pastCell).toBeDisabled();

        // * A future date is enabled and can be selected
        const futureDate = getSelectableDate(2);
        await goToDisplayedMonth(datePicker(page), futureDate);
        const futureCell = getDayPickerDayCell(datePicker(page), futureDate.getDate());
        await expect(futureCell).not.toHaveClass(/rdp-day_disabled/);
        await expect(futureCell).toBeEnabled();
        await futureCell.click();

        // * The date selection is shown
        await expect(group.locator('.date-time-input__value')).toBeVisible();
        await expect(group.locator('.date-time-input__value')).not.toBeEmpty();
    },
);

/**
 * @objective Verify a datetime field with a custom time interval offers time options in its menu
 */
test('MM-T2530D - DateTime field with custom time interval', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {page} = await openDateTimeDialog(pw, request, 'interval');

    // * Verify the custom interval datetime field
    const group = formGroup(page, 'Custom Interval Time');
    await group.scrollIntoViewIfNeeded();
    await expect(group.locator('.apps-form-datetime-input')).toBeVisible();

    // # Open the time menu
    await openTimeMenu(page, 'Custom Interval Time');

    // * The menu lists time options
    await expect(timeOptions(page).first()).toBeVisible();
});

/**
 * @objective Verify submitting the dialog with a selected date posts a success message
 */
test(
    'MM-T2530E - Form submission with date and datetime values',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {channelsPage, page} = await openDateTimeDialog(pw, request, 'basic');

        // # Select a date and submit
        await openDatePicker(page, 'Event Date');
        await selectDateFromPicker(page, getSelectableDate());
        await appsModal(page).locator('#appsModalSubmit').click();

        // * The dialog closes and the submission is acknowledged
        await expect(appsModal(page)).toHaveCount(0);
        await expect((await channelsPage.getLastPost()).container).toContainText('Form submitted successfully');
    },
);

/**
 * @objective Verify relative default values (today, +1d) pre-populate the date and datetime fields
 */
test('MM-T2530F - Relative date values functionality', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    // # Open the dialog with relative default values
    const {page} = await openDateTimeDialog(pw, request, 'relative');

    // * The relative date field with 'today' default is pre-populated
    const dateGroup = formGroup(page, 'Relative Date Example');
    await dateGroup.scrollIntoViewIfNeeded();
    await expect(dateGroup.locator('.date-time-input__value')).toBeVisible();
    await expect(dateGroup.locator('.date-time-input__value')).not.toBeEmpty();

    // * The relative datetime field with '+1d' default is pre-populated
    const dateTimeGroup = formGroup(page, 'Relative DateTime Example');
    await dateTimeGroup.scrollIntoViewIfNeeded();
    await expect(dateTimeGroup.locator('.apps-form-datetime-input')).not.toBeEmpty();
});

/**
 * @objective Verify the selected date is displayed with en-US locale formatting
 */
test('MM-T2530G - Date field locale formatting', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    // The Playwright browser runs with the en-US locale by default.
    const {page} = await openDateTimeDialog(pw, request, 'basic');

    // # Open the date picker and select a date
    await openDatePicker(page, 'Event Date');
    const selectedDate = getSelectableDate();
    await selectDateFromPicker(page, selectedDate);

    // * The value uses en-US formatting (e.g. "Aug 10, 2025") with the selected day
    const value = formGroup(page, 'Event Date').locator('.date-time-input__value');
    await expect(value).toHaveText(/^\s*[A-Z][a-z]{2} \d{1,2}, \d{4}\s*$/);
    const text = ((await value.textContent()) ?? '').trim();
    const match = text.match(/^[A-Z][a-z]{2} (\d{1,2}), \d{4}$/);
    expect(Number(match![1])).toBe(selectedDate.getDate());
});

/**
 * @objective Verify the datetime field time menu follows the user's 12h/24h clock preference
 */
test(
    'MM-T2530H - DateTime field respects 12h/24h time preference',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        // # Set the user preference to 24-hour time and open the dialog
        const {channelsPage, page, command, user, userClient} = await openDateTimeDialog(pw, request, '', {
            use24Hour: true,
        });

        // # Select a date and open the time menu
        await openDatePicker(page, 'Meeting Time', '.dateTime__date .date-time-input');
        await selectDateFromPicker(page, getSelectableDate());
        await openTimeMenu(page, 'Meeting Time');

        // * The dropdown shows 24-hour times (e.g. "14:00")
        await expect(timeOptions(page).first()).toHaveText(/^\d{2}:\d{2}$/);

        // # Select a time
        await timeOptions(page).nth(5).click();

        // * The selected time is shown in 24-hour format
        await expect(formGroup(page, 'Meeting Time').locator('.dateTime__time .date-time-input__value')).toHaveText(
            /^\d{2}:\d{2}$/,
        );

        // # Close the dialog and switch to 12-hour time
        await appsModal(page).locator('#appsModalCancel').click();
        await expect(appsModal(page)).toHaveCount(0);
        await userClient.savePreferences(user.id, [
            {user_id: user.id, category: 'display_settings', name: 'use_military_time', value: 'false'},
        ]);
        await page.reload();
        await channelsPage.toBeVisible();

        // # Open the dialog again, select a date and open the time menu
        await reopenDateTimeDialog(channelsPage, page, command.trigger);
        await openDatePicker(page, 'Meeting Time', '.dateTime__date .date-time-input');
        await selectDateFromPicker(page, getSelectableDate(3));
        await openTimeMenu(page, 'Meeting Time');

        // * The dropdown shows 12-hour times (e.g. "2:00 PM")
        await expect(timeOptions(page).first()).toHaveText(/\d{1,2}:\d{2} [AP]M/);
    },
);

/**
 * @objective Verify a time can be typed into the manual entry field and is normalized
 */
test('MM-T2530O - Manual time entry (basic functionality)', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {page} = await openDateTimeDialog(pw, request, 'timezone-manual');

    await expect(appsModal(page).locator('#appsModalLabel')).toContainText('Timezone & Manual Entry Demo');

    // * The local manual entry field exists
    const group = formGroup(page, 'Your Local Time (Manual Entry)');
    await expect(group).toBeVisible();
    await expect(group.locator('.help-text')).toContainText('Type any time');

    // # Type a time in the manual entry field
    const input = group.locator('input#time_input');
    await expect(input).toBeVisible();
    await input.fill('3:45pm');
    await input.blur();

    // * The time is accepted and normalized
    await expect(input).not.toHaveClass(/error/);
    await expect(input).toHaveValue('3:45 PM');

    // # Submit the form
    await appsModal(page).locator('#appsModalSubmit').click();

    // * The dialog closes
    await expect(appsModal(page)).toHaveCount(0);
});

/**
 * @objective Verify manual time entry accepts several input formats and normalizes them to 12h
 */
test('MM-T2530P - Manual time entry (multiple formats)', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {page} = await openDateTimeDialog(pw, request, 'timezone-manual');
    const input = formGroup(page, 'Your Local Time (Manual Entry)').locator('input#time_input');

    const testFormats = [
        {input: '12a', expected12h: '12:00 AM'},
        {input: '14:30', expected12h: '2:30 PM'},
        {input: '9pm', expected12h: '9:00 PM'},
    ];

    for (const {input: typed, expected12h} of testFormats) {
        // # Type the time and blur
        await input.fill(typed);
        await input.blur();

        // * The time is formatted correctly
        await expect(input).toHaveValue(expected12h);
    }
});

/**
 * @objective Verify an invalid manual time shows an error state that clears once a valid time is entered
 */
test('MM-T2530Q - Manual time entry (invalid format)', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {page} = await openDateTimeDialog(pw, request, 'timezone-manual');
    const input = formGroup(page, 'Your Local Time (Manual Entry)').locator('input#time_input');

    // # Type an invalid time
    await input.fill('abc');
    await input.blur();

    // * The error state is shown
    await expect(input).toHaveClass(/error/);

    // # Type a valid time
    await input.fill('2:30pm');
    await input.blur();

    // * The error clears
    await expect(input).not.toHaveClass(/error/);
});

/**
 * @objective Verify a timezone-aware datetime dropdown shows the zone indicator and midnight-based options
 */
test('MM-T2530R - Timezone support (dropdown)', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    // Timezone conversion can't be observed when the browser already runs in London time
    test.skip(isLondon(), 'Browser timezone is London, so timezone conversion cannot be tested');

    const {page} = await openDateTimeDialog(pw, request, 'timezone-manual');

    // * The timezone indicator is shown
    const group = formGroup(page, 'London Office Hours (Dropdown)');
    await expect(group.getByText('Times in GMT')).toBeVisible();

    // # Select a date
    await openDatePicker(page, 'London Office Hours (Dropdown)', '.dateTime__date .date-time-input');
    await selectDateFromPicker(page, getSelectableDate());

    // # Open the time dropdown
    await openTimeMenu(page, 'London Office Hours (Dropdown)');

    // * The dropdown starts at midnight (London time)
    await expect(timeOptions(page).first()).toHaveText(/^(12:00 AM|00:00)$/);

    // # Select a time and submit
    await timeOptions(page).nth(5).click();
    await appsModal(page).locator('#appsModalSubmit').click();

    // * The dialog closes (UTC conversion is verified server-side)
    await expect(appsModal(page)).toHaveCount(0);
});

/**
 * @objective Verify a timezone-aware datetime field accepts a manually typed time
 */
test('MM-T2530S - Timezone support (manual entry)', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    test.skip(isLondon(), 'Browser timezone is London, so timezone conversion cannot be tested');

    const {page} = await openDateTimeDialog(pw, request, 'timezone-manual');

    // * The timezone indicator is shown
    const group = formGroup(page, 'London Office Hours (Manual Entry)');
    await expect(group.getByText('Times in GMT')).toBeVisible();

    // # Select a date
    await openDatePicker(page, 'London Office Hours (Manual Entry)', '.dateTime__date .date-time-input');
    await selectDateFromPicker(page, getSelectableDate());

    // # Type a time in manual entry
    const input = group.locator('input#time_input');
    await input.fill('2:30pm');
    await input.blur();

    // * The time is accepted
    await expect(input).not.toHaveClass(/error/);

    // # Submit the form
    await appsModal(page).locator('#appsModalSubmit').click();

    // * The dialog closes (timezone conversion happens server-side)
    await expect(appsModal(page)).toHaveCount(0);
});
