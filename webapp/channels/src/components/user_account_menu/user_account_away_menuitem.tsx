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
    isStatusAway: boolean;
}

export default function UserAccountAwayMenuItem(props: Props) {
    const dispatch = useDispatch();
    const {formatMessage} = useIntl();
    const statusBadgeProps = getStatusBadgeProps(UserStatuses.AWAY, formatMessage, 'icon');

    function handleClick() {
        if (props.shouldConfirmBeforeStatusChange) {
            dispatch(
                openModal({
                    modalId: ModalIdentifiers.RESET_STATUS,
                    dialogType: ResetStatusModal,
                    dialogProps: {
                        newStatus: UserStatuses.AWAY,
                    },
                }),
            );
        } else {
            dispatch(
                setStatus({
                    user_id: props.userId,
                    status: UserStatuses.AWAY,
                }),
            );
        }
    }

    const trailingElement = useMemo(() => {
        if (props.isStatusAway) {
            return (
                <CheckIcon
                    size={16}
                    className='userAccountMenu_menuItemTrailingCheckIcon'
                    aria-hidden='true'
                />
            );
        }

        return null;
    }, [props.isStatusAway]);

    return (
        <Menu.Item
            leadingElement={
                statusBadgeProps && (
                    <span
                        className='userAccountMenu_awayMenuItem_icon'
                        aria-hidden='true'
                    >
                        <StatusBadge {...statusBadgeProps} />
                    </span>
                )
            }
            labels={
                <FormattedMessage
                    id='userAccountMenu.awayMenuItem.label'
                    defaultMessage='Away'
                />
            }
            trailingElements={trailingElement}
            aria-checked={props.isStatusAway}
            onClick={handleClick}
        />
    );
}
