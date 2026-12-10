// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {Provider} from 'react-redux';
import {Router} from 'react-router-dom';

import store from 'stores/redux_store';

import {makeAsyncComponent} from 'components/async_load';
import ChunkLoadErrorBoundary from 'components/chunk_load_error_boundary';
import PlainChunkLoadErrorScreen from 'components/chunk_load_error_boundary/plain_chunk_load_error_screen';

import {getHistory} from 'utils/browser_history';

const Root = makeAsyncComponent('Root', () => import('components/root'));

const App = () => {
    return (
        <Provider store={store}>
            <Router history={getHistory()}>
                <ChunkLoadErrorBoundary fallback={<PlainChunkLoadErrorScreen/>}>
                    <Root/>
                </ChunkLoadErrorBoundary>
            </Router>
        </Provider>
    );
};

export default React.memo(App);
