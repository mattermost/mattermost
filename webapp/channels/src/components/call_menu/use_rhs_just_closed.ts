// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useEffect, useRef, useState} from 'react';
import {useSelector} from 'react-redux';

import {Constants} from 'utils/constants';

import type {GlobalState} from 'types/store';

/**
 * Returns true for a moment after the right-hand sidebar closes. The call button then sits where the sidebar's
 * close button was, and a quick second click would otherwise start a call by accident.
 */
export default function useRhsJustClosed(): boolean {
    const rhsOpen = useSelector((state: GlobalState) => state.views.rhs.isSidebarOpen);
    const [justClosed, setJustClosed] = useState(false);
    const prevRhsOpen = useRef(rhsOpen);

    useEffect(() => {
        const closed = prevRhsOpen.current && !rhsOpen;
        prevRhsOpen.current = rhsOpen;
        if (!closed) {
            return undefined;
        }

        setJustClosed(true);
        const timer = window.setTimeout(() => setJustClosed(false), Constants.CHANNEL_HEADER_BUTTON_DISABLE_TIMEOUT);
        return () => {
            window.clearTimeout(timer);
            setJustClosed(false);
        };
    }, [rhsOpen]);

    return justClosed;
}
