// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {APIRequestContext} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';
import {getFullDialog} from './dialog_payloads';

const inputTypes: Record<string, string> = {
    realname: 'text',
    someemail: 'email',
    somenumber: 'number',
    somepassword: 'password',
};

async function setupFullDialog(pw: PlaywrightExtended, request: APIRequestContext) {
    const {user, team, command} = await setupDialogCommand(pw, request, {
        trigger: 'dialog',
        requestPath: '/dialog_request',
        description: 'Test for dialog',
        displayName: 'Dialog',
    });
    const {channelsPage, page} = await loginAndOpenTeam(pw, user, team.name);
    const fullDialog = getFullDialog(command.id, '').dialog;
    return {channelsPage, page, command, fullDialog};
}

async function openFullDialog(pw: PlaywrightExtended, request: APIRequestContext, suffix = '') {
    const setup = await setupFullDialog(pw, request);
    await postSlashCommand(setup.channelsPage, `/${setup.command.trigger} ${suffix}`);
    const modal = setup.channelsPage.appsModal;
    await expect(modal.container).toBeVisible();
    return {...setup, modal};
}

for (const width of [700, 375]) {
    /**
     * @objective Verify a wide table in the dialog introduction scrolls horizontally and vertically within a labelled region
     */
    test(`Wide introduction table is scrollable at ${width}px`, {tag: '@interactive_dialog'}, async ({pw, request}) => {
        const {channelsPage, page, command} = await setupFullDialog(pw, request);
        await page.setViewportSize({width, height: 800});

        // # Post a message containing a table
        await channelsPage.postMessage('| Post header | Value |\n| --- | --- |\n| Normal | Table |');

        // * Post tables are not sticky and not height capped
        await expect(channelsPage.centerView.markdownTableHeaderCell('Post header')).toHaveCSS('position', 'static');
        await expect(channelsPage.centerView.markdownTableWrapper('Post header')).toHaveCSS('max-height', 'none');

        // # Open the dialog whose introduction has a wide table
        await postSlashCommand(channelsPage, `/${command.trigger} wide_table`);

        const dialog = channelsPage.appsModal;
        await expect(dialog.introductionText('Dialog introduction')).toBeVisible();
        await expect(dialog.introductionText('Scroll horizontally to see more columns.')).toBeVisible();

        // * The table wrapper is a focusable region that overflows in both directions
        const wrapper = dialog.introductionTableWrapper;
        await expect(wrapper).toHaveAttribute('tabindex', '0');
        await expect(wrapper).toHaveAttribute('role', 'region');
        const sizes = await wrapper.evaluate((el: Element) => ({
            scrollWidth: el.scrollWidth,
            clientWidth: el.clientWidth,
            scrollHeight: el.scrollHeight,
            clientHeight: el.clientHeight,
        }));
        expect(sizes.scrollWidth).toBeGreaterThan(sizes.clientWidth);
        expect(sizes.scrollHeight).toBeGreaterThan(sizes.clientHeight);
        expect(sizes.clientHeight).toBeLessThanOrEqual(400);

        // * It scrolls in both directions and the header cell stays pinned to the top
        const result = await wrapper.evaluate((el: Element) => {
            const cell = el.querySelector('th')!;
            el.scrollTop = 200;
            el.scrollLeft = 200;
            return {
                scrollTop: el.scrollTop,
                scrollLeft: el.scrollLeft,
                cellTop: cell.getBoundingClientRect().top,
                wrapperTop: el.getBoundingClientRect().top,
            };
        });
        expect(result.scrollTop).toBeGreaterThan(0);
        expect(result.scrollLeft).toBeGreaterThan(0);
        expect(Math.abs(result.cellTop - result.wrapperTop)).toBeLessThanOrEqual(2);

        await expect(dialog.form.input('realname')).toHaveValue('default text');
    });
}

/**
 * @objective Verify the full dialog renders its header, every element, help texts and footer buttons
 */
test('MM-T2491 - UI check', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {modal, fullDialog} = await openFullDialog(pw, request);

    // * The header contains the icon, title and close button
    await expect(modal.icon).toHaveAttribute('src', /.+/);
    await expect(modal.title).toHaveText(fullDialog.title);
    await expect(modal.closeButton).toBeVisible();

    // * The body contains all the elements
    await expect.poll(() => modal.formGroups.count()).toBeGreaterThanOrEqual(fullDialog.elements.length);
    const count = await modal.formGroups.count();
    for (let index = 0; index < count; index++) {
        const element = fullDialog.elements[index];
        if (!element) {
            continue;
        }
        const group = modal.fieldAt(index);
        await expect(group.label).toContainText(element.display_name);

        if (['someuserselector', 'somechannelselector', 'someoptionselector'].includes(element.name)) {
            // * The select is rendered and its menu opens on click
            await expect(group.selectInput).toBeVisible();
            await expect(async () => {
                await group.selectInput.click({timeout: 5000});
                await expect(modal.selectMenu).toBeVisible({timeout: 2000});
            }).toPass({timeout: 20000});

            // # Close the menu by clicking the title (Escape could also dismiss the whole dialog)
            await modal.title.click();
            await expect(modal.selectMenu).toHaveCount(0);
        } else if (element.name === 'someradiooptions') {
            // * Compass radios hide the native input, so check the visible labels and the input state
            await expect(group.radioInputs).toHaveCount(2);
            await expect(group.radioOptionLabels).toHaveCount(2);
            for (let i = 0; i < 2; i++) {
                await expect(group.radioInputs.nth(i)).not.toBeChecked();
            }
        } else if (element.name === 'boolean_input') {
            await expect(group.checkbox).toBeVisible();
            await expect(group.checkboxInput).toBeChecked();
            await expect(group.checkboxText).toHaveText(element.placeholder);
        } else {
            const input = group.input(element.name);
            await expect(input).toBeVisible();
            await expect(input).toHaveValue(element.default || '');
            await expect(input).toHaveAttribute('placeholder', element.placeholder || '');
        }

        // * Inputs use the right type to take advantage of built-in validation
        if (inputTypes[element.name]) {
            await expect(group.input(element.name)).toHaveAttribute('type', inputTypes[element.name]);
        }

        if (element.help_text) {
            await expect(group.helpText).toContainText(element.help_text);
        }
    }

    // * The footer contains cancel and submit buttons
    await expect(modal.cancelButton).toHaveText('Cancel');
    await expect(modal.submitButton).toHaveText(fullDialog.submit_label);

    await modal.close();
});

/**
 * @objective Verify the Cancel button closes the dialog
 */
test('MM-T2492 - Cancel button works', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {modal} = await openFullDialog(pw, request);

    // # Click Cancel
    await modal.cancel();

    // * The modal is closed
    await expect(modal.container).toHaveCount(0);
});

/**
 * @objective Verify the "X" button closes the dialog
 */
test('MM-T2493 - "X" closes the dialog', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {modal} = await openFullDialog(pw, request);

    // # Click the "X" button
    await modal.closeButton.click();

    // * The modal is closed
    await expect(modal.container).toHaveCount(0);
});

/**
 * @objective Verify submitting an empty form shows required errors only on required elements without defaults
 */
test(
    'MM-T2494 - Correct error messages displayed if empty form is submitted',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {modal, fullDialog} = await openFullDialog(pw, request);

        // # Submit the empty form
        await modal.submit();

        // * The modal is still open
        await expect(modal.container).toBeVisible();

        // * Required elements without a value show an error and the others do not
        for (const [index, element] of fullDialog.elements.entries()) {
            const error = modal.fieldAt(index).errorText;
            if (!element.optional && !element.default) {
                await expect(error).toContainText('This field is required.');
            } else {
                await expect(error).toHaveCount(0);
            }
        }

        await modal.close();
    },
);

/**
 * @objective Verify the browser's email validation rejects an invalid email address
 */
test('MM-T2495_1 - Email validation for invalid input', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {modal} = await openFullDialog(pw, request);

    // # Enter an invalid email and submit
    const invalidEmail = 'invalid-email';
    const email = modal.form.input('someemail');
    await email.scrollIntoViewIfNeeded();
    await email.fill(invalidEmail);
    await modal.submit();

    // * Exactly one input is invalid, with the browser's missing-@ message
    await expect(modal.invalidInputs).toHaveCount(1);
    const message = await email.evaluate((el: HTMLInputElement) => el.validationMessage);
    expect(message).toContain("Please include an '@' in the email address.");
    expect(message).toContain(`'${invalidEmail}' is missing an '@'.`);

    await modal.close();
});

/**
 * @objective Verify a valid email address passes the browser's email validation
 */
test('MM-T2495_2 - Email validation for valid input', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {modal} = await openFullDialog(pw, request);

    // # Enter a valid email and submit
    const email = modal.form.input('someemail');
    await email.scrollIntoViewIfNeeded();
    await email.fill('test@mattermost.com');
    await modal.submit();

    // * No input is invalid
    await expect(modal.invalidInputs).toHaveCount(0);

    await modal.close();
});

/**
 * @objective Verify a non-numeric value in the number field is rejected by the number input validation and the dialog is not submitted
 */
test('MM-T2496_1 - Number validation for invalid input', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {modal} = await openFullDialog(pw, request);

    // # Enter an invalid number and submit
    const number = modal.form.input('somenumber');
    await number.scrollIntoViewIfNeeded();
    await number.pressSequentially('invalid-number');
    await modal.submit();

    // * The browser's number validation rejects the value, so the dialog stays open and nothing is submitted
    await expect(number).toHaveJSProperty('validity.valid', false);
    await expect(number).toHaveJSProperty('validationMessage', 'Please enter a number.');
    await expect(modal.container).toBeVisible();

    await modal.close();
});

/**
 * @objective Verify a valid number in the number field shows no error
 */
test('MM-T2496_2 - Number validation for valid input', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {modal} = await openFullDialog(pw, request);

    // # Enter a valid number and submit
    const number = modal.form.input('somenumber');
    await number.scrollIntoViewIfNeeded();
    await number.fill('12');
    await modal.submit();

    // * The number element shows no error
    await expect(modal.fieldAt(2).errorText).toHaveCount(0);

    await modal.close();
});

/**
 * @objective Verify the password element is rendered as a masked password input
 */
test('MM-T2501 - Password element check', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    // # Open the full dialog
    const {modal} = await openFullDialog(pw, request);

    // * The password input is visible and masked
    const password = modal.form.input('somepassword');
    await expect(password).toBeVisible();
    await expect(password).toHaveAttribute('type', 'password');

    await modal.close();
});
