// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {act, renderHookWithContext} from 'tests/react_testing_utils';
import {Constants} from 'utils/constants';

import useSidebarClickGuard from './use_sidebar_click_guard';

describe('useSidebarClickGuard', () => {
    beforeEach(() => {
        jest.useFakeTimers();
    });

    afterEach(() => {
        jest.useRealTimers();
    });

    test('allows clicks while the sidebar stays open or closed', () => {
        const {result, replaceStoreState} = renderHookWithContext(() => useSidebarClickGuard(), {views: {rhs: {isSidebarOpen: false}}});
        expect(result.current).toBe(true);

        replaceStoreState({views: {rhs: {isSidebarOpen: true}}});
        expect(result.current).toBe(true);
    });

    test('ignores clicks for a moment after the sidebar closes', () => {
        const {result, replaceStoreState} = renderHookWithContext(() => useSidebarClickGuard(), {views: {rhs: {isSidebarOpen: true}}});

        replaceStoreState({views: {rhs: {isSidebarOpen: false}}});
        expect(result.current).toBe(false);

        act(() => {
            jest.advanceTimersByTime(Constants.CHANNEL_HEADER_BUTTON_DISABLE_TIMEOUT - 1);
        });
        expect(result.current).toBe(false);

        act(() => {
            jest.advanceTimersByTime(1);
        });
        expect(result.current).toBe(true);
    });
});
