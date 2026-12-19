// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {FormattedMessage, defineMessages, useIntl} from 'react-intl';
import {useSelector} from 'react-redux';

import {DownloadOutlineIcon} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {WithTooltip} from '@mattermost/shared/components/tooltip';

import {Permissions} from 'mattermost-redux/constants';
import {haveISystemPermission} from 'mattermost-redux/selectors/entities/roles';

import DisabledReasonTooltip from 'components/common/disabled_reason_tooltip';
import ExternalLink from 'components/external_link';

import type {GlobalState} from 'types/store';

import type {LogDownload} from './types';

const messages = defineMessages({
    file: {id: 'admin.logs.download.file', defaultMessage: 'Download log file'},
    filtered: {id: 'admin.logs.download.filtered', defaultMessage: 'Download filtered log'},
    fileTooltip: {id: 'admin.logs.download.fileTooltip', defaultMessage: 'The complete log file, as it is on the server'},
    fileTooltipNode: {id: 'admin.logs.download.fileTooltipNode', defaultMessage: 'The complete log file of {node}, as it is on the server'},
    filteredTooltip: {id: 'admin.logs.download.filteredTooltip', defaultMessage: 'Every entry in the log file that matches the filters, not only the ones shown'},
    filteredTooltipNode: {id: 'admin.logs.download.filteredTooltipNode', defaultMessage: 'Every entry in the log file of {node} that matches the filters, not only the ones shown'},
    selectNode: {id: 'admin.logs.download.selectNode', defaultMessage: 'Select a node to download its log.'},
    selectNodeSupportPacket: {id: 'admin.logs.download.selectNodeSupportPacket', defaultMessage: 'Select a node to download its log. The Support Packet includes the logs of every node.'},
    nodesPending: {id: 'admin.logs.download.nodesPending', defaultMessage: 'The download is available once the nodes of this server are known.'},
});

type Props = LogDownload & {
    location: string;
};

// Only admins who can manage the system can generate a Support Packet, so only they are pointed to it
function DisabledDownloadButton({label, icon, nodesPending}: {label: React.ReactNode; icon: React.ReactNode; nodesPending: boolean}) {
    const intl = useIntl();
    const canGenerateSupportPacket = useSelector((state: GlobalState) => haveISystemPermission(state, {permission: Permissions.MANAGE_SYSTEM}));

    let reason = messages.selectNode;
    if (nodesPending) {
        reason = messages.nodesPending;
    } else if (canGenerateSupportPacket) {
        reason = messages.selectNodeSupportPacket;
    }

    return (
        <DisabledReasonTooltip reason={intl.formatMessage(reason)}>
            <Button
                emphasis='primary'
                size='medium'
                disabled={true}
                leadingIcon={icon}
            >
                {label}
            </Button>
        </DisabledReasonTooltip>
    );
}

// Names the download it gives, so an admin who forgot a filter doesn't send a partial log thinking it's complete
export default function DownloadLogButton({url, filtered, node, nodesPending = false, location}: Props) {
    const intl = useIntl();

    const label = <FormattedMessage {...(filtered ? messages.filtered : messages.file)}/>;
    const icon = <Icon glyph={<DownloadOutlineIcon/>}/>;

    if (url === null) {
        return (
            <DisabledDownloadButton
                label={label}
                icon={icon}
                nodesPending={nodesPending}
            />
        );
    }

    let tooltip;
    if (filtered) {
        tooltip = node ? intl.formatMessage(messages.filteredTooltipNode, {node}) : intl.formatMessage(messages.filteredTooltip);
    } else {
        tooltip = node ? intl.formatMessage(messages.fileTooltipNode, {node}) : intl.formatMessage(messages.fileTooltip);
    }

    return (
        <WithTooltip title={tooltip}>
            <Button
                asChild={true}
                emphasis='primary'
                size='medium'
                leadingIcon={icon}
            >
                <ExternalLink
                    location={location}
                    href={url}
                >
                    {label}
                </ExternalLink>
            </Button>
        </WithTooltip>
    );
}
