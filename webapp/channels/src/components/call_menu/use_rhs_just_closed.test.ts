// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {act, renderHookWithContext} from 'tests/react_testing_utils';
import {Constants} from 'utils/constants';

import useRhsJustClosed from './use_rhs_just_closed';

describe('useRhsJustClosed', () => {
    beforeEach(() => {
        jest.useFakeTimers();
    });

    afterEach(() => {
        jest.useRealTimers();
    });

    test('stays false while the sidebar stays open or closed', () => {
        const {result, replaceStoreState} = renderHookWithContext(() => useRhsJustClosed(), {views: {rhs: {isSidebarOpen: false}}});
        expect(result.current).toBe(false);

        replaceStoreState({views: {rhs: {isSidebarOpen: true}}});
        expect(result.current).toBe(false);
    });

    test('is true for a moment after the sidebar closes', () => {
        const {result, replaceStoreState} = renderHookWithContext(() => useRhsJustClosed(), {views: {rhs: {isSidebarOpen: true}}});

        replaceStoreState({views: {rhs: {isSidebarOpen: false}}});
        expect(result.current).toBe(true);

        act(() => {
            jest.advanceTimersByTime(Constants.CHANNEL_HEADER_BUTTON_DISABLE_TIMEOUT - 1);
        });
        expect(result.current).toBe(true);

        act(() => {
            jest.advanceTimersByTime(1);
        });
        expect(result.current).toBe(false);
    });
});
