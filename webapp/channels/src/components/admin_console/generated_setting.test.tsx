// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import GeneratedSetting from './generated_setting';

describe('components/admin_console/GeneratedSetting', () => {
    const baseProps = {
        id: 'FileSettings.PublicLinkSalt',
        label: 'Public Link Salt:',
        helpText: 'help text',
        value: 'current-value',
        disabled: false,
        setByEnv: false,
    };

    test('regenerates a 32-character URL-safe base64 value', async () => {
        const onChange = jest.fn();
        renderWithContext(
            <GeneratedSetting
                {...baseProps}
                onChange={onChange}
            />,
        );

        await userEvent.click(screen.getByRole('button', {name: 'Regenerate'}));
        await userEvent.click(screen.getByRole('button', {name: 'Regenerate'}));

        expect(onChange).toHaveBeenCalledTimes(2);
        const [[firstId, first], [, second]] = onChange.mock.calls;
        expect(firstId).toBe(baseProps.id);
        expect(first).toMatch(/^[A-Za-z0-9_-]{32}$/);
        expect(second).toMatch(/^[A-Za-z0-9_-]{32}$/);
        expect(second).not.toBe(first);
    });

    test('replaces the base64 characters + and / with - and _', async () => {
        const spy = jest.spyOn(crypto, 'getRandomValues').mockImplementation((array) => {
            const bytes = array as Uint8Array;
            for (let i = 0; i < bytes.length; i += 3) {
                bytes.set([0xfb, 0xff, 0xbf], i);
            }
            return array;
        });
        const onChange = jest.fn();
        renderWithContext(
            <GeneratedSetting
                {...baseProps}
                onChange={onChange}
            />,
        );

        await userEvent.click(screen.getByRole('button', {name: 'Regenerate'}));

        expect(onChange).toHaveBeenCalledWith(baseProps.id, '-_-_'.repeat(8));

        spy.mockRestore();
    });

    test('disables regenerating when the value is set by an environment variable', () => {
        renderWithContext(
            <GeneratedSetting
                {...baseProps}
                setByEnv={true}
                onChange={jest.fn()}
            />,
        );

        expect(screen.getByRole('button', {name: 'Regenerate'})).toBeDisabled();
    });
});
