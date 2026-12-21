// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {createMemoryHistory} from 'history';
import React from 'react';

import type {HealthFinding} from '@mattermost/types/health';

import {renderWithContext, screen, userEvent, within} from 'tests/react_testing_utils';
import {getHistory} from 'utils/browser_history';

import FindingRow from './finding_row';

const now = Date.now();
const consolePath = '/admin_console/environment/push_notification_server';
const docsURL = 'https://mattermost.com/pl/configure-push-notifications';

function makeFinding(overrides: Partial<HealthFinding> = {}): HealthFinding {
    return {
        fingerprint: 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
        code: 'push_bad_scheme',
        subject: 'EmailSettings.PushNotificationServer',
        scope: '',
        severity: 'critical',
        state: 'firing',
        area: 'notifications',
        surface: 'product',
        title: 'Push notification server is not HTTPS',
        remediation: 'Set Push Notification Server to an https:// URL.',
        message: 'The push server uses http://.',
        message_id: 'health.rule.push_bad_scheme.message.http',
        details: {url: 'http://push.example.com'},
        first_seen_at: now - 60000,
        last_seen_at: now,
        state_since: now - 60000,
        ...overrides,
    };
}

function header() {
    return within(screen.getByRole('button', {name: /Push notification server is not HTTPS/}));
}

function renderRow(finding: HealthFinding, {expanded = false, hideArea = false, hideSeverity = false, onToggle = jest.fn(), state = {}} = {}) {
    const onMute = jest.fn();
    const onUnmute = jest.fn();
    const history = createMemoryHistory();
    jest.spyOn(history, 'push');
    renderWithContext(
        <ul>
            <FindingRow
                finding={finding}
                now={now}
                expanded={expanded}
                onToggle={onToggle}
                onMute={onMute}
                onUnmute={onUnmute}
                hideArea={hideArea}
                hideSeverity={hideSeverity}
            />
        </ul>,
        state,
        {history},
    );
    return {history, onToggle, onMute, onUnmute};
}

describe('components/admin_console/health_dashboard/finding_row', () => {
    test('a firing finding shows its title, message, severity, area and how long it has been open', () => {
        renderRow(makeFinding());

        expect(screen.getByText('Push notification server is not HTTPS')).toBeInTheDocument();
        expect(screen.getByText('The push server uses http://.')).toBeInTheDocument();
        expect(screen.getByTestId('healthFindingBadge')).toHaveTextContent(/^Critical$/);
        expect(screen.getByTestId('healthFindingArea')).toHaveTextContent('Notifications');
        expect(header().getByText('Open for 1 minute')).toBeInTheDocument();
    });

    test('hideArea omits the area tag', () => {
        renderRow(makeFinding(), {hideArea: true});

        expect(screen.queryByTestId('healthFindingArea')).not.toBeInTheDocument();
    });

    test('hideSeverity omits the badge of a firing finding, whose section names its severity', () => {
        renderRow(makeFinding({severity: 'warning'}), {hideSeverity: true, expanded: true});

        expect(screen.queryByTestId('healthFindingBadge')).not.toBeInTheDocument();
        expect(screen.queryByText('Warning')).not.toBeInTheDocument();
    });

    test.each([
        ['unknown' as const],
        ['resolved' as const],
    ])('hideSeverity omits the badge of a %s finding but keeps the severity in the detail', (state) => {
        renderRow(makeFinding({state, severity: 'warning'}), {hideSeverity: true, expanded: true});

        expect(screen.queryByTestId('healthFindingBadge')).not.toBeInTheDocument();
        expect(header().queryByText('Warning')).not.toBeInTheDocument();
        const detail = screen.getByRole('button', {name: /Push notification server is not HTTPS/}).getAttribute('aria-controls')!;
        expect(within(document.getElementById(detail)!).getByText('Warning')).toBeVisible();
    });

    test('an unknown finding shows its message as the cause and how long it has been unable to run', () => {
        renderRow(makeFinding({state: 'unknown', message: 'Config section unavailable.', state_since: now - (125 * 60000)}));

        expect(screen.getByText('Config section unavailable.')).toBeInTheDocument();
        expect(screen.getByTestId('healthFindingBadge')).toHaveTextContent(/^Couldn't run$/);
        expect(header().getByText("Couldn't run for 2 hours")).toBeInTheDocument();
    });

    test('an unknown finding without a message falls back to a generic cause', () => {
        renderRow(makeFinding({state: 'unknown', message: ''}));

        expect(screen.getByText("This check couldn't run, and the server didn't say why.")).toBeInTheDocument();
        expect(screen.getByText('Push notification server is not HTTPS')).toBeInTheDocument();
    });

    test('a resolved finding says when it resolved', () => {
        renderRow(makeFinding({state: 'resolved', state_since: now - (2 * 60 * 60000)}));

        expect(screen.getByTestId('healthFindingBadge')).toHaveTextContent(/^Resolved$/);
        expect(screen.getByRole('button', {name: /Resolved 2 hours ago/})).toBeInTheDocument();
    });

    test('a finding resolved because its node left says so instead of claiming it was fixed', () => {
        renderRow(makeFinding({
            scope: 'node-3',
            state: 'resolved',
            state_since: now - (2 * 60 * 60000),
            last_seen_at: now - (3 * 60 * 60000),
            message: 'PushNotificationServer http://push.example.com uses http://.',
            details: {url: 'http://push.example.com'},
            resolved_reason: 'node_left',
        }), {expanded: true, hideSeverity: true});

        const row = screen.getByTestId('healthFinding-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa');
        expect(row).toHaveClass('HealthFinding--nodeLeft');

        // Shown even where hideSeverity drops the badge of other states.
        expect(screen.getByTestId('healthFindingBadge')).toHaveTextContent(/^Server no longer present$/);
        expect(screen.getByText('PushNotificationServer http://push.example.com uses http://.')).toBeInTheDocument();
        expect(expandedDetail()).toHaveTextContent(/The check no longer runs here, so this does not mean the problem was fixed\./);

        const toggle = screen.getByRole('button', {name: /Push notification server is not HTTPS on node-3/});
        expect(toggle).toHaveAccessibleName(/Last seen 3 hours ago/);
        expect(toggle).not.toHaveAccessibleName(/Resolved/);

        expect(detailTerms(expandedDetail())).toEqual(['Severity', 'Last seen', 'Node', 'url']);
    });

    test('a resolved finding with no resolved reason is not shown as a node that left', () => {
        renderRow(makeFinding({state: 'resolved', scope: 'node-3', state_since: now - (2 * 60 * 60000)}), {expanded: true});

        expect(screen.getByTestId('healthFinding-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')).not.toHaveClass('HealthFinding--nodeLeft');
        expect(screen.getByTestId('healthFindingBadge')).toHaveTextContent(/^Resolved$/);
        expect(screen.getByRole('button', {name: /Resolved 2 hours ago/})).toBeInTheDocument();
        expect(expandedDetail()).not.toHaveTextContent(/does not mean the problem was fixed/);
    });

    test('a node-scoped finding names its node', () => {
        renderRow(makeFinding({scope: 'node-3'}));

        expect(screen.getByText('Push notification server is not HTTPS on node-3')).toBeInTheDocument();
    });

    test('the expand control is a button that reports its state and asks the page to toggle', async () => {
        const {onToggle} = renderRow(makeFinding());

        const toggle = screen.getByRole('button', {name: /Push notification server is not HTTPS/});
        expect(toggle).toHaveAttribute('aria-expanded', 'false');
        const detail = document.getElementById(toggle.getAttribute('aria-controls')!);
        expect(detail).not.toBeVisible();

        await userEvent.click(toggle);
        toggle.focus();
        await userEvent.keyboard('{Enter}');

        expect(onToggle).toHaveBeenCalledTimes(2);
        expect(onToggle).toHaveBeenCalledWith('aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa');
    });

    test('the chevron after the Mute button also toggles the row, without adding a second control for keyboards or screen readers', async () => {
        const {onToggle, onMute} = renderRow(makeFinding());

        const row = screen.getByTestId('healthFinding-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa');
        const chevron = row.querySelector<HTMLButtonElement>('.HealthFinding__chevron')!;
        const mute = screen.getByRole('button', {name: 'Mute'});
        expect(mute.compareDocumentPosition(chevron) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
        expect(chevron).toHaveAttribute('tabindex', '-1');
        expect(chevron).toHaveAttribute('aria-hidden', 'true');

        await userEvent.click(chevron);

        expect(onToggle).toHaveBeenCalledWith('aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa');
        expect(onMute).not.toHaveBeenCalled();
        expect(screen.getAllByRole('button')).toEqual([screen.getByRole('button', {name: /Push notification server is not HTTPS/}), mute]);
    });

    function expandedDetail() {
        const toggle = screen.getByRole('button', {name: /Push notification server is not HTTPS/});
        expect(toggle).toHaveAttribute('aria-expanded', 'true');
        const detail = document.getElementById(toggle.getAttribute('aria-controls')!)!;
        expect(detail).toBeVisible();
        return detail;
    }

    function detailTerms(detail: HTMLElement) {
        return Array.from(detail.querySelectorAll('dt')).map((term) => term.textContent);
    }

    test('the expanded detail shows the remediation, when the finding opened, its node and details, without repeating the severity or state', () => {
        renderRow(makeFinding({scope: 'node-3'}), {expanded: true});

        const detail = expandedDetail();
        expect(within(detail).getByRole('heading', {name: 'How to fix it'})).toBeInTheDocument();
        expect(within(detail).getByText('Set Push Notification Server to an https:// URL.')).toBeInTheDocument();
        expect(within(detail).getByRole('heading', {name: 'Details'})).toBeInTheDocument();
        expect(detailTerms(detail)).toEqual(['Open since', 'Node', 'url']);
        expect(within(detail).queryByText('Critical')).not.toBeInTheDocument();
        expect(within(detail).getByText('node-3')).toBeInTheDocument();
        expect(within(detail).getByText('http://push.example.com')).toBeInTheDocument();
        expect(within(detail).queryByText('Open for 1 minute')).not.toBeInTheDocument();
    });

    test('a firing finding first seen in an earlier state shows the date and time it was first detected', () => {
        const firstSeenAt = Date.parse('2026-11-04T12:00:00Z');
        renderRow(makeFinding({details: {}, first_seen_at: firstSeenAt, state_since: now - 60000}), {expanded: true});

        const detail = expandedDetail();
        expect(detailTerms(detail)).toEqual(['First detected', 'Open since']);
        expect(within(detail).getByText('First detected').nextElementSibling).toHaveTextContent(/^Wednesday, November 4, 2026 at 12:00:00 PM UTC$/);
    });

    test('a node-scoped finding shows its node, even without other details', () => {
        renderRow(makeFinding({details: {}, scope: 'node-3'}), {expanded: true});

        const detail = expandedDetail();
        expect(detailTerms(detail)).toEqual(['Open since', 'Node']);
        expect(within(detail).getByText('Node').nextElementSibling).toHaveTextContent('node-3');
    });

    test.each([
        ['resolved' as const, 'Resolved'],
        ['unknown' as const, "Couldn't run since"],
    ])('a %s finding shows its severity and when it entered its state, but not when it was first detected', (state, since) => {
        renderRow(makeFinding({state, first_seen_at: now - (3 * 24 * 60 * 60000), state_since: now - 60000}), {expanded: true});

        const detail = expandedDetail();
        expect(detailTerms(detail)).toEqual(['Severity', since, 'url']);
        expect(within(detail).getByText('Severity').nextElementSibling).toHaveTextContent('Critical');
    });

    describe('exact times', () => {
        const at = (iso: string) => Date.parse(iso);
        const muter = {state: {entities: {users: {profiles: {user1: {id: 'user1', username: 'alice', first_name: '', last_name: '', nickname: ''}}}}}};

        beforeEach(() => {
            jest.useFakeTimers();
            jest.setSystemTime(at('2026-05-03T12:00:00Z'));
        });

        afterEach(() => {
            jest.useRealTimers();
        });

        function detailValue(term: string) {
            return within(expandedDetail()).getByText(term, {selector: 'dt'}).nextElementSibling;
        }

        test.each([
            ['firing', {state: 'firing' as const}, 'Open since', 'Sunday, May 3, 2026 at 9:15:30 AM UTC'],
            ['unknown', {state: 'unknown' as const}, "Couldn't run since", 'Sunday, May 3, 2026 at 9:15:30 AM UTC'],
            ['resolved', {state: 'resolved' as const}, 'Resolved', 'Sunday, May 3, 2026 at 9:15:30 AM UTC'],
            ['node-left', {state: 'resolved' as const, resolved_reason: 'node_left' as const, last_seen_at: at('2026-05-02T23:59:59Z')}, 'Last seen', 'Saturday, May 2, 2026 at 11:59:59 PM UTC'],
        ])('an expanded %s finding lists the exact time behind its row, even without other details', (_, overrides, term, expected) => {
            renderRow(makeFinding({details: {}, first_seen_at: at('2026-05-03T09:15:30Z'), state_since: at('2026-05-03T09:15:30Z'), ...overrides}), {expanded: true});

            expect(detailValue(term)).toHaveTextContent(new RegExp(`^${expected}$`));
        });

        test('an expanded muted finding also lists when it was muted', () => {
            renderRow(makeFinding({muted_at: at('2026-05-03T08:59:00Z'), muted_by: 'user1'}), {expanded: true, ...muter});

            expect(detailTerms(expandedDetail())).toEqual(['Open since', 'Muted', 'url']);
            expect(detailValue('Muted')).toHaveTextContent(/^Sunday, May 3, 2026 at 8:59:00 AM UTC$/);
        });

        const mutedFinding = () => makeFinding({state_since: at('2026-05-03T09:15:30Z'), muted_at: at('2026-05-03T08:59:00Z'), muted_by: 'user1'});

        test('hovering the duration shows when the finding opened', async () => {
            const user = userEvent.setup({advanceTimers: jest.advanceTimersByTime});
            renderRow(mutedFinding(), muter);

            await user.hover(header().getByText(/^Open for /));

            expect(await screen.findByRole('tooltip')).toHaveTextContent(/^Open since Sunday, May 3, 2026 at 9:15:30 AM UTC$/);
        });

        test('hovering the muted time shows when the finding was muted', async () => {
            const user = userEvent.setup({advanceTimers: jest.advanceTimersByTime});
            renderRow(mutedFinding(), muter);

            await user.hover(screen.getByTestId('healthFindingMutedBy').querySelector('time')!);

            expect(await screen.findByRole('tooltip')).toHaveTextContent(/^Sunday, May 3, 2026 at 8:59:00 AM UTC$/);
        });

        test('the times on a row are not tab stops, as its expanded detail lists them', async () => {
            const user = userEvent.setup({advanceTimers: jest.advanceTimersByTime});
            renderRow(mutedFinding(), muter);

            await user.tab();
            expect(screen.getByRole('button', {name: /Push notification server is not HTTPS/})).toHaveFocus();
            await user.tab();
            expect(screen.getByRole('button', {name: 'Unmute'})).toHaveFocus();
            await user.tab();
            expect(document.body).toHaveFocus();
            expect(screen.queryByRole('tooltip')).not.toBeInTheDocument();
        });
    });

    describe('finding text', () => {
        test('the message shows code spans as code, but not URLs as links, as it sits inside the row toggle', () => {
            renderRow(makeFinding({message: 'Set `EmailSettings.PushNotificationServer` to https://push.example.com.'}));

            const message = header().getByText(/to https:\/\/push\.example\.com\.$/);
            expect(message.querySelector('code')).toHaveTextContent(/^EmailSettings\.PushNotificationServer$/);
            expect(message).toHaveTextContent(/^Set EmailSettings\.PushNotificationServer to https:\/\/push\.example\.com\.$/);
            expect(screen.queryByRole('link')).not.toBeInTheDocument();
        });

        test('the remediation shows code spans as code and URLs as links that open in a new tab', () => {
            const url = 'https://docs.example.com/push-proxy';
            renderRow(makeFinding({remediation: `Run \`mmctl config set ClusterSettings.Enable false\`, then see ${url}.`}), {expanded: true});

            const remediation = screen.getByRole('heading', {name: 'How to fix it'}).nextElementSibling as HTMLElement;
            expect(remediation).toHaveTextContent(`Run mmctl config set ClusterSettings.Enable false, then see ${url}.`);
            expect(remediation.querySelector('code')).toHaveTextContent(/^mmctl config set ClusterSettings\.Enable false$/);
            const link = within(remediation).getByRole('link', {name: url});
            expect(link).toHaveAttribute('href', url);
            expect(link).toHaveAttribute('target', '_blank');
            expect(link).toHaveAttribute('rel', 'noopener noreferrer');
        });

        test('the title stays plain text even with backticks', () => {
            renderRow(makeFinding({title: 'Push notification server is not `HTTPS`'}));

            const title = within(screen.getByRole('button', {name: /is not `HTTPS`/})).getByText('Push notification server is not `HTTPS`');
            expect(title.querySelector('code')).not.toBeInTheDocument();
        });
    });

    describe('resolve here', () => {
        test('is omitted when the finding has neither a console path nor a docs URL', () => {
            renderRow(makeFinding(), {expanded: true});

            expect(screen.queryByRole('heading', {name: 'Resolve here'})).not.toBeInTheDocument();
            expect(screen.queryByRole('link')).not.toBeInTheDocument();
        });

        test('shows only the setting card when only the console path is set', () => {
            renderRow(makeFinding({console_path: consolePath}), {expanded: true});

            expect(screen.getByRole('heading', {name: 'Resolve here'})).toBeInTheDocument();
            expect(screen.getByRole('link', {name: 'Open this setting in the System Console'})).toBeInTheDocument();
            expect(screen.queryByRole('link', {name: 'Read the documentation'})).not.toBeInTheDocument();
        });

        test('shows only the documentation card when only the docs URL is set', () => {
            renderRow(makeFinding({docs_url: docsURL}), {expanded: true});

            expect(screen.getByRole('link', {name: 'Read the documentation'})).toBeInTheDocument();
            expect(screen.queryByRole('link', {name: 'Open this setting in the System Console'})).not.toBeInTheDocument();
        });

        test('the setting card navigates within the app', async () => {
            const {history} = renderRow(makeFinding({console_path: consolePath}), {expanded: true});

            await userEvent.click(screen.getByRole('link', {name: 'Open this setting in the System Console'}));

            expect(history.push).toHaveBeenCalledWith(consolePath);
            expect(history.location.pathname).toBe(consolePath);
        });

        test('the documentation card opens externally in a new tab', () => {
            renderRow(makeFinding({docs_url: docsURL}), {expanded: true});

            const link = screen.getByRole('link', {name: 'Read the documentation'});
            expect(link).toHaveAttribute('href', expect.stringContaining(docsURL));
            expect(link).toHaveAttribute('target', '_blank');
            expect(link).toHaveAttribute('rel', 'noopener noreferrer');
        });
    });

    describe('go to setting', () => {
        test('is offered for a firing finding with a console path and navigates within the app', async () => {
            renderRow(makeFinding({console_path: consolePath}), {expanded: true});

            await userEvent.click(screen.getByRole('button', {name: 'Go to setting'}));

            expect(getHistory().push).toHaveBeenCalledWith(consolePath);
        });

        test('is not offered without a console path', () => {
            renderRow(makeFinding({docs_url: docsURL}), {expanded: true});

            expect(screen.queryByRole('button', {name: 'Go to setting'})).not.toBeInTheDocument();
        });
    });

    describe('mute', () => {
        test.each([
            ['firing' as const],
            ['unknown' as const],
        ])('a %s finding offers Mute next to the row, without expanding it', async (state) => {
            const {onMute, onToggle} = renderRow(makeFinding({state}));

            await userEvent.click(screen.getByRole('button', {name: 'Mute'}));

            expect(onMute).toHaveBeenCalledWith('aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa');
            expect(onToggle).not.toHaveBeenCalled();
        });

        test('a resolved finding offers no mute', () => {
            renderRow(makeFinding({state: 'resolved'}));

            expect(screen.queryByRole('button', {name: 'Mute'})).not.toBeInTheDocument();
            expect(screen.queryByRole('button', {name: 'Unmute'})).not.toBeInTheDocument();
        });

        test('a muted finding offers Unmute and says who muted it and when', async () => {
            const {onUnmute} = renderRow(
                makeFinding({muted_at: now - (3 * 60 * 60000), muted_by: 'user1'}),
                {state: {entities: {users: {profiles: {user1: {id: 'user1', username: 'alice', first_name: '', last_name: '', nickname: ''}}}}}},
            );

            expect(screen.getByTestId('healthFindingMutedBy')).toHaveTextContent('Muted by @alice 3 hours ago');
            expect(screen.queryByRole('button', {name: 'Mute'})).not.toBeInTheDocument();

            await userEvent.click(screen.getByRole('button', {name: 'Unmute'}));

            expect(onUnmute).toHaveBeenCalledWith('aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa');
        });

        test('a finding muted moments ago says just now', () => {
            renderRow(
                makeFinding({muted_at: Date.now(), muted_by: 'user1'}),
                {state: {entities: {users: {profiles: {user1: {id: 'user1', username: 'alice', first_name: '', last_name: '', nickname: ''}}}}}},
            );

            expect(screen.getByTestId('healthFindingMutedBy')).toHaveTextContent('Muted by @alice just now');
        });

        test('the muter is shown by full name, with their avatar, when names are displayed that way', () => {
            renderRow(
                makeFinding({muted_at: now - (3 * 60 * 60000), muted_by: 'user1'}),
                {state: {entities: {
                    general: {config: {TeammateNameDisplay: 'full_name'}},
                    users: {profiles: {user1: {id: 'user1', username: 'alice', first_name: 'Alice', last_name: 'Liddell', nickname: ''}}},
                }}},
            );

            const mutedBy = screen.getByTestId('healthFindingMutedBy');
            expect(mutedBy).toHaveTextContent('Muted by Alice Liddell 3 hours ago');
            expect(mutedBy.querySelector('img')).toHaveAttribute('src', expect.stringContaining('/users/user1/image'));
        });

        test('an unmuted finding shows no muted attribution', () => {
            renderRow(makeFinding());

            expect(screen.queryByTestId('healthFindingMutedBy')).not.toBeInTheDocument();
        });
    });
});
