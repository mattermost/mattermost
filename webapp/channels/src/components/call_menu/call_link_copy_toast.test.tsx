// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {act, fireEvent, renderWithContext, screen} from 'tests/react_testing_utils';

import {CallLinkCopyToast} from './call_link_copy_toast';

describe('CallLinkCopyToast', () => {
    beforeEach(() => {
        jest.useFakeTimers();
    });

    afterEach(() => {
        jest.useRealTimers();
    });

    const renderToast = (copied = true) => {
        const onHide = jest.fn();
        renderWithContext(
            <CallLinkCopyToast
                anchor={null}
                copied={copied}
                onHide={onHide}
            />,
        );
        return onHide;
    };

    const advance = (ms: number) => act(() => {
        jest.advanceTimersByTime(ms);
    });

    test('confirms the link was copied', () => {
        renderToast(true);

        expect(screen.getByRole('status')).toHaveTextContent('Call link copied');
    });

    test('says so when the link could not be copied', () => {
        renderToast(false);

        expect(screen.getByRole('status')).toHaveTextContent('Couldn\'t copy call link');
    });

    test('hides itself after three seconds', () => {
        const onHide = renderToast();

        advance(2999);
        expect(onHide).not.toHaveBeenCalled();
        advance(1);
        expect(onHide).toHaveBeenCalledTimes(1);
    });

    test('hides when its close button is pressed', () => {
        const onHide = renderToast();

        fireEvent.click(screen.getByRole('button', {name: 'Close'}));

        expect(onHide).toHaveBeenCalledTimes(1);
    });

    test('holds while the pointer is over it, then hides after the time it had left', () => {
        const onHide = renderToast();
        const toast = screen.getByRole('status').closest('.CallLinkCopyToast')!;

        advance(1000);
        fireEvent.mouseEnter(toast);
        advance(10000);
        expect(onHide).not.toHaveBeenCalled();

        fireEvent.mouseLeave(toast);
        advance(1999);
        expect(onHide).not.toHaveBeenCalled();
        advance(1);
        expect(onHide).toHaveBeenCalledTimes(1);
    });
});
