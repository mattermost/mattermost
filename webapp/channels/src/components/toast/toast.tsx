// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React from 'react';
import type {ReactNode, MouseEventHandler} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {WithTooltip} from '@mattermost/shared/components/tooltip';

import CloseIcon from 'components/widgets/icons/close_icon';
import UnreadAboveIcon from 'components/widgets/icons/unread_above_icon';
import UnreadBelowIcon from 'components/widgets/icons/unread_below_icon';

import Constants from 'utils/constants';

import './toast.scss';

export type Props = {
    onClick?: MouseEventHandler<HTMLButtonElement>;
    onClickMessage?: ReactNode;
    onDismiss?: () => void;
    children?: ReactNode;
    show: boolean;
    showActions?: boolean; //used for showing jump actions
    width: number;
    extraClasses?: string;
    jumpDirection?: 'up' | 'down';
};

export default function Toast({
    onClick,
    onClickMessage,
    onDismiss,
    children,
    show,
    showActions,
    width,
    extraClasses = '',
    jumpDirection = 'down',
}: Props) {
    const {formatMessage} = useIntl();

    function handleDismiss() {
        if (typeof onDismiss === 'function') {
            onDismiss();
        }
    }

    const toastClass = classNames('toast', {
        toast__visible: show,
        [extraClasses]: extraClasses.length > 0,
    });

    const toastActionClass = classNames('toast__message', {
        toast__pointer: showActions,
    });

    return (
        <div className={toastClass}>
            {showActions ? (
                <button
                    type='button'
                    className={toastActionClass}
                    onClick={onClick}
                >
                    <span className='toast__jump'>
                        {jumpDirection === 'down' ? (<UnreadBelowIcon/>) : (<UnreadAboveIcon/>)}
                        {width > Constants.MOBILE_SCREEN_WIDTH && onClickMessage}
                    </span>
                    {children}
                </button>
            ) : (
                <div className={toastActionClass}>
                    {children}
                </div>
            )}
            <WithTooltip
                title={
                    <>
                        <FormattedMessage
                            id='general_button.close'
                            defaultMessage='Close'
                        />
                        <div className='tooltip__shortcut--txt'>
                            <FormattedMessage
                                id='general_button.esc'
                                defaultMessage='Esc'
                            />
                        </div>
                    </>
                }
                disabled={!showActions || !show}
            >
                <button
                    type='button'
                    className='toast__dismiss'
                    onClick={handleDismiss}
                    aria-label={formatMessage({id: 'general_button.close', defaultMessage: 'Close'})}
                    data-testid={extraClasses ? `dismissToast-${extraClasses}` : 'dismissToast'}
                >
                    <CloseIcon
                        className='close-btn'
                        id='dismissToast'
                    />
                </button>
            </WithTooltip>
        </div>
    );
}
