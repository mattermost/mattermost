// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {type JSX, useEffect} from 'react';
import {defineMessage, FormattedMessage, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {
    PlusIcon,
    AccountPlusOutlineIcon,
    FolderPlusOutlineIcon,
    AccountMultiplePlusOutlineIcon,
    GlobeIcon,
    AccountOutlineIcon,
} from '@mattermost/compass-icons/components';
import {Icon} from '@mattermost/compass-ui/components/icon';

import {savePreferences} from 'mattermost-redux/actions/preferences';
import {getInt} from 'mattermost-redux/selectors/entities/preferences';
import {getCurrentTeamId} from 'mattermost-redux/selectors/entities/teams';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';

import {switchToChannels} from 'actions/views/onboarding_tasks';
import {getSidebarBrowseOrAddChannelMenuPluginComponents} from 'selectors/plugins';

import {useInviteCapability} from 'components/invitation_modal/invite_capability';
import * as Menu from 'components/menu';
import {AutoTourStatus, OnboardingTourSteps, TTNameMapToATStatusKey, TutorialTourName} from 'components/tours';
import {useShowOnboardingTutorialStep, CreateAndJoinChannelsTour, InvitePeopleTour} from 'components/tours/onboarding_tour';

import {useProductRailKind} from 'hooks/useProductRailKind';
import type {KindMessages} from 'utils/channel_kind';

import type {GlobalState} from 'types/store';
import type {SidebarBrowseOrAddChannelMenuAction} from 'types/store/plugins';

export const ELEMENT_ID_FOR_BROWSE_OR_ADD_CHANNEL_MENU = 'browserOrAddChannelMenu';
export const ELEMENT_ID_FOR_BROWSE_OR_ADD_CHANNEL_MENU_BUTTON = 'browseOrAddChannelMenuButton';

const BrowseOrAddChannelMenuTrigger = Menu.createMenuIconButtonTrigger({
    size: 'small',
    style: 'inverted',
    rounded: true,
    className: 'browseOrAddChannelMenuTrigger',
});

type Props = {
    canCreateChannel: boolean;
    onCreateNewChannelClick: () => void;
    canJoinPublicChannel: boolean;
    onBrowseChannelClick: () => void;
    onOpenDirectMessageClick: () => void;
    canCreateCustomGroups: boolean;
    onCreateNewUserGroupClick: () => void;
    unreadFilterEnabled: boolean;
    onCreateNewCategoryClick: () => void;
    onInvitePeopleClick: () => void;
};

/* eslint-disable formatjs/enforce-placeholders -- no placeholders */
const browseMessages: KindMessages = {
    channel: defineMessage({id: 'sidebarLeft.browserOrCreateChannelMenu.browseChannelsMenuItem.primaryLabel', defaultMessage: 'Browse channels'}),
    board: defineMessage({id: 'sidebarLeft.browserOrCreateChannelMenu.browseChannelsMenuItem.primaryLabel.board', defaultMessage: 'Browse boards'}),
};
/* eslint-enable formatjs/enforce-placeholders */

export default function SidebarBrowserOrAddChannelMenu(props: Props) {
    const {formatMessage} = useIntl();
    const productRailKind = useProductRailKind();
    const currentTeamId = useSelector(getCurrentTeamId);
    const pluginMenuItems = useSelector(getSidebarBrowseOrAddChannelMenuPluginComponents);

    const dispatch = useDispatch();
    const currentUserId = useSelector(getCurrentUserId);
    const showCreateAndJoinChannelsTutorialTip = useShowOnboardingTutorialStep(OnboardingTourSteps.CREATE_AND_JOIN_CHANNELS);
    const showInvitePeopleTutorialTip = useShowOnboardingTutorialStep(OnboardingTourSteps.INVITE_PEOPLE);
    const {mode: inviteMode} = useInviteCapability();
    const isAutoTourEnabled = useSelector((state: GlobalState) => getInt(
        state,
        TutorialTourName.ONBOARDING_TUTORIAL_STEP,
        TTNameMapToATStatusKey[TutorialTourName.ONBOARDING_TUTORIAL_STEP],
        AutoTourStatus.DISABLED,
    ) === AutoTourStatus.ENABLED);

    // The invite tip is the only control that advances this step. Skip it when the item is hidden.
    // A dismissed tour keeps this step saved, so only an active tour should change the open view.
    useEffect(() => {
        if (inviteMode !== 'none' || !showInvitePeopleTutorialTip || !currentUserId) {
            return;
        }

        dispatch(savePreferences(currentUserId, [{
            user_id: currentUserId,
            category: TutorialTourName.ONBOARDING_TUTORIAL_STEP,
            name: currentUserId,
            value: String(OnboardingTourSteps.SEND_MESSAGE),
        }]));
        if (!isAutoTourEnabled) {
            return;
        }

        Menu.dismissMenu();
        dispatch(switchToChannels());
    }, [currentUserId, dispatch, inviteMode, isAutoTourEnabled, showInvitePeopleTutorialTip]);

    let createNewChannelMenuItem: JSX.Element | null = null;
    if (props.canCreateChannel) {
        createNewChannelMenuItem = (
            <Menu.Item
                id='createNewChannelMenuItem'
                onClick={props.onCreateNewChannelClick}
                leadingElement={<PlusIcon size={18}/>}
                labels={(
                    <FormattedMessage
                        id='sidebarLeft.browserOrCreateChannelMenu.createNewChannelMenuItem.primaryLabel'
                        defaultMessage='Create new channel'
                    />
                )}
                trailingElements={showCreateAndJoinChannelsTutorialTip && <CreateAndJoinChannelsTour/>}
                aria-haspopup='true'
            />
        );
    }

    let browseChannelsMenuItem: JSX.Element | null = null;
    if (props.canJoinPublicChannel) {
        browseChannelsMenuItem = (
            <Menu.Item
                id='browseChannelsMenuItem'
                onClick={props.onBrowseChannelClick}
                leadingElement={<GlobeIcon size={18}/>}
                labels={<FormattedMessage {...browseMessages[productRailKind]}/>}
                aria-haspopup='true'
            />
        );
    }

    const createDirectMessageMenuItem = (
        <Menu.Item
            id='openDirectMessageMenuItem'
            onClick={props.onOpenDirectMessageClick}
            leadingElement={<AccountOutlineIcon size={18}/>}
            labels={(
                <FormattedMessage
                    id='sidebarLeft.browserOrCreateChannelMenu.openDirectMessageMenuItem.primaryLabel'
                    defaultMessage='Open a direct message'
                />
            )}
            aria-haspopup='true'
        />
    );

    let createUserGroupMenuItem: JSX.Element | null = null;
    if (props.canCreateCustomGroups) {
        createUserGroupMenuItem = (
            <Menu.Item
                id='createUserGroupMenuItem'
                onClick={props.onCreateNewUserGroupClick}
                leadingElement={<AccountMultiplePlusOutlineIcon size={18}/>}
                labels={(
                    <FormattedMessage
                        id='sidebarLeft.browserOrCreateChannelMenu.createUserGroupMenuItem.primaryLabel'
                        defaultMessage='Create new user group'
                    />
                )}
                aria-haspopup='true'
            />
        );
    }

    let createNewCategoryMenuItem: JSX.Element | null = null;
    if (!props.unreadFilterEnabled) {
        createNewCategoryMenuItem = (
            <Menu.Item
                id='createCategoryMenuItem'
                onClick={props.onCreateNewCategoryClick}
                leadingElement={<FolderPlusOutlineIcon size={18}/>}
                labels={(
                    <FormattedMessage
                        id='sidebarLeft.browserOrCreateChannelMenu.createCategoryMenuItem.primaryLabel'
                        defaultMessage='Create new category'
                    />
                )}
                aria-haspopup='true'
            />
        );
    }

    let invitePeopleMenuItem: JSX.Element | null = null;
    if (inviteMode !== 'none') {
        const guestsOnly = inviteMode === 'guests';
        invitePeopleMenuItem = (
            <Menu.Item
                id='invitePeopleMenuItem'
                onClick={props.onInvitePeopleClick}
                leadingElement={<AccountPlusOutlineIcon size={18}/>}
                labels={guestsOnly ? (
                    <>
                        <FormattedMessage
                            id='sidebarLeft.browserOrCreateChannelMenu.inviteGuestsMenuItem.primaryLabel'
                            defaultMessage='Invite guests'
                            description='Menu item in the sidebar + menu that opens the invite dialog, shown when the user can invite guests but cannot add members.'
                        />
                        <FormattedMessage
                            id='sidebarLeft.browserOrCreateChannelMenu.inviteGuestsMenuItem.secondaryLabel'
                            defaultMessage='Invite guests to the team'
                            description='Secondary description under the Invite guests item in the sidebar + menu.'
                        />
                    </>
                ) : (
                    <>
                        <FormattedMessage
                            id='sidebarLeft.browserOrCreateChannelMenu.invitePeopleMenuItem.primaryLabel'
                            defaultMessage='Invite people'
                        />
                        <FormattedMessage
                            id='sidebarLeft.browserOrCreateChannelMenu.invitePeopleMenuItem.secondaryLabel'
                            defaultMessage='Add people to the team'
                        />
                    </>
                )}
                trailingElements={showInvitePeopleTutorialTip && <InvitePeopleTour/>}
                aria-haspopup='true'
            />
        );
    }

    let pluggableMenuItems: JSX.Element[] = [];
    let afterCreateChannelMenuItems: JSX.Element[] = [];
    if (pluginMenuItems) {
        const toMenuItem = (item: SidebarBrowseOrAddChannelMenuAction) => {
            const handlePluginItemClick = () => {
                if (item.action) {
                    item.action(currentTeamId);
                }
            };

            return (
                <Menu.Item
                    id={item.id + '_pluginmenuitem'}
                    key={item.id + '_pluginmenuitem'}
                    onClick={handlePluginItemClick}
                    leadingElement={item.icon}
                    labels={<span>{item.text}</span>}
                />
            );
        };
        afterCreateChannelMenuItems = pluginMenuItems.filter((item) => item.placement === 'afterCreateChannel').map(toMenuItem);
        pluggableMenuItems = pluginMenuItems.filter((item) => item.placement !== 'afterCreateChannel').map(toMenuItem);
    }

    return (
        <Menu.Container
            menuButton={{
                id: ELEMENT_ID_FOR_BROWSE_OR_ADD_CHANNEL_MENU_BUTTON,
                'aria-label': formatMessage({
                    id: 'sidebarLeft.browserOrCreateChannelMenuButton.label',
                    defaultMessage: 'Browse or create channels',
                }),
                as: BrowseOrAddChannelMenuTrigger,
                children: <Icon glyph={<PlusIcon/>}/>,
            }}
            menuButtonTooltip={{
                text: formatMessage({id: 'sidebarLeft.browserOrCreateChannelMenuButton.label', defaultMessage: 'Browse or create channels'}),
            }}
            menu={{
                id: 'browserOrAddChannelMenu',
                'aria-labelledby': ELEMENT_ID_FOR_BROWSE_OR_ADD_CHANNEL_MENU_BUTTON,
            }}
        >
            {createNewChannelMenuItem}
            {afterCreateChannelMenuItems}
            {browseChannelsMenuItem}
            {createDirectMessageMenuItem}
            {createUserGroupMenuItem}
            {pluggableMenuItems}
            {Boolean(createNewCategoryMenuItem) &&
                <Menu.Separator/>
            }
            {createNewCategoryMenuItem}
            {invitePeopleMenuItem && <Menu.Separator/>}
            {invitePeopleMenuItem}
        </Menu.Container>
    );
}
