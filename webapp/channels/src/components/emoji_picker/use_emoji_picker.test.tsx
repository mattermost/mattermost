// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {act, renderWithContext, screen} from 'tests/react_testing_utils';
import {WindowSizes} from 'utils/constants';

import useEmojiPicker, {getTransformOrigin} from './use_emoji_picker';

describe('getTransformOrigin', () => {
    test.each([
        ['top', 'center bottom'],
        ['top-start', 'left bottom'],
        ['top-end', 'right bottom'],
        ['bottom', 'center top'],
        ['bottom-start', 'left top'],
        ['bottom-end', 'right top'],
        ['left', 'right center'],
        ['left-start', 'right center'],
        ['left-end', 'right center'],
        ['right', 'left center'],
        ['right-start', 'left center'],
        ['right-end', 'left center'],
    ])('should keep the edge nearest the trigger fixed for %s', (placement, expected) => {
        expect(getTransformOrigin(placement)).toBe(expected);
    });
});

describe('useEmojiPicker', () => {
    function Harness({open}: {open: boolean}) {
        const {emojiPicker} = useEmojiPicker({
            showEmojiPicker: open,
            setShowEmojiPicker: jest.fn(),
            onEmojiClick: jest.fn(),
        });

        return <>{emojiPicker}</>;
    }

    const mobileState = {views: {browser: {windowSize: WindowSizes.MOBILE_VIEW}}};
    const desktopState = {views: {browser: {windowSize: WindowSizes.DESKTOP_VIEW}}};

    test('should not leave a closed picker mounted when the window grows from mobile to desktop', () => {
        const {rerender, updateStoreState} = renderWithContext(<Harness open={false} />, mobileState);

        rerender(<Harness open={true} />);
        expect(screen.getByRole('dialog')).toBeInTheDocument();

        rerender(<Harness open={false} />);
        expect(screen.queryByRole('dialog')).not.toBeInTheDocument();

        act(() => updateStoreState(desktopState));

        expect(document.querySelector('.emoji-picker-overlay')).not.toBeInTheDocument();
    });
});
