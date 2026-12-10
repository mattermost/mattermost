// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/* eslint-disable formatjs/no-literal-string-in-jsx -- shown before translations load */

import React from 'react';

import {reloadPage} from 'utils/browser_utils';

// Shown when the app's root fails to download, before translations and the theme are available.
export default function PlainChunkLoadErrorScreen() {
    return (
        <div className='ChunkLoadErrorBoundary__plain'>
            <h1>{"The app couldn't finish loading"}</h1>
            <p>{'Part of the app failed to download. Reload the page to try again.'}</p>
            <button
                type='button'
                onClick={reloadPage}
            >
                {'Reload'}
            </button>
        </div>
    );
}
