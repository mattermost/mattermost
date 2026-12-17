// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useCallback, useEffect, useState} from 'react';

import {General} from 'mattermost-redux/constants';
import type {ActionResult} from 'mattermost-redux/types/actions';

import {useLatest} from 'hooks/useLatest';

import type {FooterProps} from './components/backstage_list';

// The server clamps per_page to PerPageMaximum (200), so lists must be fetched
// in pages of that size and accumulated rather than in a single large request.
export const SERVER_PAGE_SIZE = General.PAGE_SIZE_MAXIMUM;

export const LIST_PAGE_SIZE = 50;

// 'partial' means a later page failed, so the list is incomplete; 'full' means nothing loaded.
export type LoadError = 'none' | 'full' | 'partial';

// previousPage is the last page fetched (empty for page 0), for endpoints that page by the last item's ID.
type FetchPage<T> = (page: number, perPage: number, previousPage: T[]) => Promise<ActionResult<T[]>>;

// A fetch function's identity is the load's dependency: a new function starts a new load.
// Pass fetchPage to fetch server pages until one comes back short, fetchAll to load the
// whole list in one request, or neither when the caller already has the whole list.
// serverPageSize defaults to SERVER_PAGE_SIZE; set it for endpoints with a lower maximum.
type LoadOptions<T> = {fetchPage: FetchPage<T>; serverPageSize?: number; fetchAll?: never} | {fetchAll: () => Promise<ActionResult>; fetchPage?: never; serverPageSize?: never} | {fetchPage?: never; fetchAll?: never; serverPageSize?: never};

// onPageShown is called with the IDs of the items on the shown page once loading is done,
// and again only when the shown page or its items change.
type PageShownOptions<T> = {onPageShown: (ids: string[]) => void; getId: (item: T) => string} | {onPageShown?: never; getId?: never};

type Options<T> = LoadOptions<T> & PageShownOptions<T> & {

    /**
     * Every item, already sorted. Filtering and paging happen in the browser.
     */
    items: T[];
    matches: (item: T, filter: string) => boolean;

    /**
     * While false, nothing is fetched and the list stays loading.
     */
    enabled?: boolean;
};

export type BackstageListPaging<T> = {
    loading: boolean;

    /**
     * Pass loadError === 'full' to BackstageList's loadFailed, so a list that failed to load isn't shown as empty.
     */
    loadError: LoadError;

    /**
     * Pass to BackstageList's onSearchChange.
     */
    onSearchChange: (filter: string) => void;

    /**
     * The lowercased search text, or '' when there is no search.
     */
    filter: string;

    /**
     * Every item that matches the search, across all pages.
     */
    matchingItems: T[];
    pageItems: T[];

    /**
     * Undefined when nothing matches.
     */
    footerProps?: Required<FooterProps>;
};

// A rejected fetch counts as a failed one, so the list never stays loading.
async function settle<T>(fetch: () => Promise<ActionResult<T>>): Promise<ActionResult<T>> {
    try {
        return await fetch();
    } catch (error) {
        return {error};
    }
}

async function fetchAllPages<T>(fetchPage: FetchPage<T>, pageSize: number, isCancelled: () => boolean): Promise<LoadError> {
    let previousPage: T[] = [];
    for (let page = 0; ; page++) {
        if (isCancelled()) {
            return 'none';
        }

        const previous = previousPage;

        // eslint-disable-next-line no-await-in-loop
        const result = await settle(() => fetchPage(page, pageSize, previous));
        if (result.error) {
            return page > 0 ? 'partial' : 'full';
        }
        if (!result.data || result.data.length < pageSize) {
            return 'none';
        }
        previousPage = result.data;
    }
}

export default function useBackstageListPaging<T>({
    items,
    matches,
    enabled = true,
    fetchPage,
    serverPageSize = SERVER_PAGE_SIZE,
    fetchAll,
    onPageShown,
    getId,
}: Options<T>): BackstageListPaging<T> {
    const [loading, setLoading] = useState(Boolean(fetchPage || fetchAll));
    const [loadError, setLoadError] = useState<LoadError>('none');
    const [filter, setFilter] = useState('');
    const [page, setPage] = useState(0);

    useEffect(() => {
        if (!enabled) {
            return undefined;
        }

        let cancelled = false;
        let load: Promise<LoadError>;
        if (fetchPage) {
            load = fetchAllPages(fetchPage, serverPageSize, () => cancelled);
        } else if (fetchAll) {
            load = settle(fetchAll).then(({error}) => (error ? 'full' : 'none'));
        } else {
            return undefined;
        }

        setLoading(true);
        setLoadError('none');
        load.then((error) => {
            if (!cancelled) {
                setLoadError(error);
                setLoading(false);
            }
        });

        return () => {
            cancelled = true;
        };
    }, [fetchPage, serverPageSize, fetchAll, enabled]);

    const onSearchChange = useCallback((value: string) => {
        setFilter(value.toLowerCase());
        setPage(0);
    }, []);

    const matching = filter ? items.filter((item) => matches(item, filter)) : items;

    // Store the clamped page, so a list that shrank and grows back doesn't jump to a later page.
    const lastPage = Math.max(Math.ceil(matching.length / LIST_PAGE_SIZE) - 1, 0);
    const shownPage = Math.min(page, lastPage);
    if (shownPage !== page) {
        setPage(shownPage);
    }

    const startIndex = shownPage * LIST_PAGE_SIZE;
    const endIndex = Math.min(startIndex + LIST_PAGE_SIZE, matching.length);
    const pageItems = matching.slice(startIndex, endIndex);

    const onPageShownRef = useLatest(onPageShown);

    const shownIdsKey = getId && !loading ? JSON.stringify(pageItems.map(getId)) : undefined;
    useEffect(() => {
        if (shownIdsKey !== undefined) {
            onPageShownRef.current?.(JSON.parse(shownIdsKey));
        }
    }, [shownPage, shownIdsKey, onPageShownRef]);

    const footerProps = matching.length === 0 ? undefined : {
        startCount: startIndex + 1,
        endCount: endIndex,
        total: matching.length,
        onPrevious: () => setPage(shownPage - 1),
        onNext: () => setPage(shownPage + 1),
        isFirstPage: shownPage === 0,
        isLastPage: shownPage === lastPage,
    };

    return {
        loading,
        loadError,
        onSearchChange,
        filter,
        matchingItems: matching,
        pageItems,
        footerProps,
    };
}
