// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {sendDemoSlashCommand} from '../../plugins/demo_plugin/helpers';

import {waitForDialogSubmit} from './dialog_network';

// Boolean elements of the demo plugin /dialog form: name, label, placeholder and default.
const booleanElements = [
    {name: 'someboolean', placeholder: 'Agree to the terms of service', checked: false},
    {name: 'someboolean_optional', placeholder: 'Sign up for monthly emails?', checked: false},
    {name: 'someboolean_default_true', placeholder: 'Enable secure login', checked: true},
    {name: 'someboolean_default_true_optional', placeholder: 'Enable painfully secure login', checked: true},
    {name: 'someboolean_default_false', placeholder: 'Agree to the annoying terms of service', checked: false},
    {name: 'someboolean_default_false_optional', placeholder: 'Throw-away account', checked: false},
];

/**
 * @objective Verify boolean elements of the demo plugin dialog honor their defaults and are submitted as booleans.
 */
test('MM-T2503 Boolean value check', {tag: '@interactive_dialog'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    await pw.ensureDemoPlugin();

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Post the /dialog slash command message
    await sendDemoSlashCommand(page, async () => {
        await channelsPage.centerView.postCreate.input.fill('/dialog');
        await channelsPage.centerView.postCreate.sendMessage();
    });

    // * Check that the apps form modal from the plugin opens up
    const modal = channelsPage.appsModal;
    await expect(modal.container).toBeVisible();

    // * Verify each boolean checkbox shows its placeholder and its default state, then check it
    for (const element of booleanElements) {
        const checkbox = modal.form.input(element.name);
        await checkbox.scrollIntoViewIfNeeded();
        await expect(checkbox).toBeVisible();
        if (element.checked) {
            await expect(checkbox).toBeChecked();
        } else {
            await expect(checkbox).not.toBeChecked();
        }
        await expect(modal.checkboxContaining(element.name)).toHaveText(element.placeholder);
        await checkbox.check();
    }

    // # Fill the remaining required fields
    await modal.form.input('someemail').fill('test@test.com');
    await modal.form.input('somepassword').fill('test');
    await modal.form.input('somenumber').fill('42');
    await modal.combobox(2).click();
    await modal.selectOptionByName('Option1').first().click();
    await modal.radioByName('Option1').click({force: true});

    // # Submit the form of the interactive dialog
    const submitResponse = waitForDialogSubmit(page);
    await modal.submit();

    // * The apps form modal should not be visible anymore
    await expect(modal.container).not.toBeVisible();

    // * Verify that submitted values are boolean and not strings
    const submission = (await submitResponse).request().postDataJSON().submission as Record<string, unknown>;
    const boolEntries = Object.entries(submission).filter(([key]) => key.includes('someboolean'));
    expect(boolEntries.length).toBeGreaterThan(0);
    for (const [, value] of boolEntries) {
        expect(typeof value).toBe('boolean');
    }
});
