// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {type JSX} from 'react';

import {isAppBinding, type AppBinding} from '@mattermost/types/apps';
import {isMessageAttachmentArray} from '@mattermost/types/message_attachments';
import type {Post, PostEmbed, PostEmbedMapPreview, PostPreviewMetadata} from '@mattermost/types/posts';
import {isArrayOf} from '@mattermost/types/utilities';

import {validateBindings} from 'mattermost-redux/utils/apps';
import {getEmbedFromMetadata, getMapPreviewEmbedsFromMetadata} from 'mattermost-redux/utils/post_utils';

import {hasInteractiveMessageProps} from 'components/block_renderer/translation';
import MapPreviewSourceControls from 'components/code_block/map_preview_source_controls';
import MessageAttachmentList from 'components/post_view/message_attachments/message_attachment_list';
import PostAttachmentOpenGraph from 'components/post_view/post_attachment_opengraph';
import PostImage from 'components/post_view/post_image';
import PostMessagePreview from 'components/post_view/post_message_preview';
import YoutubeVideo from 'components/youtube_video';

import webSocketClient from 'client/web_websocket_client';
import PluggableErrorBoundary from 'plugins/pluggable/error_boundary';
import {injectIntl} from 'utils/inject_intl';
import type {WrappedComponentProps} from 'utils/inject_intl';
import {matchMapPreviewSources} from 'utils/map_preview_source';
import type {TextFormattingOptions} from 'utils/text_formatting';

import type {PostWillRenderEmbedComponent} from 'types/store/plugins';

import EmbeddedBindings from '../embedded_bindings/embedded_bindings';
import InteractiveMessages from '../interactive_messages';

export type Props = {
    post: Post;
    pluginPostWillRenderEmbedComponents?: PostWillRenderEmbedComponent[];
    children?: JSX.Element;
    isEmbedVisible?: boolean;
    options?: Partial<TextFormattingOptions>;
    appsEnabled: boolean;
    mmBlocksEnabled: boolean;
    handleFileDropdownOpened?: (open: boolean) => void;
    actions: {
        toggleEmbedVisibility: (id: string) => void;
    };
};

function mapPreviewKey(embed: PostEmbed) {
    const data = embed.data as Partial<PostEmbedMapPreview> | undefined;
    return `map_preview_${data?.entity_type_id}_${data?.entity_value}_${data?.occurrence_id ?? ''}`;
}

class PostBodyAdditionalContent extends React.PureComponent<Props & WrappedComponentProps> {
    toggleEmbedVisibility = () => {
        this.props.actions.toggleEmbedVisibility(this.props.post.id);
    };

    getEmbed = () => {
        const {metadata} = this.props.post;
        return getEmbedFromMetadata(metadata);
    };

    // Spatial previews ride alongside a link preview instead of replacing it.
    getMapPreviewEmbeds = (primary: PostEmbed | null) => {
        return getMapPreviewEmbedsFromMetadata(this.props.post.metadata).filter((embed) => embed !== primary);
    };

    isEmbedToggleable = (embed: PostEmbed) => {
        const postWillRenderEmbedComponents = this.props.pluginPostWillRenderEmbedComponents || [];
        for (const c of postWillRenderEmbedComponents) {
            if (c.match(embed)) {
                return Boolean(c.toggleable);
            }
        }

        return embed.type === 'image' || (embed.type === 'opengraph' && YoutubeVideo.isYoutubeLink(embed.url));
    };

    renderEmbed = (embed: PostEmbed) => {
        const postWillRenderEmbedComponents = this.props.pluginPostWillRenderEmbedComponents || [];
        for (const c of postWillRenderEmbedComponents) {
            if (c.match(embed)) {
                const Component = c.component;
                const matchedSource = embed.type === 'map_preview' ?
                    matchMapPreviewSources(this.props.post, postWillRenderEmbedComponents).byEmbed.get(embed) :
                    undefined;
                return (embed.type === 'map_preview' || this.props.isEmbedVisible) && (
                    <>
                        <PluggableErrorBoundary pluginId={c.pluginId}>
                            <Component
                                embed={embed}
                                post={this.props.post}
                                webSocketClient={webSocketClient}
                            />
                        </PluggableErrorBoundary>
                        {matchedSource && (
                            <MapPreviewSourceControls
                                code={matchedSource.code}
                                language={matchedSource.language}
                                displayLanguage={matchedSource.displayLanguage}
                            />
                        )}
                    </>
                );
            }
        }
        switch (embed.type) {
        case 'image':
            if (!this.props.isEmbedVisible) {
                return null;
            }

            return (
                <PostImage
                    imageMetadata={this.props.post.metadata.images[embed.url]}
                    link={embed.url}
                    post={this.props.post}
                />
            );

        case 'message_attachment': {
            const attachments = isMessageAttachmentArray(this.props.post.props?.attachments) ? this.props.post.props?.attachments : [];

            return (
                <MessageAttachmentList
                    attachments={attachments}
                    postId={this.props.post.id}
                    options={this.props.options}
                    imagesMetadata={this.props.post.metadata.images}
                />
            );
        }

        case 'opengraph':
            if (YoutubeVideo.isYoutubeLink(embed.url)) {
                if (!this.props.isEmbedVisible) {
                    return null;
                }

                return (
                    <YoutubeVideo
                        postId={this.props.post.id}
                        link={embed.url}
                        show={this.props.isEmbedVisible}
                    />
                );
            }

            return (
                <PostAttachmentOpenGraph
                    postId={this.props.post.id}
                    link={embed.url}
                    isEmbedVisible={this.props.isEmbedVisible}
                    post={this.props.post}
                    toggleEmbedVisibility={this.toggleEmbedVisibility}
                />
            );
        case 'permalink': {
            const permalink = embed.data as PostPreviewMetadata | undefined;
            if (permalink?.post_id) {
                return (
                    <PostMessagePreview
                        metadata={permalink}
                        handleFileDropdownOpened={this.props.handleFileDropdownOpened}
                    />
                );
            }
            return null;
        }
        default:
            return null;
        }
    };

    renderToggle = (prependToggle: boolean) => {
        return (
            <button
                key='toggle'
                className={`style--none post__embed-visibility color--link ${prependToggle ? 'pull-left' : ''}`}
                data-expanded={this.props.isEmbedVisible}
                aria-label={this.props.intl.formatMessage({id: 'accessibility.toggle_embed_visibility', defaultMessage: 'Toggle Embed Visibility'})}
                onClick={this.toggleEmbedVisibility}
            />
        );
    };

    render() {
        const embed = this.getEmbed();

        // New Interactive Messages framework — checked first per priority order.
        // When the feature flag is on, mm_blocks/blocks/cards/attachments are all
        // handled here. The existing paths below are only reached when the flag is off.
        if (this.props.mmBlocksEnabled) {
            const props = this.props.post.props as Record<string, unknown>;

            if (hasInteractiveMessageProps(props)) {
                return (
                    <>
                        {this.props.children}
                        <InteractiveMessages post={this.props.post}/>
                    </>
                );
            }
        }

        if (this.props.appsEnabled) {
            const appEmbeds = isArrayOf<AppBinding>(this.props.post.props?.app_bindings, isAppBinding) ? validateBindings(this.props.post.props?.app_bindings) : [];
            if (appEmbeds.length) {
                // TODO Put some log / message if the form is not valid?
                return (
                    <>
                        {this.props.children}
                        <EmbeddedBindings
                            embeds={appEmbeds}
                            post={this.props.post}
                        />
                    </>
                );
            }
        }

        if (embed) {
            const mapPreviewEmbeds = this.getMapPreviewEmbeds(embed);
            const toggleable = this.isEmbedToggleable(embed);
            const prependToggle = (/^\s*https?:\/\/.*$/).test(this.props.post.message);

            return (
                <div>
                    {(toggleable && prependToggle) && this.renderToggle(true)}
                    {this.props.children}
                    {(toggleable && !prependToggle) && this.renderToggle(false)}
                    {this.renderEmbed(embed)}
                    {mapPreviewEmbeds.map((mapPreview) => (
                        <React.Fragment key={mapPreviewKey(mapPreview)}>
                            {this.renderEmbed(mapPreview)}
                        </React.Fragment>
                    ))}
                </div>
            );
        }

        return this.props.children;
    }
}

export default injectIntl(PostBodyAdditionalContent);
