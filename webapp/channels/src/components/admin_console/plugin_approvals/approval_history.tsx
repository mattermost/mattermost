// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useRef, useState} from 'react';
import {FormattedMessage, defineMessages} from 'react-intl';

import {Button} from '@mattermost/compass-ui/components/button';
import type {PluginV2ApprovalEvent} from '@mattermost/types/plugins';

import {Client4} from 'mattermost-redux/client';

import LoadingScreen from 'components/loading_screen';

import Collapsible from './collapsible';
import DateAndTime from './date_and_time';
import PermissionList, {TierTag} from './permission_list';

const PER_PAGE = 20;

const messages = defineMessages({
    approvedAdmin: {id: 'admin.plugin_approvals.history.approved', defaultMessage: 'Version {version} approved by @{user}'},
    approvedAutomatic: {id: 'admin.plugin_approvals.history.approved_automatic', defaultMessage: 'Version {version} approved automatically'},
    approvedCovered: {id: 'admin.plugin_approvals.history.approved_covered', defaultMessage: 'Version {version} covered by an earlier approval'},
    approvedGitOps: {id: 'admin.plugin_approvals.history.approved_gitops', defaultMessage: 'Version {version} approved in the Kubernetes resource'},
    approvedLocal: {id: 'admin.plugin_approvals.history.approved_local', defaultMessage: 'Version {version} approved from the server\'s command line'},
    approvedRegistry: {id: 'admin.plugin_approvals.history.approved_registry', defaultMessage: 'Approved in the plugin registry file'},
    revokedAdmin: {id: 'admin.plugin_approvals.history.revoked', defaultMessage: 'Version {version} revoked by @{user}'},
    revokedOther: {id: 'admin.plugin_approvals.history.revoked_other', defaultMessage: 'Version {version} revoked from the server\'s command line'},
});

function eventMessage(event: PluginV2ApprovalEvent) {
    if (event.event === 'revoked') {
        return event.source === 'admin' ? messages.revokedAdmin : messages.revokedOther;
    }
    switch (event.source) {
    case 'automatic':
        return messages.approvedAutomatic;
    case 'covered':
        return messages.approvedCovered;
    case 'gitops':
        return messages.approvedGitOps;
    case 'local':
        return messages.approvedLocal;
    case 'registry':
        return messages.approvedRegistry;
    default:
        return messages.approvedAdmin;
    }
}

type Props = {
    pluginId: string;
    count: number;
};

export default function ApprovalHistory({pluginId, count}: Props) {
    const [events, setEvents] = useState<PluginV2ApprovalEvent[]>([]);
    const [loading, setLoading] = useState(false);
    const [hasMore, setHasMore] = useState(true);
    const [error, setError] = useState('');
    const requested = useRef(false);

    const loadMore = useCallback(async () => {
        setLoading(true);
        setError('');
        try {
            const page = await Client4.getPluginV2ApprovalHistory(pluginId, events[events.length - 1]?.id, PER_PAGE);
            setEvents((prev) => [...prev, ...page]);
            setHasMore(page.length === PER_PAGE);
        } catch (err) {
            setError((err as Error).message);
        } finally {
            setLoading(false);
        }
    }, [events, pluginId]);

    const handleOpen = () => {
        if (!requested.current) {
            requested.current = true;
            loadMore();
        }
    };

    return (
        <Collapsible
            title={
                <FormattedMessage
                    id='admin.plugin_approvals.history.title'
                    defaultMessage='History'
                />
            }
            detail={
                <FormattedMessage
                    id='admin.plugin_approvals.history.count'
                    defaultMessage='{count, plural, one {# entry} other {# entries}}'
                    values={{count}}
                />
            }
            onOpen={handleOpen}
        >
            <div className='PluginApprovals__history'>
                {events.map((event) => (
                    <Collapsible
                        key={event.id}
                        title={
                            <FormattedMessage
                                {...eventMessage(event)}
                                values={{version: event.version, user: event.actor_username || event.actor_id}}
                            />
                        }
                        detail={<DateAndTime value={event.created_at}/>}
                    >
                        <div className='PluginApprovals__historyEntry'>
                            {event.risk_tier === 'standard' && <TierTag tier={event.risk_tier}/>}
                            {event.sign_off === 'typed_plugin_id' && (
                                <p>
                                    <FormattedMessage
                                        id='admin.plugin_approvals.history.typed_plugin_id'
                                        defaultMessage='Confirmed by typing the plugin ID.'
                                    />
                                </p>
                            )}
                            <PermissionList permissions={event.permissions}/>
                        </div>
                    </Collapsible>
                ))}
                {error && <p role='alert'>{error}</p>}
                {loading && events.length === 0 && <LoadingScreen/>}
                {hasMore && (events.length > 0 || error) && (
                    <Button
                        type='button'
                        size='small'
                        emphasis='tertiary'
                        loading={loading}
                        onClick={loadMore}
                    >
                        {error ? (
                            <FormattedMessage
                                id='admin.plugin_approvals.history.try_again'
                                defaultMessage='Try again'
                            />
                        ) : (
                            <FormattedMessage
                                id='admin.plugin_approvals.history.load_more'
                                defaultMessage='Load more'
                            />
                        )}
                    </Button>
                )}
            </div>
        </Collapsible>
    );
}
