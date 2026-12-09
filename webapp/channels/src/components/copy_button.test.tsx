// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {defineMessage} from 'react-intl';

import {act, fireEvent, renderWithContext, screen} from 'tests/react_testing_utils';

import CopyButton from './copy_button';

describe('components/CopyButton', () => {
    const writeText = jest.fn();
    const copyTokenLabel = defineMessage({id: 'integrations.copy_token', defaultMessage: 'Copy Token'});

    beforeEach(() => {
        writeText.mockReset().mockResolvedValue(undefined);
        Object.defineProperty(navigator, 'clipboard', {configurable: true, value: {writeText}});
    });

    afterEach(() => {
        Object.defineProperty(navigator, 'clipboard', {configurable: true, value: undefined});
    });

    test('should copy the content and confirm it until the feedback period ends', async () => {
        jest.useFakeTimers();

        try {
            renderWithContext(
                <CopyButton
                    content='secret-token'
                    label={copyTokenLabel}
                    iconButtonProps={{size: 'x-small'}}
                />,
            );

            fireEvent.click(screen.getByRole('button', {name: 'Copy Token'}));
            await act(async () => {});

            expect(writeText).toHaveBeenCalledWith('secret-token');
            expect(screen.getByRole('button', {name: 'Copied'})).toBeInTheDocument();

            act(() => {
                jest.advanceTimersByTime(2000);
            });

            expect(screen.getByRole('button', {name: 'Copy Token'})).toBeInTheDocument();
        } finally {
            jest.useRealTimers();
        }
    });

    test('should show an error instead of confirming when the copy fails', async () => {
        writeText.mockRejectedValue(new Error('denied'));
        renderWithContext(
            <CopyButton
                content='secret-token'
                label={copyTokenLabel}
                iconButtonProps={{size: 'x-small'}}
            />,
        );

        fireEvent.click(screen.getByRole('button', {name: 'Copy Token'}));

        expect(await screen.findByRole('button', {name: 'Copy failed'})).toBeInTheDocument();
        expect(screen.queryByRole('button', {name: 'Copied'})).not.toBeInTheDocument();
    });

    test('should only confirm the copy once the clipboard write finishes', async () => {
        let finishWrite: () => void = () => {};
        writeText.mockReturnValue(
            new Promise<void>((resolve) => {
                finishWrite = resolve;
            }),
        );
        renderWithContext(
            <CopyButton
                content='secret-token'
                label={copyTokenLabel}
                iconButtonProps={{size: 'x-small'}}
            />,
        );

        fireEvent.click(screen.getByRole('button', {name: 'Copy Token'}));
        await act(async () => {});

        expect(screen.getByRole('button', {name: 'Copy Token'})).toBeInTheDocument();

        await act(async () => finishWrite());

        expect(screen.getByRole('button', {name: 'Copied'})).toBeInTheDocument();
    });

    test('should label the inline code block control by content type and confirm a copy', async () => {
        const {rerender} = renderWithContext(<CopyButton content='const a = 1;' />);

        expect(screen.getByRole('button', {name: 'Copy code'})).toBeInTheDocument();

        rerender(
            <CopyButton
                content='plain text'
                isForText={true}
            />,
        );

        fireEvent.click(screen.getByRole('button', {name: 'Copy text'}));

        expect(await screen.findByRole('button', {name: 'Copied'})).toBeInTheDocument();
        expect(writeText).toHaveBeenCalledWith('plain text');
    });
});
