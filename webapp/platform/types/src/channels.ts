// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Team} from './teams';
import type {IDMappedObjects, RelationOneToManyUnique, RelationOneToOne} from './utilities';

// e.g.
// **O**pen channel,
// **P**rivate channel,
// **D**irect message to one other,
// **G**roup direct message to 2+ others
export type ChannelType = 'O' | 'P' | 'D' | 'G' | 'threads';

export type ChannelStats = {
    channel_id: string;
    member_count: number;
    guest_count: number;
    pinnedpost_count: number;
    files_count: number;
};

export type ChannelNotifyProps = {
    desktop_threads: 'default' | 'all' | 'mention' | 'none';
    desktop: 'default' | 'all' | 'mention' | 'none';
    desktop_sound: 'default' | 'on' | 'off';
    desktop_notification_sound?: 'default' | 'Bing' | 'Crackle' | 'Down' | 'Hello' | 'Ripple' | 'Upstairs';
    email: 'default' | 'all' | 'mention' | 'none';
    mark_unread: 'all' | 'mention';
    push: 'default' | 'all' | 'mention' | 'none';
    push_threads: 'default' | 'all' | 'mention' | 'none';
    ignore_channel_mentions: 'default' | 'off' | 'on';
    channel_auto_follow_threads: 'off' | 'on';
};

export type ChannelBanner = {
    enabled?: boolean;
    text?: string;
    background_color?: string;
    attribute_banner_disabled?: boolean;
};

export function channelBannerEnabled(banner: ChannelBanner | undefined): boolean {
    if (!banner) {
        return false;
    }

    return Boolean(banner.enabled) && Boolean(banner.text) && Boolean(banner.background_color);
}

export type ChannelMemberRestriction = '' | 'read_only' | 'commenter';

export type Channel = {
    id: string;
    create_at: number;
    update_at: number;
    delete_at: number;
    team_id: string;
    type: ChannelType;
    display_name: string;
    name: string;
    header: string;
    purpose: string;
    last_post_at: number;
    last_root_post_at: number;
    creator_id: string;
    scheme_id: string;
    teammate_id?: string;
    status?: string;
    group_constrained: boolean;
    shared?: boolean;
    props?: Record<string, any>;
    policy_id?: string | null;
    banner_info?: ChannelBanner;
    policy_enforced?: boolean;

    /**
     * Per-action map of the policy(ies) attached to this channel. Populated
     * lazily by the server only when {@link policy_enforced} is true and the
     * read path goes through a hydrated seam (e.g. App.GetChannel).
     *
     * Keys are action identifiers (e.g. "membership",
     * "upload_file_attachment"); values are always true when the key is
     * present. Consumers that care about a specific action should check
     * `policy_actions?.membership` rather than `policy_enforced`, because a
     * channel with only a permission-policy (e.g. file upload restriction)
     * will have `policy_enforced=true` but `policy_actions.membership=false`.
     *
     * Treat as optional everywhere — older server builds and unhydrated
     * read paths leave this undefined, in which case callers should fall
     * back to {@link policy_enforced} for the legacy "any AC policy
     * attached" semantic.
     */
    policy_actions?: Record<string, boolean>;

    /**
     * True when the channel's policy opts into the membership sync job's add
     * pass, i.e. matching users are added to the channel automatically.
     */
    policy_auto_add?: boolean;

    /** @deprecated Use {@link policy_auto_add}, which this now mirrors. */
    policy_is_active?: boolean;
    default_category_name?: string;
    managed_category_name?: string;
    autotranslation?: boolean;
    discoverable?: boolean;
    disable_join_leave_messages?: boolean;
    default_user_restriction?: ChannelMemberRestriction;
    default_guest_restriction?: ChannelMemberRestriction;

    // Create-only: attribute values to store with the channel. Sent so the server
    // can refuse a channel that would not satisfy its own required attributes.
    property_values?: ChannelPropertyValuePatchItems;
};

export type ChannelPropertyValuePatchItems = Array<{field_id: string; value: unknown}>;

export type ServerChannel = Channel & {

    /**
     * The total number of posts in this channel, not including join/leave messages
     *
     * @remarks This field will be moved to a {@link ChannelMessageCount} object when this channel is stored in Redux.
     */
    total_msg_count: number;

    /**
     * The number of root posts in this channel, not including join/leave messages
     *
     * @remarks This field will be moved to a {@link ChannelMessageCount} object when this channel is stored in Redux.
     */
    total_msg_count_root: number;
};

export type ChannelMessageCount = {

    /** The total number of posts in this channel, not including join/leave messages */
    total: number;

    /** The number of root posts in this channel, not including join/leave messages */
    root: number;
};

export type ChannelWithTeamData = Channel & {
    team_display_name: string;
    team_name: string;
    team_update_at: number;
};

export type ChannelsWithTotalCount = {
    channels: ChannelWithTeamData[];
    total_count: number;
};

export type ChannelJoinRequestStatus = 'pending' | 'approved' | 'denied' | 'withdrawn';

export type ChannelJoinRequest = {
    id: string;
    channel_id: string;
    user_id: string;
    message: string;
    status: ChannelJoinRequestStatus;
    denial_reason: string;
    create_at: number;
    update_at: number;
    reviewed_by: string;
    reviewed_at: number;
};

export type ChannelJoinRequestList = {
    requests: ChannelJoinRequest[];
    total_count: number;
};

export type GetChannelJoinRequestsOptions = {
    status?: ChannelJoinRequestStatus;
    page?: number;
    per_page?: number;
};

export type ChannelJoinRequestPatch = {
    status: 'approved' | 'denied';
    denial_reason?: string;
};

export type ChannelJoinRequestApprovalResponse = {
    status: 'approved';
};

// Slice of ChannelsState holding pending/past join requests by channel.
//
// `myPendingByChannel`: pending request that the current user has open against
// a given channel, used by Browse rows and the Request to Join modal.
// `byChannel`: admin-queue lists keyed by channel id (filled when an admin
// opens the queue UI).
// `countsByChannel`: pending count per channel, used by the indicator triad
// on the channel header / LHS / RHS.
// `myList`: the current user's pending requests across channels (My Pending
// Requests tab).
export type ChannelJoinRequestsState = {
    myPendingByChannel: Record<string, ChannelJoinRequest>;
    byChannel: Record<string, ChannelJoinRequest[]>;
    countsByChannel: Record<string, number>;
    myList: ChannelJoinRequest[];
};

export type ChannelMembership = {
    channel_id: string;
    user_id: string;
    roles: string;
    last_viewed_at: number;

    /** The number of posts in this channel which have been read by the user */
    msg_count: number;

    /** The number of root posts in this channel which have been read by the user */
    msg_count_root: number;

    /** The number of unread mentions in this channel */
    mention_count: number;

    /** The number of unread mentions in root posts in this channel */
    mention_count_root: number;

    /** The number of unread urgent mentions in this channel */
    urgent_mention_count: number;

    notify_props: Partial<ChannelNotifyProps>;
    last_update_at: number;
    scheme_user: boolean;
    scheme_admin: boolean;

    /** Restricts what the member can do in the channel: read only, or reply in threads only */
    scheme_restriction?: ChannelMemberRestriction;
    post_root_id?: string;
    autotranslation_disabled?: boolean;
};

export type ChannelUnread = {
    channel_id: string;
    user_id: string;
    team_id: string;

    /** The number of posts which have been read by the user */
    msg_count: number;

    /** The number of root posts which have been read by the user */
    msg_count_root: number;

    /** The number of unread mentions in this channel */
    mention_count: number;

    /** The number of unread urgent mentions in this channel */
    urgent_mention_count: number;

    /** The number of unread mentions in root posts in this channel */
    mention_count_root: number;

    last_viewed_at: number;
    deltaMsgs: number;
};

export type ChannelsState = {
    currentChannelId: string;
    channels: IDMappedObjects<Channel>;
    channelsInTeam: RelationOneToManyUnique<Team, Channel>;
    myMembers: RelationOneToOne<Channel, ChannelMembership>;
    roles: RelationOneToOne<Channel, Set<string>>;
    membersInChannel: RelationOneToOne<Channel, Record<string, ChannelMembership>>;
    stats: RelationOneToOne<Channel, ChannelStats>;
    groupsAssociatedToChannel: any;
    totalCount: number;
    manuallyUnread: RelationOneToOne<Channel, boolean>;
    channelModerations: RelationOneToOne<Channel, ChannelModeration[]>;
    channelMemberCountsByGroup: RelationOneToOne<Channel, ChannelMemberCountsByGroup>;
    messageCounts: RelationOneToOne<Channel, ChannelMessageCount>;
    channelsMemberCount: Record<string, number>;
    restrictedDMs: RelationOneToOne<Channel, boolean>;
    joinRequests: ChannelJoinRequestsState;
};

export type ChannelModeration = {
    name: string;
    roles: {
        guests?: {
            value: boolean;
            enabled: boolean;
        };
        members: {
            value: boolean;
            enabled: boolean;
        };
        admins: {
            value: boolean;
            enabled: boolean;
        };
    };
};

export type ChannelModerationPatch = {
    name: string;
    roles: {
        guests?: boolean;
        members?: boolean;
    };
};

export type ChannelMemberCountByGroup = {
    group_id: string;
    channel_member_count: number;
    channel_member_timezones_count: number;
};

export type ChannelMemberCountsByGroup = Record<string, ChannelMemberCountByGroup>;

export type ChannelViewResponse = {
    status: string;
    last_viewed_at_times: RelationOneToOne<Channel, number>;
};

export type ChannelSearchOpts = {
    nonAdminSearch?: boolean;
    exclude_default_channels?: boolean;
    not_associated_to_group?: string;
    team_ids?: string[];
    group_constrained?: boolean;
    exclude_group_constrained?: boolean;
    public?: boolean;
    private?: boolean;
    include_deleted?: boolean;
    include_search_by_id?: boolean;
    exclude_remote?: boolean;
    deleted?: boolean;
    page?: number;
    per_page?: number;
    access_control_policy_enforced?: boolean;
    exclude_access_control_policy_enforced?: boolean;
    parent_access_control_policy_id?: string;
};
