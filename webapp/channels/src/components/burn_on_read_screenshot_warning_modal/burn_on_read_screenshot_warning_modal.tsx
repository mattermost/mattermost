// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback} from 'react';
import {useIntl} from 'react-intl';

import {GenericModal} from '@mattermost/components';

import './burn_on_read_screenshot_warning_modal.scss';

interface Props {
    show: boolean;
    onConfirm: () => void;
}

/**
 * Warning modal shown when a screenshot key is detected. The opaque backdrop hides the
 * content while it is displayed; the confirm button, Esc and Enter close it.
 */
const BurnOnReadScreenshotWarningModal: React.FC<Props> = ({show, onConfirm}) => {
    const {formatMessage} = useIntl();

    const title = formatMessage({
        id: 'post.burn_on_read.screenshot_warning.title',
        defaultMessage: 'Screenshot detected',
    });

    const message = formatMessage({
        id: 'post.burn_on_read.screenshot_warning.body',
        defaultMessage: 'Burn-on-Read messages are intended to be temporary and confidential. Capturing or sharing this content outside the conversation may violate your organization\'s data handling policy.',
    });

    const confirmButtonText = formatMessage({
        id: 'post.burn_on_read.screenshot_warning.acknowledge',
        defaultMessage: 'I Understand',
    });

    // Closing goes through onHide (button, Esc and Enter), so confirm itself has nothing to do.
    const noop = useCallback((): void => {}, []);

    return (
        <GenericModal
            id='burnOnReadScreenshotWarningModal'
            className='BurnOnReadScreenshotWarningModal'
            show={show}
            modalHeaderText={title}
            onHide={onConfirm}
            backdrop='static'
            keyboardEscape={true}
            backdropClassName='BurnOnReadScreenshotWarningModal__backdrop'
            showCloseButton={false}
            compassDesign={true}
            handleConfirm={noop}
            confirmButtonText={confirmButtonText}
            autoCloseOnConfirmButton={true}
            autoFocusConfirmButton={true}
        >
            <div className='BurnOnReadScreenshotWarningModal__body'>
                {message}
            </div>
        </GenericModal>
    );
};

export default BurnOnReadScreenshotWarningModal;
