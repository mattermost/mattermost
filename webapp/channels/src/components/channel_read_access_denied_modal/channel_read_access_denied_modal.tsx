// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useState} from 'react';
import {Modal} from 'react-bootstrap';
import {FormattedMessage} from 'react-intl';

import {Button} from '@mattermost/shared/components/button';

type Props = {
    onExited: () => void;
    channelName?: string;

    // Set when direct and group messages were lost rather than a channel: 'all' when the
    // session's dm_gm_read_access decision hides every one, 'one' when a rule about the
    // conversation's members denies the open one.
    conversations?: 'all' | 'one';
};

export default function ChannelReadAccessDeniedModal({onExited, channelName, conversations}: Props) {
    const [show, setShow] = useState(true);
    const onHide = useCallback(() => setShow(false), []);

    const name = channelName || (
        <FormattedMessage
            id='channel_access_denied.channelName'
            defaultMessage='this channel'
        />
    );

    return (
        <Modal
            dialogClassName='a11y__modal'
            show={show}
            onHide={onHide}
            onExited={onExited}
            role='none'
            aria-labelledby='channelAccessDeniedModalLabel'
        >
            <Modal.Header closeButton={true}>
                <Modal.Title
                    componentClass='h1'
                    id='channelAccessDeniedModalLabel'
                >
                    <FormattedMessage
                        id='channel_access_denied.title'
                        defaultMessage='No longer available'
                    />
                </Modal.Title>
            </Modal.Header>
            <Modal.Body>
                <p>
                    {conversations === 'all' && (
                        <FormattedMessage
                            id='channel_access_denied.dm_gm.body'
                            defaultMessage='You no longer have access to direct and group messages. They will reappear if access is restored.'
                        />
                    )}
                    {conversations === 'one' && (
                        <FormattedMessage
                            id='channel_access_denied.dm_gm.conversation_body'
                            defaultMessage='You no longer have access to this conversation. It will reappear if access is restored.'
                        />
                    )}
                    {!conversations && (
                        <FormattedMessage
                            id='channel_access_denied.body'
                            defaultMessage='You no longer have access to {channel}. Your membership has not changed, and the channel will reappear if you regain access.'
                            values={{channel: <span className='name'>{name}</span>}}
                        />
                    )}
                </p>
            </Modal.Body>
            <Modal.Footer>
                <Button
                    type='button'
                    emphasis='primary'
                    onClick={onHide}
                    id='channelAccessDeniedBtn'
                >
                    <FormattedMessage
                        id='channel_access_denied.okay'
                        defaultMessage='Okay'
                    />
                </Button>
            </Modal.Footer>
        </Modal>
    );
}
