// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {Client4} from 'mattermost-redux/client';

import {
    clearAttributeFieldValueCountCache,
    peekAttributeFieldValueCount,
    prefetchAttributeFieldValueCounts,
    refreshAttributeFieldValueCount,
} from './value_count_cache';

describe('value_count_cache', () => {
    beforeEach(() => {
        clearAttributeFieldValueCountCache();
        jest.restoreAllMocks();
    });

    it('warms the cache on a successful refresh', async () => {
        jest.spyOn(Client4, 'getPropertyFieldValueCount').mockResolvedValue({count: 7});

        await expect(refreshAttributeFieldValueCount('user', 'field-a')).resolves.toBe(7);
        expect(peekAttributeFieldValueCount('user', 'field-a')).toBe(7);
    });

    it('does not warm the cache on a failed refresh', async () => {
        jest.spyOn(Client4, 'getPropertyFieldValueCount').mockRejectedValue(new Error('nope'));

        await expect(refreshAttributeFieldValueCount('user', 'field-a')).resolves.toBe('error');
        expect(peekAttributeFieldValueCount('user', 'field-a')).toBeUndefined();
    });

    it('ignores a superseded in-flight prefetch after cancel', async () => {
        let resolveCount: (value: {count: number}) => void = () => {};
        jest.spyOn(Client4, 'getPropertyFieldValueCount').mockImplementation(() => new Promise((resolve) => {
            resolveCount = resolve;
        }));

        const cancel = prefetchAttributeFieldValueCounts([{objectType: 'user', fieldId: 'field-a'}]);
        cancel();
        resolveCount({count: 3});

        // Let the cancelled promise settle.
        await Promise.resolve();
        await Promise.resolve();

        expect(peekAttributeFieldValueCount('user', 'field-a')).toBeUndefined();
    });
});
