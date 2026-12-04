// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import debounce from 'lodash/debounce';
import React, {useCallback, useEffect, useMemo, useState} from 'react';
import {FormattedMessage, defineMessage, useIntl} from 'react-intl';
import {useSelector} from 'react-redux';
import {useHistory} from 'react-router-dom';

import type {Channel, ChannelJoinRequest} from '@mattermost/types/channels';
import type {UserProfile} from '@mattermost/types/users';

import {ProfilesInChannelSortBy} from 'mattermost-redux/actions/users';

import {areChannelAccessControlIndicatorsEnabled, getConnectionId} from 'selectors/general';

import AlertBanner from 'components/alert_banner';
import ChannelInviteModal from 'components/channel_invite_modal';
import useAccessControlAttributes, {EntityType} from 'components/common/hooks/useAccessControlAttributes';
import ExternalLink from 'components/external_link';
import MoreDirectChannels from 'components/more_direct_channels';
import AlertTag from 'components/widgets/tag/alert_tag';
import TagGroup from 'components/widgets/tag/tag_group';

import {useChannelKind} from 'hooks/useChannelKind';
import type {KindMessages} from 'utils/channel_kind';
import {isMembershipPolicyEnforced} from 'utils/channel_utils';
import Constants, {ModalIdentifiers} from 'utils/constants';
import {formatAttributeName} from 'utils/format_attribute_name';

import type {ModalData} from 'types/actions';

import DefaultMemberRole from './default_member_role';
import Header from './header';
import MemberList, {ListItemType} from './member_list';
import type {ChannelMember, ListItem} from './member_list';
import PendingJoinRequests from './pending_join_requests';
import SearchBar from './search';

import './channel_members_rhs.scss';

const USERS_PER_PAGE = 100;

const messages = {
    policyRecommended: {
        channel: defineMessage({
            id: 'channel_members_rhs.policy_recommended_description',
            defaultMessage: 'This channel has recommended members based on user attributes',
        }),
        board: defineMessage({
            id: 'channel_members_rhs.policy_recommended_description.board',
            defaultMessage: 'This board has recommended members based on user attributes',
        }),
    },
    policyRestricted: {
        channel: defineMessage({
            id: 'channel_members_rhs.policy_enforced_restrictions',
            defaultMessage: 'Channel access is restricted by user attributes',
        }),
        board: defineMessage({
            id: 'channel_members_rhs.policy_enforced_restrictions.board',
            defaultMessage: 'Board access is restricted by user attributes',
        }),
    },
} satisfies Record<string, KindMessages>;

export interface Props {
    channel: Channel;
    currentUserIsChannelAdmin: boolean;
    membersCount: number;
    searchTerms: string;
    canGoBack: boolean;
    teamUrl: string;
    channelMembers: ChannelMember[];
    canManageMembers: boolean;

    // Discoverable Private Channels — admin pending join requests queue
    canManageJoinRequests: boolean;
    pendingJoinRequests: ChannelJoinRequest[];

    actions: {
        openModal: <P>(modalData: ModalData<P>) => void;
        openDirectChannelToUserId: (userId: string) => Promise<{data: Channel}>;
        closeRightHandSide: () => void;
        goBack: () => void;
        setChannelMembersRhsSearchTerm: (terms: string) => void;
        loadProfilesAndReloadChannelMembers: (page: number, perParge: number, channelId: string, sort: string, options?: Record<string, unknown>, reconcile?: boolean) => void;
        loadMyChannelMemberAndRole: (channelId: string) => void;
        searchProfilesAndChannelMembers: (term: string, options: any) => Promise<{data: UserProfile[]}>;
        fetchRemoteClusterInfo: (remoteId: string, includeDeleted?: boolean, forceRefresh?: boolean) => void;
        getChannelJoinRequests: (channelId: string, opts?: {status?: string}) => Promise<unknown>;
        countPendingChannelJoinRequests: (channelId: string) => Promise<unknown>;
    };
}

export default function ChannelMembersRHS({
    channel,
    currentUserIsChannelAdmin,
    searchTerms,
    membersCount,
    canGoBack,
    teamUrl,
    channelMembers,
    canManageMembers,
    canManageJoinRequests,
    pendingJoinRequests,
    actions,
}: Props) {
    const history = useHistory();

    const [list, setList] = useState<ListItem[]>([]);

    const [page, setPage] = useState(0);
    const [isNextPageLoading, setIsNextPageLoading] = useState(false);
    const {formatMessage} = useIntl();
    const channelKind = useChannelKind(channel);

    // Only channels whose policy controls membership surface attribute
    // tags in the RHS — a permission-only policy (e.g. file upload) has
    // no bearing on who can be a member.
    const isMembershipPolicy = isMembershipPolicyEnforced(channel);

    // Admins can disable the attribute indicators to avoid leaking policy
    // details; when off we skip fetching/rendering the tags entirely.
    const indicatorsEnabled = useSelector(areChannelAccessControlIndicatorsEnabled);

    // The websocket connection id changes whenever we get a fresh connection that
    // could not be resumed (e.g. after a server restart), meaning membership events
    // emitted while we were disconnected were not replayed. Reload the roster then.
    const connectionId = useSelector(getConnectionId);
    const {structuredAttributes, loading} = useAccessControlAttributes(
        EntityType.Channel,
        channel.id,
        isMembershipPolicy && indicatorsEnabled,
    );

    // Memoise the rendered access-control tags so they don't re-render on
    // every unrelated state change in the centre channel.
    const accessControlTags = useMemo(() => {
        if (structuredAttributes.length === 0) {
            return null;
        }
        return (
            <TagGroup>
                {structuredAttributes.flatMap((attribute) =>
                    attribute.values.map((value) => {
                        const attributeLabel = formatAttributeName(attribute.name);
                        return (
                            <AlertTag
                                key={`${attribute.name}-${value}`}
                                tooltipTitle={attributeLabel}
                                text={`${attributeLabel}: ${value}`}
                            />
                        );
                    }),
                )}
            </TagGroup>
        );
    }, [structuredAttributes]);

    const searching = searchTerms !== '';

    const isDefaultChannel = channel.name === Constants.DEFAULT_CHANNEL;

    // show search if there's more than 20 or if the user have an active search.
    const showSearch = searching || membersCount >= 20;

    useEffect(() => {
        return () => {
            actions.setChannelMembersRhsSearchTerm('');
        };
    }, []);

    useEffect(() => {
        const listcp: ListItem[] = [];

        if (channelMembers.length > 0) {
            listcp.push({
                type: ListItemType.FirstSeparator,
                data: (
                    <h3 className='channel-members-rhs__member-list-title'>
                        <FormattedMessage
                            id='channel_members_rhs.list.members_title'
                            defaultMessage='Members ({count})'
                            description='Heading above the list of channel members in the members panel. {count} is the number of members.'
                            values={{count: membersCount}}
                        />
                    </h3>
                ),
            });
        }

        channelMembers.forEach((member) => listcp.push({type: ListItemType.Member, data: member}));

        if (JSON.stringify(list) !== JSON.stringify(listcp)) {
            setList(listcp);
        }
    }, [channelMembers, membersCount]);

    useEffect(() => {
        if (channel.type === Constants.DM_CHANNEL) {
            let rhsAction = actions.closeRightHandSide;
            if (canGoBack) {
                rhsAction = actions.goBack;
            }
            rhsAction();
            return;
        }

        setPage(0);
        setIsNextPageLoading(false);
        actions.setChannelMembersRhsSearchTerm('');
        actions.loadProfilesAndReloadChannelMembers(0, USERS_PER_PAGE, channel.id, ProfilesInChannelSortBy.Admin, {}, true);
        actions.loadMyChannelMemberAndRole(channel.id);

        if (canManageJoinRequests) {
            actions.getChannelJoinRequests(channel.id, {status: 'pending'});
            actions.countPendingChannelJoinRequests(channel.id);
        }

    // connectionId is included so the roster is reloaded on a fresh websocket
    // connection: adds/removes that happened while we were disconnected (e.g. a
    // shared-channel membership sync during a server restart) are otherwise never
    // reflected, since the missed websocket events are not replayed.
    }, [channel.id, channel.type, canManageJoinRequests, connectionId]);

    const setSearchTerms = async (terms: string) => {
        actions.setChannelMembersRhsSearchTerm(terms);
    };

    const doSearch = useMemo(() => debounce(async (terms: string) => {
        await actions.searchProfilesAndChannelMembers(terms, {in_team_id: channel.team_id, in_channel_id: channel.id});
    }, Constants.SEARCH_TIMEOUT_MILLISECONDS), [actions.searchProfilesAndChannelMembers, channel]);

    useEffect(() => {
        if (searchTerms) {
            doSearch(searchTerms);
        }
    }, [searchTerms]);

    const inviteMembers = () => {
        if (channel.type === Constants.GM_CHANNEL) {
            return actions.openModal({
                modalId: ModalIdentifiers.CREATE_DM_CHANNEL,
                dialogType: MoreDirectChannels,
                dialogProps: {isExistingChannel: true, focusOriginElement: 'channelInfoRHSAddPeopleButton'},
            });
        }

        return actions.openModal({
            modalId: ModalIdentifiers.CHANNEL_INVITE,
            dialogType: ChannelInviteModal,
            dialogProps: {channel},
        });
    };

    const openDirectMessage = useCallback(async (user: UserProfile) => {
        // we first prepare the DM channel...
        await actions.openDirectChannelToUserId(user.id);

        // ... and then redirect to it
        history.push(teamUrl + '/messages/@' + user.username);

        await actions.closeRightHandSide();
    }, [actions.openDirectChannelToUserId, history, teamUrl, actions.closeRightHandSide]);

    const loadMore = useCallback(async () => {
        setIsNextPageLoading(true);

        await actions.loadProfilesAndReloadChannelMembers(page + 1, USERS_PER_PAGE, channel.id, ProfilesInChannelSortBy.Admin);
        setPage(page + 1);

        setIsNextPageLoading(false);
    }, [actions.loadProfilesAndReloadChannelMembers, page, channel.id],
    );

    const showPendingJoinRequests = canManageJoinRequests;

    return (
        <div
            id='rhsContainer'
            className='sidebar-right__body channel-members-rhs'
        >

            <Header
                channel={channel}
                canGoBack={canGoBack}
                onClose={actions.closeRightHandSide}
                goBack={actions.goBack}
                onAddPeople={canManageMembers ? inviteMembers : undefined}
            />
            {/* Show banner only for channels whose policy gates membership. */}
            {isMembershipPolicy && (
                <div className='channel-members-rhs__alert-container policy-enforced'>
                    <AlertBanner
                        mode='info'
                        variant='app'
                        title={formatMessage((channel.type === Constants.OPEN_CHANNEL ? messages.policyRecommended : messages.policyRestricted)[channelKind])}
                    >
                        {accessControlTags}
                        {loading && <span className='loading-indicator'>{'Loading...'}</span>}
                    </AlertBanner>
                </div>
            )}

            {/* Users with user management permissions have special restrictions in the default channel */}
            {(canManageMembers && isDefaultChannel && !currentUserIsChannelAdmin) && (
                <div className='channel-members-rhs__alert-container'>
                    <AlertBanner
                        mode='info'
                        variant='app'
                        message={formatMessage({
                            id: 'channel_members_rhs.default_channel_moderation_restrictions',
                            defaultMessage: 'In this channel, you can only remove guests. Only <link>channel admins</link> can manage other members.',
                        }, {
                            link: (msg: React.ReactNode) => (
                                <ExternalLink
                                    href='https://docs.mattermost.com/welcome/about-user-roles.html#channel-admin'
                                    location='channel_members_rhs'
                                >
                                    {msg}
                                </ExternalLink>
                            ),
                        })}
                    />
                </div>
            )}

            {showSearch && (
                <SearchBar
                    terms={searchTerms}
                    onInput={setSearchTerms}
                />
            )}

            <DefaultMemberRole channel={channel}/>

            <div className='channel-members-rhs__members-container'>
                {showPendingJoinRequests && (
                    <PendingJoinRequests
                        channelId={channel.id}
                        requests={pendingJoinRequests}
                    />
                )}
                {channelMembers.length > 0 && (
                    <MemberList
                        searchTerms={searchTerms}
                        members={list}
                        channel={channel}
                        openDirectMessage={openDirectMessage}
                        fetchRemoteClusterInfo={actions.fetchRemoteClusterInfo}
                        loadMore={loadMore}
                        hasNextPage={channelMembers.length < membersCount}
                        isNextPageLoading={isNextPageLoading}
                    />
                )}
            </div>
        </div>
    );
}
