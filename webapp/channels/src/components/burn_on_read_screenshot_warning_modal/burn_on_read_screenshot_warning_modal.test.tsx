// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {fireEvent, renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import BurnOnReadScreenshotWarningModal from './burn_on_read_screenshot_warning_modal';

describe('BurnOnReadScreenshotWarningModal', () => {
    const baseProps = {
        show: true,
        onConfirm: jest.fn(),
    };

    it('should render title and body text', () => {
        renderWithContext(<BurnOnReadScreenshotWarningModal {...baseProps}/>);

        expect(screen.getByText('Screenshot detected')).toBeInTheDocument();
        expect(screen.getByText(/may violate your organization's data handling policy/)).toBeInTheDocument();
    });

    it('should not render when show is false', () => {
        renderWithContext(
            <BurnOnReadScreenshotWarningModal
                {...baseProps}
                show={false}
            />,
        );

        expect(screen.queryByText('Screenshot detected')).not.toBeInTheDocument();
    });

    it('should call onConfirm when acknowledge button is clicked', async () => {
        const onConfirm = jest.fn();
        renderWithContext(
            <BurnOnReadScreenshotWarningModal
                {...baseProps}
                onConfirm={onConfirm}
            />,
        );

        await userEvent.click(screen.getByText('I Understand'));

        expect(onConfirm).toHaveBeenCalled();
    });

    it('should close on Escape', () => {
        const onConfirm = jest.fn();
        renderWithContext(
            <BurnOnReadScreenshotWarningModal
                {...baseProps}
                onConfirm={onConfirm}
            />,
        );

        // react-overlays closes on keyCode 27, which userEvent leaves at 0.
        fireEvent.keyDown(document, {key: 'Escape', keyCode: 27});

        expect(onConfirm).toHaveBeenCalled();
    });

    it('should close on Enter', async () => {
        const onConfirm = jest.fn();
        renderWithContext(
            <BurnOnReadScreenshotWarningModal
                {...baseProps}
                onConfirm={onConfirm}
            />,
        );

        await userEvent.keyboard('{Enter}');

        expect(onConfirm).toHaveBeenCalled();
    });

    it('should not render a close button', () => {
        const {container} = renderWithContext(<BurnOnReadScreenshotWarningModal {...baseProps}/>);

        expect(container.querySelector('.close')).not.toBeInTheDocument();
    });

    it('should render the opaque backdrop', () => {
        const {container} = renderWithContext(<BurnOnReadScreenshotWarningModal {...baseProps}/>);

        const backdrop = container.ownerDocument.querySelector('.BurnOnReadScreenshotWarningModal__backdrop');
        expect(backdrop).toBeInTheDocument();
    });
});
