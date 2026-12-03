// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React from 'react';
import type {ReactNode, CSSProperties} from 'react';
import {FormattedMessage, defineMessages} from 'react-intl';
import type {MessageDescriptor, MessageValue, NoMessageValues} from 'react-intl';

import {EmptyState} from '@mattermost/compass-ui/components/empty-state';

import {renderNoResultsVariantIllustration} from './no_results_variant_illustration';
import {NoResultsVariant, NoResultsLayout} from './types';

import './no_results_indicator.scss';

interface Props {
    expanded?: boolean;
    iconGraphic?: ReactNode;
    title?: ReactNode;
    subtitle?: ReactNode;
    variant?: NoResultsVariant;
    titleValues?: Record<string, ReactNode>;
    subtitleValues?: Record<string, ReactNode>;
    style?: CSSProperties;
    layout?: NoResultsLayout;
    titleClassName?: string;
    subtitleClassName?: string;
}

const titleMap = defineMessages<{readonly [NoResultsVariant.Search]: {readonly channelName: MessageValue}; readonly [NoResultsVariant.Files]: {readonly searchTerm: MessageValue}; readonly [NoResultsVariant.ChannelSearch]: {readonly channelName: MessageValue}; readonly [NoResultsVariant.Mentions]: NoMessageValues; readonly [NoResultsVariant.MentionsFiltered]: NoMessageValues; readonly [NoResultsVariant.FlaggedPosts]: NoMessageValues; readonly [NoResultsVariant.PinnedPosts]: NoMessageValues; readonly [NoResultsVariant.ChannelFiles]: NoMessageValues; readonly [NoResultsVariant.ChannelFilesFiltered]: NoMessageValues; readonly [NoResultsVariant.UserGroups]: NoMessageValues; readonly [NoResultsVariant.UserGroupMembers]: NoMessageValues; readonly [NoResultsVariant.UserGroupsArchived]: NoMessageValues}>({
    [NoResultsVariant.Search]: {
        id: 'no_results.search.title',
        defaultMessage: 'No results for “{channelName}”',
    },
    [NoResultsVariant.Files]: {
        id: 'no_results.Files.title',
        defaultMessage: 'No file results for “{searchTerm}”',
    },
    [NoResultsVariant.ChannelSearch]: {
        id: 'no_results.channel_search.title',
        defaultMessage: 'No results for “{channelName}”',
    },
    [NoResultsVariant.Mentions]: {
        id: 'no_results.mentions.title',
        defaultMessage: 'No mentions yet',
    },
    [NoResultsVariant.MentionsFiltered]: {
        id: 'no_results.mentions_filtered.title',
        defaultMessage: 'No mentions match your filters',
    },
    [NoResultsVariant.FlaggedPosts]: {
        id: 'no_results.flagged_posts.title',
        defaultMessage: 'No saved messages yet',
    },
    [NoResultsVariant.PinnedPosts]: {
        id: 'no_results.pinned_messages.title',
        defaultMessage: 'No pinned messages yet',
    },
    [NoResultsVariant.ChannelFiles]: {
        id: 'no_results.channel_files.title',
        defaultMessage: 'No files yet',
    },
    [NoResultsVariant.ChannelFilesFiltered]: {
        id: 'no_results.channel_files_filtered.title',
        defaultMessage: 'No files found',
    },
    [NoResultsVariant.UserGroups]: {
        id: 'no_results.user_groups.title',
        defaultMessage: 'No groups yet',
    },
    [NoResultsVariant.UserGroupMembers]: {
        id: 'no_results.user_group_members.title',
        defaultMessage: 'No members yet',
    },
    [NoResultsVariant.UserGroupsArchived]: {
        id: 'no_results.user_groups.archived.title',
        defaultMessage: 'No archived groups',
    },
});

const subtitleMap = defineMessages<{readonly [NoResultsVariant.Search]: NoMessageValues; readonly [NoResultsVariant.Files]: NoMessageValues; readonly [NoResultsVariant.ChannelSearch]: NoMessageValues; readonly [NoResultsVariant.Mentions]: NoMessageValues; readonly [NoResultsVariant.MentionsFiltered]: NoMessageValues; readonly [NoResultsVariant.FlaggedPosts]: {readonly buttonText: MessageValue}; readonly [NoResultsVariant.PinnedPosts]: {readonly text: MessageValue}; readonly [NoResultsVariant.ChannelFiles]: NoMessageValues; readonly [NoResultsVariant.ChannelFilesFiltered]: NoMessageValues; readonly [NoResultsVariant.UserGroups]: NoMessageValues; readonly [NoResultsVariant.UserGroupMembers]: NoMessageValues; readonly [NoResultsVariant.UserGroupsArchived]: NoMessageValues}>({
    [NoResultsVariant.Search]: {
        id: 'no_results.search.subtitle',
        defaultMessage: 'Check the spelling or try another search.',
    },
    [NoResultsVariant.Files]: {
        id: 'no_results.Files.subtitle',
        defaultMessage: 'Check the spelling or try another search.',
    },
    [NoResultsVariant.ChannelSearch]: {
        id: 'no_results.channel_search.subtitle',
        defaultMessage: 'Check the spelling or try another search.',
    },
    [NoResultsVariant.Mentions]: {
        id: 'no_results.mentions.subtitle',
        defaultMessage: 'Messages where someone mentions you or includes your trigger words are saved here.',
    },
    [NoResultsVariant.MentionsFiltered]: {
        id: 'no_results.mentions_filtered.subtitle',
        defaultMessage: 'Try removing or changing a filter to see more of your mentions.',
    },
    [NoResultsVariant.FlaggedPosts]: {
        id: 'no_results.flagged_posts.subtitle',
        defaultMessage: 'To save something for later, open the context menu on a message and choose {buttonText}. Saved messages are only visible to you',
    },
    [NoResultsVariant.PinnedPosts]: {
        id: 'no_results.pinned_messages.subtitle',
        defaultMessage: 'To pin important messages, open the context menu on a message and choose {text}. Pinned messages will be visible to everyone in this channel.',
    },
    [NoResultsVariant.ChannelFiles]: {
        id: 'no_results.channel_files.subtitle',
        defaultMessage: 'Files posted in this channel will show here.',
    },
    [NoResultsVariant.ChannelFilesFiltered]: {
        id: 'no_results.channel_files_filtered.subtitle',
        defaultMessage: "This channel doesn't contain any files with the selected file format.",
    },
    [NoResultsVariant.UserGroups]: {
        id: 'no_results.user_groups.subtitle',
        defaultMessage: 'Groups are a custom collection of users that can be used for mentions and invites.',
    },
    [NoResultsVariant.UserGroupMembers]: {
        id: 'no_results.user_group_members.subtitle',
        defaultMessage: 'There are currently no members in this group, please add one.',
    },
    [NoResultsVariant.UserGroupsArchived]: {
        id: 'no_results.user_groups.archived.subtitle',
        defaultMessage: 'Groups that are no longer relevant or are not being used can be archived',
    },
});

const NoResultsIndicator = ({
    expanded,
    style,
    variant,
    iconGraphic,
    titleValues,
    title: titleProp,
    subtitleValues,
    subtitle: subtitleProp,
    layout = NoResultsLayout.Vertical,
    titleClassName,
    subtitleClassName,
}: Props) => {
    const defaultTitle = variant ? (
        <FormattedMessage
            {...titleMap[variant] as MessageDescriptor}
            values={titleValues}
        />
    ) : null;

    const defaultSubtitle = variant ? (
        <FormattedMessage
            {...subtitleMap[variant] as MessageDescriptor}
            values={subtitleValues}
        />
    ) : null;

    const title = titleProp === undefined ? defaultTitle : titleProp;
    const subtitle = subtitleProp === undefined ? defaultSubtitle : subtitleProp;

    let resolvedIllustration = iconGraphic;
    if (resolvedIllustration === undefined && variant) {
        resolvedIllustration = renderNoResultsVariantIllustration(variant);
    }

    const useCompassEmptyState = layout === NoResultsLayout.Vertical && Boolean(title || subtitle || resolvedIllustration);

    let content;

    if (useCompassEmptyState) {
        content = (
            <div
                className={classNames('no-results__wrapper', 'no-results__wrapper--compass')}
                data-testid='no-results-wrapper'
                style={style}
            >
                <EmptyState
                    className='no-results__empty-state'
                    illustration={resolvedIllustration ? {
                        'aria-label': '',
                        children: resolvedIllustration,
                    } : undefined}
                    title={title == null ? '' : (
                        <span
                            className={classNames(titleClassName)}
                            data-testid='no-results-title'
                        >
                            {title}
                        </span>
                    )}
                    description={subtitle ? (
                        <span className={classNames(subtitleClassName)}>
                            {subtitle}
                        </span>
                    ) : undefined}
                />
            </div>
        );
    } else {
        content = (
            <div
                className={classNames('no-results__wrapper', {'horizontal-layout': layout === NoResultsLayout.Horizontal})}
                data-testid='no-results-wrapper'
                style={style}
            >
                {resolvedIllustration}

                <div className='no-results__text-container'>
                    {title && (
                        <h3
                            className={classNames('no-results__title', {'only-title': !subtitle}, titleClassName)}
                            data-testid='no-results-title'
                        >
                            {title}
                        </h3>
                    )}

                    {subtitle && (
                        <div className={classNames('no-results__subtitle', subtitleClassName)}>
                            {subtitle}
                        </div>
                    )}
                </div>
            </div>
        );
    }

    if (expanded) {
        content = (
            <div className='no-results__holder'>
                {content}
            </div>
        );
    }

    return content;
};

export default NoResultsIndicator;
