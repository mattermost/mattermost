// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useMemo, type JSX, type ReactNode} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import OutgoingWebhookSvg from '@mattermost/compass-ui/illustrations/outgoing-webhook';
import type {Channel} from '@mattermost/types/channels';
import type {OutgoingWebhook} from '@mattermost/types/integrations';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';
import type {IDMappedObjects} from '@mattermost/types/utilities';

import type {ActionResult} from 'mattermost-redux/types/actions';

import AlertBanner from 'components/alert_banner';
import BackstageList, {BackstageListFooter} from 'components/backstage/components/backstage_list';
import useBackstageListPaging from 'components/backstage/useBackstageListPaging';
import type {LoadError} from 'components/backstage/useBackstageListPaging';
import ExternalLink from 'components/external_link';
import InstalledOutgoingWebhook, {matchesFilter} from 'components/integrations/installed_outgoing_webhook';

import {DeveloperLinks} from 'utils/constants';

export type Props = {

    /**
    *  Data used in passing down as props for webhook modifications
    */
    team: Team;

    /**
    * Data used for checking if webhook is created by current user
    */
    user: UserProfile;

    /**
    *  Data used for checking modification privileges
    */
    canManageOthersWebhooks: boolean;

    /**
    * Data used in passing down as props for showing webhook details
    */
    outgoingWebhooks: OutgoingWebhook[];

    /**
    * Data used in sorting for displaying list and as props channel details
    */
    channels: IDMappedObjects<Channel>;

    /**
    *  Data used in passing down as props for webhook -created by label
    */
    users: IDMappedObjects<UserProfile>;

    /**
    *  Data used in passing as argument for loading webhooks
    */
    teamId: string;

    actions: {

        /**
        * The function to call for removing outgoingWebhook
        */
        removeOutgoingHook: (hookId: string) => Promise<ActionResult>;

        /**
        * The function to call for outgoingWebhook List and for the status of api
        */
        loadOutgoingHooksAndProfilesForTeam: (teamId: string, page: number, perPage: number) => Promise<ActionResult<OutgoingWebhook[]>>;

        /**
        * The function to call for regeneration of webhook token
        */
        regenOutgoingHookToken: (hookId: string) => Promise<ActionResult>;
    };

    /**
    * Whether or not outgoing webhooks are enabled.
    */
    enableOutgoingWebhooks: boolean;
};

function LoadErrorBanner({loadError}: {loadError: LoadError}) {
    if (loadError === 'none') {
        return null;
    }

    if (loadError === 'partial') {
        return (
            <AlertBanner
                mode='warning'
                message={
                    <FormattedMessage
                        id='installed_outgoing_webhooks.load_error.partial'
                        defaultMessage='Some outgoing webhooks could not be loaded, so this list may be incomplete. Refresh the page to try again.'
                        description='Warning banner on the Outgoing Webhooks list page when some, but not all, webhooks failed to load.'
                    />
                }
            />
        );
    }

    return (
        <AlertBanner
            mode='danger'
            message={
                <FormattedMessage
                    id='installed_outgoing_webhooks.load_error.full'
                    defaultMessage='Outgoing webhooks could not be loaded. Refresh the page to try again.'
                    description='Error banner on the Outgoing Webhooks list page when no webhooks could be loaded.'
                />
            }
        />
    );
}

export default function InstalledOutgoingWebhooks({
    team,
    user,
    canManageOthersWebhooks,
    outgoingWebhooks,
    channels,
    users,
    teamId,
    actions,
    enableOutgoingWebhooks,
}: Props) {
    const {formatMessage} = useIntl();
    const {loadOutgoingHooksAndProfilesForTeam, regenOutgoingHookToken, removeOutgoingHook} = actions;

    const fetchPage = useCallback(
        (page: number, perPage: number) => loadOutgoingHooksAndProfilesForTeam(teamId, page, perPage),
        [loadOutgoingHooksAndProfilesForTeam, teamId],
    );

    const sortedWebhooks = useMemo(() => {
        const unknownChannel = formatMessage({id: 'installed_outgoing_webhooks.unknown_channel', defaultMessage: 'A Private Webhook'});
        const displayName = (hook: OutgoingWebhook) => {
            if (hook.display_name) {
                return hook.display_name;
            }
            const channel = channels[hook.channel_id];
            return channel ? channel.display_name : unknownChannel;
        };
        return [...outgoingWebhooks].sort((a, b) => displayName(a).localeCompare(displayName(b)));
    }, [outgoingWebhooks, channels, formatMessage]);

    const matches = useCallback(
        (hook: OutgoingWebhook, filter: string) => matchesFilter(hook, channels[hook.channel_id], filter),
        [channels],
    );

    const {loading, loadError, onSearchChange, pageItems, footerProps} = useBackstageListPaging({
        fetchPage,
        items: sortedWebhooks,
        matches,
        enabled: enableOutgoingWebhooks,
    });

    const handleRegenToken = useCallback((hook: OutgoingWebhook) => {
        regenOutgoingHookToken(hook.id);
    }, [regenOutgoingHookToken]);

    const handleDelete = useCallback((hook: OutgoingWebhook) => {
        removeOutgoingHook(hook.id);
    }, [removeOutgoingHook]);

    const renderList = (): [JSX.Element[], boolean, ReactNode?] => {
        const rows = pageItems.map((hook) => (
            <InstalledOutgoingWebhook
                key={hook.id}
                outgoingWebhook={hook}
                onRegenToken={handleRegenToken}
                onDelete={handleDelete}
                creator={users[hook.creator_id] || {}}
                canChange={canManageOthersWebhooks || user.id === hook.creator_id}
                team={team}
                channel={channels[hook.channel_id]}
            />
        ));

        if (!footerProps) {
            return [rows, false];
        }

        return [rows, true, (
            <BackstageListFooter
                key='footer'
                {...footerProps}
            />
        )];
    };

    return (
        <BackstageList
            header={
                <FormattedMessage
                    id='installed_outgoing_webhooks.header'
                    defaultMessage='Outgoing Webhooks'
                />
            }
            addText={
                <FormattedMessage
                    id='installed_outgoing_webhooks.add'
                    defaultMessage='Add Outgoing Webhook'
                />
            }
            addLink={'/' + team.name + '/integrations/outgoing_webhooks/add'}
            addButtonId='addOutgoingWebhook'
            emptyIllustration={<OutgoingWebhookSvg/>}
            emptyText={
                <FormattedMessage
                    id='installed_outgoing_webhooks.empty'
                    defaultMessage='No outgoing webhooks found'
                />
            }
            emptyTextSearch={
                <FormattedMessage
                    id='installed_outgoing_webhooks.search.empty'

                    // searchTerm provided by BackstageList
                    // eslint-disable-next-line formatjs/enforce-placeholders
                    defaultMessage='No outgoing webhooks match <b>{searchTerm}</b>'
                    values={{
                        b: (chunks) => <b>{chunks}</b>,
                    }}
                />
            }
            helpText={
                <FormattedMessage
                    id='installed_outgoing_webhooks.help'
                    defaultMessage='Use outgoing webhooks to connect external tools to Mattermost. {buildYourOwn} or visit the {appDirectory} to find self-hosted, third-party apps and integrations.'
                    values={{
                        buildYourOwn: (
                            <ExternalLink
                                href={DeveloperLinks.SETUP_OUTGOING_WEBHOOKS}
                                location='installed_outgoing_webhooks'
                            >
                                <FormattedMessage
                                    id='installed_outgoing_webhooks.help.buildYourOwn'
                                    defaultMessage='Build your own'
                                />
                            </ExternalLink>
                        ),
                        appDirectory: (
                            <ExternalLink
                                href='https://mattermost.com/marketplace'
                                location='installed_outgoing_webhooks'
                            >
                                <FormattedMessage
                                    id='installed_outgoing_webhooks.help.appDirectory'
                                    defaultMessage='App Directory'
                                />
                            </ExternalLink>
                        ),
                    }}
                />
            }
            searchPlaceholder={formatMessage({
                id: 'installed_outgoing_webhooks.search',
                defaultMessage: 'Search Outgoing Webhooks',
            })}
            loading={loading}
            error={<LoadErrorBanner loadError={loadError}/>}
            hideFooter={true}
            onSearchChange={onSearchChange}
        >
            {renderList}
        </BackstageList>
    );
}
