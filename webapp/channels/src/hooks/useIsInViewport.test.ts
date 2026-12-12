// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {act, renderHook} from '@testing-library/react';

import {useIsInViewport} from './useIsInViewport';

describe('useIsInViewport', () => {
    let observerCallback: IntersectionObserverCallback;
    const observe = jest.fn();
    const disconnect = jest.fn();
    const originalObserver = window.IntersectionObserver;

    beforeEach(() => {
        jest.clearAllMocks();
        window.IntersectionObserver = jest.fn((callback: IntersectionObserverCallback) => {
            observerCallback = callback;
            return {observe, disconnect} as unknown as IntersectionObserver;
        }) as unknown as typeof IntersectionObserver;
    });

    afterEach(() => {
        window.IntersectionObserver = originalObserver;
    });

    const ref = {current: document.createElement('div')};

    const report = (isIntersecting: boolean) => {
        act(() => {
            observerCallback([{isIntersecting} as IntersectionObserverEntry], {} as IntersectionObserver);
        });
    };

    it('should follow the observer once enabled', () => {
        const {result} = renderHook(() => useIsInViewport(ref, true));

        expect(observe).toHaveBeenCalledWith(ref.current);
        expect(result.current).toBe(true);

        report(false);
        expect(result.current).toBe(false);

        report(true);
        expect(result.current).toBe(true);
    });

    it('should be false and not observe when disabled', () => {
        const {result} = renderHook(() => useIsInViewport(ref, false));

        expect(window.IntersectionObserver).not.toHaveBeenCalled();
        expect(result.current).toBe(false);
    });

    it('should disconnect when disabled or unmounted', () => {
        const {rerender, unmount} = renderHook(({enabled}) => useIsInViewport(ref, enabled), {initialProps: {enabled: true}});

        rerender({enabled: false});
        expect(disconnect).toHaveBeenCalledTimes(1);

        rerender({enabled: true});
        unmount();
        expect(disconnect).toHaveBeenCalledTimes(2);
    });

    it('should fail closed when IntersectionObserver is unavailable', () => {
        // @ts-expect-error simulating an environment without IntersectionObserver
        delete window.IntersectionObserver;

        const {result} = renderHook(() => useIsInViewport(ref, true));

        expect(result.current).toBe(true);
    });
});
