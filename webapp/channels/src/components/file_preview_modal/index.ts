// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {connect} from 'react-redux';

import type {Post} from '@mattermost/types/posts';

import {getConfig} from 'mattermost-redux/selectors/entities/general';
import {getPost} from 'mattermost-redux/selectors/entities/posts';

import {isRevealedBurnOnReadForRecipient} from 'selectors/burn_on_read_posts';
import {getIsMobileView} from 'selectors/views/browser';

import {makeAsyncComponent} from 'components/async_load';

import {canDownloadFiles} from 'utils/file_utils';

import type {GlobalState} from 'types/store';

import type {Props} from './file_preview_modal';

const FilePreviewModal = makeAsyncComponent<Props>('FilePreviewModal', () => import('./file_preview_modal'));

type OwnProps = {
    post?: Post;
    postId?: string;
};

export function mapStateToProps(state: GlobalState, ownProps: OwnProps) {
    const config = getConfig(state);
    const post = ownProps.post || getPost(state, ownProps.postId || '');

    return {
        canDownloadFiles: canDownloadFiles(config),
        enablePublicLink: config.EnablePublicLink === 'true',
        isMobileView: getIsMobileView(state),
        isRevealedBurnOnRead: isRevealedBurnOnReadForRecipient(state, post),
        pluginFilePreviewComponents: state.plugins.components.FilePreview,
        post,
    };
}

export default connect(mapStateToProps)(FilePreviewModal);
