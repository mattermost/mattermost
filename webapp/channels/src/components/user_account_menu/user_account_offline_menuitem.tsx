// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useMemo} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {useDispatch} from 'react-redux';

import {CheckIcon} from '@mattermost/compass-icons/components';
import {StatusBadge} from '@mattermost/compass-ui/components/status-badge';
import type {UserProfile} from '@mattermost/types/users';

import {setStatus} from 'mattermost-redux/actions/users';

import {openModal} from 'actions/views/modals';

import * as Menu from 'components/menu';
import ResetStatusModal from 'components/reset_status_modal';

import {ModalIdentifiers, UserStatuses} from 'utils/constants';
import {getStatusBadgeProps} from 'utils/status_badge';

interface Props {
    userId: UserProfile['id'];
    shouldConfirmBeforeStatusChange: boolean;
    isStatusOffline: boolean;
}

export default function UserAccountOfflineMenuItem(props: Props) {
    const dispatch = useDispatch();
    const {formatMessage} = useIntl();
    const statusBadgeProps = getStatusBadgeProps(UserStatuses.OFFLINE, formatMessage, 'icon');

    function handleClick() {
        if (props.shouldConfirmBeforeStatusChange) {
            dispatch(
                openModal({
                    modalId: ModalIdentifiers.RESET_STATUS,
                    dialogType: ResetStatusModal,
                    dialogProps: {
                        newStatus: UserStatuses.OFFLINE,
                    },
                }),
            );
        } else {
            dispatch(
                setStatus({
                    user_id: props.userId,
                    status: UserStatuses.OFFLINE,
                }),
            );
        }
    }

    const trailingElement = useMemo(() => {
        if (props.isStatusOffline) {
            return (
                <CheckIcon
                    size={16}
                    className='userAccountMenu_menuItemTrailingCheckIcon'
                    aria-hidden='true'
                />
            );
        }

        return null;
    }, [props.isStatusOffline]);

    return (
        <Menu.Item
            leadingElement={
                statusBadgeProps && (
                    <span
                        className='userAccountMenu_offlineMenuItem_icon'
                        aria-hidden='true'
                    >
                        <StatusBadge {...statusBadgeProps} />
                    </span>
                )
            }
            labels={
                <FormattedMessage
                    id='userAccountMenu.offlineMenuItem.label'
                    defaultMessage='Offline'
                />
            }
            trailingElements={trailingElement}
            aria-checked={props.isStatusOffline}
            onClick={handleClick}
        />
    );
}
