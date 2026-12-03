// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {FormattedMessage, defineMessage} from 'react-intl';
import type {MessageTag} from 'react-intl';
import type {RouteComponentProps} from 'react-router-dom';

import {Button} from '@mattermost/compass-ui/components/button';

import AdvancedCreatePost from 'components/advanced_create_post';
import ChannelBanner from 'components/channel_banner/channel_banner';
import ChannelBookmarks from 'components/channel_bookmarks';
import ChannelHeader from 'components/channel_header';
import deferComponentRender from 'components/deferComponentRender';
import {DropOverlayIdCenterChannel, FileUploadOverlay} from 'components/file_upload_overlay/file_upload_overlay';
import PostView from 'components/post_view';

import WebSocketClient from 'client/web_websocket_client';
import type {KindMessages} from 'utils/channel_kind';
import {channelKindMessages} from 'utils/channel_kind_messages';

import {ChannelComposerBanner} from './channel_composer_banner';
import ChannelViewPluginComponent from './channel_view_plugin_component';
import InputLoading from './input_loading';

import type {PropsFromRedux} from './index';

export type Props = PropsFromRedux & RouteComponentProps<{
    team?: string;
    identifier?: string;
    postid?: string;
    subpath?: string;
}>;

/* eslint-disable formatjs/enforce-placeholders -- values are passed where each message is rendered */
const messages = {
    archived: {
        channel: defineMessage<{readonly b: MessageTag}>({
            id: 'channelView.archivedChannel',
            defaultMessage: 'You are viewing an <b>archived channel</b>. New messages cannot be posted.',
        }),
        board: defineMessage<{readonly b: MessageTag}>({
            id: 'channelView.archivedChannel.board',
            defaultMessage: 'You are viewing an <b>archived board</b>. New messages cannot be posted.',
        }),
    },
} satisfies Record<string, KindMessages>;
/* eslint-enable formatjs/enforce-placeholders */

type State = {
    channelId: string;
    url: string;
    focusedPostId?: string;
    deferredPostView: any;
    waitForLoader: boolean;
};

export default class ChannelView extends React.PureComponent<Props, State> {
    public static createDeferredPostView = () => {
        return deferComponentRender(
            PostView,
            <div
                id='post-list'
                className='a11y__region'
                data-a11y-sort-order='1'
                data-a11y-focus-child={true}
                data-a11y-order-reversed={true}
            />,
        );
    };

    static getDerivedStateFromProps(props: Props, state: State) {
        let updatedState = {};
        const focusedPostId = props.match.params.postid;

        if (props.match.url !== state.url && props.channelId !== state.channelId) {
            updatedState = {deferredPostView: ChannelView.createDeferredPostView(), url: props.match.url, focusedPostId};
        }

        if (props.channelId !== state.channelId) {
            updatedState = {...updatedState, channelId: props.channelId, focusedPostId};
        }

        if (focusedPostId && focusedPostId !== state.focusedPostId) {
            updatedState = {...updatedState, focusedPostId};
        }

        if (Object.keys(updatedState).length) {
            return updatedState;
        }

        return null;
    }

    channelViewRef: React.RefObject<HTMLDivElement | null>;

    constructor(props: Props) {
        super(props);

        this.state = {
            url: props.match.url,
            channelId: props.channelId,
            focusedPostId: props.match.params.postid,
            deferredPostView: ChannelView.createDeferredPostView(),
            waitForLoader: false,
        };

        this.channelViewRef = React.createRef();
    }

    onClickCloseChannel = () => {
        this.props.goToLastViewedChannel();
    };

    onUpdateInputShowLoader = (v: boolean) => {
        this.setState({waitForLoader: v});
    };

    componentDidMount() {
        this.props.loadPostAttributeFields(this.props.channelId);
        this.redirectUnhandledSubpath();
    }

    componentDidUpdate(prevProps: Props) {
        // TODO: debounce
        if (prevProps.channelId !== this.props.channelId) {
            WebSocketClient.updateActiveChannel(this.props.channelId);
            this.props.loadPostAttributeFields(this.props.channelId);
        }

        // If we're restricting direct messages and the value is not yet set, fetch it
        if (this.props.canRestrictDirectMessage && this.props.restrictDirectMessage === undefined) {
            this.props.fetchIsRestrictedDM(this.props.channelId);
        }

        this.redirectUnhandledSubpath();
    }

    // Until the route's channel is current, channelViewPluginComponent still reflects the previous channel.
    isRouteChannelCurrent = () => {
        const {match, channelId, channelName, teamUrl} = this.props;
        const identifier = match.params.identifier?.toLowerCase();
        return Boolean(channelId) &&
            teamUrl === `/${match.params.team}` &&
            (identifier === channelName.toLowerCase() || identifier === channelId.toLowerCase());
    };

    getHandledSubpath = () => {
        const {match, channelViewPluginComponent} = this.props;
        if (!channelViewPluginComponent?.handlesSubpaths) {
            return undefined;
        }
        return (this.isRouteChannelCurrent() && match.params.subpath) || '';
    };

    redirectUnhandledSubpath = () => {
        const {match, history, channelViewPluginComponent, pluginsLoaded} = this.props;
        if (match.params.subpath && pluginsLoaded && !channelViewPluginComponent?.handlesSubpaths && this.isRouteChannelCurrent()) {
            history.replace(`/${match.params.team}/channels/${match.params.identifier}`);
        }
    };

    render() {
        const {channelViewPluginComponent} = this.props;
        const {focusedPostId} = this.state;

        let center: React.ReactNode;
        if (channelViewPluginComponent) {
            const subpath = this.getHandledSubpath();
            center = (
                <ChannelViewPluginComponent
                    registration={channelViewPluginComponent}
                    channelId={this.props.channelId}
                    focusedPostId={subpath ? undefined : focusedPostId}
                    subpath={subpath}
                />
            );
        }

        let createPost;
        if (this.props.deactivatedChannel) {
            createPost = (
                <div
                    className='post-create__container AdvancedTextEditor__ctr'
                    id='post-create'
                >
                    <div
                        className='channel-archived__message'
                    >
                        <FormattedMessage
                            id='channelView.archivedChannelWithDeactivatedUser'
                            defaultMessage='You are viewing an archived channel with a <b>deactivated user</b>. New messages cannot be posted.'
                            values={{
                                b: (chunks) => <b>{chunks}</b>,
                            }}
                        />
                        <Button
                            emphasis='primary'
                            className='channel-archived__close-btn'
                            onClick={this.onClickCloseChannel}
                        >
                            <FormattedMessage
                                id='center_panel.archived.closeChannel'
                                defaultMessage='Close Channel'
                            />
                        </Button>
                    </div>
                </div>
            );
        } else if (this.props.channelIsArchived) {
            createPost = (
                <div
                    className='post-create__container'
                    id='post-create'
                >
                    <div
                        id='channelArchivedMessage'
                        className='channel-archived__message'
                    >
                        <FormattedMessage
                            {...messages.archived[this.props.channelKind]}
                            values={{
                                b: (chunks) => <b>{chunks}</b>,
                            }}
                        />
                        <Button
                            emphasis='primary'
                            className='channel-archived__close-btn'
                            onClick={this.onClickCloseChannel}
                        >
                            <FormattedMessage {...channelKindMessages.closeChannel[this.props.channelKind]}/>
                        </Button>
                    </div>
                </div>
            );
        } else if (this.props.restrictDirectMessage) {
            createPost = (
                <div
                    className='post-create__container'
                    id='post-create'
                >
                    <div
                        id='noSharedTeamMessage'
                        className='channel-archived__message'
                    >
                        <FormattedMessage
                            id='channelView.noSharedTeam'
                            defaultMessage='You no longer have any teams in common with this user. New messages cannot be posted.'
                        />
                        <Button
                            emphasis='primary'
                            className='channel-archived__close-btn'
                            onClick={this.onClickCloseChannel}
                        >
                            <FormattedMessage
                                id='center_panel.noSharedTeam.closeChannel'
                                defaultMessage='Close Channel'
                            />
                        </Button>
                    </div>
                </div>
            );
        } else if (this.props.missingChannelRole || this.state.waitForLoader) {
            createPost = <InputLoading updateWaitForLoader={this.onUpdateInputShowLoader}/>;
        } else {
            createPost = (
                <div
                    id='post-create'
                    data-testid='post-create'
                    className='post-create__container AdvancedTextEditor__ctr'
                >
                    <ChannelComposerBanner channelId={this.props.channelId}/>
                    <AdvancedCreatePost/>
                </div>
            );
        }

        if (!center) {
            const DeferredPostView = this.state.deferredPostView;
            center = (
                <>
                    <DeferredPostView
                        channelId={this.props.channelId}
                        focusedPostId={focusedPostId}
                    />
                    {createPost}
                </>
            );
        }

        return (
            <div
                ref={this.channelViewRef}
                id='app-content'
                className='app__content'
            >
                {!channelViewPluginComponent && (
                    <FileUploadOverlay
                        overlayType='center'
                        id={DropOverlayIdCenterChannel}
                    />
                )}
                <ChannelHeader key='channelHeader'/>
                <ChannelBanner
                    key='channelBanner'
                    channelId={this.props.channelId}
                />
                {this.props.isChannelBookmarksEnabled && (
                    <ChannelBookmarks
                        key='channelBookmarks'
                        channelId={this.props.channelId}
                    />
                )}
                {center}
            </div>
        );
    }
}
