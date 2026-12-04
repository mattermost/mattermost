// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen, fireEvent} from 'tests/react_testing_utils';

import TokenExpiryPicker from './token_expiry_picker';

describe('TokenExpiryPicker', () => {
    const renderPicker = (onParentKeyDown: jest.Mock, onPresetChange = jest.fn()) => {
        renderWithContext(
            // eslint-disable-next-line jsx-a11y/no-static-element-interactions
            <div onKeyDown={onParentKeyDown}>
                <TokenExpiryPicker
                    idPrefix='test'
                    expiryPreset='none'
                    customExpiryDate=''
                    maxLifetimeDays={0}
                    enforceExpiry={false}
                    onPresetChange={onPresetChange}
                    onCustomDateChange={jest.fn()}
                />
            </div>,
        );
        return screen.getByRole('combobox');
    };

    test('reports the chosen preset', () => {
        const onPresetChange = jest.fn();
        const trigger = renderPicker(jest.fn(), onPresetChange);

        fireEvent.click(trigger);
        fireEvent.pointerUp(screen.getByRole('option', {name: '30 days'}));

        expect(onPresetChange).toHaveBeenCalledWith('30d');
    });

    test('Escape closes only the open menu and is not passed on to a surrounding modal', () => {
        const onParentKeyDown = jest.fn();
        const trigger = renderPicker(onParentKeyDown);

        fireEvent.click(trigger);
        expect(trigger).toHaveAttribute('aria-expanded', 'true');

        fireEvent.keyDown(trigger, {key: 'Escape'});

        expect(trigger).toHaveAttribute('aria-expanded', 'false');
        expect(onParentKeyDown).not.toHaveBeenCalled();
    });

    test('Escape reaches the surrounding modal when the menu is closed', () => {
        const onParentKeyDown = jest.fn();
        const trigger = renderPicker(onParentKeyDown);

        fireEvent.keyDown(trigger, {key: 'Escape'});

        expect(onParentKeyDown).toHaveBeenCalledTimes(1);
    });
});
