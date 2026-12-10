// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, type JSX} from 'react';
import {FormattedMessage} from 'react-intl';
import {Link} from 'react-router-dom';

import BotAccountsSvg from '@mattermost/compass-ui/illustrations/bot-accounts';
import type {Bot as BotType} from '@mattermost/types/bots';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile, UserAccessToken} from '@mattermost/types/users';
import type {RelationOneToOne} from '@mattermost/types/utilities';

import type {ActionResult} from 'mattermost-redux/types/actions';

import AlertBanner from 'components/alert_banner';
import BackstageList, {BackstageListFooter} from 'components/backstage/components/backstage_list';
import ExternalLink from 'components/external_link';

import {getHistory} from 'utils/browser_history';
import Constants from 'utils/constants';
import * as Utils from 'utils/utils';

import type {ModalData} from 'types/actions';

import Bot, {matchesFilter} from './bot';
import type {BotCreateWarnings} from './bot_create_warnings';
import {parseBotCreateWarnings, stripBotCreateWarningsParam} from './bot_create_warnings';
import BotCreateWarningsBanner from './bot_create_warnings_banner';

// The server clamps per_page to PerPageMaximum (200), so bots must be fetched
// in pages of that size and accumulated rather than in a single large request.
const BOTS_PER_PAGE = 200;

const BOTS_PER_LIST_PAGE = 50;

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

// Distinguishes a clean load from a total failure (no bots fetched) and a
// partial failure (a later page failed, so the list is incomplete).
type LoadError = 'none' | 'full' | 'partial';

type State = {
    loading: boolean;
    loadError: LoadError;
    createWarnings?: BotCreateWarnings;
    page: number;
    createdTokens: Record<string, UserAccessToken>;
};

// BackstageList owns the search text, so the page actually shown, and its bots, are only known while it renders.
function ShownPage({page, userIds, onShown}: {page: number; userIds: string[]; onShown: (page: number, userIds: string[]) => void}) {
    const userIdsKey = userIds.join(',');
    useEffect(() => {
        onShown(page, userIdsKey ? userIdsKey.split(',') : []);
    }, [page, userIdsKey, onShown]);

    return null;
}

export default class Bots extends React.PureComponent<Props, State> {
    private requestedTokenUserIds = new Set<string>();

    public constructor(props: Props) {
        super(props);

        this.state = {
            loading: true,
            loadError: 'none',
            createWarnings: props.location ? parseBotCreateWarnings(props.location.search) : undefined,
            page: 0,
            createdTokens: {},
        };
    }

    public componentDidMount(): void {
        this.loadAllBots();

        if (this.props.appsEnabled) {
            this.props.actions.fetchAppsBotIDs();
        }

        const {location} = this.props;
        const search = location ? stripBotCreateWarningsParam(location.search) : undefined;
        if (location && search !== undefined) {
            getHistory().replace(location.pathname + search);
        }
    }

    private async loadAllBots(): Promise<void> {
        const allBots: BotType[] = [];
        let page = Constants.Integrations.START_PAGE_NUM;
        let loadError: LoadError = 'none';

        // Fetch successive pages until one comes back short, since the server
        // caps each request at BOTS_PER_PAGE and never returns every bot at once.
        for (;;) {
            // eslint-disable-next-line no-await-in-loop
            const result = await this.props.actions.loadBots(page, BOTS_PER_PAGE);

            // A failed fetch returns an error rather than data. Surface it so the
            // user knows the list failed to load (first page) or is incomplete
            // (a later page), instead of silently showing an empty/truncated list.
            if (result.error) {
                loadError = allBots.length > 0 ? 'partial' : 'full';
                break;
            }

            if (!result.data) {
                break;
            }

            allBots.push(...result.data);

            if (result.data.length < BOTS_PER_PAGE) {
                break;
            }
            page++;
        }

        // A resolved owner is what marks a bot user-owned, so the row would render as
        // plugin-owned (no expiry control) while this is still in flight. Profiles are
        // fetched directly rather than through getMissingProfilesByIds, which also loads
        // statuses: the page shows none, and a plugin owner ID would fail the status request.
        const userIds = [...new Set(allBots.flatMap((bot) => [bot.owner_id, bot.user_id]))];
        const requests = [];
        for (let i = 0; i < userIds.length; i += PROFILES_PER_REQUEST) {
            requests.push(this.props.actions.getProfilesByIds(userIds.slice(i, i + PROFILES_PER_REQUEST)));
        }
        await Promise.all(requests);

        this.setState({loading: false, loadError});
    }

    private handlePageShown = (page: number, userIds: string[]): void => {
        // Store the clamped page, so a list that shrank and grows back doesn't jump to a later page.
        if (page !== this.state.page) {
            this.setState({page});
        }

        for (const userId of userIds) {
            this.loadTokens(userId);
        }
    };

    private async loadTokens(userId: string): Promise<void> {
        if (this.requestedTokenUserIds.has(userId)) {
            return;
        }

        this.requestedTokenUserIds.add(userId);
        const {error} = await this.props.actions.getUserAccessTokensForUser(userId);
        if (error) {
            // Let the next visit to this page try again.
            this.requestedTokenUserIds.delete(userId);
        }
    }

    private handleTokenCreated = (botUserId: string, token: UserAccessToken): void => {
        this.setState((state) => ({createdTokens: {...state.createdTokens, [botUserId]: token}}));
    };

    private handleTokenDismissed = (botUserId: string, tokenId: string): void => {
        this.setState((state) => {
            const {[botUserId]: dismissed, ...createdTokens} = state.createdTokens;
            return dismissed?.id === tokenId ? {createdTokens} : null;
        });
    };

    private resetPage = (): void => {
        this.setState({page: 0});
    };

    private renderLoadError(): JSX.Element | null {
        if (this.state.loadError === 'none') {
            return null;
        }

        if (this.state.loadError === 'partial') {
            return (
                <AlertBanner
                    mode='warning'
                    message={
                        <FormattedMessage
                            id='bots.manage.load_error.partial'
                            defaultMessage='Some bot accounts could not be loaded, so this list may be incomplete. Refresh the page to try again.'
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
                        id='bots.manage.load_error.full'
                        defaultMessage='Bot accounts could not be loaded. Refresh the page to try again.'
                    />
                }
            />
        );
    }

    private dismissCreateWarnings = (): void => {
        this.setState({createWarnings: undefined});
    };

    private renderBanners(): JSX.Element {
        return (
            <>
                <BotCreateWarningsBanner
                    warnings={this.state.createWarnings}
                    onDismiss={this.dismissCreateWarnings}
                />
                {this.renderLoadError()}
            </>
        );
    }

    DisabledSection(props: {disabledBots: JSX.Element[]; count: number}): JSX.Element | null {
        if (props.disabledBots.length === 0) {
            return null;
        }
        return (
            <>
                <div className='bot-list__heading'>
                    <FormattedMessage
                        id='bots.manage.disabled_count'
                        defaultMessage='Disabled ({count, number})'
                        description='Section heading above the disabled bots in the Bot Accounts list; {count} is the number of disabled bots that match any search, across all pages.'
                        values={{count: props.count}}
                    />
                </div>
                <div className='bot-list__disabled'>
                    {props.disabledBots}
                </div>
            </>
        );
    }

    EnabledSection(props: {enabledBots: JSX.Element[]; count: number}): JSX.Element {
        return (
            <div>
                {props.enabledBots.length > 0 && (
                    <div className='bot-list__heading'>
                        <FormattedMessage
                            id='bots.manage.enabled_count'
                            defaultMessage='Enabled ({count, number})'
                            description='Section heading above the enabled bots in the Bot Accounts list; {count} is the number of enabled bots that match any search, across all pages.'
                            values={{count: props.count}}
                        />
                    </div>
                )}
                {props.enabledBots}
            </div>
        );
    }

    renderSummary(total: number, matching: number, filter?: string): JSX.Element {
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

    botToJSX = (bot: BotType): JSX.Element => {
        return (
            <Bot
                key={bot.user_id}
                bot={bot}
                owner={this.props.owners[bot.user_id]}
                user={this.props.users[bot.user_id]}
                pluginDisplayName={this.props.pluginDisplayNames?.[bot.user_id]}
                accessTokens={(this.props.accessTokens && this.props.accessTokens[bot.user_id]) || {}}
                actions={this.props.actions}
                team={this.props.team}
                fromApp={this.props.appsBotIDs.includes(bot.user_id)}
                maxLifetimeDays={this.props.maxLifetimeDays}
                createdToken={this.state.createdTokens[bot.user_id]}
                onTokenCreated={this.handleTokenCreated}
                onTokenDismissed={this.handleTokenDismissed}
            />
        );
    };

    bots = (filter?: string): [JSX.Element[], boolean, JSX.Element?] => {
        const bots = Object.values(this.props.bots).sort((a, b) => a.username.localeCompare(b.username));
        const match = (bot: BotType) => matchesFilter(bot, filter, this.props.owners[bot.user_id]);
        const enabledBots = bots.filter((bot) => bot.delete_at === 0).filter(match);
        const disabledBots = bots.filter((bot) => bot.delete_at > 0).filter(match);
        const matching = enabledBots.length + disabledBots.length;

        // The list can shrink while a later page is shown, so fall back to the last page.
        const lastPage = Math.max(Math.ceil(matching / BOTS_PER_LIST_PAGE) - 1, 0);
        const page = Math.min(this.state.page, lastPage);
        const startIndex = page * BOTS_PER_LIST_PAGE;
        const endIndex = Math.min(startIndex + BOTS_PER_LIST_PAGE, matching);
        const pageBots = [...enabledBots, ...disabledBots].slice(startIndex, endIndex);

        const sections = [(
            <div key='sections'>
                <div className='bot-list__summary'>
                    {this.renderSummary(bots.length, matching, filter)}
                </div>
                <this.EnabledSection
                    enabledBots={pageBots.filter((bot) => bot.delete_at === 0).map(this.botToJSX)}
                    count={enabledBots.length}
                />
                <this.DisabledSection
                    disabledBots={pageBots.filter((bot) => bot.delete_at > 0).map(this.botToJSX)}
                    count={disabledBots.length}
                />
                <ShownPage
                    page={page}
                    userIds={pageBots.map((bot) => bot.user_id)}
                    onShown={this.handlePageShown}
                />
            </div>
        )];

        if (matching === 0) {
            return [sections, false];
        }

        const footer = (
            <BackstageListFooter
                startCount={startIndex + 1}
                endCount={endIndex}
                total={matching}
                onPrevious={() => this.setState({page: page - 1})}
                onNext={() => this.setState({page: page + 1})}
                isFirstPage={page === 0}
                isLastPage={page === lastPage}
            />
        );

        return [sections, true, footer];
    };

    public render(): JSX.Element {
        return (
            <BackstageList
                header={
                    <FormattedMessage
                        id='bots.manage.header'
                        defaultMessage='Bot Accounts'
                    />
                }
                addText={this.props.createBots &&
                    <FormattedMessage
                        id='bots.manage.add'
                        defaultMessage='Add Bot Account'
                    />
                }
                addLink={'/' + this.props.team.name + '/integrations/bots/add'}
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
                searchPlaceholder={Utils.localizeMessage({id: 'bots.manage.search', defaultMessage: 'Search Bot Accounts'})}
                loading={this.state.loading}
                error={this.renderBanners()}
                hideFooter={true}
                onSearchChange={this.resetPage}
            >
                {this.bots}
            </BackstageList>
        );
    }
}
