// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {PropertyField} from '@mattermost/types/properties';
import type {Page} from '@playwright/test';

import {expect} from '@mattermost/playwright-lib';

import {deleteClassificationFieldsIfExist} from '../../channels/channel_classification/helpers';
import {
    CLASSIFICATION_MARKINGS_ADMIN_PATH,
    deleteClassificationMarkingsFieldIfExists,
} from '../site_configuration/classification_markings_helpers';

const CLASSIFICATION_ATTRIBUTE_PATH = '/admin_console/system_attributes/manage_attributes/classification';
const PROPERTY_GROUP = 'access_control';
const CLASSIFICATION_FIELD_NAME = 'classification';
const CLEARANCE_FIELD_NAME = 'clearance';

export const NATO_FIRST_LEVEL = 'NATO UNCLASSIFIED';

async function activeFields(adminClient: Client4, objectType: string): Promise<PropertyField[]> {
    const fields = await adminClient.getPropertyFields(PROPERTY_GROUP, objectType, {
        targetType: 'system',
        perPage: 200,
    });
    return fields.filter((field) => field.delete_at === 0);
}

export type ClassificationFields = {
    template?: PropertyField;
    system?: PropertyField;
    channel?: PropertyField;
    user?: PropertyField;
    post?: PropertyField;
};

/**
 * The active fields classification owns, one per object type, read over the API.
 * Each is matched by the name classification gives it, so a field of another
 * attribute is never reported.
 */
export async function getClassificationFields(adminClient: Client4): Promise<ClassificationFields> {
    const named = (fields: PropertyField[], name: string) => fields.find((field) => field.name === name);
    const [template, system, channel, user, post] = await Promise.all([
        activeFields(adminClient, 'template'),
        activeFields(adminClient, 'system'),
        activeFields(adminClient, 'channel'),
        activeFields(adminClient, 'user'),
        activeFields(adminClient, 'post'),
    ]);

    return {
        template: named(template, CLASSIFICATION_FIELD_NAME),
        system: named(system, CLASSIFICATION_FIELD_NAME),
        channel: named(channel, CLASSIFICATION_FIELD_NAME),
        user: named(user, CLEARANCE_FIELD_NAME),
        post: named(post, CLASSIFICATION_FIELD_NAME),
    };
}

/**
 * Clean slate for these specs. The post field is deleted first, because the
 * existing cleanups do not know about it and the template cannot be deleted
 * while a post field is linked to it.
 */
export async function deleteClassificationFieldsWithPosts(adminClient: Client4) {
    try {
        const posts = await activeFields(adminClient, 'post');
        for (const field of posts.filter((f) => f.name === CLASSIFICATION_FIELD_NAME && f.linked_field_id)) {
            await adminClient.deletePropertyField(PROPERTY_GROUP, 'post', field.id);
        }
    } catch {
        // The property routes may be unavailable; nothing to delete then.
    }

    try {
        const users = await activeFields(adminClient, 'user');
        for (const field of users.filter((f) => f.name === CLEARANCE_FIELD_NAME && f.linked_field_id)) {
            await adminClient.deletePropertyField(PROPERTY_GROUP, 'user', field.id);
        }
    } catch {
        // Same as above.
    }

    await deleteClassificationFieldsIfExist(adminClient);
    await deleteClassificationMarkingsFieldIfExists(adminClient);
}

async function selectPreset(page: Page, label: string) {
    await page.getByTestId('classificationPreset').click();
    const menu = page.locator('.DropDown__menu');
    await expect(menu).toBeVisible();
    await menu.getByText(label, {exact: true}).click();
}

/**
 * Turns Classification Markings on through the console with the NATO preset and
 * waits until the template, system and channel fields exist on the server. The
 * Save button is disabled while the save runs too, so it cannot tell when the
 * fields are written, and navigating away earlier abandons the rest of the save.
 */
export async function enableClassificationMarkings(page: Page, adminClient: Client4) {
    await page.goto(CLASSIFICATION_MARKINGS_ADMIN_PATH);
    await page.locator('input[name="classificationEnabled"][value="true"]').click();
    await selectPreset(page, 'NATO');
    await expect(page.getByLabel('Classification level name').first()).toHaveValue(NATO_FIRST_LEVEL);

    await page.getByTestId('saveSetting').click();
    await expect
        .poll(async () => {
            const fields = await getClassificationFields(adminClient);
            return Boolean(fields.template && fields.system && fields.channel);
        })
        .toBe(true);
    await expect(page.getByTestId('saveSetting')).toBeDisabled();
    await expect(page.locator('.admin-console-save .error-message')).toBeEmpty();
}

/**
 * Turns Classification Markings off through the console and waits until every
 * field classification owns is gone from the server, confirming the prompt Save
 * shows before deleting.
 */
export async function disableClassificationMarkings(page: Page, adminClient: Client4) {
    await page.goto(CLASSIFICATION_MARKINGS_ADMIN_PATH);
    await page.locator('input[name="classificationEnabled"][value="false"]').click();

    await page.getByTestId('saveSetting').click();
    await page.getByRole('button', {name: 'Turn off and delete values'}).click();
    await expect
        .poll(async () => Object.values(await getClassificationFields(adminClient)).filter(Boolean))
        .toEqual([]);
    await expect(page.getByTestId('saveSetting')).toBeDisabled();
    await expect(page.locator('.admin-console-save .error-message')).toBeEmpty();
}

/**
 * Opens the Classification attribute page and waits for it to load.
 */
export async function gotoClassificationAttributePage(page: Page) {
    await page.goto(CLASSIFICATION_ATTRIBUTE_PATH);
    await expect(page.getByTestId('classificationAttributeName')).toBeVisible();
}

export function appliesToAddResource(page: Page) {
    return page.getByTestId('appliesToAddResource');
}

export function appliesToPostRow(page: Page) {
    return page.getByTestId('attributeAppliesToRow-post');
}

export function appliesToAddResourceItem(page: Page, type: 'channel' | 'post') {
    return page.getByTestId(`appliesToAddResource-${type}`);
}

/**
 * Stages Posts on the Classification attribute page through the Add resource menu.
 */
export async function stagePostsResource(page: Page) {
    await appliesToAddResource(page).click();
    await appliesToAddResourceItem(page, 'post').click();
    await expect(appliesToPostRow(page)).toBeVisible();
}

/**
 * Stages Posts and saves, waiting for the post field to exist on the server.
 */
export async function applyPostsResource(page: Page, adminClient: Client4) {
    await stagePostsResource(page);
    await page.getByTestId('saveSetting').click();
    await expect.poll(async () => (await getClassificationFields(adminClient)).post).toBeDefined();
    await expect(page.getByTestId('saveSetting')).toBeDisabled();
}

/**
 * Asks to remove the Posts row, opening it first when it is collapsed (it starts
 * collapsed, and stays open after a cancelled removal). The confirmation modal is
 * left open.
 */
export async function askToRemovePostsResource(page: Page) {
    const remove = page.getByTestId('attributeAppliesToRow-post-remove');
    if (!(await remove.isVisible())) {
        await page.getByTestId('attributeAppliesToRow-post-toggle').click();
    }
    await remove.click();
    await expect(page.getByTestId('removePostResourceModal')).toBeVisible();
}

/**
 * Returns the id of the classification level option with the given name on the template field.
 */
export async function levelId(adminClient: Client4, levelName: string) {
    const {template} = await getClassificationFields(adminClient);
    const options = (template?.attrs?.options ?? []) as Array<{id: string; name: string}>;
    const option = options.find((o) => o.name === levelName);
    if (!option) {
        throw new Error(`classification level ${levelName} not found on the template`);
    }
    return option.id;
}
