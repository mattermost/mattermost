// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {Client4} from 'mattermost-redux/client';

import InitialLoadingScreen from 'components/initial_loading_screen';

import {reloadPage} from 'utils/browser_utils';
import {
    claimAutoReload,
    fetchServerVersionAndBuild,
    getVersionAndBuild,
    isChunkLoadError,
    randomDelay,
    reportChunkLoadError,
} from 'utils/chunk_load';
import type {ChunkLoadError} from 'utils/chunk_load';

import './chunk_load_error_boundary.scss';

type Props = {
    children: React.ReactNode;

    // Shown in place of children after a chunk fails to download
    fallback: React.ReactNode;
};

type State = {
    error?: Error;
};

export default class ChunkLoadErrorBoundary extends React.PureComponent<Props, State> {
    private readonly pageVersion = getVersionAndBuild(Client4.getServerVersion());
    private reloadTimeout?: number;
    private unmounted = false;

    state: State = {};

    static getDerivedStateFromError(error: Error): State {
        return {error};
    }

    componentDidCatch(error: Error) {
        if (isChunkLoadError(error)) {
            this.handleChunkLoadError(error);
        }
    }

    componentWillUnmount() {
        this.unmounted = true;
        window.clearTimeout(this.reloadTimeout);
    }

    handleChunkLoadError = async (error: ChunkLoadError) => {
        InitialLoadingScreen.hide();

        // The browser can't see why a download failed, so only a server upgrade since this page loaded justifies reloading on its own.
        const serverVersion = await fetchServerVersionAndBuild();
        if (this.unmounted) {
            return;
        }

        const autoReload = Boolean(this.pageVersion && serverVersion && serverVersion !== this.pageVersion) && claimAutoReload();

        reportChunkLoadError(error, autoReload);

        if (autoReload) {
            this.reloadTimeout = window.setTimeout(reloadPage, randomDelay(5000, 30000));
        }
    };

    render() {
        const {error} = this.state;

        if (!error) {
            return this.props.children;
        }

        if (!isChunkLoadError(error)) {
            throw error;
        }

        return (
            <div
                className='ChunkLoadErrorBoundary'
                role='alert'
            >
                {this.props.fallback}
            </div>
        );
    }
}
