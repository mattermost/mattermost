// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {act, renderHook} from '@testing-library/react';

import useCopyText from './useCopyText';

describe('components/common/hooks/useCopyText', () => {
    const writeText = jest.fn();

    beforeEach(() => {
        jest.useFakeTimers();
        writeText.mockReset().mockResolvedValue(undefined);
        Object.defineProperty(navigator, 'clipboard', {configurable: true, value: {writeText}});
    });

    afterEach(() => {
        jest.useRealTimers();
        Object.defineProperty(navigator, 'clipboard', {configurable: true, value: undefined});
    });

    test('should copy the text given up front and reset after the timeout', async () => {
        const {result} = renderHook(() => useCopyText({text: 'up front', successCopyTimeout: 1000}));

        await act(async () => result.current.onClick());

        expect(writeText).toHaveBeenCalledWith('up front');
        expect(result.current.copiedRecently).toBe(true);
        expect(result.current.copyError).toBe(false);

        act(() => {
            jest.advanceTimersByTime(999);
        });
        expect(result.current.copiedRecently).toBe(true);

        act(() => {
            jest.advanceTimersByTime(1);
        });
        expect(result.current.copiedRecently).toBe(false);
    });

    test('should copy text given at call time', async () => {
        const {result} = renderHook(() => useCopyText());

        await act(async () => result.current.copy('at call time'));

        expect(writeText).toHaveBeenCalledWith('at call time');
        expect(result.current.copiedRecently).toBe(true);
    });

    test('should report a failed copy and reset after the timeout', async () => {
        writeText.mockRejectedValue(new Error('denied'));
        const {result} = renderHook(() => useCopyText({successCopyTimeout: 1000}));

        await act(async () => result.current.copy('text'));

        expect(result.current.copiedRecently).toBe(false);
        expect(result.current.copyError).toBe(true);

        act(() => {
            jest.advanceTimersByTime(1000);
        });
        expect(result.current.copyError).toBe(false);
    });

    test('should clear a previous error after a successful copy', async () => {
        writeText.mockRejectedValueOnce(new Error('denied'));
        const {result} = renderHook(() => useCopyText());

        await act(async () => result.current.copy('text'));
        expect(result.current.copyError).toBe(true);

        await act(async () => result.current.copy('text'));
        expect(result.current.copyError).toBe(false);
        expect(result.current.copiedRecently).toBe(true);
    });

    test('should restart the timeout when copying again', async () => {
        const {result} = renderHook(() => useCopyText({successCopyTimeout: 1000}));

        await act(async () => result.current.copy('first'));
        act(() => {
            jest.advanceTimersByTime(600);
        });
        await act(async () => result.current.copy('second'));
        act(() => {
            jest.advanceTimersByTime(600);
        });

        expect(result.current.copiedRecently).toBe(true);

        act(() => {
            jest.advanceTimersByTime(400);
        });
        expect(result.current.copiedRecently).toBe(false);
    });

    test('should still expire feedback while a retry is pending', async () => {
        const {result} = renderHook(() => useCopyText({successCopyTimeout: 1000}));

        await act(async () => result.current.copy('first'));
        expect(result.current.copiedRecently).toBe(true);

        writeText.mockImplementation(() => new Promise<void>(() => {}));
        act(() => {
            result.current.copy('second');
            jest.advanceTimersByTime(1000);
        });

        expect(result.current.copiedRecently).toBe(false);
    });

    test('should time feedback from the last of overlapping copies', async () => {
        const finishWrites: Array<() => void> = [];
        writeText.mockImplementation(() => new Promise<void>((resolve) => finishWrites.push(resolve)));
        const {result} = renderHook(() => useCopyText({successCopyTimeout: 1000}));

        act(() => {
            result.current.copy('first');
            result.current.copy('second');
        });
        await act(async () => finishWrites[0]());
        act(() => {
            jest.advanceTimersByTime(600);
        });
        await act(async () => finishWrites[1]());
        act(() => {
            jest.advanceTimersByTime(600);
        });

        expect(result.current.copiedRecently).toBe(true);

        act(() => {
            jest.advanceTimersByTime(400);
        });
        expect(result.current.copiedRecently).toBe(false);
    });
});
