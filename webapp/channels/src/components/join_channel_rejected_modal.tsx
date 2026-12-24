// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {FormattedMessage} from 'react-intl';

import ConfirmModal from 'components/confirm_modal';

type Props = {
    onExited: () => void;
};

function JoinChannelRejectedModal({onExited}: Props) {
    const [show, setShow] = React.useState<boolean>(true);

    const handleHide = () => {
        setShow(false);
    };

    return (
        <ConfirmModal
            show={show}
            title={
                <FormattedMessage
                    id='join_channel_rejected_modal.title'
                    defaultMessage='Unable to join channel'
                />
            }
            message={
                <FormattedMessage
                    id='join_channel_rejected_modal.message'
                    defaultMessage='Channel access is restricted by user attribute values. Only users with the matching attribute values can join the channel.'
                />
            }
            confirmButtonText={
                <FormattedMessage
                    id='generic.okay'
                    defaultMessage='Okay'
                />
            }
            hideCancel={true}
            onConfirm={handleHide}
            onCancel={handleHide}
            onExited={onExited}
        />
    );
}

export default React.memo(JoinChannelRejectedModal);
