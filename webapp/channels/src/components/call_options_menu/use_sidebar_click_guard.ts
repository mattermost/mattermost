// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useEffect, useRef, useState} from 'react';
import {useSelector} from 'react-redux';

import {Constants} from 'utils/constants';

import type {GlobalState} from 'types/store';

/**
 * Returns false for a moment after the right-hand sidebar closes. The call button then sits where the sidebar's
 * close button was, and a quick second click would otherwise start a call by accident.
 */
export default function useSidebarClickGuard(): boolean {
    const sidebarOpen = useSelector((state: GlobalState) => state.views.rhs.isSidebarOpen);
    const [clickEnabled, setClickEnabled] = useState(true);
    const prevSidebarOpen = useRef(sidebarOpen);

    useEffect(() => {
        const closed = prevSidebarOpen.current && !sidebarOpen;
        prevSidebarOpen.current = sidebarOpen;
        if (!closed) {
            return undefined;
        }

        setClickEnabled(false);
        const timer = window.setTimeout(() => setClickEnabled(true), Constants.CHANNEL_HEADER_BUTTON_DISABLE_TIMEOUT);
        return () => {
            window.clearTimeout(timer);
            setClickEnabled(true);
        };
    }, [sidebarOpen]);

    return clickEnabled;
}
