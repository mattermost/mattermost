// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {type ConnectedProps, connect} from 'react-redux';

import type {Channel} from '@mattermost/types/channels';
import type {Post, PostEmbedMapPreview} from '@mattermost/types/posts';

import {createSelector} from 'mattermost-redux/selectors/create_selector';
import {getChannel} from 'mattermost-redux/selectors/entities/channels';
import {getConfig, getLicense} from 'mattermost-redux/selectors/entities/general';
import {
    getMyGroupMentionKeysForChannel,
    getMyGroupMentionKeys,
} from 'mattermost-redux/selectors/entities/groups';
import {getBool} from 'mattermost-redux/selectors/entities/preferences';
import {getCurrentTeam} from 'mattermost-redux/selectors/entities/teams';
import {getCurrentTimezone} from 'mattermost-redux/selectors/entities/timezone';
import {getCurrentUserMentionKeys, getHighlightWithoutNotificationKeys} from 'mattermost-redux/selectors/entities/users';
import {getMapPreviewEmbedsFromMetadata} from 'mattermost-redux/utils/post_utils';

import {getChannelKind} from 'utils/channel_kind';
import {canManageMembers} from 'utils/channel_utils';
import {Preferences} from 'utils/constants';
import {isEnterpriseOrSKUStarterFree} from 'utils/license_utils';
import type {MentionKey} from 'utils/text_formatting';

import type {GlobalState} from 'types/store';
import type {PostWillRenderEmbedComponent} from 'types/store/plugins';

import PostMarkdown, {type OwnProps} from './post_markdown';

export function makeGetMentionKeysForPost(): (
    state: GlobalState,
    post?: Post,
    channel?: Channel,
) => MentionKey[] {
    return createSelector(
        'makeGetMentionKeysForPost',
        getCurrentUserMentionKeys,
        (state: GlobalState, post?: Post) => post,
        (state: GlobalState, post?: Post, channel?: Channel) =>
            (channel ? getMyGroupMentionKeysForChannel(state, channel.team_id, channel.id) : getMyGroupMentionKeys(state, false)),
        (mentionKeysWithoutGroups, post, groupMentionKeys) => {
            let mentionKeys = mentionKeysWithoutGroups;
            if (!post?.props?.disable_group_highlight) {
                mentionKeys = mentionKeys.concat(groupMentionKeys);
            }

            if (post?.props?.mentionHighlightDisabled) {
                mentionKeys = mentionKeys.filter(
                    (value) => !['@all', '@channel', '@here'].includes(value.key),
                );
            }

            return mentionKeys;
        },
    );
}

export function hasPluginTooltips(linkTooltip?: unknown[]): boolean {
    return Boolean(linkTooltip?.length);
}

const mapPreviewLanguageAliases: Record<string, string[]> = {
    cot: ['cursorontarget'],
};

export function getHiddenMapPreviewLanguages(
    post?: Post,
    embedComponents?: PostWillRenderEmbedComponent[],
): string[] | undefined {
    if (!embedComponents?.length) {
        return undefined;
    }

    const embeds = getMapPreviewEmbedsFromMetadata(post?.metadata);
    if (!embeds.length) {
        return undefined;
    }

    const languages = new Set<string>();
    for (const embed of embeds) {
        if (!embedComponents.some((c) => c.match(embed))) {
            continue;
        }
        const kind = (embed.data as Partial<PostEmbedMapPreview> | undefined)?.kind?.toLowerCase();
        if (!kind) {
            continue;
        }
        languages.add(kind);
        for (const alias of mapPreviewLanguageAliases[kind] ?? []) {
            languages.add(alias);
        }
    }

    return languages.size > 0 ? Array.from(languages) : undefined;
}

function makeGetHiddenMapPreviewLanguages() {
    return createSelector(
        'makeGetHiddenMapPreviewLanguages',
        (_state: GlobalState, post?: Post) => post?.metadata?.embeds,
        (state: GlobalState) => state.plugins.components.PostWillRenderEmbed,
        (_state: GlobalState, post?: Post) => post,
        (_embeds, embedComponents, post) => getHiddenMapPreviewLanguages(post, embedComponents),
    );
}

function makeMapStateToProps() {
    const getMentionKeysForPost = makeGetMentionKeysForPost();
    const getHiddenLanguages = makeGetHiddenMapPreviewLanguages();

    return (state: GlobalState, ownProps: OwnProps) => {
        const channel = getChannel(state, ownProps.channelId);
        const currentTeam = getCurrentTeam(state);

        const license = getLicense(state);

        const config = getConfig(state);
        const isEnterpriseReady = config.BuildEnterpriseReady === 'true';

        return {
            channel,
            channelKind: getChannelKind(state, ownProps.post ? {id: ownProps.post.channel_id} : null),
            currentTeam,
            pluginHooks: state.plugins.components.MessageWillFormat,
            hasPluginTooltips: hasPluginTooltips(state.plugins.components.LinkTooltip),
            hiddenCodeBlockLanguages: getHiddenLanguages(state, ownProps.post),
            isUserCanManageMembers: channel && canManageMembers(state, channel),
            mentionKeys: getMentionKeysForPost(state, ownProps.post, channel),
            highlightKeys: getHighlightWithoutNotificationKeys(state),
            isMilitaryTime: getBool(state, Preferences.CATEGORY_DISPLAY_SETTINGS, Preferences.USE_MILITARY_TIME, false),
            timezone: getCurrentTimezone(state),
            hideGuestTags: getConfig(state).HideGuestTags === 'true',
            isEnterpriseOrSKUStarterFree: isEnterpriseOrSKUStarterFree(license, isEnterpriseReady),
            isEnterpriseReady,
            renderEmoticonsAsEmoji: getBool(state, Preferences.CATEGORY_DISPLAY_SETTINGS, Preferences.RENDER_EMOTICONS_AS_EMOJI, Preferences.RENDER_EMOTICONS_AS_EMOJI_DEFAULT === 'true'),
        };
    };
}

const connector = connect(makeMapStateToProps);

export type PropsFromRedux = ConnectedProps<typeof connector>;

export default connector(PostMarkdown);
