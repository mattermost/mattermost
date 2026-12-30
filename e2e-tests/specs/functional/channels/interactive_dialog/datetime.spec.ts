// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {APIRequestContext} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';

import {loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';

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
    const {channelsPage} = await loginAndOpenTeam(pw, user, team.name);
    await postSlashCommand(channelsPage, `/${command.trigger} ${variant}`);
    await expect(channelsPage.appsModal.container).toBeVisible();
    return {channelsPage, dialog: channelsPage.appsModal, command, user, team, userClient};
}

/** Re-opens the dialog on an already logged-in page. */
async function reopenDateTimeDialog(channelsPage: ChannelsPage, trigger: string, variant = '') {
    await postSlashCommand(channelsPage, `/${trigger} ${variant}`);
    await expect(channelsPage.appsModal.container).toBeVisible();
}

// Offset from today (default 2 days) to avoid midnight boundary issues.
function getSelectableDate(daysFromToday = 2) {
    const now = new Date();
    return new Date(now.getFullYear(), now.getMonth(), now.getDate() + daysFromToday);
}

const isLondon = () => {
    const tz = new Intl.DateTimeFormat().resolvedOptions().timeZone;
    return tz === 'Europe/London' || tz === 'GMT' || tz.includes('London');
};

/**
 * @objective Verify the date field renders with its label and help text and a picked date appears in the field
 */
test('MM-T2530A - Date field UI and basic functionality', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {dialog} = await openDateTimeDialog(pw, request, 'basic');

    await expect(dialog.title).toContainText('DateTime Fields Test');

    // * Verify the Event Date form group
    const group = dialog.field('Event Date');
    await expect(group.container).toBeVisible();
    await expect(group.label).toContainText('Event Date');
    await expect(group.helpText).toContainText('Select the date for your event');
    await expect(group.dateInput).toBeVisible();

    // # Open date picker and select a date
    await dialog.openDatePicker('Event Date');
    await dialog.dateTimePicker.selectDate(getSelectableDate());

    // * The selected date appears in the field
    await expect(group.dateValue).toBeVisible();
    await expect(group.dateValue).not.toBeEmpty();
});

/**
 * @objective Verify the datetime field renders date and time parts and allows picking both
 */
test('MM-T2530B - DateTime field UI and functionality', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {dialog} = await openDateTimeDialog(pw, request);

    // * Verify the Meeting Time datetime field
    const group = dialog.field('Meeting Time');
    await expect(group.container).toBeVisible();
    await expect(group.label).toContainText('Meeting Time');
    await expect(group.helpText).toContainText('Select the date and time for your meeting');
    await expect(group.dateTimeInput).toBeVisible();

    // * Verify datetime input structure
    await expect(group.dateTimeRoot).toBeVisible();
    await expect(group.dateTimeDatePart).toBeVisible();
    await expect(group.dateTimeTimePart).toBeVisible();

    // # Open date picker and select date
    await dialog.openDatePicker('Meeting Time', true);
    await dialog.dateTimePicker.selectDate(getSelectableDate(3));

    // # Open time menu and select time
    await dialog.openTimeMenu('Meeting Time');
    await dialog.dateTimePicker.timeOptions.first().click();

    // * The time menu closes after choosing
    await expect(dialog.dateTimePicker.timeMenu).toBeHidden();
});

/**
 * @objective Verify a date field with a min_date constraint disables past dates and allows future ones
 */
test(
    'MM-T2530C - Date field validation with min_date constraint',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {dialog} = await openDateTimeDialog(pw, request, 'mindate');

        // * Verify the Future Date Only field
        const group = dialog.field('Future Date Only');
        await expect(group.container).toBeVisible();
        await expect(group.label).toContainText('Future Date Only');
        await expect(group.helpText).toContainText('Must be today or later');

        // # Open the date picker for the constrained field
        await dialog.openDatePicker('Future Date Only');

        // * A past date is disabled (2 days ago to avoid the midnight boundary)
        const pastDate = getSelectableDate(-2);
        await dialog.dateTimePicker.showMonthOf(pastDate);
        const pastCell = dialog.dateTimePicker.dayCell(pastDate);
        await expect(pastCell).toHaveClass(/rdp-day_disabled/);
        await expect(pastCell).toBeDisabled();

        // * A future date is enabled and can be selected
        const futureDate = getSelectableDate(2);
        await dialog.dateTimePicker.showMonthOf(futureDate);
        const futureCell = dialog.dateTimePicker.dayCell(futureDate);
        await expect(futureCell).not.toHaveClass(/rdp-day_disabled/);
        await expect(futureCell).toBeEnabled();
        await futureCell.click();

        // * The date selection is shown
        await expect(group.dateValue).toBeVisible();
        await expect(group.dateValue).not.toBeEmpty();
    },
);

/**
 * @objective Verify a datetime field with a custom time interval offers time options in its menu
 */
test('MM-T2530D - DateTime field with custom time interval', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {dialog} = await openDateTimeDialog(pw, request, 'interval');

    // * Verify the custom interval datetime field
    const group = dialog.field('Custom Interval Time');
    await group.container.scrollIntoViewIfNeeded();
    await expect(group.dateTimeInput).toBeVisible();

    // # Open the time menu
    await dialog.openTimeMenu('Custom Interval Time');

    // * The menu lists time options
    await expect(dialog.dateTimePicker.timeOptions.first()).toBeVisible();
});

/**
 * @objective Verify submitting the dialog with a selected date posts a success message
 */
test(
    'MM-T2530E - Form submission with date and datetime values',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {channelsPage, dialog} = await openDateTimeDialog(pw, request, 'basic');

        // # Select a date and submit
        await dialog.openDatePicker('Event Date');
        await dialog.dateTimePicker.selectDate(getSelectableDate());
        await dialog.submit();

        // * The dialog closes and the submission is acknowledged
        await expect(dialog.container).toHaveCount(0);
        await expect((await channelsPage.getLastPost()).container).toContainText('Form submitted successfully');
    },
);

/**
 * @objective Verify relative default values (today, +1d) pre-populate the date and datetime fields
 */
test('MM-T2530F - Relative date values functionality', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    // # Open the dialog with relative default values
    const {dialog} = await openDateTimeDialog(pw, request, 'relative');

    // * The relative date field with 'today' default is pre-populated
    const dateGroup = dialog.field('Relative Date Example');
    await dateGroup.container.scrollIntoViewIfNeeded();
    await expect(dateGroup.dateValue).toBeVisible();
    await expect(dateGroup.dateValue).not.toBeEmpty();

    // * The relative datetime field with '+1d' default is pre-populated
    const dateTimeGroup = dialog.field('Relative DateTime Example');
    await dateTimeGroup.container.scrollIntoViewIfNeeded();
    await expect(dateTimeGroup.dateTimeInput).not.toBeEmpty();
});

/**
 * @objective Verify the selected date is displayed with en-US locale formatting
 */
test('MM-T2530G - Date field locale formatting', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    // The Playwright browser runs with the en-US locale by default.
    const {dialog} = await openDateTimeDialog(pw, request, 'basic');

    // # Open the date picker and select a date
    await dialog.openDatePicker('Event Date');
    const selectedDate = getSelectableDate();
    await dialog.dateTimePicker.selectDate(selectedDate);

    // * The value uses en-US formatting (e.g. "Aug 10, 2025") with the selected day
    const value = dialog.field('Event Date').dateValue;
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
        const {channelsPage, dialog, command, user, userClient} = await openDateTimeDialog(pw, request, '', {
            use24Hour: true,
        });

        // # Select a date and open the time menu
        await dialog.openDatePicker('Meeting Time', true);
        await dialog.dateTimePicker.selectDate(getSelectableDate());
        await dialog.openTimeMenu('Meeting Time');

        // * The dropdown shows 24-hour times (e.g. "14:00")
        await expect(dialog.dateTimePicker.timeOptions.first()).toHaveText(/^\d{2}:\d{2}$/);

        // # Select a time
        await dialog.dateTimePicker.timeOptions.nth(5).click();

        // * The selected time is shown in 24-hour format
        await expect(dialog.field('Meeting Time').dateTimePicker.timeValue).toHaveText(/^\d{2}:\d{2}$/);

        // # Close the dialog and switch to 12-hour time
        await dialog.cancel();
        await expect(dialog.container).toHaveCount(0);
        await userClient.savePreferences(user.id, [
            {user_id: user.id, category: 'display_settings', name: 'use_military_time', value: 'false'},
        ]);
        await channelsPage.reload();
        await channelsPage.toBeVisible();

        // # Open the dialog again, select a date and open the time menu
        await reopenDateTimeDialog(channelsPage, command.trigger);
        await dialog.openDatePicker('Meeting Time', true);
        await dialog.dateTimePicker.selectDate(getSelectableDate(3));
        await dialog.openTimeMenu('Meeting Time');

        // * The dropdown shows 12-hour times (e.g. "2:00 PM")
        await expect(dialog.dateTimePicker.timeOptions.first()).toHaveText(/\d{1,2}:\d{2} [AP]M/);
    },
);

/**
 * @objective Verify a time can be typed into the manual entry field and is normalized
 */
test('MM-T2530O - Manual time entry (basic functionality)', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {dialog} = await openDateTimeDialog(pw, request, 'timezone-manual');

    await expect(dialog.title).toContainText('Timezone & Manual Entry Demo');

    // * The local manual entry field exists
    const group = dialog.field('Your Local Time (Manual Entry)');
    await expect(group.container).toBeVisible();
    await expect(group.helpText).toContainText('Type any time');

    // # Type a time in the manual entry field
    const input = group.manualTimeInput;
    await expect(input).toBeVisible();
    await input.fill('3:45pm');
    await input.blur();

    // * The time is accepted and normalized
    await expect(input).not.toHaveClass(/error/);
    await expect(input).toHaveValue('3:45 PM');

    // # Submit the form
    await dialog.submit();

    // * The dialog closes
    await expect(dialog.container).toHaveCount(0);
});

/**
 * @objective Verify manual time entry accepts several input formats and normalizes them to 12h
 */
test('MM-T2530P - Manual time entry (multiple formats)', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {dialog} = await openDateTimeDialog(pw, request, 'timezone-manual');
    const input = dialog.field('Your Local Time (Manual Entry)').manualTimeInput;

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
    const {dialog} = await openDateTimeDialog(pw, request, 'timezone-manual');
    const input = dialog.field('Your Local Time (Manual Entry)').manualTimeInput;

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

    const {dialog} = await openDateTimeDialog(pw, request, 'timezone-manual');

    // * The timezone indicator is shown
    const group = dialog.field('London Office Hours (Dropdown)');
    await expect(group.timezoneIndicator('Times in GMT')).toBeVisible();

    // # Select a date
    await dialog.openDatePicker('London Office Hours (Dropdown)', true);
    await dialog.dateTimePicker.selectDate(getSelectableDate());

    // # Open the time dropdown
    await dialog.openTimeMenu('London Office Hours (Dropdown)');

    // * The dropdown starts at midnight (London time)
    await expect(dialog.dateTimePicker.timeOptions.first()).toHaveText(/^(12:00 AM|00:00)$/);

    // # Select a time and submit
    await dialog.dateTimePicker.timeOptions.nth(5).click();
    await dialog.submit();

    // * The dialog closes (UTC conversion is verified server-side)
    await expect(dialog.container).toHaveCount(0);
});

/**
 * @objective Verify a timezone-aware datetime field accepts a manually typed time
 */
test('MM-T2530S - Timezone support (manual entry)', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    test.skip(isLondon(), 'Browser timezone is London, so timezone conversion cannot be tested');

    const {dialog} = await openDateTimeDialog(pw, request, 'timezone-manual');

    // * The timezone indicator is shown
    const group = dialog.field('London Office Hours (Manual Entry)');
    await expect(group.timezoneIndicator('Times in GMT')).toBeVisible();

    // # Select a date
    await dialog.openDatePicker('London Office Hours (Manual Entry)', true);
    await dialog.dateTimePicker.selectDate(getSelectableDate());

    // # Type a time in manual entry
    const input = group.manualTimeInput;
    await input.fill('2:30pm');
    await input.blur();

    // * The time is accepted
    await expect(input).not.toHaveClass(/error/);

    // # Submit the form
    await dialog.submit();

    // * The dialog closes (timezone conversion happens server-side)
    await expect(dialog.container).toHaveCount(0);
});
