// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {FormattedMessage} from 'react-intl';

import {EmptyState} from '@mattermost/compass-ui/components/empty-state';

import {reloadPage} from 'utils/browser_utils';

export default function ChunkLoadErrorScreen() {
    return (
        <EmptyState
            titleLevel={1}
            title={
                <FormattedMessage
                    id='chunk_load_error.title'
                    defaultMessage="The app couldn't finish loading"
                />
            }
            description={
                <FormattedMessage
                    id='chunk_load_error.description'
                    defaultMessage='Part of the app failed to download. Reload the page to try again.'
                />
            }
            action={{
                children: (
                    <FormattedMessage
                        id='chunk_load_error.reload'
                        defaultMessage='Reload'
                    />
                ),
                onClick: reloadPage,
            }}
        />
    );
}
