// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {Page} from '@playwright/test';

import {expect} from '@mattermost/playwright-lib';

import accessRules from './system_roles_console_access.json';
import consoleInputs from './console_example_inputs.json';

export type SystemRole = 'system_manager' | 'system_user_manager' | 'system_read_only_admin';

type AccessRule = {section: string} & Record<SystemRole, string>;
type ConsoleInput = {section: string; disabledInputs: Array<{path: string; selector: string}>};

/**
 * Walks every System Console section and verifies the signed-in user's access matches the expected
 * level for the role: no access (absent from the sidebar), read-only (inputs disabled) or read+write.
 */
export async function verifyConsoleSectionsForRole(page: Page, role: SystemRole, adminClient: Client4) {
    // Settings set through MM_* env vars are disabled for every role, so they cannot show a role's write access
    const envOverrides = (await adminClient.getEnvironmentConfig()) as Record<string, Record<string, unknown>>;
    const isSetByEnv = (selector: string) =>
        Object.entries(envOverrides).some(([group, settings]) =>
            Object.entries(settings ?? {}).some(
                ([key, overridden]) => overridden && selector.startsWith(`${group}.${key}`),
            ),
        );

    await page.goto('/admin_console');
    await expect(page.getByTestId('admin-sidebar')).toBeVisible();

    for (const rule of accessRules as AccessRule[]) {
        const {section} = rule;
        const access = rule[role];

        if (access === 'none') {
            // * No access: the section is not in the sidebar
            await expect(page.getByTestId(section), `${section} should be hidden for ${role}`).toHaveCount(0);
            continue;
        }

        if (access !== 'read' && access !== 'read+write') {
            continue;
        }

        // * Read or read+write access: the section is in the sidebar
        await expect(page.getByTestId(section), `${section} should be listed for ${role}`).toHaveCount(1);

        const inputs = (consoleInputs as ConsoleInput[]).find((item) => item.section === section)?.disabledInputs ?? [];
        for (const {path, selector} of inputs) {
            if (!path.length || !selector.length) {
                continue;
            }

            await page.goto(path);

            // * Read-only sections have disabled inputs, read+write sections have enabled ones
            const input = page.getByTestId(selector);
            if (access === 'read') {
                await expect(input, `${section}/${selector} should be disabled for ${role}`).toBeDisabled();
            } else if (!isSetByEnv(selector)) {
                await expect(input, `${section}/${selector} should be enabled for ${role}`).toBeEnabled();
            }
        }
    }
}
