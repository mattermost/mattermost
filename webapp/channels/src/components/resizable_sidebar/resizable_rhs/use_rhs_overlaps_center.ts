// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type React from 'react';
import {useEffect, useState} from 'react';

import {CENTER_MIN_WIDTH} from '../constants';

/**
 * Whether the RHS has to cover the center channel because there isn't room for both side by side.
 *
 * The room left beside the LHS depends on the team sidebar, the app bar and the LHS width, so it is
 * measured instead of being tied to a window width.
 */
export default function useRhsOverlapsCenter(
    enabled: boolean,
    rightWidthHolderRef: React.RefObject<HTMLElement | null>,
    rhsWidth: number,
) {
    const [overlapsCenter, setOverlapsCenter] = useState(false);

    useEffect(() => {
        const mainWrapper = rightWidthHolderRef.current?.closest<HTMLElement>('.main-wrapper');

        if (!enabled || !mainWrapper || typeof ResizeObserver === 'undefined') {
            setOverlapsCenter(false);
            return undefined;
        }

        const lhs = mainWrapper.querySelector<HTMLElement>('#SidebarContainer');

        const update = () => {
            const roomBesideLhs = mainWrapper.clientWidth - (lhs?.offsetWidth ?? 0);
            setOverlapsCenter(roomBesideLhs - rhsWidth < CENTER_MIN_WIDTH);
        };

        const observer = new ResizeObserver(update);
        observer.observe(mainWrapper);
        if (lhs) {
            observer.observe(lhs);
        }
        update();

        return () => observer.disconnect();
    }, [enabled, rightWidthHolderRef, rhsWidth]);

    return enabled && overlapsCenter;
}
