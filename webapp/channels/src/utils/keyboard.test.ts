// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import * as UserAgent from '@mattermost/shared/utils/user_agent';

import * as Keyboard from './keyboard';

jest.mock('@mattermost/shared/utils/user_agent', () => ({
    ...jest.requireActual('@mattermost/shared/utils/user_agent'),
    isMac: jest.fn(() => false),
    isMacApp: jest.fn(() => false),
    isDesktopApp: jest.fn(() => false),
    getDesktopVersion: jest.fn(() => ''),
}));

describe('isSearchShortcut', () => {
    afterEach(() => {
        jest.mocked(UserAgent.isMac).mockReturnValue(false);
        jest.mocked(UserAgent.isMacApp).mockReturnValue(false);
        jest.mocked(UserAgent.isDesktopApp).mockReturnValue(false);
        jest.mocked(UserAgent.getDesktopVersion).mockReturnValue('');
    });

    const f = {key: 'f', keyCode: 70};
    const browser = {mac: false, macApp: false, desktop: false, desktopVersion: ''};
    const macBrowser = {...browser, mac: true};
    const desktop = {...browser, desktop: true, desktopVersion: '5.10.0'};
    const macDesktop = {mac: true, macApp: true, desktop: true, desktopVersion: '5.10.0'};

    test.each([
        ['Ctrl+Shift+F in a browser', browser, {...f, ctrlKey: true, shiftKey: true}, true],
        ['Cmd+Shift+F in a Mac browser', macBrowser, {...f, metaKey: true, shiftKey: true}, true],
        ['plain Ctrl+F in a browser, which is find-in-page', browser, {...f, ctrlKey: true}, false],
        ['Ctrl+Shift+F on a Mac, where Cmd is the modifier', macBrowser, {...f, ctrlKey: true, shiftKey: true}, false],
        ['Shift+F without a modifier', browser, {...f, shiftKey: true}, false],
        ['Ctrl+Shift+G', browser, {key: 'g', keyCode: 71, ctrlKey: true, shiftKey: true}, false],
        ['Ctrl+F in the Desktop app', desktop, {...f, ctrlKey: true}, true],
        ['Ctrl+Shift+F in the Desktop app, sent by its Find menu item', desktop, {...f, ctrlKey: true, shiftKey: true}, true],
        ['plain Ctrl+F in a Desktop app older than 4.7.0', {...desktop, desktopVersion: '4.6.0'}, {...f, ctrlKey: true}, false],
        ['Cmd+F in the Mac Desktop app', macDesktop, {...f, metaKey: true}, true],
        ['Ctrl+Cmd+F in the Mac Desktop app, which toggles full screen', macDesktop, {...f, metaKey: true, ctrlKey: true}, false],
    ])('%s', (_, agent, init, expected) => {
        jest.mocked(UserAgent.isMac).mockReturnValue(agent.mac);
        jest.mocked(UserAgent.isMacApp).mockReturnValue(agent.macApp);
        jest.mocked(UserAgent.isDesktopApp).mockReturnValue(agent.desktop);
        jest.mocked(UserAgent.getDesktopVersion).mockReturnValue(agent.desktopVersion);

        expect(Keyboard.isSearchShortcut(new KeyboardEvent('keydown', init))).toBe(expected);
    });
});

describe('isKeyPressed', () => {
    test('Key match is used over keyCode if it exists', () => {
        for (const data of [
            {
                event: new KeyboardEvent('keydown', {key: '/', keyCode: 55}),
                key: ['/', 191],
                valid: true,
            },
            {
                event: new KeyboardEvent('keydown', {key: 'ù', keyCode: 191}),
                key: ['/', 191],
                valid: true,
            },
        ]) {
            expect(Keyboard.isKeyPressed(data.event, data.key as [string, number])).toEqual(data.valid);
        }
    });

    test('Key match works for both uppercase and lower case', () => {
        for (const data of [
            {
                event: new KeyboardEvent('keydown', {key: 'A', keyCode: 65, code: 'KeyA'}),
                key: ['a', 65],
                valid: true,
            },
            {
                event: new KeyboardEvent('keydown', {key: 'a', keyCode: 65, code: 'KeyA'}),
                key: ['a', 65],
                valid: true,
            },
        ]) {
            expect(Keyboard.isKeyPressed(data.event, data.key as [string, number])).toEqual(data.valid);
        }
    });

    test('KeyCode is used for dead letter keys', () => {
        for (const data of [
            {
                event: new KeyboardEvent('keydown', {key: 'Dead', keyCode: 222}),
                key: ['', 222],
                valid: true,
            },
            {
                event: new KeyboardEvent('keydown', {key: 'Dead', keyCode: 222}),
                key: ['not-used-field', 222],
                valid: true,
            },
            {
                event: new KeyboardEvent('keydown', {key: 'Dead', keyCode: 222}),
                key: [null, 222],
                valid: true,
            },
            {
                event: new KeyboardEvent('keydown', {key: 'Dead', keyCode: 222}),
                key: [null, 223],
                valid: false,
            },
        ]) {
            expect(Keyboard.isKeyPressed(data.event, data.key as [string, number])).toEqual(data.valid);
        }
    });

    test('KeyCode is used for unidentified keys', () => {
        for (const data of [
            {
                event: new KeyboardEvent('keydown', {key: 'Unidentified', keyCode: 2220, code: 'Unidentified'}),
                key: ['', 2220],
                valid: true,
            },
            {
                event: new KeyboardEvent('keydown', {key: 'Unidentified', keyCode: 2220, code: 'Unidentified'}),
                key: ['not-used-field', 2220],
                valid: true,
            },
            {
                event: new KeyboardEvent('keydown', {key: 'Unidentified', keyCode: 2220, code: 'Unidentified'}),
                key: [null, 2220],
                valid: true,
            },
            {
                event: new KeyboardEvent('keydown', {key: 'Unidentified', keyCode: 2220, code: 'Unidentified'}),
                key: [null, 2221],
                valid: false,
            },
        ]) {
            expect(Keyboard.isKeyPressed(data.event, data.key as [string, number])).toEqual(data.valid);
        }
    });

    test('KeyCode is used for undefined keys', () => {
        for (const data of [
            {
                event: {keyCode: 2221},
                key: ['', 2221],
                valid: true,
            },
            {
                event: {keyCode: 2221},
                key: ['not-used-field', 2221],
                valid: true,
            },
            {
                event: {keyCode: 2221},
                key: [null, 2221],
                valid: true,
            },
            {
                event: {keyCode: 2221},
                key: [null, 2222],
                valid: false,
            },
        ]) {
            expect(Keyboard.isKeyPressed(data.event as KeyboardEvent, data.key as [string, number])).toEqual(data.valid);
        }
    });

    test('keyCode is used for determining if it exists', () => {
        for (const data of [
            {
                event: {key: 'a', keyCode: 65},
                key: ['k', 65],
                valid: true,
            },
            {
                event: {key: 'b', keyCode: 66},
                key: ['y', 66],
                valid: true,
            },
        ]) {
            expect(Keyboard.isKeyPressed(data.event as KeyboardEvent, data.key as [string, number])).toEqual(data.valid);
        }
    });

    test('key should be tested as fallback for different layout of english keyboards', () => {
        //key will be k for keyboards like dvorak but code will be keyV as `v` is pressed
        const event = {key: 'k', code: 'KeyV'};
        const key: [string, number] = ['k', 2221];
        expect(Keyboard.isKeyPressed(event as KeyboardEvent, key)).toEqual(true);
    });
});
