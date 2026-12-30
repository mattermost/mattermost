// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useMemo} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import IncomingWebhookSvg from '@mattermost/compass-ui/illustrations/incoming-webhook';
import type {Channel} from '@mattermost/types/channels';
import type {IncomingWebhook} from '@mattermost/types/integrations';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';
import type {IDMappedObjects} from '@mattermost/types/utilities';

import type {ActionResult} from 'mattermost-redux/types/actions';

import BackstageList, {BackstageListFooter} from 'components/backstage/components/backstage_list';
import BackstageLoadErrorBanner from 'components/backstage/components/backstage_load_error_banner';
import useBackstageListPaging from 'components/backstage/useBackstageListPaging';
import ExternalLink from 'components/external_link';
import InstalledIncomingWebhook, {matchesFilter} from 'components/integrations/installed_incoming_webhook';

import {DeveloperLinks} from 'utils/constants';

type Props = {
    team: Team;
    user: UserProfile;
    incomingHooks: IncomingWebhook[];
    channels: IDMappedObjects<Channel>;
    users: IDMappedObjects<UserProfile>;
    canManageOthersWebhooks: boolean;
    enableIncomingWebhooks: boolean;
    actions: {
        removeIncomingHook: (hookId: string) => Promise<ActionResult>;
        loadIncomingHooksAndProfilesForTeam: (teamId: string, page: number, perPage: number) => Promise<ActionResult<IncomingWebhook[]>>;
    };
};

export default function InstalledIncomingWebhooks({
    team,
    user,
    incomingHooks,
    channels,
    users,
    canManageOthersWebhooks,
    enableIncomingWebhooks,
    actions,
}: Props) {
    const {formatMessage} = useIntl();
    const {loadIncomingHooksAndProfilesForTeam, removeIncomingHook} = actions;

    const fetchPage = useCallback(
        (page: number, perPage: number) => loadIncomingHooksAndProfilesForTeam(team.id, page, perPage),
        [loadIncomingHooksAndProfilesForTeam, team.id],
    );

    const sortedWebhooks = useMemo(() => {
        const unknownChannel = formatMessage({id: 'installed_incoming_webhooks.unknown_channel', defaultMessage: 'A Private Webhook'});
        const displayName = (hook: IncomingWebhook) => {
            if (hook.display_name) {
                return hook.display_name;
            }
            const channel = channels[hook.channel_id];
            return channel ? channel.display_name : unknownChannel;
        };

        // Work out each name once, rather than twice per comparison.
        return incomingHooks.
            map((hook) => ({hook, name: displayName(hook)})).
            sort((a, b) => a.name.localeCompare(b.name)).
            map(({hook}) => hook);
    }, [incomingHooks, channels, formatMessage]);

    const matches = useCallback(
        (hook: IncomingWebhook, filter: string) => matchesFilter(hook, channels[hook.channel_id], filter),
        [channels],
    );

    const {loading, loadError, onSearchChange, pageItems, footerProps} = useBackstageListPaging({
        fetchPage,
        items: sortedWebhooks,
        matches,
        enabled: enableIncomingWebhooks,
    });

    const handleDelete = useCallback((hook: IncomingWebhook) => {
        removeIncomingHook(hook.id);
    }, [removeIncomingHook]);

    const rows = pageItems.map((hook) => (
        <InstalledIncomingWebhook
            key={hook.id}
            incomingWebhook={hook}
            onDelete={handleDelete}
            creator={users[hook.user_id] || {}}
            canChange={canManageOthersWebhooks || user.id === hook.user_id}
            team={team}
            channel={channels[hook.channel_id]}
        />
    ));

    return (
        <BackstageList
            header={
                <FormattedMessage
                    id='installed_incoming_webhooks.header'
                    defaultMessage='Incoming Webhooks'
                />
            }
            addText={
                <FormattedMessage
                    id='installed_incoming_webhooks.add'
                    defaultMessage='Add Incoming Webhook'
                />
            }
            addLink={'/' + team.name + '/integrations/incoming_webhooks/add'}
            addButtonId='addIncomingWebhook'
            emptyIllustration={<IncomingWebhookSvg/>}
            emptyText={
                <FormattedMessage
                    id='installed_incoming_webhooks.empty'
                    defaultMessage='No incoming webhooks found'
                />
            }
            emptyTextSearch={
                <FormattedMessage
                    id='installed_incoming_webhooks.emptySearch'
                    // eslint-disable-next-line formatjs/enforce-placeholders -- searchTerm provided by BackstageList
                    defaultMessage='No incoming webhooks match <strong>{searchTerm}</strong>'
                    values={{
                        strong: (chunks) => <strong>{chunks}</strong>,
                    }}
                />
            }
            helpText={
                <FormattedMessage
                    id='installed_incoming_webhooks.help'
                    defaultMessage='Use incoming webhooks to connect external tools to Mattermost. {buildYourOwn} or visit the {appDirectory} to find self-hosted, third-party apps and integrations.'
                    values={{
                        buildYourOwn: (
                            <ExternalLink
                                location='installed_incoming_webhooks'
                                href={DeveloperLinks.SETUP_INCOMING_WEBHOOKS}
                            >
                                <FormattedMessage
                                    id='installed_incoming_webhooks.help.buildYourOwn'
                                    defaultMessage='Build Your Own'
                                />
                            </ExternalLink>
                        ),
                        appDirectory: (
                            <ExternalLink
                                href='https://mattermost.com/marketplace'
                                location='installed_incoming_webhooks'
                            >
                                <FormattedMessage
                                    id='installed_incoming_webhooks.help.appDirectory'
                                    defaultMessage='App Directory'
                                />
                            </ExternalLink>
                        ),
                    }}
                />
            }
            searchPlaceholder={formatMessage({id: 'installed_incoming_webhooks.search', defaultMessage: 'Search Incoming Webhooks'})}
            loading={loading}
            loadFailed={loadError === 'full'}
            error={
                <BackstageLoadErrorBanner
                    loadError={loadError}
                    partialMessage={
                        <FormattedMessage
                            id='installed_incoming_webhooks.load_error.partial'
                            defaultMessage='Some incoming webhooks could not be loaded, so this list may be incomplete. Refresh the page to try again.'
                            description='Warning banner on the Incoming Webhooks list page when some, but not all, webhooks failed to load.'
                        />
                    }
                    fullMessage={
                        <FormattedMessage
                            id='installed_incoming_webhooks.load_error.full'
                            defaultMessage='Incoming webhooks could not be loaded. Refresh the page to try again.'
                            description='Error banner on the Incoming Webhooks list page when no webhooks could be loaded.'
                        />
                    }
                />
            }
            footer={footerProps ? <BackstageListFooter {...footerProps}/> : null}
            onSearchChange={onSearchChange}
        >
            {rows}
        </BackstageList>
    );
}
