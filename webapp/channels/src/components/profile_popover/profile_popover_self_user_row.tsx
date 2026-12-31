// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {AccountOutlineIcon, SendIcon} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {IconButton} from '@mattermost/compass-ui/components/icon-button';
import {WithTooltip} from '@mattermost/shared/components/tooltip';
import type {GlobalState} from '@mattermost/types/store';

import {hasDirectChannelWithUser} from 'mattermost-redux/selectors/entities/channels';
import {canStartDmGm, isDmGmReadDenied} from 'mattermost-redux/selectors/entities/render_permissions';

import {openModal} from 'actions/views/modals';

import UserSettingsModal from 'components/user_settings/modal';

import {ModalIdentifiers} from 'utils/constants';

type Props = {
    userId: string;
    currentUserId: string;
    haveOverrideProp: boolean;
    hide?: () => void;
    returnFocus: () => void;
    handleCloseModals: () => void;
    handleShowDirectChannel: (e: React.MouseEvent<HTMLButtonElement>) => void;
};

const ProfilePopoverSelfUserRow = ({
    userId,
    currentUserId,
    haveOverrideProp,
    hide,
    returnFocus,
    handleCloseModals,
    handleShowDirectChannel,
}: Props) => {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();

    // Hidden rather than disabled: there is no one else to explain the restriction to.
    const canOpenSelfDM = useSelector((state: GlobalState) => !isDmGmReadDenied(state) && (hasDirectChannelWithUser(state, userId) || canStartDmGm(state)));

    const handleEditAccountSettings = useCallback(() => {
        hide?.();

        // Close other modals first, or the settings modal would be closed with them.
        handleCloseModals();
        dispatch(openModal({
            modalId: ModalIdentifiers.USER_SETTINGS,
            dialogType: UserSettingsModal,
            dialogProps: {isContentProductSettings: false, onExited: returnFocus},
        }));
    }, [hide, returnFocus, handleCloseModals]);

    if (userId !== currentUserId || haveOverrideProp) {
        return null;
    }

    return (
        <div
            className='user-popover__bottom-row-container'
        >
            <Button
                type='button'
                emphasis='primary'
                size='small'
                onClick={handleEditAccountSettings}
                leadingIcon={<Icon glyph={<AccountOutlineIcon/>}/>}
            >
                <FormattedMessage
                    id='user_profile.account.editProfile'
                    defaultMessage='Edit Profile'
                />
            </Button>
            {canOpenSelfDM && (
                <WithTooltip
                    title={formatMessage({id: 'user_profile.send.dm.yourself', defaultMessage: 'Send yourself a message'})}
                >
                    <IconButton
                        size='small'
                        icon={<Icon glyph={<SendIcon/>}/>}
                        onClick={handleShowDirectChannel}
                        aria-label={formatMessage({id: 'user_profile.send.dm.yourself', defaultMessage: 'Send yourself a message'})}
                    />
                </WithTooltip>
            )}
        </div>
    );
};

export default ProfilePopoverSelfUserRow;
