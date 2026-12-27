// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify emoji characters on the same row of a post do not overlap each other.
 */
test('MM-T165 Emoji in a post do not overlap', {tag: '@messaging'}, async ({pw}) => {
    const emojis =
        '😈🤣👘😘😋😋😛🤨😎😏😛🤓😋😖🤨😫😫😚😒😋☹️🤨😒😒🤪😖😋😒😋🤨😏😩🤨😀🤨😇🧐🙃🤨🙃😟😛😔🧐☹️🤬😱😳🤫🤫😥😳🤔😨🤗😢😑🤢🤢🤢🤮🤮😪😑😑🤔😴🤭😵😑😷🤐🤐👙👨‍👧‍👧👨‍👨‍👧‍👦👚👩‍👦‍👦👔👩‍👧‍👦👠👩‍👦‍👦👨‍👦‍👦';

    // # Post a long run of emoji
    const {user, team} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(emojis);
    const post = await channelsPage.getLastPost();

    // * Verify emoji that share a row do not overlap
    const boxes = await post.emoticon.evaluateAll((elements: Element[]) => {
        return elements.map((element) => {
            const box = element.getBoundingClientRect();
            return {top: box.top, left: box.left, right: box.right};
        });
    });
    expect(boxes.length).toBeGreaterThan(1);
    for (let i = 0; i < boxes.length - 1; i++) {
        const current = boxes[i];
        const next = boxes[i + 1];
        if (Math.abs(current.top - next.top) < 1) {
            expect(current.right).toBeLessThanOrEqual(next.left + 1);
        }
    }
});
