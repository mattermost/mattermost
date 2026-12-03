// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {defineMessage, useIntl} from 'react-intl';

import PhoneInTalkIcon from '@mattermost/compass-icons/components/phone-in-talk';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {IconButton} from '@mattermost/compass-ui/components/icon-button';
import {WithTooltip} from '@mattermost/shared/components/tooltip';

import './call_options_menu.scss';

type Props = {
    id: string;
};

export const inCallMessage = defineMessage({
    id: 'start_call_menu.in_call',
    defaultMessage: 'In call',
    description: 'Label for the call button or menu item while the user is ringing or in a Mattermost call.',
});

/**
 * The call button in a DM header or profile popover while the current user is starting, ringing, or in a call
 * there. It only shows that state, so clicking it does nothing.
 */
const InCallButton = ({id}: Props) => {
    const {formatMessage} = useIntl();

    return (
        <WithTooltip
            title={formatMessage(inCallMessage)}
        >
            <IconButton
                id={id}
                className='InCallButton'
                size='small'
                active={true}
                aria-pressed={true}
                aria-label={formatMessage(inCallMessage)}
                icon={(
                    <span className='InCallButton__icon'>
                        <Icon glyph={<PhoneInTalkIcon/>}/>
                    </span>
                )}
            />
        </WithTooltip>
    );
};

export default InCallButton;
