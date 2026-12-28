// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import type {ReactNode} from 'react';

import AlertBanner from 'components/alert_banner';

import type {LoadError} from '../useBackstageListPaging';

type Props = {
    loadError: LoadError;

    /**
     * Shown as a warning when a later page failed, so the list may be incomplete.
     */
    partialMessage: ReactNode;

    /**
     * Shown as an error when nothing could be loaded.
     */
    fullMessage: ReactNode;
};

export default function BackstageLoadErrorBanner({loadError, partialMessage, fullMessage}: Props) {
    if (loadError === 'none') {
        return null;
    }

    return (
        <AlertBanner
            mode={loadError === 'partial' ? 'warning' : 'danger'}
            message={loadError === 'partial' ? partialMessage : fullMessage}
        />
    );
}
