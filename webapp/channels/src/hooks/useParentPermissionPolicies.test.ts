// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {Client4} from 'mattermost-redux/client';

import {renderHookWithContext, waitFor} from 'tests/react_testing_utils';

import {useParentPermissionPolicies} from './useParentPermissionPolicies';

describe('hooks/useParentPermissionPolicies', () => {
    let getParentPermissionPolicies: jest.SpyInstance;

    beforeEach(() => {
        getParentPermissionPolicies = jest.spyOn(Client4, 'getChannelParentPermissionPolicies');
    });

    afterEach(() => {
        jest.restoreAllMocks();
    });

    test('returns applies from the endpoint, fetching once per channel', async () => {
        getParentPermissionPolicies.mockResolvedValue({applies: true});

        const {result, rerender} = renderHookWithContext((props?: {channelId: string}) => useParentPermissionPolicies(props?.channelId ?? ''), {});
        rerender({channelId: 'channel1'});

        await waitFor(() => expect(result.current).toBe(true));
        rerender({channelId: 'channel1'});
        expect(getParentPermissionPolicies).toHaveBeenCalledTimes(1);
        expect(getParentPermissionPolicies).toHaveBeenCalledWith('channel1');

        getParentPermissionPolicies.mockResolvedValue({applies: false});
        rerender({channelId: 'channel2'});
        expect(result.current).toBe(false);
        await waitFor(() => expect(getParentPermissionPolicies).toHaveBeenCalledWith('channel2'));
        expect(getParentPermissionPolicies).toHaveBeenCalledTimes(2);
        await waitFor(() => expect(result.current).toBe(false));
    });

    test('is false while loading', async () => {
        let resolve: (value: {applies: boolean}) => void = () => {};
        getParentPermissionPolicies.mockReturnValue(new Promise((r) => {
            resolve = r;
        }));

        const {result} = renderHookWithContext(() => useParentPermissionPolicies('channel1'));

        expect(result.current).toBe(false);
        await waitFor(() => expect(getParentPermissionPolicies).toHaveBeenCalledTimes(1));
        expect(result.current).toBe(false);

        resolve({applies: true});
        await waitFor(() => expect(result.current).toBe(true));
    });

    test('is false on error', async () => {
        getParentPermissionPolicies.mockRejectedValue({status_code: 500, message: 'failed'});

        const {result} = renderHookWithContext(() => useParentPermissionPolicies('channel1'));

        await waitFor(() => expect(getParentPermissionPolicies).toHaveBeenCalledTimes(1));
        await new Promise((r) => setTimeout(r, 0));
        expect(result.current).toBe(false);
    });

    test('ignores a response for a channel it has moved away from', async () => {
        let resolveFirst: (value: {applies: boolean}) => void = () => {};
        getParentPermissionPolicies.mockReturnValueOnce(new Promise((r) => {
            resolveFirst = r;
        }));
        getParentPermissionPolicies.mockResolvedValueOnce({applies: false});

        const {result, rerender} = renderHookWithContext((props?: {channelId: string}) => useParentPermissionPolicies(props?.channelId ?? ''), {});
        rerender({channelId: 'channel1'});
        await waitFor(() => expect(getParentPermissionPolicies).toHaveBeenCalledWith('channel1'));

        rerender({channelId: 'channel2'});
        await waitFor(() => expect(getParentPermissionPolicies).toHaveBeenCalledWith('channel2'));

        resolveFirst({applies: true});
        await new Promise((r) => setTimeout(r, 0));
        expect(result.current).toBe(false);
    });

    test('never renders the previous channel\'s result for a new or empty channel id', async () => {
        getParentPermissionPolicies.mockResolvedValueOnce({applies: true});
        getParentPermissionPolicies.mockReturnValueOnce(new Promise(() => {}));

        const rendered: Array<[string, boolean]> = [];
        const {result, rerender} = renderHookWithContext((props?: {channelId: string}) => {
            const channelId = props?.channelId ?? '';
            const applies = useParentPermissionPolicies(channelId);
            rendered.push([channelId, applies]);
            return applies;
        }, {});
        rerender({channelId: 'channel1'});
        await waitFor(() => expect(result.current).toBe(true));

        rerender({channelId: 'channel2'});
        rerender({channelId: ''});

        expect(rendered.filter(([channelId, applies]) => channelId !== 'channel1' && applies)).toEqual([]);
    });

    test('skips the request when there is no channel id', () => {
        const {result} = renderHookWithContext(() => useParentPermissionPolicies(''));

        expect(result.current).toBe(false);
        expect(getParentPermissionPolicies).not.toHaveBeenCalled();
    });
});
