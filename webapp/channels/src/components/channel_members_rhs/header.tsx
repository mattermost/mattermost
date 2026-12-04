// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import styled from 'styled-components';

import {
    AccountPlusOutlineIcon,
    ArrowBackIosIcon,
    CloseIcon,
} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {IconButton} from '@mattermost/compass-ui/components/icon-button';
import {WithTooltip} from '@mattermost/shared/components/tooltip';
import type {Channel} from '@mattermost/types/channels';

interface Props {
    channel: Channel;
    canGoBack: boolean;

    onClose: () => void;
    goBack: () => void;
    onAddPeople?: () => void;
}

const HeaderTitle = styled.span`
    line-height: 2.4rem;
`;

const Header = ({channel, canGoBack, onClose, goBack, onAddPeople}: Props) => {
    const {formatMessage} = useIntl();

    return (
        <div className='sidebar--right__header'>
            <span className='sidebar--right__title'>

                {canGoBack && (
                    <WithTooltip title={formatMessage({id: 'rhs_header.back.icon', defaultMessage: 'Back Icon'})}>
                        <IconButton
                            size='small'
                            className='sidebar--right__back'
                            icon={<Icon glyph={<ArrowBackIosIcon/>}/>}
                            onClick={goBack}
                            aria-label={formatMessage({id: 'rhs_header.back.icon', defaultMessage: 'Back Icon'})}
                        />
                    </WithTooltip>
                )}
                <h2>
                    <HeaderTitle
                        id='rhsPanelTitle'
                    >
                        <FormattedMessage
                            id='channel_members_rhs.header.title'
                            defaultMessage='Members'
                        />
                    </HeaderTitle>

                    {channel.display_name &&
                    <span
                        className='style--none sidebar--right__title__subtitle'
                    >
                        {channel.display_name}
                    </span>
                    }
                </h2>
            </span>

            <div className='channel-members-rhs__header-actions'>
                {onAddPeople && (
                    <Button
                        className='add-members'
                        emphasis='primary'
                        size='small'
                        leadingIcon={<Icon glyph={<AccountPlusOutlineIcon/>}/>}
                        onClick={onAddPeople}
                    >
                        <FormattedMessage
                            id='channel_members_rhs.header.add_people'
                            defaultMessage='Add people'
                            description='Button in the header of the channel members panel that opens the dialog to add people to the channel.'
                        />
                    </Button>
                )}
                <WithTooltip
                    title={
                        <FormattedMessage
                            id='rhs_header.closeSidebarTooltip'
                            defaultMessage='Close'
                        />
                    }
                >
                    <IconButton
                        id='rhsCloseButton'
                        size='small'
                        className='sidebar--right__close'
                        icon={<Icon glyph={<CloseIcon/>}/>}
                        aria-label={formatMessage({id: 'rhs_header.closeTooltip.icon', defaultMessage: 'Close Sidebar Icon'})}
                        onClick={onClose}
                    />
                </WithTooltip>
            </div>
        </div>
    );
};

export default Header;
