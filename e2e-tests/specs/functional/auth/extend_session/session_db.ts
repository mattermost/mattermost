// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * session_db.ts - direct DB helpers for the extend-session E2E suite.
 *
 * Session expiry is stored server-side and cannot be moved through the API, so the specs rewrite
 * `Sessions.ExpiresAt` directly to simulate elapsed time, then invalidate the server's session cache
 * so the change takes effect.
 *
 * Connects via testConfig.postgresUrl with a one-shot `pg.Client` and parameterized queries.
 */

import {Client} from 'pg';
import type {Client4} from '@mattermost/client';

import {expect, test, testConfig} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

export type DbSession = {
    id: string;
    userId: string;
    createAt: number;
    expiresAt: number;
    lastActivityAt: number;
};

type SessionRow = {id: string; userid: string; createat: string; expiresat: string; lastactivityat: string};

function toSession(row: SessionRow): DbSession {
    return {
        id: row.id,
        userId: row.userid,
        createAt: parseInt(row.createat, 10),
        expiresAt: parseInt(row.expiresat, 10),
        lastActivityAt: parseInt(row.lastactivityat, 10),
    };
}

async function runQuery(sql: string, params: unknown[]): Promise<SessionRow[]> {
    const client = new Client({connectionString: testConfig.postgresUrl});
    await client.connect();
    try {
        const result = await client.query(sql, params);
        return result.rows as SessionRow[];
    } finally {
        await client.end();
    }
}

/** Sessions of the user that have not expired yet, most recently active first. */
export async function getActiveSessions(userId: string): Promise<DbSession[]> {
    const rows = await runQuery(
        'SELECT id, userid, createat, expiresat, lastactivityat FROM sessions WHERE userid = $1 AND expiresat > $2 ORDER BY lastactivityat DESC LIMIT 50',
        [userId, Date.now()],
    );
    return rows.map(toSession);
}

export async function getSession(sessionId: string): Promise<DbSession> {
    const rows = await runQuery('SELECT id, userid, createat, expiresat, lastactivityat FROM sessions WHERE id = $1', [
        sessionId,
    ]);
    expect(rows, `session ${sessionId} should exist`).toHaveLength(1);
    return toSession(rows[0]);
}

/** Rewrites the session's expiry, returning the stored session. */
export async function setSessionExpiry(sessionId: string, expiresAt: number): Promise<DbSession> {
    const rows = await runQuery(
        'UPDATE sessions SET expiresat = $1 WHERE id = $2 RETURNING id, userid, createat, expiresat, lastactivityat',
        [Math.round(expiresAt), sessionId],
    );
    expect(rows, `session ${sessionId} should be updated`).toHaveLength(1);
    return toSession(rows[0]);
}

/** Moves the session's expiry and drops the server's cached copy so the new value is read back. */
export async function expireSessionAt(adminClient: Client4, sessionId: string, expiresAt: number): Promise<DbSession> {
    const updated = await setSessionExpiry(sessionId, expiresAt);
    expect(updated.expiresAt).toBe(Math.round(expiresAt));
    await adminClient.invalidateCaches();
    return updated;
}

const ONE_HOUR = 60 * 60 * 1000;
const THIRTY_SECONDS = 30 * 1000;

/**
 * Verifies that a session about to expire is extended by activity: after the session is set to
 * expire 30 seconds from now, visiting a channel pushes the expiry out to the configured session length
 * (given in hours) from now, and the user can keep posting afterwards.
 */
export async function verifyExtendedSession(
    adminClient: Client4,
    channelsPage: ChannelsPage,
    userId: string,
    sessionLengthInHours: number,
    postMessage: (message: string) => Promise<void>,
    gotoChannel: () => Promise<void>,
) {
    await gotoChannel();

    // # Get the active session as baseline reference
    const initialSessions = await getActiveSessions(userId);
    expect(initialSessions).toHaveLength(1);
    const initialSession = initialSessions[0];

    // # Post a message to the channel
    const now = Date.now();
    await postMessage(`${now}`);

    // # Make the session expire 30 seconds from now, drop the cache and reload
    const soonToExpire = Date.now() + THIRTY_SECONDS;
    const updatedSession = await expireSessionAt(adminClient, initialSession.id, soonToExpire);
    await channelsPage.reload();

    // # Visit the default channel
    await gotoChannel();

    // * Verify the session was extended according to the session length setting
    await expect
        .poll(async () =>
            (await getActiveSessions(userId)).map((session) => session.expiresAt > updatedSession.expiresAt),
        )
        .toEqual([true]);
    const extendedSessions = await getActiveSessions(userId);
    expect(extendedSessions).toHaveLength(1);
    const extendedSession = extendedSessions[0];
    expect(extendedSession.id).toBe(updatedSession.id);
    expect(extendedSession.expiresAt).toBeGreaterThan(initialSession.expiresAt);
    expect(Math.abs(extendedSession.expiresAt - (now + sessionLengthInHours * ONE_HOUR))).toBeLessThan(THIRTY_SECONDS);

    // # Post several times to check that the session continues and does not redirect to the login page
    for (let i = 0; i < 20; i++) {
        await postMessage(`${i}`);
    }
    await expect(channelsPage.page).not.toHaveURL(/\/login/);
}

/**
 * Verifies that a session about to expire is not extended by activity: it stays at the soon-to-expire
 * value, and the user ends up on the login page with no active session.
 */
export async function verifyNotExtendedSession(
    adminClient: Client4,
    channelsPage: ChannelsPage,
    userId: string,
    postMessage: (message: string) => Promise<void>,
    gotoChannel: () => Promise<void>,
) {
    // The 30 second expiry plus the webapp noticing it can exceed the default 60 second test timeout
    test.setTimeout(3 * 60 * 1000);

    await gotoChannel();

    // # Get the active session as baseline reference
    const initialSessions = await getActiveSessions(userId);
    expect(initialSessions).toHaveLength(1);
    const initialSession = initialSessions[0];
    expect(initialSession.expiresAt).toBeGreaterThan(0);

    // # Post a message to the channel
    await postMessage(`now: ${Date.now()}`);

    // # Make the session expire 30 seconds from now, drop the cache and reload
    const soonToExpire = Date.now() + THIRTY_SECONDS;
    const updatedSession = await expireSessionAt(adminClient, initialSession.id, soonToExpire);
    await channelsPage.reload();
    await gotoChannel();

    // * Verify the session was not extended
    const soonToExpireSessions = await getActiveSessions(userId);
    expect(soonToExpireSessions).toHaveLength(1);
    expect(soonToExpireSessions[0].id).toBe(updatedSession.id);
    expect(soonToExpireSessions[0].expiresAt).toBe(updatedSession.expiresAt);

    // * Verify the user is redirected to the login page once the session expires
    await expect(channelsPage.page).toHaveURL(/\/login/, {timeout: 2 * 60 * 1000});

    // * Verify the user has no active session, and the expired session was not extended
    expect(await getActiveSessions(userId)).toHaveLength(0);
    const unExtendedSession = await getSession(initialSession.id);
    expect(unExtendedSession.expiresAt).toBe(soonToExpire);
    expect(unExtendedSession.expiresAt).toBeLessThan(Date.now());
}
