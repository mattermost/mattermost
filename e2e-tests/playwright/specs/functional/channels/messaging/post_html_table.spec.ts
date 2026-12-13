// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify pasting an HTML table that contains an image with an error handler does not raise a Content Security Policy violation.
 */
test('Pasting HTML table in message box should not trigger CSP violation', {tag: '@messaging'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Listen for a CSP violation, then paste an HTML table into the message box
    await page.evaluate(() => {
        (window as unknown as {cspViolation: boolean}).cspViolation = false;
        document.addEventListener('securitypolicyviolation', () => {
            (window as unknown as {cspViolation: boolean}).cspViolation = true;
        });
        const data = new DataTransfer();
        data.setData('text/html', '<table><img src="null" onerror="alert(\'xss\')" /></table>');
        document
            .querySelector('#post_textbox')
            ?.dispatchEvent(new ClipboardEvent('paste', {bubbles: true, cancelable: true, clipboardData: data}));
    });

    // * Verify no CSP violation was reported
    await expect
        .poll(async () => page.evaluate(() => (window as unknown as {cspViolation: boolean}).cspViolation), {
            timeout: pw.duration.ten_sec,
        })
        .toBe(false);
});
