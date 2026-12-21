// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useMemo, useRef, useState, type JSX} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {Link} from 'react-router-dom';

import BotAccountsSvg from '@mattermost/compass-ui/illustrations/bot-accounts';
import type {Bot as BotType} from '@mattermost/types/bots';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile, UserAccessToken} from '@mattermost/types/users';
import type {RelationOneToOne} from '@mattermost/types/utilities';

import type {ActionResult} from 'mattermost-redux/types/actions';

import BackstageList, {BackstageListFooter} from 'components/backstage/components/backstage_list';
import BackstageLoadErrorBanner from 'components/backstage/components/backstage_load_error_banner';
import useBackstageListPaging from 'components/backstage/useBackstageListPaging';
import ExternalLink from 'components/external_link';

import {getHistory} from 'utils/browser_history';

import type {ModalData} from 'types/actions';

import Bot, {matchesFilter} from './bot';
import type {BotCreateWarnings} from './bot_create_warnings';
import {parseBotCreateWarnings, stripBotCreateWarningsParam} from './bot_create_warnings';
import BotCreateWarningsBanner from './bot_create_warnings_banner';

// Matches the batch size mattermost-redux uses for /users/ids requests.
const PROFILES_PER_REQUEST = 100;

type Props = {

    /**
    *  Map from botUserId to bot.
    */
    bots: Record<string, BotType>;

    /**
     * List of bot IDs managed by the app framework
     */
    appsBotIDs: string[];

    /**
     * Whether apps framework is enabled
     */
    appsEnabled: boolean;

    /**
    *  Map from botUserId to accessTokens.
    */
    accessTokens?: RelationOneToOne<UserProfile, Record<string, UserAccessToken>>;

    /**
    *  Map from botUserId to owner.
    */
    owners: Record<string, UserProfile>;

    /**
    *  Map from botUserId to user.
    */
    users: Record<string, UserProfile>;
    pluginDisplayNames?: Record<string, string>;
    createBots?: boolean;
    maxLifetimeDays: number;

    actions: {

        /**
         * Ensure we have bot accounts
         */
        loadBots: (page?: number, perPage?: number) => Promise<ActionResult<BotType[]>>;

        /**
        * Load access tokens for bot accounts
        */
        getUserAccessTokensForUser: (userId: string, page?: number, perPage?: number) => Promise<ActionResult>;

        /**
        * Access token managment
        */
        createUserAccessToken: (userId: string, description: string, expiresAt?: number) => Promise<ActionResult<UserAccessToken>>;

        revokeUserAccessToken: (tokenId: string) => Promise<ActionResult>;
        enableUserAccessToken: (tokenId: string) => Promise<ActionResult>;
        disableUserAccessToken: (tokenId: string) => Promise<ActionResult>;
        rotateUserAccessToken: (tokenId: string, expiresAt?: number) => Promise<ActionResult<UserAccessToken>>;
        openModal: <P>(modalData: ModalData<P>) => void;

        /**
        * Load the owners and users of bot accounts
        */
        getProfilesByIds: (userIds: string[]) => Promise<ActionResult>;

        /**
        * Disable a bot
        */
        disableBot: (userId: string) => Promise<ActionResult>;

        /**
        * Enable a bot
        */
        enableBot: (userId: string) => Promise<ActionResult>;

        /**
         * Load bot IDs managed by the apps
         */
        fetchAppsBotIDs: () => Promise<ActionResult>;
    };

    /**
    *  Only used for routing since backstage is team based.
    */
    team: Team;

    /**
     * From react-router. `search` may carry create warnings from the Add Bot page.
     */
    location?: {pathname: string; search: string};
};

const isEnabled = (bot: BotType) => bot.delete_at === 0;
const isDisabled = (bot: BotType) => !isEnabled(bot);
const getBotId = (bot: BotType) => bot.user_id;

function DisabledSection({rows, count}: {rows: JSX.Element[]; count: number}) {
    if (rows.length === 0) {
        return null;
    }
    return (
        <>
            <div className='bot-list__heading'>
                <FormattedMessage
                    id='bots.manage.disabled_count'
                    defaultMessage='Disabled ({count, number})'
                    description='Section heading above the disabled bots in the Bot Accounts list; {count} is the number of disabled bots that match any search, across all pages.'
                    values={{count}}
                />
            </div>
            <div className='bot-list__disabled'>
                {rows}
            </div>
        </>
    );
}

function EnabledSection({rows, count}: {rows: JSX.Element[]; count: number}) {
    return (
        <div>
            {rows.length > 0 && (
                <div className='bot-list__heading'>
                    <FormattedMessage
                        id='bots.manage.enabled_count'
                        defaultMessage='Enabled ({count, number})'
                        description='Section heading above the enabled bots in the Bot Accounts list; {count} is the number of enabled bots that match any search, across all pages.'
                        values={{count}}
                    />
                </div>
            )}
            {rows}
        </div>
    );
}

function Summary({total, matching, filter}: {total: number; matching: number; filter: string}) {
    if (filter) {
        return (
            <FormattedMessage
                id='bots.manage.count_filtered'
                defaultMessage='{matching, number} of {total, plural, one {# bot account} other {# bot accounts}}'
                description='Summary line above the Bot Accounts list while a search is applied; {matching} is the number of bots that match the search and {total} is the number of all bot accounts.'
                values={{matching, total}}
            />
        );
    }

    return (
        <FormattedMessage
            id='bots.manage.count'
            defaultMessage='{total, plural, one {# bot account} other {# bot accounts}}'
            description='Summary line above the Bot Accounts list with no search applied; {total} is the number of all bot accounts.'
            values={{total}}
        />
    );
}

export default function Bots({
    bots,
    appsBotIDs,
    appsEnabled,
    accessTokens,
    owners,
    users,
    pluginDisplayNames,
    createBots,
    maxLifetimeDays,
    actions,
    team,
    location,
}: Props) {
    const {formatMessage} = useIntl();
    const {loadBots, getProfilesByIds, getUserAccessTokensForUser, fetchAppsBotIDs} = actions;

    const [createWarnings, setCreateWarnings] = useState<BotCreateWarnings | undefined>(() => (location ? parseBotCreateWarnings(location.search) : undefined));
    const [createdTokens, setCreatedTokens] = useState<Record<string, UserAccessToken>>({});

    useEffect(() => {
        if (appsEnabled) {
            fetchAppsBotIDs();
        }
    }, [appsEnabled, fetchAppsBotIDs]);

    useEffect(() => {
        const search = location ? stripBotCreateWarningsParam(location.search) : undefined;
        if (location && search !== undefined) {
            getHistory().replace(location.pathname + search);
        }
    }, [location]);

    const fetchedBots = useRef<BotType[]>([]);
    const fetchPage = useCallback(async (page: number, perPage: number) => {
        if (page === 0) {
            fetchedBots.current = [];
        }
        const result = await loadBots(page, perPage);
        fetchedBots.current.push(...(result.data ?? []));

        // The hook stops after an error or a short page, so load the profiles of every fetched bot
        // before it leaves loading: without its owner a user-owned row renders as plugin-owned.
        // getMissingProfilesByIds is avoided because it also loads statuses: the page shows none,
        // and a plugin owner ID would fail the status request.
        if (result.error || !result.data || result.data.length < perPage) {
            const userIds = [...new Set(fetchedBots.current.flatMap((bot) => [bot.owner_id, bot.user_id]))];
            const requests = [];
            for (let i = 0; i < userIds.length; i += PROFILES_PER_REQUEST) {
                requests.push(getProfilesByIds(userIds.slice(i, i + PROFILES_PER_REQUEST)));
            }
            await Promise.all(requests);
        }

        return result;
    }, [loadBots, getProfilesByIds]);

    // Enabled bots come first, so paging runs through the Enabled section and then the Disabled one.
    const sortedBots = useMemo(() => {
        const sorted = Object.values(bots).sort((a, b) => a.username.localeCompare(b.username));
        return [...sorted.filter(isEnabled), ...sorted.filter(isDisabled)];
    }, [bots]);

    const matches = useCallback(
        (bot: BotType, filter: string) => matchesFilter(bot, filter, owners[bot.user_id]),
        [owners],
    );

    const requestedTokenUserIds = useRef(new Set<string>());
    const loadTokens = useCallback(async (userId: string) => {
        if (requestedTokenUserIds.current.has(userId)) {
            return;
        }

        requestedTokenUserIds.current.add(userId);
        const {error} = await getUserAccessTokensForUser(userId);
        if (error) {
            // Let the next visit to this page try again.
            requestedTokenUserIds.current.delete(userId);
        }
    }, [getUserAccessTokensForUser]);

    const handlePageShown = useCallback((userIds: string[]) => {
        userIds.forEach(loadTokens);
    }, [loadTokens]);

    const {loading, loadError, onSearchChange, filter, matchingItems, pageItems, footerProps} = useBackstageListPaging({
        fetchPage,
        items: sortedBots,
        matches,
        onPageShown: handlePageShown,
        getId: getBotId,
    });

    const handleTokenCreated = useCallback((botUserId: string, token: UserAccessToken) => {
        setCreatedTokens((tokens) => ({...tokens, [botUserId]: token}));
    }, []);

    const handleTokenDismissed = useCallback((botUserId: string, tokenId: string) => {
        setCreatedTokens((tokens) => {
            const {[botUserId]: dismissed, ...rest} = tokens;
            return dismissed?.id === tokenId ? rest : tokens;
        });
    }, []);

    const dismissCreateWarnings = useCallback(() => setCreateWarnings(undefined), []);

    const botToJSX = (bot: BotType) => (
        <Bot
            key={bot.user_id}
            bot={bot}
            owner={owners[bot.user_id]}
            user={users[bot.user_id]}
            pluginDisplayName={pluginDisplayNames?.[bot.user_id]}
            accessTokens={accessTokens?.[bot.user_id] || {}}
            actions={actions}
            team={team}
            fromApp={appsBotIDs.includes(bot.user_id)}
            maxLifetimeDays={maxLifetimeDays}
            createdToken={createdTokens[bot.user_id]}
            onTokenCreated={handleTokenCreated}
            onTokenDismissed={handleTokenDismissed}
        />
    );

    // One wrapper holds both sections, so it is left out when nothing matches to let BackstageList show its empty state.
    const sections = matchingItems.length === 0 ? [] : [(
        <div key='sections'>
            <div className='bot-list__summary'>
                <Summary
                    total={sortedBots.length}
                    matching={matchingItems.length}
                    filter={filter}
                />
            </div>
            <EnabledSection
                rows={pageItems.filter(isEnabled).map(botToJSX)}
                count={matchingItems.filter(isEnabled).length}
            />
            <DisabledSection
                rows={pageItems.filter(isDisabled).map(botToJSX)}
                count={matchingItems.filter(isDisabled).length}
            />
        </div>
    )];

    return (
        <BackstageList
            header={
                <FormattedMessage
                    id='bots.manage.header'
                    defaultMessage='Bot Accounts'
                />
            }
            addText={createBots &&
                <FormattedMessage
                    id='bots.manage.add'
                    defaultMessage='Add Bot Account'
                />
            }
            addLink={'/' + team.name + '/integrations/bots/add'}
            addButtonId='addBotAccount'
            emptyIllustration={<BotAccountsSvg/>}
            emptyText={
                <FormattedMessage
                    id='bots.manage.empty'
                    defaultMessage='No bot accounts found'
                />
            }
            emptyTextSearch={
                <FormattedMessage
                    id='bots.emptySearch'
                    // eslint-disable-next-line formatjs/enforce-placeholders -- searchTerm provided by BackstageList
                    defaultMessage='No bot accounts match <b>{searchTerm}</b>'
                    values={{
                        b: (chunks) => <b>{chunks}</b>,
                    }}
                />
            }
            helpText={
                <>
                    <FormattedMessage
                        id='bots.manage.help1'
                        defaultMessage='Use {botAccounts} to integrate with Mattermost through plugins or the API. Bot accounts are available to everyone on your server. '
                        values={{
                            botAccounts: (
                                <ExternalLink
                                    href='https://mattermost.com/pl/default-bot-accounts'
                                    location='bots'
                                >
                                    <FormattedMessage
                                        id='bots.manage.bot_accounts'
                                        defaultMessage='Bot Accounts'
                                    />
                                </ExternalLink>
                            ),
                        }}
                    />
                    <FormattedMessage
                        id='bots.help2'
                        defaultMessage={'Enable bot account creation in the <a>System Console</a>.'}
                        values={{
                            a: (chunks) => <Link to='/admin_console/integrations/bot_accounts'>{chunks}</Link>,
                        }}
                    />
                </>
            }
            searchPlaceholder={formatMessage({id: 'bots.manage.search', defaultMessage: 'Search Bot Accounts'})}
            loading={loading}
            loadFailed={loadError === 'full'}
            error={
                <>
                    <BotCreateWarningsBanner
                        warnings={createWarnings}
                        onDismiss={dismissCreateWarnings}
                    />
                    <BackstageLoadErrorBanner
                        loadError={loadError}
                        partialMessage={
                            <FormattedMessage
                                id='bots.manage.load_error.partial'
                                defaultMessage='Some bot accounts could not be loaded, so this list may be incomplete. Refresh the page to try again.'
                            />
                        }
                        fullMessage={
                            <FormattedMessage
                                id='bots.manage.load_error.full'
                                defaultMessage='Bot accounts could not be loaded. Refresh the page to try again.'
                            />
                        }
                    />
                </>
            }
            footer={footerProps ? <BackstageListFooter {...footerProps}/> : null}
            onSearchChange={onSearchChange}
        >
            {sections}
        </BackstageList>
    );
}
