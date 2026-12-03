// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useRef, useState, type JSX} from 'react';
import {FormattedMessage} from 'react-intl';
import {Link, useHistory} from 'react-router-dom';

import {Button} from '@mattermost/compass-ui/components/button';
import type {Bot} from '@mattermost/types/bots';
import type {Command, IncomingWebhook, OAuthApp, OutgoingOAuthConnection, OutgoingWebhook} from '@mattermost/types/integrations';
import type {Team} from '@mattermost/types/teams';
import type {IDMappedObjects} from '@mattermost/types/utilities';

import BackstageHeader from 'components/backstage/components/backstage_header';
import CopyButton from 'components/copy_button';
import ExternalLink from 'components/external_link';
import type {BotCreateWarnings} from 'components/integrations/bots/bot_create_warnings';
import {parseBotCreateWarnings, stripBotCreateWarningsParam} from 'components/integrations/bots/bot_create_warnings';
import BotCreateWarningsBanner from 'components/integrations/bots/bot_create_warnings_banner';
import {takePendingBotToken} from 'components/integrations/bots/bot_pending_token';

import {Constants, DeveloperLinks, ErrorPageTypes} from 'utils/constants';
import {defineMessages} from 'utils/define_message';
import {getSiteURL} from 'utils/url';

type Props = {
    team: Team;
    location: {pathname: string; search: string};
    commands: IDMappedObjects<Command>;
    oauthApps: IDMappedObjects<OAuthApp>;
    incomingHooks: IDMappedObjects<IncomingWebhook>;
    outgoingHooks: IDMappedObjects<OutgoingWebhook>;
    bots: Record<string, Bot>;
    outgoingOAuthConnections: Record<string, OutgoingOAuthConnection>;
};

const ConfirmIntegration = ({team, location, commands, oauthApps, incomingHooks, outgoingHooks, bots, outgoingOAuthConnections}: Props): JSX.Element | null => {
    const history = useHistory();

    const type = (new URLSearchParams(location.search)).get('type') || '';
    const id = (new URLSearchParams(location.search)).get('id') || '';

    useEffect(() => {
        window.addEventListener('keypress', handleKeyPress);

        return () => {
            window.removeEventListener('keypress', handleKeyPress);
        };
    });

    const isBotConfirmation = type === Constants.Integrations.BOT && Boolean(bots[id]);
    const takenBotToken = useRef<{id: string; token?: string}>(undefined);
    const [takenToken, setTakenToken] = useState<{id: string; token?: string}>();
    const botToken = takenToken?.id === id ? takenToken : undefined;
    const [botCreateWarnings, setBotCreateWarnings] = useState<BotCreateWarnings | undefined>(() => (isBotConfirmation ? parseBotCreateWarnings(location.search) : undefined));

    useEffect(() => {
        if (takenBotToken.current?.id !== id) {
            takenBotToken.current = {id, token: takePendingBotToken(id)};
        }
        setTakenToken(takenBotToken.current);
    }, [id]);

    useEffect(() => {
        const search = isBotConfirmation ? stripBotCreateWarningsParam(location.search) : undefined;
        if (search !== undefined) {
            history.replace(location.pathname + search);
        }
    }, []); // eslint-disable-line react-hooks/exhaustive-deps

    const handleKeyPress = (e: KeyboardEvent) => {
        if (e.key === 'Enter') {
            history.push('/' + team.name + '/integrations/' + type);
        }
    };

    let headerText: JSX.Element;
    let helpText: JSX.Element | JSX.Element[];
    let tokenText: JSX.Element;

    const command = commands[id];
    const incomingHook = incomingHooks[id];
    const outgoingHook = outgoingHooks[id];
    const oauthApp = oauthApps[id];
    const outgoingOAuthConnection = outgoingOAuthConnections[id];
    const bot = bots[id];

    if (type === Constants.Integrations.COMMAND && command) {
        const commandToken = command.token;

        headerText = (
            <FormattedMessage
                id='slash_commands.header'
                defaultMessage='Slash Commands'
            />
        );
        helpText = (
            <p>
                <FormattedMessage
                    id='add_command.doneHelp'
                    defaultMessage='Your slash command is set up. The following token will be sent in the outgoing payload. Please use it to verify the request came from your Mattermost team (details at <link>Slash Commands</link>).'
                    values={{
                        link: (msg) => (
                            <ExternalLink
                                href={DeveloperLinks.SETUP_CUSTOM_SLASH_COMMANDS}
                                location='confirm_integration'
                            >
                                {msg}
                            </ExternalLink>
                        ),
                    }}
                />
            </p>
        );
        tokenText = (
            <p className='word-break--all'>
                <FormattedMessage
                    id='add_command.token'
                    defaultMessage='<b>Token</b>: {token}'
                    values={{
                        token: <code>{commandToken}</code>,
                        b: (chunks) => <b>{chunks}</b>,
                    }}
                />
                <CopyButton
                    label={messages.copyToken}
                    content={commandToken}
                    className='ml-2'
                    iconButtonProps={{size: 'x-small'}}
                    testId='copyText'
                />
            </p>
        );
    } else if (type === Constants.Integrations.INCOMING_WEBHOOK && incomingHook) {
        const incomingHookToken = getSiteURL() + '/hooks/' + incomingHook.id;

        headerText = (
            <FormattedMessage
                id={'incoming_webhooks.header'}
                defaultMessage='Incoming Webhooks'
            />
        );
        helpText = (
            <p>
                <FormattedMessage
                    id='add_incoming_webhook.doneHelp'
                    defaultMessage='Your incoming webhook is set up. Please send data to the following URL (details at <link>Incoming Webhooks</link>).'
                    values={{
                        link: (msg) => (
                            <ExternalLink
                                href={DeveloperLinks.SETUP_INCOMING_WEBHOOKS}
                                location='confirm_integration'
                            >
                                {msg}
                            </ExternalLink>
                        ),
                    }}
                />
            </p>
        );
        tokenText = (
            <p className='word-break--all'>
                <FormattedMessage
                    id='add_incoming_webhook.url'
                    defaultMessage='<b>URL</b>: {url}'
                    values={{
                        url: <code>{incomingHookToken}</code>,
                        b: (chunks) => <b>{chunks}</b>,
                    }}
                />
                <CopyButton
                    label={messages.copyToken}
                    content={incomingHookToken}
                    className='ml-2'
                    iconButtonProps={{size: 'x-small'}}
                    testId='copyText'
                />
            </p>
        );
    } else if (type === Constants.Integrations.OUTGOING_WEBHOOK && outgoingHook) {
        const outgoingHookToken = outgoingHook.token;

        headerText = (
            <FormattedMessage
                id={'add_outgoing_webhook.header'}
                defaultMessage='Outgoing Webhooks'
            />
        );
        helpText = (
            <p>
                <FormattedMessage
                    id='add_outgoing_webhook.doneHelp'
                    defaultMessage='Your outgoing webhook is set up. The following token will be sent in the outgoing payload. Please use it to verify that the request came from your Mattermost team (details at <link>Outgoing Webhooks</link>).'
                    values={{
                        link: (msg) => (
                            <ExternalLink
                                href={DeveloperLinks.SETUP_OUTGOING_WEBHOOKS}
                                location='confirm_integration'
                            >
                                {msg}
                            </ExternalLink>
                        ),
                    }}
                />
            </p>
        );
        tokenText = (
            <p className='word-break--all'>
                <FormattedMessage
                    id='add_outgoing_webhook.token'
                    defaultMessage='<b>Token</b>: {token}'
                    values={{
                        token: <code>{outgoingHookToken}</code>,
                        b: (chunks) => <b>{chunks}</b>,
                    }}
                />
                <CopyButton
                    label={messages.copyToken}
                    content={outgoingHookToken}
                    className='ml-2'
                    iconButtonProps={{size: 'x-small'}}
                    testId='copyText'
                />
            </p>
        );
    } else if (type === Constants.Integrations.OAUTH_APP && oauthApp) {
        const oauthAppToken = oauthApp.id;
        const oauthAppSecret = oauthApp.client_secret;
        const isPublicClient = !oauthAppSecret || oauthAppSecret === '';

        headerText = (
            <FormattedMessage
                id={'installed_oauth2_apps.header'}
                defaultMessage='OAuth 2.0 Applications'
            />
        );

        helpText = [];

        // Show different help text for public vs confidential clients
        if (isPublicClient) {
            helpText.push(
                <p key='add_oauth_app.doneHelp'>
                    <FormattedMessage
                        id='add_oauth_app.doneHelp.public'
                        defaultMessage='Your OAuth 2.0 public client application is set up. Please use the following Client ID when requesting authorization for your application. Public clients must use PKCE for authorization (details at <link>oAuth 2.0 Applications</link>).'
                        values={{
                            link: (msg) => (
                                <ExternalLink
                                    href={DeveloperLinks.SETUP_OAUTH2}
                                    location='confirm_integration'
                                >
                                    {msg}
                                </ExternalLink>
                            ),
                        }}
                    />
                </p>,
            );
        } else {
            helpText.push(
                <p key='add_oauth_app.doneHelp'>
                    <FormattedMessage
                        id='add_oauth_app.doneHelp'
                        defaultMessage='Your OAuth 2.0 application is set up. Please use the following Client ID and Client Secret when requesting authorization for your application (details at <link>oAuth 2.0 Applications</link>).'
                        values={{
                            link: (msg) => (
                                <ExternalLink
                                    href={DeveloperLinks.SETUP_OAUTH2}
                                    location='confirm_integration'
                                >
                                    {msg}
                                </ExternalLink>
                            ),
                        }}
                    />
                </p>,
            );
        }

        helpText.push(
            <p key='add_oauth_app.clientId'>
                <FormattedMessage
                    id='add_oauth_app.clientId'
                    defaultMessage='<b>Client ID</b>: {id}'
                    values={{
                        id: <code>{oauthAppToken}</code>,
                        b: (chunks) => <b>{chunks}</b>,
                    }}
                />
                <CopyButton
                    label={messages.copyClientId}
                    content={oauthAppToken}
                    className='ml-2'
                    iconButtonProps={{size: 'x-small'}}
                    testId='copyText'
                />
                {!isPublicClient && (
                    <>
                        <br/>
                        <FormattedMessage
                            id='add_oauth_app.clientSecret'
                            defaultMessage='<b>Client Secret</b>: {secret}'
                            values={{
                                secret: <code>{oauthAppSecret}</code>,
                                b: (chunks) => <b>{chunks}</b>,
                            }}
                        />
                        <CopyButton
                            label={messages.copyClientSecret}
                            content={oauthAppSecret}
                            className='ml-2'
                            iconButtonProps={{size: 'x-small'}}
                            testId='copyText'
                        />
                    </>
                )}
            </p>,
        );

        helpText.push(
            <p key='add_oauth_app.doneUrlHelp'>
                <FormattedMessage
                    id='add_oauth_app.doneUrlHelp'
                    defaultMessage='Here are your authorized redirect URLs.'
                />
            </p>,
        );

        tokenText = (
            <p className='word-break--all'>
                <FormattedMessage
                    id='add_oauth_app.url'
                    defaultMessage='<b>URL(s)</b>: {url}'
                    values={{
                        url: oauthApp.callback_urls.join(', '),
                        b: (chunks) => <b>{chunks}</b>,
                    }}
                />
            </p>
        );
    } else if (type === Constants.Integrations.OUTGOING_OAUTH_CONNECTIONS && outgoingOAuthConnection) {
        const clientId = outgoingOAuthConnection.client_id;
        const username = outgoingOAuthConnection.credentials_username;
        const password = outgoingOAuthConnection.credentials_password;

        headerText = (
            <FormattedMessage
                id='installed_outgoing_oauth_connections.header'
                defaultMessage='Outgoing OAuth Connections'
            />
        );

        helpText = [];
        helpText.push(
            <p key='add_outgoing_oauth_connection.doneHelp'>
                <FormattedMessage
                    id='add_outgoing_oauth_connection.doneHelp'
                    defaultMessage='Your Outgoing OAuth 2.0 Connection is set up. When a request is sent to one of the following Audience URLs, the Client ID and Client Secret will now be used to retrieve a token from the Token URL, before sending the integration request (details at <link>Outgoing OAuth 2.0 Connections</link>).'
                    values={{
                        link: (msg) => (
                            <ExternalLink
                                href={DeveloperLinks.SETUP_OAUTH2} // TODO: dev docs for outgoing oauth connections feature
                                location='confirm_integration'
                            >
                                {msg}
                            </ExternalLink>
                        ),
                    }}
                />
            </p>,
        );
        helpText.push(
            <p key='add_outgoing_oauth_connection.clientId'>
                <FormattedMessage
                    id='add_outgoing_oauth_connection.clientId'
                    defaultMessage='<b>Client ID</b>: {id}'
                    values={{
                        id: <code>{clientId}</code>,
                        b: (chunks) => <b>{chunks}</b>,
                    }}
                />
                <br/>
                <FormattedMessage
                    id='add_outgoing_oauth_connection.clientSecret'
                    defaultMessage='<b>Client Secret</b>: ********'
                    values={{
                        b: (chunks) => <b>{chunks}</b>,
                    }}
                />
            </p>,
        );

        if (outgoingOAuthConnection.grant_type === 'password') {
            helpText.push(
                <p key='add_outgoing_oauth_connection.username'>
                    <FormattedMessage
                        id='add_outgoing_oauth_connection.username'
                        defaultMessage='<b>Username</b>: {username}'
                        values={{
                            username,
                            b: (chunks) => <b>{chunks}</b>,
                        }}
                    />
                    <CopyButton
                        label={messages.copyUsername}
                        content={username || ''}
                        className='ml-2'
                        iconButtonProps={{size: 'x-small'}}
                        testId='copyText'
                    />
                    <br/>
                    <FormattedMessage
                        id='add_outgoing_oauth_connection.password'
                        defaultMessage='<b>Password</b>: {password}'
                        values={{
                            password,
                            b: (chunks) => <b>{chunks}</b>,
                        }}
                    />
                </p>,
            );
        }

        tokenText = (
            <>
                <p className='word-break--all'>
                    <FormattedMessage
                        id='add_outgoing_oauth_connection.token_url'
                        defaultMessage='<b>Token URL</b>: {url}'
                        values={{
                            url: <code>{outgoingOAuthConnection.oauth_token_url}</code>,
                            b: (chunks) => <b>{chunks}</b>,
                        }}
                    />
                </p>
                <p className='word-break--all'>
                    <FormattedMessage
                        id='add_outgoing_oauth_connection.audience_urls'
                        defaultMessage='<b>Audience URL(s)</b>: {url}'
                        values={{
                            url: <code>{outgoingOAuthConnection.audiences.join(', ')}</code>,
                            b: (chunks) => <b>{chunks}</b>,
                        }}
                    />
                </p>
            </>
        );
    } else if (type === Constants.Integrations.BOT && bot) {
        if (!botToken) {
            return null;
        }
        if (!botToken.token) {
            history.replace(`/${team.name}/integrations/bots`);
            return null;
        }

        headerText = (
            <FormattedMessage
                id='bots.manage.header'
                defaultMessage='Bot Accounts'
            />
        );
        helpText = (
            <p>
                <FormattedMessage
                    id='bots.manage.created.text'
                    defaultMessage='Your bot account <strong>{botname}</strong> has been created successfully. Please use the following access token to connect to the bot (see <link>documentation</link> for further details).'
                    values={{
                        botname: bot.display_name || bot.username,
                        strong: (msg) => <b>{msg}</b>,
                        link: (msg) => (
                            <ExternalLink
                                href='https://mattermost.com/pl/default-bot-accounts'
                                location='confirm_integration'
                            >
                                {msg}
                            </ExternalLink>
                        ),
                    }}
                />
            </p>
        );
        tokenText = (
            <p className='word-break--all'>
                <FormattedMessage
                    id='add_outgoing_webhook.token'
                    defaultMessage='<b>Token</b>: {token}'
                    values={{
                        token: <code>{botToken.token}</code>,
                        b: (chunks) => <b>{chunks}</b>,
                    }}
                />
                <CopyButton
                    label={messages.copyToken}
                    content={botToken.token}
                    className='ml-2'
                    iconButtonProps={{size: 'x-small'}}
                    testId='copyText'
                />
                <br/>
                <br/>
                <FormattedMessage
                    id='add_outgoing_webhook.token.message'
                    defaultMessage='Make sure to add this bot account to teams and channels you want it to interact in. See <link>documentation</link> to learn more.'
                    values={{
                        link: (msg) => (
                            <ExternalLink
                                href='https://mattermost.com/pl/default-bot-accounts'
                                location='confirm_integration'
                            >
                                {msg}
                            </ExternalLink>
                        ),
                    }}
                />
            </p>
        );
    } else {
        history.replace(`/error?type=${ErrorPageTypes.PAGE_NOT_FOUND}`);
        return null;
    }

    return (
        <div className='backstage-content row'>
            <BackstageHeader>
                <Link to={'/' + team.name + '/integrations/' + type}>
                    {headerText}
                </Link>
                <FormattedMessage
                    id='integrations.add'
                    defaultMessage='Add'
                />
            </BackstageHeader>
            <div className='backstage-form backstage-form__confirmation'>
                <h4
                    className='backstage-form__title'
                    id='formTitle'
                >
                    <FormattedMessage
                        id='integrations.successful'
                        defaultMessage='Setup Successful'
                    />
                </h4>
                {type === Constants.Integrations.BOT && (
                    <BotCreateWarningsBanner
                        warnings={botCreateWarnings}
                        onDismiss={() => setBotCreateWarnings(undefined)}
                    />
                )}
                {helpText}
                {tokenText}
                <div className='backstage-form__footer'>
                    <Button
                        asChild={true}
                        emphasis='primary'
                        id='doneButton'
                    >
                        <Link to={'/' + team.name + '/integrations/' + type}>
                            <FormattedMessage
                                id='integrations.done'
                                defaultMessage='Done'
                            />
                        </Link>
                    </Button>
                </div>
            </div>
        </div>
    );
};

const messages = defineMessages({
    copyClientId: {
        id: 'integrations.copy_client_id',
        defaultMessage: 'Copy Client Id',
    },
    copyClientSecret: {
        id: 'integrations.copy_client_secret',
        defaultMessage: 'Copy Client Secret',
    },
    copyToken: {
        id: 'integrations.copy_token',
        defaultMessage: 'Copy Token',
    },
    copyUsername: {
        id: 'integrations.copy_username',
        defaultMessage: 'Copy Username',
    },
});

export default ConfirmIntegration;
