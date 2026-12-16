// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useState} from 'react';
import {useSelector} from 'react-redux';

import useDidUpdate from 'components/common/hooks/useDidUpdate';

import {Constants} from 'utils/constants';

import type {GlobalState} from 'types/store';

/**
 * Returns true for a moment after the right-hand sidebar closes. The call button then sits where the sidebar's
 * close button was, and a quick second click would otherwise start a call by accident.
 */
export default function useRhsJustClosed(): boolean {
    const rhsOpen = useSelector((state: GlobalState) => state.views.rhs.isSidebarOpen);
    const [justClosed, setJustClosed] = useState(false);

    // A boolean that changed and is now false has just gone from open to closed.
    useDidUpdate(() => {
        if (rhsOpen) {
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
