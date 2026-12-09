// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState, useCallback} from 'react';
import {FormattedMessage, defineMessage, useIntl} from 'react-intl';
import {useDispatch} from 'react-redux';

import {Button} from '@mattermost/compass-ui/components/button';
import type {Channel} from '@mattermost/types/channels';

import {deleteChannel} from 'actions/views/channel';

import ConfirmationModal from 'components/confirm_modal';

import {useChannelKind} from 'hooks/useChannelKind';
import type {KindMessages} from 'utils/channel_kind';
import {channelKindMessages} from 'utils/channel_kind_messages';

import ChannelSettingsReadOnlyNotice from './channel_settings_read_only_notice';

type ChannelSettingsArchiveTabProps = {
    channel: Channel;
    onHide: () => void;
    isReadOnly?: boolean;
};

function ChannelSettingsArchiveTab({
    channel,
    onHide,
    isReadOnly = false,
}: ChannelSettingsArchiveTabProps) {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();
    const channelKind = useChannelKind(channel);

    const [showArchiveConfirmModal, setShowArchiveConfirmModal] = useState(false);

    const handleArchiveChannel = useCallback(() => {
        setShowArchiveConfirmModal(true);
    }, []);

    const doArchiveChannel = async () => {
        // Call the delete channel action which handles validation, redirection, and notification sounds
        await dispatch(deleteChannel(channel.id));

        // Close the modal
        onHide();
    };

    return (
        <div className='ChannelSettingsModal__archiveTab'>
            {isReadOnly && <ChannelSettingsReadOnlyNotice/>}
            <FormattedMessage {...messages.warning[channelKind]}/>
            <Button
                type='button'
                destructive={true}
                onClick={handleArchiveChannel}
                disabled={isReadOnly}
                id='channelSettingsArchiveChannelButton'
                aria-label={formatMessage(messages.buttonAriaLabel[channelKind], {displayName: channel.display_name})}
            >
                <FormattedMessage {...messages.button[channelKind]}/>
            </Button>

            {showArchiveConfirmModal && (
                <ConfirmationModal
                    id='archiveChannelConfirmModal'
                    show={true}
                    title={formatMessage(messages.confirmTitle[channelKind])}
                    message={
                        <div>
                            <p>
                                <FormattedMessage {...channelKindMessages.archivedChannelsWarning[channelKind]}/>
                            </p>
                            <p>
                                <FormattedMessage
                                    {...channelKindMessages.confirmArchive[channelKind]}
                                    values={{
                                        display_name: channel.display_name,
                                        strong: (chunks) => <strong>{chunks}</strong>,
                                    }}
                                />
                            </p>
                        </div>
                    }
                    confirmButtonText={formatMessage({id: 'channel_settings.modal.confirmArchive', defaultMessage: 'Confirm'})}
                    onConfirm={doArchiveChannel}
                    onCancel={() => setShowArchiveConfirmModal(false)}
                    destructive={true}
                    modalClass='archiveChannelConfirmModal'
                    focusOriginElement='channelSettingsArchiveChannelButton'
                    isStacked={true}
                />
            )}
        </div>
    );
}

/* eslint-disable formatjs/enforce-placeholders -- values are passed where each message is rendered */
const messages = {
    warning: {
        channel: defineMessage({
            id: 'channel_settings.archive.warning',
            defaultMessage: "Archiving a channel removes it from the user interface, but doesn't permanently delete the channel. New messages can't be posted to archived channels.",
        }),
        board: defineMessage({
            id: 'channel_settings.archive.warning.board',
            defaultMessage: "Archiving a board removes it from the user interface, but doesn't permanently delete the board. New messages can't be posted to archived boards.",
        }),
        space: defineMessage({
            id: 'channel_settings.archive.warning.space',
            defaultMessage: "Archiving a space removes it from the user interface, but doesn't permanently delete the space. New messages can't be posted to archived spaces.",
        }),
    },
    button: {
        channel: defineMessage({
            id: 'channel_settings.archive.button',
            defaultMessage: 'Archive this channel',
        }),
        board: defineMessage({
            id: 'channel_settings.archive.button.board',
            defaultMessage: 'Archive this board',
        }),
        space: defineMessage({
            id: 'channel_settings.archive.button.space',
            defaultMessage: 'Archive this space',
        }),
    },
    buttonAriaLabel: {
        channel: defineMessage({
            id: 'channel_settings.archive.button.aria_label',
            defaultMessage: 'Archive channel {displayName}',
        }),
        board: defineMessage({
            id: 'channel_settings.archive.button.aria_label.board',
            defaultMessage: 'Archive board {displayName}',
        }),
        space: defineMessage({
            id: 'channel_settings.archive.button.aria_label.space',
            defaultMessage: 'Archive space {displayName}',
        }),
    },
    confirmTitle: {
        channel: defineMessage({
            id: 'channel_settings.modal.archiveTitle',
            defaultMessage: 'Archive channel?',
        }),
        board: defineMessage({
            id: 'channel_settings.modal.archiveTitle.board',
            defaultMessage: 'Archive board?',
        }),
        space: defineMessage({
            id: 'channel_settings.modal.archiveTitle.space',
            defaultMessage: 'Archive space?',
        }),
    },
} satisfies Record<string, KindMessages>;
/* eslint-enable formatjs/enforce-placeholders */

export default ChannelSettingsArchiveTab;
