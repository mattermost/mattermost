// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';
import type {ComponentProps} from 'react';

import type {UserAccessToken} from '@mattermost/types/users';

import {fireEvent, renderWithContext, screen, waitFor} from 'tests/react_testing_utils';
import {TestHelper as UtilsTestHelper} from 'utils/test_helper';

import Bot from './bot';

type TokenOwnerProps = 'createdToken' | 'onTokenCreated' | 'onTokenDismissed';

// Bots owns the created token of each row; this stands in for it.
function BotWithTokenOwner(props: Omit<ComponentProps<typeof Bot>, TokenOwnerProps>) {
    const [createdToken, setCreatedToken] = useState<UserAccessToken>();
    return (
        <Bot
            {...props}
            createdToken={createdToken}
            onTokenCreated={(_, token) => setCreatedToken(token)}
            onTokenDismissed={(_, tokenId) => setCreatedToken((token) => (token?.id === tokenId ? undefined : token))}
        />
    );
}

describe('components/integrations/bots/Bot', () => {
    const team = UtilsTestHelper.getTeamMock();
    const FROZEN_NOW = new Date(2026, 5, 15, 12, 0, 0).getTime();
    const DAY_MS = 24 * 60 * 60 * 1000;
    const actions = {
        disableBot: jest.fn().mockResolvedValue({data: true}),
        enableBot: jest.fn().mockResolvedValue({data: true}),
        createUserAccessToken: jest.fn(),
        revokeUserAccessToken: jest.fn().mockResolvedValue({data: true}),
        enableUserAccessToken: jest.fn(),
        disableUserAccessToken: jest.fn(),
        rotateUserAccessToken: jest.fn(),
        openModal: jest.fn(),
    };

    beforeAll(() => {
        jest.useFakeTimers().setSystemTime(FROZEN_NOW);
    });

    afterAll(() => {
        jest.useRealTimers();
    });

    beforeEach(() => {
        jest.clearAllMocks();
    });

    afterEach(() => {
        Object.defineProperty(navigator, 'clipboard', {configurable: true, value: undefined});
    });

    it('plugin-managed bot shows the managing plugin id', () => {
        const bot = UtilsTestHelper.getBotMock({user_id: '1', owner_id: 'com.mattermost.calls'});
        const user = UtilsTestHelper.getUserMock({id: bot.user_id});
        renderWithContext(
            <BotWithTokenOwner
                bot={bot}
                user={user}
                owner={undefined}
                accessTokens={{}}
                team={team}
                actions={actions}
                fromApp={false}
                maxLifetimeDays={0}
            />,
        );

        expect(screen.getByText(/\(@\)/)).toBeInTheDocument();
        expect(screen.getByText('Managed by plugin com.mattermost.calls')).toBeInTheDocument();

        // if bot managed by plugin, remove ability to edit from UI
        expect(screen.queryByText('Create New Token')).not.toBeInTheDocument();
        expect(screen.queryByText('Edit')).not.toBeInTheDocument();
        expect(screen.queryByText(/^Disable$/)).not.toBeInTheDocument();
        expect(screen.queryByText(/^Enable$/)).not.toBeInTheDocument();
    });

    it('plugin-managed bot shows the managing plugin display name', () => {
        const bot = UtilsTestHelper.getBotMock({user_id: '1', owner_id: 'com.mattermost.calls'});
        const user = UtilsTestHelper.getUserMock({id: bot.user_id});
        renderWithContext(
            <BotWithTokenOwner
                bot={bot}
                user={user}
                owner={undefined}
                pluginDisplayName='Calls'
                accessTokens={{}}
                team={team}
                actions={actions}
                fromApp={false}
                maxLifetimeDays={0}
            />,
        );

        expect(screen.getByText('Managed by Calls plugin')).toBeInTheDocument();
        expect(screen.queryByText('Managed by plugin com.mattermost.calls')).not.toBeInTheDocument();
    });

    it('plugin-managed bot without a known plugin id falls back to a generic label', () => {
        const bot = UtilsTestHelper.getBotMock({user_id: '1', owner_id: ''});
        const user = UtilsTestHelper.getUserMock({id: bot.user_id});
        renderWithContext(
            <BotWithTokenOwner
                bot={bot}
                user={user}
                owner={undefined}
                accessTokens={{}}
                team={team}
                actions={actions}
                fromApp={false}
                maxLifetimeDays={0}
            />,
        );

        expect(screen.getByText('Managed by a plugin')).toBeInTheDocument();
        expect(screen.queryByText('Create New Token')).not.toBeInTheDocument();
        expect(screen.queryByText('Edit')).not.toBeInTheDocument();
        expect(screen.queryByText(/^Disable$/)).not.toBeInTheDocument();
        expect(screen.queryByText(/^Enable$/)).not.toBeInTheDocument();
    });

    it('app bot', () => {
        const bot = UtilsTestHelper.getBotMock({user_id: '1'});
        const user = UtilsTestHelper.getUserMock({id: bot.user_id});
        renderWithContext(
            <BotWithTokenOwner
                bot={bot}
                user={user}
                owner={undefined}
                accessTokens={{}}
                team={team}
                actions={actions}
                fromApp={true}
                maxLifetimeDays={0}
            />,
        );

        expect(screen.getByText(/\(@\)/)).toBeInTheDocument();
        expect(screen.getByText('Managed by Apps Framework')).toBeInTheDocument();

        // if bot managed by app framework, ability to edit from UI is retained
        expect(screen.getByText('Create New Token')).toBeInTheDocument();
        expect(screen.getByText('Edit')).toBeInTheDocument();
        expect(screen.getByText('Disable')).toBeInTheDocument();
        expect(screen.queryByText(/^Enable$/)).not.toBeInTheDocument();
    });

    it('app bot takes precedence over a plugin owner id', () => {
        const bot = UtilsTestHelper.getBotMock({user_id: '1', owner_id: 'com.mattermost.calls'});
        const user = UtilsTestHelper.getUserMock({id: bot.user_id});
        renderWithContext(
            <BotWithTokenOwner
                bot={bot}
                user={user}
                owner={undefined}
                accessTokens={{}}
                team={team}
                actions={actions}
                fromApp={true}
                maxLifetimeDays={0}
            />,
        );

        expect(screen.getByText('Managed by Apps Framework')).toBeInTheDocument();
        expect(screen.queryByText(/Managed by plugin/)).not.toBeInTheDocument();
    });

    it('disabled plugin bot keeps the plugin id and only offers Enable', () => {
        const bot = UtilsTestHelper.getBotMock({user_id: '1', owner_id: 'com.mattermost.calls'});
        bot.delete_at = 100; // disabled
        const user = UtilsTestHelper.getUserMock({id: bot.user_id});
        renderWithContext(
            <BotWithTokenOwner
                bot={bot}
                user={user}
                owner={undefined}
                accessTokens={{}}
                team={team}
                actions={actions}
                fromApp={false}
                maxLifetimeDays={0}
            />,
        );
        expect(screen.getByText(/\(@\)/)).toBeInTheDocument();
        expect(screen.getByText('Managed by plugin com.mattermost.calls')).toBeInTheDocument();
        expect(screen.queryByText('Create New Token')).not.toBeInTheDocument();
        expect(screen.queryByText('Edit')).not.toBeInTheDocument();
        expect(screen.queryByText(/^Disable$/)).not.toBeInTheDocument();
        expect(screen.getByText('Enable')).toBeInTheDocument();
    });

    it('bot with owner', () => {
        const bot = UtilsTestHelper.getBotMock({user_id: '1', owner_id: '1'});
        const owner = UtilsTestHelper.getUserMock({id: bot.owner_id});
        const user = UtilsTestHelper.getUserMock({id: bot.user_id});
        renderWithContext(
            <BotWithTokenOwner
                bot={bot}
                owner={owner}
                user={user}
                accessTokens={{}}
                team={team}
                actions={actions}
                fromApp={false}
                maxLifetimeDays={0}
            />,
        );
        expect(screen.getByText(`Managed by ${owner.username}`)).toBeInTheDocument();
        expect(screen.queryByText(/plugin/)).not.toBeInTheDocument();

        // if bot is not managed by plugin, ability to edit from UI is retained
        expect(screen.getByText('Create New Token')).toBeInTheDocument();
        expect(screen.getByText('Edit')).toBeInTheDocument();
        expect(screen.getByText('Disable')).toBeInTheDocument();
    });

    it.each(['system-bot', 'content-review'])('protected system bot %s hides Edit and Disable but keeps token management', (username) => {
        const bot = UtilsTestHelper.getBotMock({user_id: '1', owner_id: '1', username, system_owned: true});
        const owner = UtilsTestHelper.getUserMock({id: bot.owner_id});
        const user = UtilsTestHelper.getUserMock({id: bot.user_id});
        renderWithContext(
            <BotWithTokenOwner
                bot={bot}
                owner={owner}
                user={user}
                accessTokens={{}}
                team={team}
                actions={actions}
                fromApp={false}
                maxLifetimeDays={0}
            />,
        );

        // Token management remains available for system-owned bots.
        expect(screen.getByText('Create New Token')).toBeInTheDocument();

        // Edit and Disable must be hidden so the bot cannot be disabled from the UI.
        expect(screen.queryByText('Edit')).not.toBeInTheDocument();
        expect(screen.queryByText(/^Disable$/)).not.toBeInTheDocument();

        // An active bot should not offer Enable.
        expect(screen.queryByText(/^Enable$/)).not.toBeInTheDocument();

        // System-owned bots are surfaced as managed by Mattermost rather than by
        // the system admin that happens to own them.
        expect(screen.getByText('Managed by Mattermost')).toBeInTheDocument();
        expect(screen.queryByText(`Managed by ${owner.username}`)).not.toBeInTheDocument();
    });

    it.each(['system-bot', 'content-review'])('protected system bot %s is exempt from the expiry policy', (username) => {
        const bot = UtilsTestHelper.getBotMock({user_id: '1', owner_id: '1', username, system_owned: true});
        const owner = UtilsTestHelper.getUserMock({id: bot.owner_id});
        const user = UtilsTestHelper.getUserMock({id: bot.user_id});
        renderWithContext(
            <BotWithTokenOwner
                bot={bot}
                owner={owner}
                user={user}
                accessTokens={{}}
                team={team}
                actions={actions}
                fromApp={false}
                maxLifetimeDays={30}
            />,
        );

        fireEvent.click(screen.getByText('Create New Token'));

        expect(document.getElementById('botTokenExpiry')).toBeNull();
        expect(screen.queryByText('Tokens can be valid for up to 30 days.')).not.toBeInTheDocument();
    });

    it('disabled protected system bot still offers a working Enable control for recovery', () => {
        const bot = UtilsTestHelper.getBotMock({user_id: 'protected-user-id', owner_id: '1', username: 'system-bot', system_owned: true});
        bot.delete_at = 100; // disabled
        const owner = UtilsTestHelper.getUserMock({id: bot.owner_id});
        const user = UtilsTestHelper.getUserMock({id: bot.user_id});
        renderWithContext(
            <BotWithTokenOwner
                bot={bot}
                owner={owner}
                user={user}
                accessTokens={{}}
                team={team}
                actions={actions}
                fromApp={false}
                maxLifetimeDays={0}
            />,
        );

        // Protection must not remove the Enable control, otherwise a disabled
        // protected bot could never be recovered from the UI.
        const enableButton = screen.getByText('Enable');
        expect(enableButton).toBeInTheDocument();
        expect(screen.queryByText('Edit')).not.toBeInTheDocument();
        expect(screen.queryByText(/^Disable$/)).not.toBeInTheDocument();

        fireEvent.click(enableButton);
        expect(actions.enableBot).toHaveBeenCalledWith('protected-user-id');
    });

    it('supports optional expiry when creating a token for a user-owned bot without a policy', async () => {
        const bot = UtilsTestHelper.getBotMock({user_id: '1', owner_id: 'owner1'});
        const owner = UtilsTestHelper.getUserMock({id: bot.owner_id, username: 'owner1'});
        const user = UtilsTestHelper.getUserMock({id: bot.user_id});
        const createUserAccessToken = jest.fn().mockResolvedValue({data: UtilsTestHelper.getUserAccessTokenMock({id: 't1', token: 'secret'})});

        renderWithContext(
            <BotWithTokenOwner
                bot={bot}
                owner={owner}
                user={user}
                accessTokens={{}}
                team={team}
                actions={{...actions, createUserAccessToken}}
                fromApp={false}
                maxLifetimeDays={0}
            />,
        );

        fireEvent.click(screen.getByText('Create New Token'));
        expect(screen.getByText('No expiry')).toBeInTheDocument();
        fireEvent.change(screen.getByLabelText('Token Description:'), {target: {value: 'deploy token'}});
        fireEvent.click(screen.getByText('Save'));

        await waitFor(() => expect(createUserAccessToken).toHaveBeenCalledWith(bot.user_id, 'deploy token', undefined));
    });

    it('requires and clamps expiry when creating a token for a user-owned bot with a maximum lifetime policy', async () => {
        const bot = UtilsTestHelper.getBotMock({user_id: '1', owner_id: 'owner1'});
        const owner = UtilsTestHelper.getUserMock({id: bot.owner_id, username: 'owner1'});
        const user = UtilsTestHelper.getUserMock({id: bot.user_id});
        const createUserAccessToken = jest.fn().mockResolvedValue({data: UtilsTestHelper.getUserAccessTokenMock({id: 't1', token: 'secret'})});

        renderWithContext(
            <BotWithTokenOwner
                bot={bot}
                owner={owner}
                user={user}
                accessTokens={{}}
                team={team}
                actions={{...actions, createUserAccessToken}}
                fromApp={false}
                maxLifetimeDays={30}
            />,
        );

        fireEvent.click(screen.getByText('Create New Token'));
        expect(screen.queryByText('No expiry')).not.toBeInTheDocument();
        expect(screen.getByText('Tokens can be valid for up to 30 days.')).toBeInTheDocument();
        fireEvent.change(screen.getByLabelText('Token Description:'), {target: {value: 'deploy token'}});
        fireEvent.click(screen.getByText('Save'));

        await waitFor(() => expect(createUserAccessToken).toHaveBeenCalledWith(bot.user_id, 'deploy token', FROZEN_NOW + (30 * DAY_MS)));
    });

    it('hides expiry presets longer than the configured maximum', () => {
        const bot = UtilsTestHelper.getBotMock({user_id: '1', owner_id: 'owner1'});
        const owner = UtilsTestHelper.getUserMock({id: bot.owner_id, username: 'owner1'});
        const user = UtilsTestHelper.getUserMock({id: bot.user_id});

        renderWithContext(
            <BotWithTokenOwner
                bot={bot}
                owner={owner}
                user={user}
                accessTokens={{}}
                team={team}
                actions={actions}
                fromApp={false}
                maxLifetimeDays={7}
            />,
        );

        fireEvent.click(screen.getByText('Create New Token'));
        expect(screen.getByText('7 days')).toBeInTheDocument();
        expect(screen.queryByText('30 days')).not.toBeInTheDocument();
        expect(screen.queryByText('90 days')).not.toBeInTheDocument();
        expect(screen.queryByText('1 year')).not.toBeInTheDocument();
    });

    it('preserves the Apps-owned bot token creation UX under a maximum lifetime policy', async () => {
        const bot = UtilsTestHelper.getBotMock({user_id: '1', owner_id: 'com.mattermost.apps'});
        const user = UtilsTestHelper.getUserMock({id: bot.user_id});
        const createUserAccessToken = jest.fn().mockResolvedValue({data: UtilsTestHelper.getUserAccessTokenMock({id: 't1', token: 'secret'})});

        renderWithContext(
            <BotWithTokenOwner
                bot={bot}
                user={user}
                owner={undefined}
                accessTokens={{}}
                team={team}
                actions={{...actions, createUserAccessToken}}
                fromApp={true}
                maxLifetimeDays={30}
            />,
        );

        fireEvent.click(screen.getByText('Create New Token'));
        expect(screen.queryByText('No expiry')).not.toBeInTheDocument();
        expect(screen.queryByText('Tokens can be valid for up to 30 days.')).not.toBeInTheDocument();
        fireEvent.change(screen.getByLabelText('Token Description:'), {target: {value: 'app token'}});
        fireEvent.click(screen.getByText('Save'));

        await waitFor(() => expect(createUserAccessToken).toHaveBeenCalledWith(bot.user_id, 'app token', undefined));
    });

    it('displays user-owned bot token expiry and status states', () => {
        const bot = UtilsTestHelper.getBotMock({user_id: '1', owner_id: 'owner1'});
        const owner = UtilsTestHelper.getUserMock({id: bot.owner_id, username: 'owner1'});
        const user = UtilsTestHelper.getUserMock({id: bot.user_id});
        const accessTokens = {
            active: UtilsTestHelper.getUserAccessTokenMock({id: 'active', user_id: bot.user_id, is_active: true}),
            expired: UtilsTestHelper.getUserAccessTokenMock({id: 'expired', user_id: bot.user_id, is_active: true, expires_at: FROZEN_NOW - DAY_MS}),
            inactive: UtilsTestHelper.getUserAccessTokenMock({id: 'inactive', user_id: bot.user_id, is_active: false, expires_at: FROZEN_NOW + DAY_MS}),
            expiring: UtilsTestHelper.getUserAccessTokenMock({id: 'expiring', user_id: bot.user_id, is_active: true, expires_at: FROZEN_NOW + (3 * DAY_MS)}),
        };

        renderWithContext(
            <BotWithTokenOwner
                bot={bot}
                owner={owner}
                user={user}
                accessTokens={accessTokens}
                team={team}
                actions={actions}
                fromApp={false}
                maxLifetimeDays={0}
            />,
        );

        expect(screen.getAllByText('Active')).toHaveLength(2);
        expect(screen.getByText('Expired')).toBeInTheDocument();
        expect(screen.getByText('Disabled')).toBeInTheDocument();
        expect(screen.getByText('Never')).toBeInTheDocument();
        expect(screen.getByText('Expires in 3 days')).toBeInTheDocument();
    });

    it('regenerates a user-owned bot token with a required expiry and shows the new secret', async () => {
        const bot = UtilsTestHelper.getBotMock({user_id: '1', owner_id: 'owner1'});
        const owner = UtilsTestHelper.getUserMock({id: bot.owner_id, username: 'owner1'});
        const user = UtilsTestHelper.getUserMock({id: bot.user_id});
        const rotateUserAccessToken = jest.fn().mockResolvedValue({data: UtilsTestHelper.getUserAccessTokenMock({id: 't1', user_id: bot.user_id, token: 'new-secret'})});
        const accessTokens = {
            t1: UtilsTestHelper.getUserAccessTokenMock({id: 't1', user_id: bot.user_id, is_active: true, description: 'old token'}),
        };

        renderWithContext(
            <BotWithTokenOwner
                bot={bot}
                owner={owner}
                user={user}
                accessTokens={accessTokens}
                team={team}
                actions={{...actions, rotateUserAccessToken}}
                fromApp={false}
                maxLifetimeDays={30}
            />,
        );

        fireEvent.click(screen.getByText('Regenerate'));
        expect(screen.getByText('Regenerate Token?')).toBeInTheDocument();
        fireEvent.click(screen.getByText('Yes, Regenerate'));

        await screen.findByText(/new-secret/);
        expect(rotateUserAccessToken).toHaveBeenCalledWith('t1', FROZEN_NOW + (30 * DAY_MS));
    });

    it('copies a newly generated bot token secret from the one-time display', async () => {
        const bot = UtilsTestHelper.getBotMock({user_id: '1', owner_id: 'owner1'});
        const owner = UtilsTestHelper.getUserMock({id: bot.owner_id, username: 'owner1'});
        const user = UtilsTestHelper.getUserMock({id: bot.user_id});
        const createUserAccessToken = jest.fn().mockResolvedValue({data: UtilsTestHelper.getUserAccessTokenMock({id: 't1', user_id: bot.user_id, token: 'new-secret'})});
        const writeText = jest.fn().mockResolvedValue(undefined);
        Object.defineProperty(navigator, 'clipboard', {configurable: true, value: {writeText}});

        renderWithContext(
            <BotWithTokenOwner
                bot={bot}
                owner={owner}
                user={user}
                accessTokens={{}}
                team={team}
                actions={{...actions, createUserAccessToken}}
                fromApp={false}
                maxLifetimeDays={0}
            />,
        );

        fireEvent.click(screen.getByText('Create New Token'));
        fireEvent.change(screen.getByLabelText('Token Description:'), {target: {value: 'deploy token'}});
        fireEvent.click(screen.getByText('Save'));

        await screen.findByText(/new-secret/);
        expect(screen.getByRole('alert')).toHaveTextContent('new-secret');
        fireEvent.click(screen.getByRole('button', {name: 'Copy Token'}));

        expect(writeText).toHaveBeenCalledWith('new-secret');
        expect(await screen.findByRole('button', {name: 'Copied'})).toBeInTheDocument();
    });

    describe('created token kept by the parent', () => {
        const bot = UtilsTestHelper.getBotMock({user_id: 'kept1', owner_id: 'owner1'});
        const owner = UtilsTestHelper.getUserMock({id: bot.owner_id, username: 'owner1'});
        const user = UtilsTestHelper.getUserMock({id: bot.user_id});
        const secretToken = (token: string) => UtilsTestHelper.getUserAccessTokenMock({id: 't1', user_id: bot.user_id, description: 'deploy token', token});

        const element = (overrides: Partial<ComponentProps<typeof Bot>> = {}) => (
            <Bot
                bot={bot}
                owner={owner}
                user={user}
                accessTokens={{t1: secretToken('kept-secret')}}
                team={team}
                actions={actions}
                fromApp={false}
                maxLifetimeDays={0}
                onTokenCreated={jest.fn()}
                onTokenDismissed={jest.fn()}
                {...overrides}
            />
        );

        const deleteToken = async (tokenId: string) => {
            fireEvent.click(document.getElementById(`${tokenId}_delete`)!);
            fireEvent.click(await screen.findByRole('button', {name: 'Delete'}));
            await waitFor(() => expect(actions.revokeUserAccessToken).toHaveBeenCalledWith(tokenId));
        };

        it('hands a created token to the parent instead of keeping it', async () => {
            const onTokenCreated = jest.fn();
            const createUserAccessToken = jest.fn().mockResolvedValue({data: secretToken('new-secret')});
            renderWithContext(element({actions: {...actions, createUserAccessToken}, onTokenCreated}));

            fireEvent.click(screen.getByText('Create New Token'));
            fireEvent.change(screen.getByLabelText('Token Description:'), {target: {value: 'deploy token'}});
            fireEvent.click(screen.getByText('Save'));

            await waitFor(() => expect(onTokenCreated).toHaveBeenCalledWith(bot.user_id, secretToken('new-secret')));
            expect(screen.queryByText(/new-secret/)).not.toBeInTheDocument();
            expect(screen.queryByLabelText('Token Description:')).not.toBeInTheDocument();
        });

        it('shows the token the parent holds', () => {
            renderWithContext(element({createdToken: secretToken('kept-secret')}));

            expect(screen.getByText(/kept-secret/)).toBeVisible();
        });

        it('follows the parent when it holds a newer token or none', () => {
            const {rerender} = renderWithContext(element({createdToken: secretToken('old-secret')}));
            expect(screen.getByText(/old-secret/)).toBeVisible();

            rerender(element({createdToken: secretToken('rotated-secret')}));
            expect(screen.getByText(/rotated-secret/)).toBeVisible();
            expect(screen.queryByText(/old-secret/)).not.toBeInTheDocument();

            rerender(element({createdToken: undefined}));
            expect(screen.queryByText(/rotated-secret/)).not.toBeInTheDocument();
        });

        it('reports Close with the shown token ID', () => {
            const onTokenDismissed = jest.fn();
            renderWithContext(element({createdToken: secretToken('kept-secret'), onTokenDismissed}));

            fireEvent.click(screen.getByText('Close'));

            expect(onTokenDismissed).toHaveBeenCalledWith(bot.user_id, 't1');
        });

        it('reports a deleted token only once the delete succeeds', async () => {
            const onTokenDismissed = jest.fn();
            actions.revokeUserAccessToken.mockResolvedValueOnce({error: new Error('failed')});
            renderWithContext(element({createdToken: secretToken('kept-secret'), onTokenDismissed}));

            await deleteToken('t1');
            expect(onTokenDismissed).not.toHaveBeenCalled();

            await deleteToken('t1');
            await waitFor(() => expect(onTokenDismissed).toHaveBeenCalledWith(bot.user_id, 't1'));
        });

        it('reports the shown token when a new token is started', () => {
            const onTokenDismissed = jest.fn();
            renderWithContext(element({createdToken: secretToken('kept-secret'), onTokenDismissed}));

            fireEvent.click(screen.getByText('Create New Token'));

            expect(onTokenDismissed).toHaveBeenCalledWith(bot.user_id, 't1');
        });
    });

    describe('enable and disable', () => {
        const owner = UtilsTestHelper.getUserMock({id: 'owner1', username: 'owner1'});
        const renderBot = (deleteAt: number) => {
            const bot = UtilsTestHelper.getBotMock({user_id: 'bot1', owner_id: owner.id, username: 'deploybot', delete_at: deleteAt});
            renderWithContext(
                <BotWithTokenOwner
                    bot={bot}
                    owner={owner}
                    user={UtilsTestHelper.getUserMock({id: bot.user_id})}
                    accessTokens={{}}
                    team={team}
                    actions={actions}
                    fromApp={false}
                    maxLifetimeDays={0}
                />,
            );
        };
        const toastContent = () => actions.openModal.mock.calls[0][0].dialogProps.content;

        it('confirms a disabled bot in a toast whose Undo enables it again', async () => {
            renderBot(0);

            fireEvent.click(screen.getByText('Disable'));

            await waitFor(() => expect(actions.openModal).toHaveBeenCalledTimes(1));
            expect(actions.disableBot).toHaveBeenCalledWith('bot1');
            expect(toastContent().message).toBe('Disabled deploybot');

            toastContent().undo();
            expect(actions.enableBot).toHaveBeenCalledWith('bot1');
        });

        it('confirms an enabled bot in a toast whose Undo disables it again', async () => {
            renderBot(1000);

            fireEvent.click(screen.getByText('Enable'));

            await waitFor(() => expect(actions.openModal).toHaveBeenCalledTimes(1));
            expect(actions.enableBot).toHaveBeenCalledWith('bot1');
            expect(toastContent().message).toBe('Enabled deploybot');

            toastContent().undo();
            expect(actions.disableBot).toHaveBeenCalledWith('bot1');
        });

        it('shows no toast when disabling fails', async () => {
            actions.disableBot.mockResolvedValueOnce({error: new Error('failed')});
            renderBot(0);

            fireEvent.click(screen.getByText('Disable'));

            await waitFor(() => expect(actions.disableBot).toHaveBeenCalled());
            expect(actions.openModal).not.toHaveBeenCalled();
        });
    });

    describe('section notices', () => {
        const renderBot = (overrides: Partial<Omit<ComponentProps<typeof Bot>, TokenOwnerProps>> = {}) => {
            const bot = UtilsTestHelper.getBotMock({user_id: '1', owner_id: 'owner1'});
            const owner = UtilsTestHelper.getUserMock({id: bot.owner_id, username: 'owner1'});
            const user = UtilsTestHelper.getUserMock({id: bot.user_id});

            renderWithContext(
                <BotWithTokenOwner
                    bot={bot}
                    owner={owner}
                    user={user}
                    accessTokens={{}}
                    team={team}
                    actions={actions}
                    fromApp={false}
                    maxLifetimeDays={0}
                    {...overrides}
                />,
            );
            return {bot};
        };

        it('shows the one-time token warning with the token details until it is closed', async () => {
            const createUserAccessToken = jest.fn().mockResolvedValue({data: UtilsTestHelper.getUserAccessTokenMock({id: 't1', user_id: '1', description: 'deploy token', token: 'new-secret'})});
            renderBot({actions: {...actions, createUserAccessToken}});

            fireEvent.click(screen.getByText('Create New Token'));
            fireEvent.change(screen.getByLabelText('Token Description:'), {target: {value: 'deploy token'}});
            fireEvent.click(screen.getByText('Save'));

            expect(await screen.findByText("Please copy the access token below. You won't be able to see it again!")).toBeVisible();
            expect(screen.getByText(/Token Description:\s*deploy token/)).toBeVisible();
            expect(screen.getByText(/Token ID:\s*t1/)).toBeVisible();
            expect(screen.getByText(/new-secret/)).toBeVisible();

            fireEvent.click(screen.getByText('Close'));

            expect(screen.queryByText("Please copy the access token below. You won't be able to see it again!")).not.toBeInTheDocument();
        });

        it('warns that regenerating a bot token invalidates the current secret', () => {
            const accessTokens = {
                t1: UtilsTestHelper.getUserAccessTokenMock({id: 't1', user_id: '1', is_active: true, description: 'old token'}),
            };
            renderBot({accessTokens});

            fireEvent.click(screen.getByText('Regenerate'));

            expect(screen.getByText('Regenerate Token?')).toBeVisible();
            expect(screen.getByText(/The current secret for this token will stop working immediately/)).toBeVisible();
            expect(screen.getByText(/Are you sure you want to regenerate the/)).toBeVisible();
        });
    });
});
