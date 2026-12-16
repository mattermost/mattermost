// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {FormattedMessage} from 'react-intl';

import {Illustration} from '@mattermost/compass-ui/components/illustration';
import {Tag} from '@mattermost/compass-ui/components/tag';
import BotAccountsSvg from '@mattermost/compass-ui/illustrations/bot-accounts';
import IncomingWebhookSvg from '@mattermost/compass-ui/illustrations/incoming-webhook';
import OutgoingWebhookSvg from '@mattermost/compass-ui/illustrations/outgoing-webhook';
import SlashCommandsSvg from '@mattermost/compass-ui/illustrations/slash-commands';
import type {Team} from '@mattermost/types/teams';

import {Permissions} from 'mattermost-redux/constants';

import OauthApplicationsSvg from 'components/common/svg_images_components/oauth_applications_svg';
import OutgoingOauthConnectionsSvg from 'components/common/svg_images_components/outgoing_oauth_connections_svg';
import WorkloadIdentitiesSvg from 'components/common/svg_images_components/workload_identities_svg';
import ExternalLink from 'components/external_link';
import SystemPermissionGate from 'components/permissions_gates/system_permission_gate';
import TeamPermissionGate from 'components/permissions_gates/team_permission_gate';

import * as Utils from 'utils/utils';

import IntegrationOption from './integration_option';

type Props = {
    siteName: string | undefined;
    enableIncomingWebhooks: boolean;
    enableOutgoingWebhooks: boolean;
    enableCommands: boolean;
    enableOAuthServiceProvider: boolean;
    enableOutgoingOAuthConnections: boolean;
    enableWorkloadIdentities?: boolean;
    team: Team;
};

export default class Integrations extends React.PureComponent <Props> {
    componentDidMount() {
        this.updateTitle();
    }

    updateTitle = () => {
        const currentSiteName = this.props.siteName || '';
        document.title = Utils.localizeMessage({id: 'admin.sidebar.integrations', defaultMessage: 'Integrations'}) + ' - ' + this.props.team.display_name + ' ' + currentSiteName;
    };

    render() {
        const options = [];

        if (this.props.enableIncomingWebhooks) {
            options.push(
                <TeamPermissionGate
                    teamId={this.props.team.id}
                    permissions={[Permissions.MANAGE_INCOMING_WEBHOOKS, Permissions.MANAGE_OWN_INCOMING_WEBHOOKS]}
                    key='incomingWebhookPermission'
                >
                    <IntegrationOption
                        key='incomingWebhook'
                        image={(
                            <Illustration
                                height='80px'
                                width='116px'
                            >
                                <IncomingWebhookSvg/>
                            </Illustration>
                        )}
                        title={
                            <FormattedMessage
                                id='integrations.incomingWebhook.title'
                                defaultMessage='Incoming Webhooks'
                            />
                        }
                        description={
                            <FormattedMessage
                                id='integrations.incomingWebhook.description'
                                defaultMessage='Incoming webhooks allow external integrations to send messages'
                            />
                        }
                        link={'/' + this.props.team.name + '/integrations/incoming_webhooks'}
                    />
                </TeamPermissionGate>,
            );
        }

        if (this.props.enableOutgoingWebhooks) {
            options.push(
                <TeamPermissionGate
                    teamId={this.props.team.id}
                    permissions={[Permissions.MANAGE_OUTGOING_WEBHOOKS, Permissions.MANAGE_OWN_OUTGOING_WEBHOOKS]}
                    key='outgoingWebhookPermission'
                >
                    <IntegrationOption
                        key='outgoingWebhook'
                        image={(
                            <Illustration
                                height='80px'
                                width='116px'
                            >
                                <OutgoingWebhookSvg/>
                            </Illustration>
                        )}
                        title={
                            <FormattedMessage
                                id='integrations.outgoingWebhook.title'
                                defaultMessage='Outgoing Webhooks'
                            />
                        }
                        description={
                            <FormattedMessage
                                id='integrations.outgoingWebhook.description'
                                defaultMessage='Outgoing webhooks allow external integrations to receive and respond to messages'
                            />
                        }
                        link={'/' + this.props.team.name + '/integrations/outgoing_webhooks'}
                    />
                </TeamPermissionGate>,
            );
        }

        if (this.props.enableCommands) {
            options.push(
                <TeamPermissionGate
                    teamId={this.props.team.id}
                    permissions={[Permissions.MANAGE_SLASH_COMMANDS, Permissions.MANAGE_OWN_SLASH_COMMANDS]}
                    key='commandPermission'
                >
                    <IntegrationOption
                        key='command'
                        image={(
                            <Illustration
                                height='80px'
                                width='136px'
                            >
                                <SlashCommandsSvg/>
                            </Illustration>
                        )}
                        title={
                            <FormattedMessage
                                id='integrations.command.title'
                                defaultMessage='Slash Commands'
                            />
                        }
                        description={
                            <FormattedMessage
                                id='integrations.command.description'
                                defaultMessage='Slash commands send events to external integrations'
                            />
                        }
                        link={'/' + this.props.team.name + '/integrations/commands'}
                    />
                </TeamPermissionGate>,
            );
        }

        if (this.props.enableOAuthServiceProvider) {
            options.push(
                <SystemPermissionGate
                    permissions={[Permissions.MANAGE_OAUTH]}
                    key='oauth2AppsPermission'
                >
                    <IntegrationOption
                        key='oauth2Apps'
                        image={(
                            <Illustration
                                height='80px'
                                width='106px'
                            >
                                <OauthApplicationsSvg/>
                            </Illustration>
                        )}
                        title={
                            <FormattedMessage
                                id='integrations.oauthApps.title'
                                defaultMessage='OAuth 2.0 Applications'
                            />
                        }
                        description={
                            <FormattedMessage
                                id='integrations.oauthApps.description'
                                defaultMessage='OAuth 2.0 allows external applications to make authorized requests to the Mattermost API'
                            />
                        }
                        link={'/' + this.props.team.name + '/integrations/oauth2-apps'}
                    />
                </SystemPermissionGate>,
            );
        }

        if (this.props.enableOutgoingOAuthConnections) {
            options.push(
                <TeamPermissionGate
                    teamId={this.props.team.id}
                    permissions={[Permissions.MANAGE_OUTGOING_OAUTH_CONNECTIONS]}
                    key='outgoingOAuthConnectionsPermission'
                >
                    <IntegrationOption
                        key='outgoingOAuthConnections'
                        image={(
                            <Illustration
                                height='80px'
                                width='106px'
                            >
                                <OutgoingOauthConnectionsSvg/>
                            </Illustration>
                        )}
                        title={
                            <FormattedMessage
                                id='integrations.outgoingOAuthConnections.title'
                                defaultMessage='Outgoing OAuth Connections'
                            />
                        }
                        description={
                            <FormattedMessage
                                id='integrations.outgoingOAuthConnections.description'
                                defaultMessage='Outgoing OAuth Connections allow custom integrations to communicate to external systems'
                            />
                        }
                        link={'/' + this.props.team.name + '/integrations/outgoing-oauth2-connections'}
                    />
                </TeamPermissionGate>,
            );
        }

        options.push(
            <SystemPermissionGate
                permissions={['manage_bots']}
                key='botsPermissions'
            >
                <IntegrationOption
                    image={(
                        <Illustration
                            height='80px'
                            width='106px'
                        >
                            <BotAccountsSvg/>
                        </Illustration>
                    )}
                    title={
                        <FormattedMessage
                            id='bots.manage.header'
                            defaultMessage='Bot Accounts'
                        />
                    }
                    description={
                        <FormattedMessage
                            id='bots.manage.description'
                            defaultMessage='Use bot accounts to integrate with Mattermost through plugins or the API'
                        />
                    }
                    link={'/' + this.props.team.name + '/integrations/bots'}
                />
            </SystemPermissionGate>,
        );

        if (this.props.enableWorkloadIdentities) {
            options.push(
                <TeamPermissionGate
                    teamId={this.props.team.id}
                    permissions={[
                        Permissions.MANAGE_WORKLOAD_IDENTITIES,
                        Permissions.MANAGE_BOTS,
                        Permissions.MANAGE_OTHERS_BOTS,
                        Permissions.MANAGE_INCOMING_WEBHOOKS,
                        Permissions.MANAGE_OWN_INCOMING_WEBHOOKS,
                    ]}
                    key='workloadIdentitiesPermissions'
                >
                    <IntegrationOption
                        key='workloadIdentities'
                        image={(
                            <Illustration
                                height='80px'
                                width='106px'
                            >
                                <WorkloadIdentitiesSvg/>
                            </Illustration>
                        )}
                        title={(
                            <span style={{display: 'inline-flex', alignItems: 'center', gap: '6px'}}>
                                <FormattedMessage
                                    id='integrations.workloadIdentities.title'
                                    defaultMessage='Workload Identities'
                                    description='Card title for Workload Identities on the Integrations landing page.'
                                />
                                <Tag
                                    label='Experimental'
                                    type='info-dim'
                                    size='small'
                                />
                            </span>
                        )}
                        description={
                            <FormattedMessage
                                id='integrations.workloadIdentities.description'
                                defaultMessage='Authenticate automations with short-lived federated tokens instead of static secrets'
                                description='Card description for Workload Identities on the Integrations landing page.'
                            />
                        }
                        link={'/' + this.props.team.name + '/integrations/workload_identities'}
                    />
                </TeamPermissionGate>,
            );
        }

        return (
            <div className='backstage-content row'>
                <div className='backstage-header'>
                    <h1>
                        <FormattedMessage
                            id='integrations.header'
                            defaultMessage='Integrations'
                        />
                    </h1>
                </div>
                <div className='backstage-list__help'>
                    <FormattedMessage
                        id='integrations.help'
                        defaultMessage='Visit the {appDirectory} to find self-hosted, third-party apps and integrations for Mattermost.'
                        values={{
                            appDirectory: (
                                <ExternalLink
                                    href='https://mattermost.com/marketplace'
                                    location='integrations'
                                >
                                    <FormattedMessage
                                        id='integrations.help.appDirectory'
                                        defaultMessage='App Directory'
                                    />
                                </ExternalLink>
                            ),
                        }}
                    />
                </div>
                <div className='integrations-list'>
                    {options}
                </div>
            </div>
        );
    }
}
