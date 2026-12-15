// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState, useEffect, useCallback, useRef} from 'react';
import {FormattedMessage, defineMessage} from 'react-intl';
import {useDispatch} from 'react-redux';

import {Button} from '@mattermost/compass-ui/components/button';
import {GenericModal} from '@mattermost/components';
import type {UserProfile} from '@mattermost/types/users';

import {getProfilesByIds, searchProfiles} from 'mattermost-redux/actions/users';
import type {ActionResult} from 'mattermost-redux/types/actions';

import SearchableUserList from 'components/searchable_user_list/searchable_user_list_container';

import type {KindMessages} from 'utils/channel_kind';

import type {ChannelKind} from 'types/store/plugins';

import './channel_access_rules_confirm_modal.scss';

type ChannelAccessRulesConfirmModalProps = {
    show: boolean;
    onHide: () => void;
    onConfirm: () => void;
    channelName: string;
    channelId: string;
    teamId: string;
    usersToAdd: string[];
    usersToRemove: string[];
    isProcessing?: boolean;
    autoSyncEnabled?: boolean;
    isStacked?: boolean;
    willShowActivityWarning?: boolean;

    /** The channel's kind, which picks the words: "board" rather than "channel" for a board. */
    channelKind?: ChannelKind;
};

const USERS_PER_PAGE = 50;
const USERS_SEARCH_LIMIT = 1000;

function ChannelAccessRulesConfirmModal({
    show,
    onHide,
    onConfirm,
    channelName,
    channelId,
    teamId,
    usersToAdd,
    usersToRemove,
    isProcessing = false,
    autoSyncEnabled = false,
    isStacked = false,
    willShowActivityWarning = false,
    channelKind = 'channel',
}: ChannelAccessRulesConfirmModalProps) {
    const dispatch = useDispatch();

    const [showUserList, setShowUserList] = useState(false);
    const [activeTab, setActiveTab] = useState<'allowed' | 'restricted'>('allowed');
    const [allowedUsers, setAllowedUsers] = useState<UserProfile[]>([]);
    const [restrictedUsers, setRestrictedUsers] = useState<UserProfile[]>([]);
    const [searchResults, setSearchResults] = useState<UserProfile[] | null>(null);
    const searchRequestId = useRef(0);

    // Load user profiles when modal opens or user list is shown
    useEffect(() => {
        if (show && showUserList) {
            loadUserProfiles();
        }
    }, [show, showUserList]);

    const loadUserProfiles = useCallback(async () => {
        // Load allowed users (users to add)
        if (usersToAdd.length > 0) {
            const result = await dispatch(getProfilesByIds(usersToAdd) as any) as ActionResult<UserProfile[]>;
            if (result?.data) {
                setAllowedUsers(result.data);
            }
        }

        // Load restricted users (users to remove)
        if (usersToRemove.length > 0) {
            const result = await dispatch(getProfilesByIds(usersToRemove) as any) as ActionResult<UserProfile[]>;
            if (result?.data) {
                setRestrictedUsers(result.data);
            }
        }
    }, [usersToAdd, usersToRemove, dispatch]);

    const clearSearch = () => {
        searchRequestId.current++;
        setSearchResults(null);
    };

    const handleViewUsers = () => {
        setShowUserList(true);
    };

    const handleHideUsers = () => {
        clearSearch();
        setShowUserList(false);
    };

    const handleTabChange = (tab: 'allowed' | 'restricted') => {
        clearSearch();
        setActiveTab(tab);
    };

    const handleSearch = async (searchTerm: string) => {
        const term = searchTerm.trim();
        if (!term) {
            clearSearch();
            return;
        }

        const requestId = ++searchRequestId.current;

        // Allowed users are team members outside the channel and restricted users are current
        // channel members, so the server search is scoped the same way before keeping only the
        // users affected by the rules.
        const affectedUserIds = new Set(activeTab === 'allowed' ? usersToAdd : usersToRemove);
        const scope = activeTab === 'allowed' ? {team_id: teamId, not_in_channel_id: channelId} : {in_channel_id: channelId};
        const result = await dispatch(searchProfiles(term, {...scope, allow_inactive: true, limit: USERS_SEARCH_LIMIT}) as any) as ActionResult<UserProfile[]>;

        if (requestId !== searchRequestId.current) {
            return;
        }

        setSearchResults((result?.data ?? []).filter((user) => affectedUserIds.has(user.id)));
    };

    const handleClose = () => {
        // Reset state when closing
        clearSearch();
        setShowUserList(false);
        setActiveTab('allowed');
        setAllowedUsers([]);
        setRestrictedUsers([]);
        onHide();
    };

    const hasChanges = usersToAdd.length > 0 || usersToRemove.length > 0;

    // Don't show modal if there are no changes
    if (!hasChanges) {
        return null;
    }

    const modalTitle = willShowActivityWarning ? (
        <FormattedMessage
            id={'channel_settings.access_rules.confirm_modal.title_with_warning'}
            defaultMessage={'Review membership impact'}
        />
    ) : (
        <FormattedMessage
            id={'channel_settings.access_rules.confirm_modal.title'}
            defaultMessage={'Save and apply rules'}
        />
    );

    const modalSubtitle = channelName;

    const membershipChangeMessage = (
        <FormattedMessage
            {...messages.membershipChange[channelKind]}
            values={{
                addCount: usersToAdd.length,
                removeCount: usersToRemove.length,
                strong: (chunks: React.ReactNode) => <strong>{chunks}</strong>,
            }}
        />
    );

    const currentUsers = searchResults ?? (activeTab === 'allowed' ? allowedUsers : restrictedUsers);
    const totalCount = activeTab === 'allowed' ? usersToAdd.length : usersToRemove.length;

    // Common buttons component
    const renderButtons = (leftButton: React.ReactNode) => (
        <div className='ChannelAccessRulesConfirmModal__buttons'>
            <div className='ChannelAccessRulesConfirmModal__buttons__left'>
                {leftButton}
            </div>
            <div className='ChannelAccessRulesConfirmModal__buttons__right'>
                <Button
                    emphasis='tertiary'
                    onClick={handleClose}
                    disabled={isProcessing}
                >
                    <FormattedMessage
                        id='channel_settings.access_rules.confirm_modal.cancel'
                        defaultMessage='Cancel'
                    />
                </Button>
                <Button
                    onClick={onConfirm}
                    disabled={isProcessing}
                    destructive={true}
                    loading={isProcessing}
                >
                    {(() => {
                        if (isProcessing) {
                            return (
                                <FormattedMessage
                                    id='channel_settings.access_rules.confirm_modal.saving'
                                    defaultMessage='Saving...'
                                />
                            );
                        }

                        if (willShowActivityWarning) {
                            return (
                                <FormattedMessage
                                    id='channel_settings.access_rules.confirm_modal.continue'
                                    defaultMessage='Continue'
                                />
                            );
                        }

                        return autoSyncEnabled ? (
                            <FormattedMessage
                                id={'channel_settings.access_rules.confirm_modal.save_and_apply'}
                                defaultMessage={'Save and apply'}
                            />
                        ) : (
                            <FormattedMessage
                                id={'channel_settings.access_rules.confirm_modal.save'}
                                defaultMessage={'Save'}
                            />
                        );
                    })()}
                </Button>
            </div>
        </div>
    );

    return (
        <GenericModal
            className='ChannelAccessRulesConfirmModal a11y__modal'
            id='channel-access-rules-confirm-modal'
            show={show}
            onHide={handleClose}
            onExited={handleClose}
            compassDesign={true}
            modalHeaderText={modalTitle}
            modalSubheaderText={modalSubtitle}
            bodyPadding={false}
            isStacked={isStacked}
        >
            {showUserList ? (

                // Detailed user list view
                <div className='ChannelAccessRulesConfirmModal__details'>
                    <div className='ChannelAccessRulesConfirmModal__message'>
                        {membershipChangeMessage}
                    </div>
                    <div className='ChannelAccessRulesConfirmModal__tabs'>
                        <button
                            className={`ChannelAccessRulesConfirmModal__tab ${activeTab === 'allowed' ? 'active' : ''}`}
                            onClick={() => handleTabChange('allowed')}
                        >
                            <FormattedMessage
                                id='channel_settings.access_rules.confirm_modal.allowed_tab'
                                defaultMessage='Allowed ({count})'
                                values={{count: usersToAdd.length}}
                            />
                        </button>
                        <button
                            className={`ChannelAccessRulesConfirmModal__tab ${activeTab === 'restricted' ? 'active' : ''}`}
                            onClick={() => handleTabChange('restricted')}
                        >
                            <FormattedMessage
                                id='channel_settings.access_rules.confirm_modal.restricted_tab'
                                defaultMessage='Restricted ({count})'
                                values={{count: usersToRemove.length}}
                            />
                        </button>
                    </div>

                    <div className='ChannelAccessRulesConfirmModal__userList'>
                        {totalCount > 0 ? (
                            <SearchableUserList
                                key={activeTab}
                                users={currentUsers}
                                usersPerPage={USERS_PER_PAGE}
                                total={totalCount}
                                actionUserProps={{}}
                                focusOnMount={false}
                                nextPage={() => {}}
                                search={handleSearch}
                            />
                        ) : (
                            <div className='ChannelAccessRulesConfirmModal__noResults'>
                                <FormattedMessage
                                    id='channel_settings.access_rules.confirm_modal.no_users'
                                    defaultMessage='No users in this category'
                                />
                            </div>
                        )}
                    </div>

                    {renderButtons(
                        <Button
                            emphasis='tertiary'
                            onClick={handleHideUsers}
                            disabled={isProcessing}
                        >
                            <FormattedMessage
                                id='channel_settings.access_rules.confirm_modal.hide_users'
                                defaultMessage='Hide users'
                            />
                        </Button>,
                    )}
                </div>
            ) : (

                // Summary view
                <div className='ChannelAccessRulesConfirmModal__summary'>
                    <div className='ChannelAccessRulesConfirmModal__message'>
                        {membershipChangeMessage}
                    </div>
                    <div className='ChannelAccessRulesConfirmModal__question'>
                        <FormattedMessage
                            id='channel_settings.access_rules.confirm_modal.question'
                            defaultMessage='Are you sure you want to save and apply the access rules?'
                        />
                    </div>
                    {renderButtons(
                        <Button
                            emphasis='tertiary'
                            onClick={handleViewUsers}
                            disabled={isProcessing}
                        >
                            <FormattedMessage
                                id='channel_settings.access_rules.confirm_modal.view_users'
                                defaultMessage='View users'
                            />
                        </Button>,
                    )}
                </div>
            )}
        </GenericModal>
    );
}

/* eslint-disable formatjs/enforce-placeholders -- values are passed where each message is rendered */
const messages = {
    membershipChange: {
        channel: defineMessage({
            id: 'channel_settings.access_rules.confirm_modal.message',
            defaultMessage: 'Applying these access rules will add <strong>{addCount, number} {addCount, plural, one {user} other {users}}</strong> to the channel and remove <strong>{removeCount, number} current channel {removeCount, plural, one {member} other {members}}</strong>.',
        }),
        board: defineMessage({
            id: 'channel_settings.access_rules.confirm_modal.message.board',
            defaultMessage: 'Applying these access rules will add <strong>{addCount, number} {addCount, plural, one {user} other {users}}</strong> to the board and remove <strong>{removeCount, number} current board {removeCount, plural, one {member} other {members}}</strong>.',
        }),
    },
} satisfies Record<string, KindMessages>;
/* eslint-enable formatjs/enforce-placeholders */

export default ChannelAccessRulesConfirmModal;
