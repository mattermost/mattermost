// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ComponentProps} from 'react';
import React from 'react';

import type {ChannelType} from '@mattermost/types/channels';
import type {ClientResponse} from '@mattermost/types/client4';
import type {Draft} from '@mattermost/types/drafts';
import type {Post, PostType} from '@mattermost/types/posts';
import type {ScheduledPost, SchedulingInfo} from '@mattermost/types/schedule_post';
import type {UserProfile, UserStatus} from '@mattermost/types/users';

import {deleteScheduledPost} from 'mattermost-redux/actions/scheduled_posts';
import {Client4} from 'mattermost-redux/client';
import {Permissions, Preferences} from 'mattermost-redux/constants';
import {PostTypes} from 'mattermost-redux/constants/posts';
import {haveIChannelPermission} from 'mattermost-redux/selectors/entities/roles';
import {getPreferenceKey} from 'mattermost-redux/utils/preference_utils';

import {getDrafts as getDraftsForTeam} from 'actions/views/drafts';
import {makeGetDrafts} from 'selectors/drafts';

import {useCreateBurnOnReadAccess} from 'components/common/hooks/useCreateBurnOnReadAccess';

import TestHelper from 'packages/mattermost-redux/test/test_helper';
import {act, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {StoragePrefixes} from 'utils/constants';

import type {PostDraft} from 'types/store/draft';

import DraftActions from './draft_actions';
import DraftRow from './draft_row';

const SCHEDULED_AT = 1735689600;

type DraftActionProps = {
    onSend: () => void;
    onSchedule: (schedulingInfo: SchedulingInfo) => void;
    onDelete: () => void;
};

type ScheduledPostActionProps = {
    onSend: () => void;
};

jest.mock('components/advanced_text_editor/use_priority', () => () => ({onSubmitCheck: () => false}));

// The real action rows call these callbacks with no arguments, so the fakes must too:
// forwarding the click event into onSend breaks the submit path.
jest.mock('components/drafts/draft_actions', () => jest.fn((props: DraftActionProps) => (
    <div>
        <button onClick={() => props.onSend()}>{'Send draft'}</button>
        <button onClick={() => props.onSchedule({scheduled_at: SCHEDULED_AT})}>{'Schedule draft'}</button>
        <button onClick={() => props.onDelete()}>{'Delete draft'}</button>
    </div>
)));
jest.mock('components/drafts/draft_actions/schedule_post_actions/scheduled_post_actions', () => (props: ScheduledPostActionProps) => (
    <div>
        <button onClick={() => props.onSend()}>{'Send scheduled post'}</button>
    </div>
));

jest.mock('components/drafts/draft_title', () => () => <div>{'Draft Title'}</div>);
jest.mock('components/common/hooks/useCreateBurnOnReadAccess', () => ({
    useCreateBurnOnReadAccess: jest.fn(() => true),
}));
jest.mock('components/drafts/panel/panel_body', () => () => <div>{'Panel Body'}</div>);
jest.mock('components/edit_scheduled_post', () => () => <div>{'Edit Scheduled Post'}</div>);
jest.mock('components/drafts/placeholder_scheduled_post_title/placeholder_scheduled_posts_title', () => () => (
    <div>{'Placeholder Scheduled Post Title'}</div>
));
jest.mock('mattermost-redux/actions/posts', () => ({
    ...jest.requireActual('mattermost-redux/actions/posts'),
    getPost: () => ({type: 'MOCK_GET_POST'}),
}));
jest.mock('mattermost-redux/actions/scheduled_posts', () => ({
    ...jest.requireActual('mattermost-redux/actions/scheduled_posts'),
    deleteScheduledPost: jest.fn(() => ({type: 'MOCK_DELETE_SCHEDULED_POST'})),
    updateScheduledPost: jest.fn(() => ({type: 'MOCK_UPDATE_SCHEDULED_POST'})),
}));
jest.mock('mattermost-redux/selectors/entities/roles', () => ({
    haveIChannelPermission: jest.fn(() => true),
}));
jest.mock('mattermost-redux/selectors/entities/channels', () => ({
    ...jest.requireActual('mattermost-redux/selectors/entities/channels'),
    isDeactivatedDirectChannel: () => false,
}));

describe('components/drafts/drafts_row', () => {
    const channelId = 'channel_id';
    const teamId = 'team_id';
    const userId = 'user_id';
    const connectionId = 'connection_id';
    const channel = {
        id: channelId,
        team_id: teamId,
        name: 'channel-name',
        display_name: 'Channel Name',
        type: 'O' as ChannelType,
        delete_at: 0,
    };
    const initialState = {
        entities: {
            channels: {channels: {[channelId]: channel}},
            teams: {
                currentTeamId: teamId,
                teams: {[teamId]: {id: teamId, name: 'team-name'}},
            },
            general: {
                config: {
                    MaxPostSize: '16383',
                    BurnOnReadDurationSeconds: '600',

                    // Synced drafts must be on for removeDraft to reach the server.
                    AllowSyncedDrafts: 'true',
                },
                license: {},
            },
            posts: {posts: {}},
            users: {
                currentUserId: userId,
                profiles: {[userId]: {id: userId, username: 'username'}},
            },
            preferences: {
                myPreferences: {
                    [getPreferenceKey(Preferences.CATEGORY_ADVANCED_SETTINGS, Preferences.ADVANCED_SYNC_DRAFTS)]: {value: 'true'},
                },
            },
        },
        storage: {
            storage: {
                [`${StoragePrefixes.DRAFT}${channelId}`]: {
                    value: {
                        message: 'draft message',
                        fileInfos: [],
                        uploadsInProgress: [],
                        channelId,
                        rootId: '',
                        updateAt: 2,
                        show: true,
                    },
                    timestamp: new Date(),
                },

                // A bystander draft, so an emptied drafts list cannot pass for a removed draft.
                [`${StoragePrefixes.DRAFT}other_channel_id`]: {
                    value: {
                        message: 'draft in another channel',
                        fileInfos: [],
                        uploadsInProgress: [],
                        channelId: 'other_channel_id',
                        rootId: '',
                        updateAt: 1,
                        show: true,
                    },
                    timestamp: new Date(),
                },
            },
        },
        websocket: {connectionId},
    };

    const baseProps: ComponentProps<typeof DraftRow> = {
        item: {
            message: 'draft message',
            updateAt: 1234,
            createAt: 1234,
            fileInfos: [],
            uploadsInProgress: [],
            channelId,
            rootId: '',
            type: 'standard' as PostType,
        } as PostDraft,
        user: {id: userId, username: 'username'} as UserProfile,
        status: 'online' as UserStatus['status'],
        displayName: 'test',
        isRemote: false,

    };

    const scheduledPost: ScheduledPost = {
        id: 'scheduled_post_id',
        scheduled_at: SCHEDULED_AT,
        create_at: 1234,
        update_at: 1234,
        user_id: userId,
        channel_id: channelId,
        root_id: '',
        message: 'scheduled message',
        props: {},
        metadata: {
            embeds: [],
            emojis: [],
            files: [],
            images: {},
        },
    };

    const serverDraft = (override: Partial<Draft>): Draft => ({
        create_at: 1,
        update_at: 1,
        delete_at: 0,
        user_id: userId,
        channel_id: channelId,
        root_id: '',
        message: '',
        props: {},
        file_ids: [],
        ...override,
    });

    let createPostSpy: jest.SpyInstance;
    let deleteDraftSpy: jest.SpyInstance;

    beforeEach(() => {
        createPostSpy = jest.spyOn(Client4, 'createPost').mockResolvedValue(TestHelper.getPostMock({
            id: 'created_post_id',
            channel_id: channelId,
            message: 'draft message',
        }));
        deleteDraftSpy = jest.spyOn(Client4, 'deleteDraft').mockResolvedValue(null);
    });

    afterEach(() => {
        jest.restoreAllMocks();
    });

    describe('sending a draft', () => {
        it('deletes the draft from the server once the post is created', async () => {
            renderWithContext(
                <DraftRow
                    {...baseProps}
                />,
                initialState,
            );

            await userEvent.click(screen.getByRole('button', {name: 'Send draft'}));

            await waitFor(() => expect(createPostSpy).toHaveBeenCalledTimes(1));
            expect(createPostSpy.mock.calls[0][0]).toMatchObject({
                channel_id: channelId,
                root_id: '',
                message: 'draft message',
            });

            await waitFor(() => expect(deleteDraftSpy).toHaveBeenCalledTimes(1));
            expect(deleteDraftSpy).toHaveBeenCalledWith(channelId, '', connectionId);
        });

        it('does not resurrect the sent draft when drafts are refetched', async () => {
            // Stands in for the server's draft table, so the refetch below sees what a team
            // switch or a page reload would.
            let serverDrafts = [
                serverDraft({channel_id: channelId, message: 'draft message', update_at: 2}),
                serverDraft({channel_id: 'other_channel_id', message: 'draft in another channel', update_at: 1}),
            ];
            deleteDraftSpy.mockImplementation((deletedChannelId: string, deletedRootId: string) => {
                serverDrafts = serverDrafts.filter(
                    (draft) => draft.channel_id !== deletedChannelId || draft.root_id !== deletedRootId,
                );
                return Promise.resolve(null);
            });
            jest.spyOn(Client4, 'getUserDrafts').mockImplementation(() => Promise.resolve([...serverDrafts]));

            const getDrafts = makeGetDrafts(false);
            const {store} = renderWithContext(
                <DraftRow
                    {...baseProps}
                />,
                initialState,
            );

            expect(getDrafts(store.getState()).map((draft) => draft.value.message)).toEqual(
                ['draft message', 'draft in another channel'],
            );

            await userEvent.click(screen.getByRole('button', {name: 'Send draft'}));
            await waitFor(() => expect(deleteDraftSpy).toHaveBeenCalledTimes(1));

            expect(serverDrafts.map((draft) => draft.message)).toEqual(['draft in another channel']);

            await store.dispatch(getDraftsForTeam(teamId));

            expect(getDrafts(store.getState()).map((draft) => draft.value.message)).toEqual(
                ['draft in another channel'],
            );
        });

        it('deletes the thread draft from the server using its root id', async () => {
            const rootId = 'root_id';
            const props = {
                ...baseProps,
                item: {
                    ...baseProps.item,
                    rootId,
                } as PostDraft,
            };
            const state = {
                ...initialState,
                entities: {
                    ...initialState.entities,
                    posts: {
                        posts: {
                            [rootId]: {
                                id: rootId,
                                channel_id: channelId,
                                root_id: '',
                                message: 'root message',
                                delete_at: 0,
                            },
                        },
                    },
                },
            };

            renderWithContext(
                <DraftRow
                    {...props}
                />,
                state,
            );

            await userEvent.click(screen.getByRole('button', {name: 'Send draft'}));

            await waitFor(() => expect(createPostSpy).toHaveBeenCalledTimes(1));
            expect(createPostSpy.mock.calls[0][0]).toMatchObject({root_id: rootId});

            await waitFor(() => expect(deleteDraftSpy).toHaveBeenCalledTimes(1));
            expect(deleteDraftSpy).toHaveBeenCalledWith(channelId, rootId, connectionId);
        });

        it('does not delete the server draft until the post is created', async () => {
            // createPost is resolved by hand because a rejection never reaches afterSubmit at
            // all, so a failing request could not tell the two orderings apart.
            let resolveCreatePost: (post: Post) => void = () => {};
            createPostSpy.mockImplementation(() => new Promise<Post>((resolve) => {
                resolveCreatePost = resolve;
            }));

            renderWithContext(
                <DraftRow
                    {...baseProps}
                />,
                initialState,
            );

            await userEvent.click(screen.getByRole('button', {name: 'Send draft'}));

            await waitFor(() => expect(createPostSpy).toHaveBeenCalledTimes(1));
            expect(deleteDraftSpy).not.toHaveBeenCalled();

            resolveCreatePost(TestHelper.getPostMock({id: 'created_post_id', channel_id: channelId}));

            await waitFor(() => expect(deleteDraftSpy).toHaveBeenCalledWith(channelId, '', connectionId));
        });
    });

    describe('scheduling a draft', () => {
        it('deletes the draft from the server once the post is scheduled', async () => {
            // createScheduledPost goes through doFetchWithResponse, which wraps the body in `data`.
            const createScheduledPostSpy = jest.spyOn(Client4, 'createScheduledPost').
                mockResolvedValue({data: scheduledPost} as ClientResponse<ScheduledPost>);

            const getDrafts = makeGetDrafts(false);
            const {store} = renderWithContext(
                <DraftRow
                    {...baseProps}
                />,
                initialState,
            );

            await userEvent.click(screen.getByRole('button', {name: 'Schedule draft'}));

            await waitFor(() => expect(createScheduledPostSpy).toHaveBeenCalledTimes(1));
            await waitFor(() => expect(deleteDraftSpy).toHaveBeenCalledTimes(1));
            expect(deleteDraftSpy).toHaveBeenCalledWith(channelId, '', connectionId);
            expect(createPostSpy).not.toHaveBeenCalled();

            // Scheduling returns before createPost, so handleOnDelete is the only thing that
            // clears the local copy; without it the row stays in the panel.
            await waitFor(() => expect(getDrafts(store.getState()).map((draft) => draft.value.message)).toEqual(
                ['draft in another channel'],
            ));
        });

        // Scheduling is the one send path that reports failure through afterSubmit.
        it('keeps the draft when scheduling fails', async () => {
            const createScheduledPostSpy = jest.spyOn(Client4, 'createScheduledPost').mockRejectedValue({message: 'could not schedule'});

            renderWithContext(
                <DraftRow
                    {...baseProps}
                />,
                initialState,
            );

            await userEvent.click(screen.getByRole('button', {name: 'Schedule draft'}));

            await waitFor(() => expect(createScheduledPostSpy).toHaveBeenCalledTimes(1));

            await waitFor(() => expect(screen.getByText('could not schedule')).toBeInTheDocument());
            expect(deleteDraftSpy).not.toHaveBeenCalled();
        });

        it('reports the failure to the scheduling dialog so it stays open', async () => {
            jest.spyOn(Client4, 'createScheduledPost').mockRejectedValue({message: 'could not schedule'});

            renderWithContext(
                <DraftRow
                    {...baseProps}
                />,
                initialState,
            );

            const {onSchedule} = jest.mocked(DraftActions).mock.calls.at(-1)![0];
            let response;
            await act(async () => {
                response = await onSchedule({scheduled_at: SCHEDULED_AT});
            });

            expect(response).toEqual({error: 'could not schedule'});
        });
    });

    describe('sending a scheduled post', () => {
        it('deletes the scheduled post and leaves the channel draft alone', async () => {
            const getDrafts = makeGetDrafts(false);
            const {store} = renderWithContext(
                <DraftRow
                    {...baseProps}
                    item={scheduledPost}
                />,
                initialState,
            );

            await userEvent.click(screen.getByRole('button', {name: 'Send scheduled post'}));

            await waitFor(() => expect(createPostSpy).toHaveBeenCalledTimes(1));
            await waitFor(() => expect(deleteScheduledPost).toHaveBeenCalledWith(userId, scheduledPost.id, connectionId));

            expect(deleteDraftSpy).not.toHaveBeenCalled();
            expect(getDrafts(store.getState()).map((draft) => draft.value.message)).toEqual(
                ['draft message', 'draft in another channel'],
            );

            // afterSubmit clears isScheduledPostBeingSent, so a second send must not fall
            // through to the channel draft branch.
            await userEvent.click(screen.getByRole('button', {name: 'Send scheduled post'}));

            await waitFor(() => expect(createPostSpy).toHaveBeenCalledTimes(2));
            expect(deleteDraftSpy).not.toHaveBeenCalled();
        });
    });

    describe('opening the message', () => {
        // useHistory is replaced with this shared mock in tests/react-router-dom_mock.
        const historyPush = (global as any).historyMock.push as jest.Mock;

        beforeEach(() => {
            historyPush.mockClear();
        });

        it('opens a scheduled post from the keyboard through its title button, not a link-role card', async () => {
            renderWithContext(
                <DraftRow
                    {...baseProps}
                    item={scheduledPost}
                />,
                initialState,
            );

            expect(screen.queryByRole('link')).not.toBeInTheDocument();

            await userEvent.tab();
            expect(screen.getByRole('button', {name: 'scheduled post in Channel Name'})).toHaveFocus();

            await userEvent.keyboard('{Enter}');
            expect(historyPush).toHaveBeenCalledTimes(1);
            expect(historyPush).toHaveBeenCalledWith('/team-name/channels/channel-name');
        });

        it('still opens a draft when the card body is clicked', async () => {
            renderWithContext(<DraftRow {...baseProps}/>, initialState);

            await userEvent.click(screen.getByText('Panel Body'));
            expect(historyPush).toHaveBeenCalledWith('/team-name/channels/channel-name');
        });
    });

    describe('burn-on-read drafts', () => {
        // DraftActions is stubbed, so the prop it was handed is the observable result.
        const lastCanSend = () => jest.mocked(DraftActions).mock.calls.at(-1)?.[0].canSend;

        beforeEach(() => {
            jest.mocked(DraftActions).mockClear();
        });

        const burnOnReadProps = {
            ...baseProps,
            item: {...baseProps.item, type: PostTypes.BURN_ON_READ} as PostDraft,
        };

        it('offers sending a burn-on-read draft while the policy allows it', () => {
            (useCreateBurnOnReadAccess as jest.Mock).mockReturnValue(true);

            renderWithContext(<DraftRow {...burnOnReadProps}/>, initialState);

            expect(lastCanSend()).toBe(true);
        });

        // Send and Schedule are both gated on canSend, and both are creation paths the
        // server would reject, so withdrawing the pair is right rather than collateral.
        it('withholds sending a burn-on-read draft once the policy denies it', () => {
            (useCreateBurnOnReadAccess as jest.Mock).mockReturnValue(false);

            renderWithContext(<DraftRow {...burnOnReadProps}/>, initialState);

            expect(lastCanSend()).toBe(false);
        });

        // The gate has to key on the draft's type, or an ordinary draft in a channel
        // where burn-on-read is denied would lose its Send button too.
        it('leaves an ordinary draft sendable even where burn-on-read is denied', () => {
            (useCreateBurnOnReadAccess as jest.Mock).mockReturnValue(false);

            renderWithContext(<DraftRow {...baseProps}/>, initialState);

            expect(lastCanSend()).toBe(true);
        });
    });

    describe('drafts in a conversation while dm_gm_write_access denies', () => {
        const dmId = 'dm_id';
        const dmDraftProps = {
            ...baseProps,
            item: {...baseProps.item, channelId: dmId} as PostDraft,
        };
        const lastActionProps = () => jest.mocked(DraftActions).mock.calls.at(-1)?.[0];

        // The real permission check, so the draft row sees the DM/GM write fold.
        beforeEach(() => {
            jest.mocked(DraftActions).mockClear();
            jest.mocked(haveIChannelPermission).mockImplementation(jest.requireActual('mattermost-redux/selectors/entities/roles').haveIChannelPermission);
        });

        afterEach(() => {
            jest.mocked(haveIChannelPermission).mockImplementation(() => true);
        });

        const makeState = (allowed: boolean) => ({
            ...initialState,
            entities: {
                ...initialState.entities,
                channels: {
                    channels: {...initialState.entities.channels.channels, [dmId]: {...channel, id: dmId, team_id: '', type: 'D' as ChannelType, name: 'user_id__other_id'}},
                    roles: {[dmId]: new Set(['channel_user'])},
                    myMembers: {},
                },
                users: {currentUserId: 'user_id', profiles: {user_id: {id: 'user_id', roles: ''}}},
                roles: {roles: {channel_user: {permissions: [Permissions.CREATE_POST]}}},
                groups: {groups: {}, myGroups: []},
                general: {...initialState.entities.general, config: {...initialState.entities.general.config, FeatureFlagPermissionPolicies: 'true'}},
                renderPermissions: {byResource: {permission: {'': {dm_gm_write_access: {allowed, evaluated: true, generation: 1}}}}},
            },
        });

        it('keeps the draft but withholds sending and editing it', () => {
            renderWithContext(<DraftRow {...dmDraftProps}/>, makeState(false));

            expect(lastActionProps()?.canSend).toBe(false);
            expect(lastActionProps()?.canEdit).toBe(false);
        });

        it('leaves the draft sendable once dm_gm_write_access allows', () => {
            renderWithContext(<DraftRow {...dmDraftProps}/>, makeState(true));

            expect(lastActionProps()?.canSend).toBe(true);
            expect(lastActionProps()?.canEdit).toBe(true);
        });
    });
});
