// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {Bot} from '@mattermost/types/bots';

import {Client4} from 'mattermost-redux/client';

import {act, renderWithContext, screen, userEvent, waitFor, within} from 'tests/react_testing_utils';
import {getHistory} from 'utils/browser_history';
import {TestHelper} from 'utils/test_helper';

import type {BotCreateWarnings} from './bot_create_warnings';
import {BOT_CREATE_WARNINGS_PARAM, serializeBotCreateWarnings} from './bot_create_warnings';
import Bots from './bots';

import ConnectedBots from './index';

const TITLE = 'Bot account created, but some settings were not saved';
const TOKEN = "An access token could not be created. Create one from this bot's Create New Token option, or ask a System Admin if you don't have permission.";
const ATTRS = 'Attributes could not be saved. Edit the bot to add them again.';

describe('components/integrations/bots/Bots', () => {
    const team = TestHelper.getTeamMock();
    const actions = {
        loadBots: jest.fn().mockReturnValue(Promise.resolve({data: []})),
        getUserAccessTokensForUser: jest.fn().mockResolvedValue({data: []}),
        createUserAccessToken: jest.fn(),
        revokeUserAccessToken: jest.fn(),
        enableUserAccessToken: jest.fn(),
        disableUserAccessToken: jest.fn(),
        rotateUserAccessToken: jest.fn(),
        getProfilesByIds: jest.fn().mockResolvedValue({data: []}),
        disableBot: jest.fn(),
        enableBot: jest.fn(),
        fetchAppsBotIDs: jest.fn(),
        openModal: jest.fn(),
    };

    function createBotsAndUsers(count: number) {
        const bots: Record<string, Bot> = {};
        const users: Record<string, ReturnType<typeof TestHelper.getUserMock>> = {};
        const botList: Bot[] = [];
        for (let i = 1; i <= count; i++) {
            const bot = TestHelper.getBotMock({user_id: String(i), username: `bot${i}`, display_name: `Bot ${i}`, delete_at: 0});
            bots[bot.user_id] = bot;
            users[bot.user_id] = TestHelper.getUserMock({id: bot.user_id});
            botList.push(bot);
        }
        const loadBots = jest.fn().mockReturnValue(Promise.resolve({data: botList}));
        return {bots, users, loadBots};
    }

    // BackstageList passes filterLowered as a DOM prop which triggers a React warning
    let consoleErrorSpy: jest.SpyInstance;
    beforeEach(() => {
        consoleErrorSpy = jest.spyOn(console, 'error').mockImplementation(() => {});
    });

    afterEach(() => {
        consoleErrorSpy.mockRestore();
    });

    it('bots', async () => {
        const {bots, users, loadBots} = createBotsAndUsers(3);

        const {container} = renderWithContext(
            <Bots
                bots={bots}
                team={team}
                accessTokens={{}}
                owners={{}}
                users={users}
                actions={{...actions, loadBots}}
                appsEnabled={false}
                appsBotIDs={[]}
                maxLifetimeDays={0}
            />,
        );

        await waitFor(() => {
            expect(screen.getByText(/Bot 1 \(@bot1\)/)).toBeInTheDocument();
            expect(screen.getByText(/Bot 2 \(@bot2\)/)).toBeInTheDocument();
            expect(screen.getByText(/Bot 3 \(@bot3\)/)).toBeInTheDocument();
        });

        // All should show plugin as managed-by since no owner
        const managedByDivs = container.querySelectorAll('.light.small');
        expect(managedByDivs.length).toBe(3);
        managedByDivs.forEach((div) => {
            expect(div.textContent).toContain('plugin');
        });
    });

    it('bots with bots from apps', async () => {
        const {bots, users, loadBots} = createBotsAndUsers(3);

        const {container} = renderWithContext(
            <Bots
                bots={bots}
                team={team}
                accessTokens={{}}
                owners={{}}
                users={users}
                actions={{...actions, loadBots}}
                appsEnabled={true}
                appsBotIDs={['3']}
                maxLifetimeDays={0}
            />,
        );

        await waitFor(() => {
            expect(screen.getByText(/Bot 1 \(@bot1\)/)).toBeInTheDocument();
            expect(screen.getByText(/Bot 2 \(@bot2\)/)).toBeInTheDocument();
            expect(screen.getByText(/Bot 3 \(@bot3\)/)).toBeInTheDocument();
        });

        // Check managed-by for each bot via DOM
        const managedByDivs = container.querySelectorAll('.light.small');
        expect(managedByDivs.length).toBe(3);

        const managedByTexts = Array.from(managedByDivs).map((div) => div.textContent);
        expect(managedByTexts.filter((t) => t?.includes('Apps Framework')).length).toBe(1);
        expect(managedByTexts.filter((t) => t?.includes('plugin')).length).toBe(2);
    });

    it('bots with plugin display names', async () => {
        const bot1 = TestHelper.getBotMock({user_id: '1', owner_id: 'playbooks', username: 'bot1', display_name: 'Bot 1', delete_at: 0});
        const bots = {
            [bot1.user_id]: bot1,
        };
        const users = {
            [bot1.user_id]: TestHelper.getUserMock({id: bot1.user_id}),
        };
        const loadBots = jest.fn().mockReturnValue(Promise.resolve({data: Object.values(bots)}));

        renderWithContext(
            <Bots
                bots={bots}
                team={team}
                accessTokens={{}}
                owners={{}}
                users={users}
                pluginDisplayNames={{[bot1.user_id]: 'Playbooks'}}
                actions={{...actions, loadBots}}
                appsEnabled={false}
                appsBotIDs={[]}
                maxLifetimeDays={0}
            />,
        );

        await waitFor(() => {
            expect(screen.getByText('Managed by Playbooks plugin')).toBeInTheDocument();
        });
    });

    it('paginates until a short page and processes bots beyond the first page', async () => {
        // A full first page forces the component to request the next page.
        const firstPage: Bot[] = [];
        const allBots: Record<string, Bot> = {};
        const allUsers: Record<string, ReturnType<typeof TestHelper.getUserMock>> = {};
        for (let i = 1; i <= 200; i++) {
            const bot = TestHelper.getBotMock({user_id: String(i), username: `bot${i}`, display_name: `Bot ${i}`, delete_at: 0});
            firstPage.push(bot);
            allBots[bot.user_id] = bot;
            allUsers[bot.user_id] = TestHelper.getUserMock({id: bot.user_id});
        }

        const newestBot = TestHelper.getBotMock({user_id: '201', username: 'irisnewbot', display_name: 'Iris Newest Bot', delete_at: 0});
        allBots[newestBot.user_id] = newestBot;
        allUsers[newestBot.user_id] = TestHelper.getUserMock({id: newestBot.user_id});

        const loadBots = jest.fn((page?: number) => {
            if (page === 0) {
                return Promise.resolve({data: firstPage});
            }
            if (page === 1) {
                return Promise.resolve({data: [newestBot]});
            }
            return Promise.resolve({data: []});
        });
        const getProfilesByIds = jest.fn().mockResolvedValue({data: []});

        renderWithContext(
            <Bots
                bots={allBots}
                team={team}
                accessTokens={{}}
                owners={{}}
                users={allUsers}
                actions={{...actions, loadBots, getProfilesByIds}}
                appsEnabled={false}
                appsBotIDs={[]}
                maxLifetimeDays={0}
            />,
        );

        // The newest bot lives on the second server page and is counted once loading completes.
        expect(await screen.findByText('201 bot accounts')).toBeInTheDocument();

        // Successive pages are requested with the server's max page size until a short page is returned.
        expect(loadBots).toHaveBeenCalledWith(0, 200);
        expect(loadBots).toHaveBeenCalledWith(1, 200);
        expect(loadBots).toHaveBeenCalledTimes(2);

        // The second-page bot was accumulated and its profile requested with the rest, at most 100 IDs per request.
        const requestedIds = getProfilesByIds.mock.calls.map(([ids]) => ids);
        expect(requestedIds.map((ids) => ids.length)).toEqual([100, 100, 2]);
        expect(requestedIds.flat()).toEqual(expect.arrayContaining(['1', '200', newestBot.user_id]));
    });

    it('requests one more page when the final data page is exactly full', async () => {
        const makeFullPage = (start: number): Bot[] => {
            const page: Bot[] = [];
            for (let i = start; i < start + 200; i++) {
                page.push(TestHelper.getBotMock({user_id: String(i), username: `bot${i}`, delete_at: 0}));
            }
            return page;
        };

        // Both data pages are exactly full, so termination requires a trailing empty page.
        const secondPage = makeFullPage(200);
        const lastBot = TestHelper.getBotMock({user_id: '400', username: 'bot400', delete_at: 0});
        secondPage[secondPage.length - 1] = lastBot;

        const loadBots = jest.fn((page?: number) => {
            if (page === 0) {
                return Promise.resolve({data: makeFullPage(0)});
            }
            if (page === 1) {
                return Promise.resolve({data: secondPage});
            }
            return Promise.resolve({data: []});
        });
        const getProfilesByIds = jest.fn().mockResolvedValue({data: []});

        renderWithContext(
            <Bots
                bots={{}}
                team={team}
                accessTokens={{}}
                owners={{}}
                users={{}}
                actions={{...actions, loadBots, getProfilesByIds}}
                appsEnabled={false}
                appsBotIDs={[]}
                maxLifetimeDays={0}
            />,
        );

        await waitFor(() => expect(loadBots).toHaveBeenCalledTimes(3));
        expect(loadBots).toHaveBeenNthCalledWith(1, 0, 200);
        expect(loadBots).toHaveBeenNthCalledWith(2, 1, 200);
        expect(loadBots).toHaveBeenNthCalledWith(3, 2, 200);
        await waitFor(() => expect(getProfilesByIds).toHaveBeenCalled());
        expect(getProfilesByIds.mock.calls.flatMap(([ids]) => ids)).toContain('400');
    });

    it('surfaces an error and completes loading when the first page fetch fails', async () => {
        const loadBots = jest.fn(() => Promise.resolve({error: {message: 'Failed to load bots'}}));
        const getProfilesByIds = jest.fn().mockResolvedValue({data: []});

        renderWithContext(
            <Bots
                bots={{}}
                team={team}
                accessTokens={{}}
                owners={{}}
                users={{}}
                actions={{...actions, loadBots, getProfilesByIds}}
                appsEnabled={false}
                appsBotIDs={[]}
                maxLifetimeDays={0}
            />,
        );

        await waitFor(() => {
            expect(screen.getByText('Bot accounts could not be loaded. Refresh the page to try again.')).toBeInTheDocument();
        });

        // Nothing loaded, so the list must not claim there are no bot accounts.
        expect(screen.queryByText('No bot accounts found')).not.toBeInTheDocument();
        expect(screen.queryByRole('button', {name: 'Next page'})).not.toBeInTheDocument();
        expect(loadBots).toHaveBeenCalledTimes(1);
        expect(loadBots).toHaveBeenCalledWith(0, 200);
        expect(getProfilesByIds).not.toHaveBeenCalled();
    });

    it('surfaces an incomplete-list warning and shows loaded bots when a later page fetch fails', async () => {
        const firstPage: Bot[] = [];
        const allBots: Record<string, Bot> = {};
        const allUsers: Record<string, ReturnType<typeof TestHelper.getUserMock>> = {};
        for (let i = 1; i <= 200; i++) {
            const bot = TestHelper.getBotMock({user_id: String(i), username: `bot${i}`, display_name: `Bot ${i}`, delete_at: 0});
            firstPage.push(bot);
            allBots[bot.user_id] = bot;
            allUsers[bot.user_id] = TestHelper.getUserMock({id: bot.user_id});
        }

        // First page loads fully, but the second page fetch fails.
        const loadBots = jest.fn((page?: number) => {
            if (page === 0) {
                return Promise.resolve({data: firstPage});
            }
            return Promise.resolve({error: {message: 'Failed to load bots'}});
        });
        const getProfilesByIds = jest.fn().mockResolvedValue({data: []});

        renderWithContext(
            <Bots
                bots={allBots}
                team={team}
                accessTokens={{}}
                owners={{}}
                users={allUsers}
                actions={{...actions, loadBots, getProfilesByIds}}
                appsEnabled={false}
                appsBotIDs={[]}
                maxLifetimeDays={0}
            />,
        );

        await waitFor(() => {
            expect(screen.getByText('Some bot accounts could not be loaded, so this list may be incomplete. Refresh the page to try again.')).toBeInTheDocument();
        });

        // The bots that did load are still rendered alongside the warning.
        expect(screen.getByText(/Bot 1 \(@bot1\)/)).toBeInTheDocument();
        expect(loadBots).toHaveBeenCalledWith(0, 200);
        expect(loadBots).toHaveBeenCalledWith(1, 200);
        expect(loadBots).toHaveBeenCalledTimes(2);
        expect(getProfilesByIds.mock.calls[0][0]).toContain('1');
    });

    it('completes loading when the first page fetch returns no data', async () => {
        const loadBots = jest.fn(() => Promise.resolve({}));
        const getProfilesByIds = jest.fn().mockResolvedValue({data: []});

        renderWithContext(
            <Bots
                bots={{}}
                team={team}
                accessTokens={{}}
                owners={{}}
                users={{}}
                actions={{...actions, loadBots, getProfilesByIds}}
                appsEnabled={false}
                appsBotIDs={[]}
                maxLifetimeDays={0}
            />,
        );

        await waitFor(() => {
            expect(screen.getByText('No bot accounts found')).toBeInTheDocument();
        });
        expect(loadBots).toHaveBeenCalledTimes(1);
        expect(loadBots).toHaveBeenCalledWith(0, 200);
        expect(getProfilesByIds).not.toHaveBeenCalled();
    });

    it('stops after a single request when there are no bots', async () => {
        const loadBots = jest.fn(() => Promise.resolve({data: []}));
        const getProfilesByIds = jest.fn().mockResolvedValue({data: []});

        renderWithContext(
            <Bots
                bots={{}}
                team={team}
                accessTokens={{}}
                owners={{}}
                users={{}}
                actions={{...actions, loadBots, getProfilesByIds}}
                appsEnabled={false}
                appsBotIDs={[]}
                maxLifetimeDays={0}
            />,
        );

        await waitFor(() => {
            expect(screen.getByText('No bot accounts found')).toBeInTheDocument();
        });
        expect(loadBots).toHaveBeenCalledTimes(1);
        expect(loadBots).toHaveBeenCalledWith(0, 200);
        expect(getProfilesByIds).not.toHaveBeenCalled();
    });

    it('bot owner tokens', async () => {
        const bot1 = TestHelper.getBotMock({user_id: '1', owner_id: '1', username: 'bot1', display_name: 'Bot 1', delete_at: 0});
        const bots = {
            [bot1.user_id]: bot1,
        };

        const owner = TestHelper.getUserMock({id: bot1.owner_id, username: 'owner1'});
        const user = TestHelper.getUserMock({id: bot1.user_id});

        const passedTokens = {
            id: TestHelper.getUserAccessTokenMock(),
        };

        const owners = {
            [bot1.user_id]: owner,
        };

        const users = {
            [bot1.user_id]: user,
        };

        const tokens = {
            [bot1.user_id]: passedTokens,
        };

        const loadBots = jest.fn().mockReturnValue(Promise.resolve({data: Object.values(bots)}));

        const {container} = renderWithContext(
            <Bots
                bots={bots}
                team={team}
                accessTokens={tokens}
                owners={owners}
                users={users}
                actions={{...actions, loadBots}}
                appsEnabled={false}
                appsBotIDs={[]}
                maxLifetimeDays={0}
            />,
        );

        await waitFor(() => {
            expect(screen.getByText(/Bot 1 \(@bot1\)/)).toBeInTheDocument();
        });

        // Owner username should be shown in managed-by section
        const managedByDiv = container.querySelector('.light.small');
        expect(managedByDiv).toBeInTheDocument();
        expect(managedByDiv!.textContent).toContain('owner1');
    });

    describe('counts', () => {
        const renderBots = (botList: Bot[], owners: Record<string, ReturnType<typeof TestHelper.getUserMock>> = {}) => {
            const bots: Record<string, Bot> = {};
            const users: Record<string, ReturnType<typeof TestHelper.getUserMock>> = {};
            for (const bot of botList) {
                bots[bot.user_id] = bot;
                users[bot.user_id] = TestHelper.getUserMock({id: bot.user_id});
            }

            return renderWithContext(
                <Bots
                    bots={bots}
                    team={team}
                    accessTokens={{}}
                    owners={owners}
                    users={users}
                    actions={{...actions, loadBots: jest.fn().mockResolvedValue({data: botList})}}
                    appsEnabled={false}
                    appsBotIDs={[]}
                    maxLifetimeDays={0}
                />,
            );
        };

        const mixedBots = [
            TestHelper.getBotMock({user_id: '1', username: 'alpha', display_name: 'Alpha', delete_at: 0}),
            TestHelper.getBotMock({user_id: '2', username: 'beta', display_name: 'Beta', delete_at: 0}),
            TestHelper.getBotMock({user_id: '3', username: 'gamma', display_name: 'Gamma', delete_at: 0}),
            TestHelper.getBotMock({user_id: '4', username: 'alphaold', display_name: 'Alpha Old', delete_at: 1000}),
            TestHelper.getBotMock({user_id: '5', username: 'delta', display_name: 'Delta', delete_at: 1000}),
        ];

        it('shows the total, enabled and disabled counts and a single-page footer', async () => {
            renderBots(mixedBots);

            expect(await screen.findByText('5 bot accounts')).toBeInTheDocument();
            expect(screen.getByText('Enabled (3)')).toBeInTheDocument();
            expect(screen.getByText('Disabled (2)')).toBeInTheDocument();
            expect(screen.getByText('1 - 5 of 5')).toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Previous page'})).toBeDisabled();
            expect(screen.getByRole('button', {name: 'Next page'})).toBeDisabled();
        });

        it('counts only the bots that match the search', async () => {
            renderBots(mixedBots);
            await screen.findByText('5 bot accounts');

            await userEvent.type(screen.getByRole('searchbox'), 'alpha');

            expect(screen.getByText('2 of 5 bot accounts')).toBeInTheDocument();
            expect(screen.getByText('Enabled (1)')).toBeInTheDocument();
            expect(screen.getByText('Disabled (1)')).toBeInTheDocument();
            expect(screen.queryByText(/Beta \(@beta\)/)).not.toBeInTheDocument();
        });

        it('hides the heading of a section the search leaves empty', async () => {
            renderBots(mixedBots);
            await screen.findByText('5 bot accounts');

            await userEvent.type(screen.getByRole('searchbox'), 'delta');

            expect(screen.getByText('1 of 5 bot accounts')).toBeInTheDocument();
            expect(screen.getByText('Disabled (1)')).toBeInTheDocument();
            expect(screen.queryByText(/^Enabled/)).not.toBeInTheDocument();

            await userEvent.clear(screen.getByRole('searchbox'));
            await userEvent.type(screen.getByRole('searchbox'), 'gamma');

            expect(screen.getByText('1 of 5 bot accounts')).toBeInTheDocument();
            expect(screen.getByText('Enabled (1)')).toBeInTheDocument();
            expect(screen.queryByText(/^Disabled/)).not.toBeInTheDocument();
        });

        it('matches the search against the owner username', async () => {
            const owner = TestHelper.getUserMock({id: 'owner', username: 'zoe'});
            renderBots(mixedBots, {2: owner, 5: owner});
            await screen.findByText('5 bot accounts');

            await userEvent.type(screen.getByRole('searchbox'), 'zoe');

            expect(screen.getByText('2 of 5 bot accounts')).toBeInTheDocument();
            expect(screen.getByText('Enabled (1)')).toBeInTheDocument();
            expect(screen.getByText('Disabled (1)')).toBeInTheDocument();
        });

        it('uses the singular for a single bot', async () => {
            renderBots([mixedBots[0]]);

            expect(await screen.findByText('1 bot account')).toBeInTheDocument();
            expect(screen.getByText('Enabled (1)')).toBeInTheDocument();
        });

        it('shows no counts when the search matches nothing', async () => {
            renderBots(mixedBots);
            await screen.findByText('5 bot accounts');

            await userEvent.type(screen.getByRole('searchbox'), 'zzz');

            expect(screen.getByText(/No bot accounts match/)).toBeInTheDocument();
            expect(screen.queryByText(/bot accounts$/)).not.toBeInTheDocument();
            expect(screen.queryByRole('button', {name: 'Next page'})).not.toBeInTheDocument();
        });
    });

    describe('paging', () => {
        const makeBots = (count: number) => {
            const botList: Bot[] = [];
            for (let i = 1; i <= count; i++) {
                const name = String(i).padStart(3, '0');
                botList.push(TestHelper.getBotMock({user_id: `id${name}`, username: `bot${name}`, display_name: `Bot ${name}`, description: '', delete_at: i % 10 === 0 ? 1000 : 0}));
            }
            return botList;
        };

        // 207 enabled bots sort before the 23 disabled ones (bot010, bot020, ..., bot230).
        const allBots = makeBots(230);
        const enabledBots = allBots.filter((bot) => bot.delete_at === 0);

        const pagingElement = (botList: Bot[], overrides: Partial<typeof actions> = {}, owners: Record<string, ReturnType<typeof TestHelper.getUserMock>> = {}) => {
            const bots: Record<string, Bot> = {};
            const users: Record<string, ReturnType<typeof TestHelper.getUserMock>> = {};
            for (const bot of botList) {
                bots[bot.user_id] = bot;
                users[bot.user_id] = TestHelper.getUserMock({id: bot.user_id});
            }
            return (
                <Bots
                    bots={bots}
                    team={team}
                    accessTokens={{}}
                    owners={owners}
                    users={users}
                    actions={{...actions, loadBots: jest.fn(async (page = 0, perPage = 200) => ({data: botList.slice(page * perPage, (page + 1) * perPage)})), ...overrides}}
                    appsEnabled={false}
                    appsBotIDs={[]}
                    maxLifetimeDays={0}
                />
            );
        };

        const rowCount = (container: HTMLElement) => container.querySelectorAll('.backstage-list__item').length;
        const rowText = (bot: Bot) => `${bot.display_name} (@${bot.username})`;
        const nextButton = () => screen.getByRole('button', {name: 'Next page'});
        const previousButton = () => screen.getByRole('button', {name: 'Previous page'});

        it('shows 50 bots per page and moves between pages with the footer buttons', async () => {
            const {container} = renderWithContext(pagingElement(allBots));

            expect(await screen.findByText('1 - 50 of 230')).toBeInTheDocument();
            expect(rowCount(container)).toBe(50);
            expect(screen.getByText(rowText(enabledBots[49]))).toBeInTheDocument();
            expect(screen.queryByText(rowText(enabledBots[50]))).not.toBeInTheDocument();
            expect(screen.getByText('230 bot accounts')).toBeInTheDocument();
            expect(screen.getByText('Enabled (207)')).toBeInTheDocument();
            expect(screen.queryByText(/^Disabled/)).not.toBeInTheDocument();
            expect(previousButton()).toBeDisabled();
            expect(nextButton()).toBeEnabled();

            await userEvent.click(nextButton());

            expect(screen.getByText('51 - 100 of 230')).toBeInTheDocument();
            expect(screen.getByText(rowText(enabledBots[50]))).toBeInTheDocument();
            expect(screen.queryByText(rowText(enabledBots[49]))).not.toBeInTheDocument();
            expect(screen.getByText('Enabled (207)')).toBeInTheDocument();
            expect(previousButton()).toBeEnabled();

            await userEvent.click(nextButton());
            await userEvent.click(nextButton());
            await userEvent.click(nextButton());

            expect(screen.getByText('201 - 230 of 230')).toBeInTheDocument();
            expect(rowCount(container)).toBe(30);
            expect(screen.getByText('Enabled (207)')).toBeInTheDocument();
            expect(screen.getByText('Disabled (23)')).toBeInTheDocument();
            expect(screen.getByText(rowText(enabledBots[206]))).toBeInTheDocument();
            expect(screen.getByText(/@bot230/)).toBeInTheDocument();
            expect(nextButton()).toBeDisabled();

            await userEvent.click(previousButton());

            expect(screen.getByText('151 - 200 of 230')).toBeInTheDocument();
            expect(screen.queryByText(/^Disabled/)).not.toBeInTheDocument();
        });

        it('searches bots on every page and starts again at page 1', async () => {
            renderWithContext(pagingElement(allBots));
            await screen.findByText('1 - 50 of 230');
            await userEvent.click(nextButton());
            await userEvent.click(nextButton());
            expect(screen.getByText('101 - 150 of 230')).toBeInTheDocument();

            await userEvent.type(screen.getByRole('searchbox'), 'bot229');

            expect(screen.getByText('1 of 230 bot accounts')).toBeInTheDocument();
            expect(screen.getByText('1 - 1 of 1')).toBeInTheDocument();
            expect(screen.getByText('Bot 229 (@bot229)')).toBeInTheDocument();

            await userEvent.clear(screen.getByRole('searchbox'));
            await userEvent.type(screen.getByRole('searchbox'), 'bot1');

            // bot100 to bot199: 90 enabled and 10 disabled.
            expect(screen.getByText('100 of 230 bot accounts')).toBeInTheDocument();
            expect(screen.getByText('1 - 50 of 100')).toBeInTheDocument();
            expect(screen.getByText('Enabled (90)')).toBeInTheDocument();

            await userEvent.click(nextButton());

            expect(screen.getByText('51 - 100 of 100')).toBeInTheDocument();
            expect(screen.getByText('Enabled (90)')).toBeInTheDocument();
            expect(screen.getByText('Disabled (10)')).toBeInTheDocument();
            expect(nextButton()).toBeDisabled();

            await userEvent.clear(screen.getByRole('searchbox'));

            expect(screen.getByText('1 - 50 of 230')).toBeInTheDocument();
        });

        it('moves back to the last page when the bots on the current page go away', async () => {
            const bots = makeBots(101);

            // The connected actions keep their identity, so re-rendering doesn't load the bots again.
            const loadBots = jest.fn().mockResolvedValue({data: bots});
            const {container, rerender} = renderWithContext(pagingElement(bots, {loadBots}));
            await screen.findByText('1 - 50 of 101');
            await userEvent.click(nextButton());
            await userEvent.click(nextButton());
            expect(screen.getByText('101 - 101 of 101')).toBeInTheDocument();

            rerender(pagingElement(bots.filter((bot) => bot.username !== 'bot100'), {loadBots}));

            expect(screen.getByText('51 - 100 of 100')).toBeInTheDocument();
            expect(rowCount(container)).toBe(50);
            expect(nextButton()).toBeDisabled();

            // The page it fell back to sticks when the list grows again.
            rerender(pagingElement(bots, {loadBots}));

            expect(screen.getByText('51 - 100 of 101')).toBeInTheDocument();
            expect(nextButton()).toBeEnabled();

            await userEvent.click(previousButton());

            expect(screen.getByText('1 - 50 of 101')).toBeInTheDocument();
            expect(previousButton()).toBeDisabled();
        });

        it('loads access tokens only for the bots on the shown page, once per bot', async () => {
            const getUserAccessTokensForUser = jest.fn().mockResolvedValue({data: []});
            const requested = () => getUserAccessTokensForUser.mock.calls.map(([userId]) => userId);
            const pageIds = (start: number) => enabledBots.slice(start, start + 50).map((bot) => bot.user_id);
            renderWithContext(pagingElement(allBots, {getUserAccessTokensForUser}));
            await screen.findByText('1 - 50 of 230');

            expect(requested()).toEqual(pageIds(0));

            await userEvent.click(nextButton());

            expect(requested()).toEqual([...pageIds(0), ...pageIds(50)]);

            await userEvent.click(previousButton());
            expect(screen.getByText('1 - 50 of 230')).toBeInTheDocument();

            expect(requested()).toHaveLength(100);

            await userEvent.click(screen.getByRole('searchbox'));
            await userEvent.paste('bot229');

            expect(screen.getByText('1 - 1 of 1')).toBeInTheDocument();
            expect(requested()).toEqual([...pageIds(0), ...pageIds(50), 'id229']);
        });

        it('requests the tokens again on the next visit when the request failed', async () => {
            let failNextId001Request = true;
            const getUserAccessTokensForUser = jest.fn(async (userId: string) => {
                if (userId === 'id001' && failNextId001Request) {
                    failNextId001Request = false;
                    return {error: new Error('network')};
                }
                return {data: []};
            });
            const requestCount = (userId: string) => getUserAccessTokensForUser.mock.calls.filter(([id]) => id === userId).length;
            renderWithContext(pagingElement(allBots, {getUserAccessTokensForUser}));
            await screen.findByText('1 - 50 of 230');
            await waitFor(() => expect(requestCount('id001')).toBe(1));

            await userEvent.click(nextButton());
            await userEvent.click(previousButton());

            await waitFor(() => expect(requestCount('id001')).toBe(2));
            expect(requestCount('id002')).toBe(1);
        });

        it('does not walk the page again when the list re-renders without changing', async () => {
            // A failed request is retried the next time the page is walked, so a retry shows a walk.
            const getUserAccessTokensForUser = jest.fn(async (userId: string) => (userId === 'id001' ? {error: new Error('network')} : {data: []}));
            const requestCount = (userId: string) => getUserAccessTokensForUser.mock.calls.filter(([id]) => id === userId).length;
            const element = pagingElement(allBots, {getUserAccessTokensForUser});
            const {rerender} = renderWithContext(element);
            await screen.findByText('1 - 50 of 230');
            await waitFor(() => expect(requestCount('id001')).toBe(1));

            rerender(React.cloneElement(element, {accessTokens: {id002: {}}}));
            await act(async () => {});

            expect(requestCount('id001')).toBe(1);
        });

        it('keeps a token created while paging away and shows it when the page comes back', async () => {
            let resolveToken: (value: {data: ReturnType<typeof TestHelper.getUserAccessTokenMock>}) => void = () => {};
            const createUserAccessToken = jest.fn(() => new Promise((resolve) => {
                resolveToken = resolve;
            }));
            renderWithContext(pagingElement(allBots, {createUserAccessToken}, {id001: TestHelper.getUserMock({id: 'owner1', username: 'owner1'})}));
            await screen.findByText('1 - 50 of 230');

            await userEvent.click(screen.getAllByText('Create New Token')[0]);
            await userEvent.type(screen.getByLabelText('Token Description:'), 'deploy token');
            await userEvent.click(screen.getByText('Save'));
            await waitFor(() => expect(createUserAccessToken).toHaveBeenCalledWith('id001', 'deploy token', undefined));

            await userEvent.click(nextButton());
            expect(screen.getByText('51 - 100 of 230')).toBeInTheDocument();

            resolveToken({data: TestHelper.getUserAccessTokenMock({id: 't1', user_id: 'id001', description: 'deploy token', token: 'new-secret'})});
            await userEvent.click(previousButton());

            expect(await screen.findByText(/new-secret/)).toBeVisible();
            expect(screen.getByText(/Token ID:\s*t1/)).toBeVisible();
        });

        describe('deleting the shown token while paging', () => {
            const owners = {id001: TestHelper.getUserMock({id: 'owner1', username: 'owner1'})};
            const token = (id: string, secret: string) => TestHelper.getUserAccessTokenMock({id, user_id: 'id001', description: id, token: secret});

            // A delete of t1 that is still running while the user pages away and back.
            const startSlowDeleteOfShownToken = async (createUserAccessToken: jest.Mock) => {
                let resolveRevoke: (value: {data: boolean}) => void = () => {};
                const revokeUserAccessToken = jest.fn(() => new Promise((resolve) => {
                    resolveRevoke = resolve;
                }));
                const element = pagingElement(allBots, {createUserAccessToken, revokeUserAccessToken}, owners);
                renderWithContext(React.cloneElement(element, {accessTokens: {id001: {t1: token('t1', '')}}}));
                await screen.findByText('1 - 50 of 230');

                await userEvent.click(screen.getAllByText('Create New Token')[0]);
                await userEvent.type(screen.getByLabelText('Token Description:'), 't1');
                await userEvent.click(screen.getByText('Save'));
                expect(await screen.findByText(/first-secret/)).toBeVisible();

                await userEvent.click(document.getElementById('t1_delete')!);
                await userEvent.click(await screen.findByRole('button', {name: 'Delete'}));
                expect(revokeUserAccessToken).toHaveBeenCalledWith('t1');
                await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

                await userEvent.click(nextButton());
                await userEvent.click(previousButton());
                expect(screen.getByText(/first-secret/)).toBeVisible();

                return (value: {data: boolean}) => act(async () => resolveRevoke(value));
            };

            it('hides the deleted token in the row shown when the delete finishes', async () => {
                const createUserAccessToken = jest.fn().mockResolvedValueOnce({data: token('t1', 'first-secret')});
                const finishRevoke = await startSlowDeleteOfShownToken(createUserAccessToken);

                await finishRevoke({data: true});

                expect(screen.queryByText(/first-secret/)).not.toBeInTheDocument();
            });

            it('keeps a newer token created before the delete finishes', async () => {
                const createUserAccessToken = jest.fn().
                    mockResolvedValueOnce({data: token('t1', 'first-secret')}).
                    mockResolvedValueOnce({data: token('t2', 'second-secret')});
                const finishRevoke = await startSlowDeleteOfShownToken(createUserAccessToken);

                await userEvent.click(screen.getAllByText('Create New Token')[0]);
                await userEvent.type(screen.getByLabelText('Token Description:'), 't2');
                await userEvent.click(screen.getByText('Save'));
                expect(await screen.findByText(/second-secret/)).toBeVisible();

                await finishRevoke({data: true});

                expect(screen.getByText(/second-secret/)).toBeVisible();
                await userEvent.click(nextButton());
                await userEvent.click(previousButton());
                expect(screen.getByText(/second-secret/)).toBeVisible();
            });
        });

        it('waits for the batched profile request before showing the list', async () => {
            const bot = TestHelper.getBotMock({user_id: 'botuser', owner_id: 'owner', username: 'bot1', display_name: 'Bot 1', delete_at: 0});
            let resolveProfiles: (value: {data: string[]}) => void = () => {};
            const getProfilesByIds = jest.fn(() => new Promise((resolve) => {
                resolveProfiles = resolve;
            }));
            renderWithContext(pagingElement([bot], {getProfilesByIds}));

            await waitFor(() => expect(getProfilesByIds).toHaveBeenCalledWith(['owner', 'botuser']));
            expect(screen.queryByText('Bot 1 (@bot1)')).not.toBeInTheDocument();

            resolveProfiles({data: []});

            expect(await screen.findByText('Bot 1 (@bot1)')).toBeInTheDocument();
            expect(getProfilesByIds).toHaveBeenCalledTimes(1);
        });
    });

    describe('counts on the connected page', () => {
        afterEach(() => {
            jest.restoreAllMocks();
        });

        it('counts every page of bots, leaves out mattermost-advisor, batches profile requests, and updates when a bot is disabled', async () => {
            const owner = TestHelper.getUserMock({id: 'owner', username: 'owner'});
            const profiles: Record<string, ReturnType<typeof TestHelper.getUserMock>> = {[owner.id]: owner};
            const serverBots: Bot[] = [];
            for (let i = 1; i <= 201; i++) {
                const id = `bot${String(i).padStart(3, '0')}`;
                serverBots.push(TestHelper.getBotMock({user_id: id, owner_id: owner.id, username: id, display_name: `Bot ${i}`, delete_at: i === 150 ? 1000 : 0}));
                profiles[id] = TestHelper.getUserMock({id, username: id, is_bot: true});
            }
            const advisor = TestHelper.getBotMock({user_id: 'advisor', owner_id: owner.id, username: 'mattermost-advisor', display_name: 'Advisor', delete_at: 0});
            serverBots.push(advisor);
            profiles[advisor.user_id] = TestHelper.getUserMock({id: advisor.user_id, username: 'mattermost-advisor', is_bot: true});

            jest.spyOn(Client4, 'getBotsIncludeDeleted').mockImplementation(async (page = 0, perPage = 200) => serverBots.slice(page * perPage, (page + 1) * perPage));
            jest.spyOn(Client4, 'getUser').mockImplementation(async (userId: string) => profiles[userId]);
            jest.spyOn(Client4, 'getProfilesByIds').mockImplementation(async (userIds: string[]) => userIds.map((id) => profiles[id]));
            jest.spyOn(Client4, 'getUserAccessTokensForUser').mockResolvedValue([]);
            jest.spyOn(Client4, 'getStatusesByIds').mockResolvedValue([]);
            jest.spyOn(Client4, 'disableBot').mockImplementation(async (userId: string) => ({...serverBots.find((bot) => bot.user_id === userId)!, delete_at: 2000}));

            renderWithContext(<ConnectedBots team={team}/>);

            expect(await screen.findByText('201 bot accounts', {}, {timeout: 5000})).toBeInTheDocument();
            expect(Client4.getBotsIncludeDeleted).toHaveBeenCalledWith(1, 200);
            expect(screen.getByText('Enabled (200)')).toBeInTheDocument();
            expect(screen.queryByText(/^Disabled/)).not.toBeInTheDocument();
            expect(screen.queryByText(/@mattermost-advisor/)).not.toBeInTheDocument();
            expect(screen.getByText('1 - 50 of 201')).toBeInTheDocument();

            // The owner, 201 bots and the advisor are 203 profiles, fetched in batches of at most 100.
            expect(Client4.getUser).not.toHaveBeenCalled();
            expect(Client4.getProfilesByIds).toHaveBeenCalledTimes(3);
            const requestedProfileIds = (Client4.getProfilesByIds as jest.Mock).mock.calls.flatMap(([ids]) => ids);
            expect(new Set(requestedProfileIds)).toEqual(new Set(Object.keys(profiles)));

            // The page shows no statuses, and a plugin owner ID would make the status request fail.
            expect(Client4.getStatusesByIds).not.toHaveBeenCalled();

            const tokenUserIds = () => (Client4.getUserAccessTokensForUser as jest.Mock).mock.calls.map(([userId]) => userId);
            await waitFor(() => expect(tokenUserIds()).toHaveLength(50));
            expect(tokenUserIds()).toEqual(serverBots.slice(0, 50).map((bot) => bot.user_id));

            const row = screen.getByText(/Bot 7 \(@bot007\)/).closest('.backstage-list__item') as HTMLElement;
            await userEvent.click(within(row).getByRole('button', {name: 'Disable'}));

            expect(await screen.findByText('Enabled (199)')).toBeInTheDocument();
            expect(screen.getByText('201 bot accounts')).toBeInTheDocument();
            expect(screen.getByText('1 - 50 of 201')).toBeInTheDocument();

            // bot007 left page 1 for the disabled section, so bot051 moved onto it and needs its tokens.
            expect(screen.queryByText(/@bot007/)).not.toBeInTheDocument();
            expect(screen.getByText(/Bot 51 \(@bot051\)/)).toBeInTheDocument();
            await waitFor(() => expect(tokenUserIds()).toHaveLength(51));
            expect(tokenUserIds()[50]).toBe('bot051');

            for (let i = 0; i < 4; i++) {
                // eslint-disable-next-line no-await-in-loop
                await userEvent.click(screen.getByRole('button', {name: 'Next page'}));
            }

            // Only bot150 is left for the last page; bot007 sorts before it, onto page 4.
            expect(screen.getByText('201 - 201 of 201')).toBeInTheDocument();
            expect(screen.getByText('Disabled (2)')).toBeInTheDocument();
            expect(screen.queryByText(/^Enabled/)).not.toBeInTheDocument();
            expect(screen.getByText(/Bot 150 \(@bot150\)/)).toBeInTheDocument();
        });
    });

    describe('create warnings', () => {
        const LIST_PATH = `/${team.name}/integrations/bots`;
        const withWarnings = (warnings: BotCreateWarnings) =>
            `${BOT_CREATE_WARNINGS_PARAM}=${encodeURIComponent(serializeBotCreateWarnings(warnings) ?? '')}`;
        const listLocation = (warnings?: BotCreateWarnings, extraSearch = '') => ({
            pathname: LIST_PATH,
            search: warnings ? `?${extraSearch}${extraSearch ? '&' : ''}${withWarnings(warnings)}` : '',
        });
        const replace = getHistory().replace as jest.Mock;
        const listElement = (location?: {pathname: string; search: string}, loadBots = jest.fn().mockResolvedValue({data: []})) => (
            <Bots
                bots={{}}
                team={team}
                accessTokens={{}}
                owners={{}}
                users={{}}
                actions={{...actions, loadBots}}
                appsEnabled={false}
                appsBotIDs={[]}
                maxLifetimeDays={0}
                location={location}
            />
        );
        const renderList = (location?: {pathname: string; search: string}, loadBots?: jest.Mock) => renderWithContext(listElement(location, loadBots));
        const waitForLoaded = () => waitFor(() => expect(screen.getByText('No bot accounts found')).toBeInTheDocument());

        it('shows no banner without location', async () => {
            renderList();
            await waitForLoaded();

            expect(screen.queryByTestId('botCreateWarnings')).toBeNull();
            expect(replace).not.toHaveBeenCalled();
        });

        it('shows no banner when the query has no warnings', async () => {
            const {unmount} = renderList(listLocation());
            await waitForLoaded();
            expect(screen.queryByTestId('botCreateWarnings')).toBeNull();
            unmount();

            renderList({pathname: LIST_PATH, search: '?foo=1'});
            await waitForLoaded();
            expect(screen.queryByTestId('botCreateWarnings')).toBeNull();
            expect(replace).not.toHaveBeenCalled();
        });

        it('shows the warnings from the query in the banner', async () => {
            renderList(listLocation({tokenFailed: true, attributesFailed: true}));
            await waitForLoaded();

            const banner = screen.getByTestId('botCreateWarnings');
            expect(within(banner).getByText(TITLE)).toBeInTheDocument();
            expect(within(banner).getByText(TOKEN)).toBeInTheDocument();
            expect(within(banner).getByText(ATTRS)).toBeInTheDocument();
        });

        it('removes bot_warnings from the URL and keeps the banner', async () => {
            renderList(listLocation({tokenFailed: true}));
            await waitForLoaded();

            expect(replace).toHaveBeenCalledTimes(1);
            expect(replace).toHaveBeenCalledWith(LIST_PATH);
            expect(screen.getByTestId('botCreateWarnings')).toBeInTheDocument();
        });

        it('keeps other query params when removing bot_warnings', async () => {
            renderList(listLocation({tokenFailed: true}, 'foo=1'));
            await waitForLoaded();

            expect(replace).toHaveBeenCalledTimes(1);
            expect(replace).toHaveBeenCalledWith(`${LIST_PATH}?foo=1`);
        });

        it('dismissing hides the banner', async () => {
            renderList(listLocation({tokenFailed: true}));
            await waitForLoaded();

            const banner = screen.getByTestId('botCreateWarnings');
            await userEvent.click(within(banner).getByRole('button', {name: 'Close'}));

            expect(screen.queryByTestId('botCreateWarnings')).toBeNull();
        });

        it('shows the warning once: it survives the cleanup rerender but not a fresh mount', async () => {
            const {rerender, unmount} = renderList(listLocation({tokenFailed: true}, 'foo=1'));
            await waitForLoaded();
            const cleanedSearch = String(replace.mock.calls[0][0]).slice(LIST_PATH.length);
            expect(cleanedSearch).toBe('?foo=1');

            rerender(listElement({pathname: LIST_PATH, search: cleanedSearch}));
            expect(within(screen.getByTestId('botCreateWarnings')).getByText(TOKEN)).toBeInTheDocument();
            expect(replace).toHaveBeenCalledTimes(1);
            unmount();

            renderList({pathname: LIST_PATH, search: cleanedSearch});
            await waitForLoaded();
            expect(screen.queryByTestId('botCreateWarnings')).toBeNull();
            expect(replace).toHaveBeenCalledTimes(1);
        });

        it('strips an unrecognized bot_warnings value without showing a banner', async () => {
            renderList({pathname: LIST_PATH, search: `?foo=1&${BOT_CREATE_WARNINGS_PARAM}=foo`});
            await waitForLoaded();

            expect(screen.queryByTestId('botCreateWarnings')).toBeNull();
            expect(replace).toHaveBeenCalledTimes(1);
            expect(replace).toHaveBeenCalledWith(`${LIST_PATH}?foo=1`);
        });

        it('shows the warning above the load error', async () => {
            renderList(listLocation({tokenFailed: true}), jest.fn().mockResolvedValue({error: {message: 'x'}}));

            const loadError = await screen.findByText('Bot accounts could not be loaded. Refresh the page to try again.');
            const banner = screen.getByTestId('botCreateWarnings');
            expect(banner.compareDocumentPosition(loadError) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
        });
    });
});
