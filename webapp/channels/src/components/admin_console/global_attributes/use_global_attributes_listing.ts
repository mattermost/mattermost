// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useCallback, useEffect, useRef, useState} from 'react';
import {useDispatch} from 'react-redux';

import type {GlobalAttributeListingRow, GlobalAttributeListingSearch, GlobalAttributeResourceType, GlobalAttributeSource} from '@mattermost/types/global_attributes';

import PropertyTypes from 'mattermost-redux/action_types/properties';
import {Client4} from 'mattermost-redux/client';

import {useDebounce} from 'hooks/useDebounce';
import {useLatest} from 'hooks/useLatest';

import {subscribeToAttributeFieldChanges} from './listing_events';

export const LISTING_DEBOUNCE_MS = 300;

export type GlobalAttributesListingOptions = {
    term?: string;
    source?: GlobalAttributeSource;
    resourceType?: GlobalAttributeResourceType;
};

export type GlobalAttributesListingResult = {
    rows: GlobalAttributeListingRow[];

    // Whether a response has arrived yet. The rows stay as the last response left
    // them while a newer request is in flight.
    loaded: boolean;
    loading: boolean;
    error: boolean;

    // True when rows were fetched for the current term/source/resourceType and
    // nothing is in flight. The table needs this before enabling reorder: clearing
    // a filter flips the props immediately, but rows stay filtered until debounce
    // and the next response land.
    querySynced: boolean;

    // True when the last successful response was for the empty (unfiltered) query.
    // Stays true while a same-query refresh is in flight, so reorder handles are
    // not unmounted (and keyboard focus lost) during the post-save refetch.
    hasUnfilteredListing: boolean;
    refetch: () => Promise<void>;

    // Apply a listing from a PUT response without a round-trip read. Does
    // nothing after unmount.
    setDirectListing: (incomingRows: GlobalAttributeListingRow[]) => void;
};

function useDebouncedValue<T>(value: T, delay: number): T {
    const [debounced, setDebounced] = useState(value);

    useEffect(() => {
        if (value === debounced) {
            return undefined;
        }
        const timeout = setTimeout(() => setDebounced(value), delay);
        return () => clearTimeout(timeout);
    }, [value, debounced, delay]);

    return debounced;
}

// Owns the listing request: the search term (debounced) and the source and
// resource type filters, one in-flight request at a time that matters, and the
// refetch triggers.
export default function useGlobalAttributesListing({
    term = '',
    source,
    resourceType,
}: GlobalAttributesListingOptions = {}): GlobalAttributesListingResult {
    const dispatch = useDispatch();

    const debouncedTerm = useDebouncedValue(term.trim(), LISTING_DEBOUNCE_MS);

    const [rows, setRows] = useState<GlobalAttributeListingRow[] | null>(null);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState(false);
    const [applied, setApplied] = useState<GlobalAttributesListingOptions | null>(null);
    const latestRequestId = useRef(0);

    // Aborted when the query changes and on unmount. Nothing that settles after
    // that, a response, a refetch or a saved listing, may write the shared
    // property field store.
    const querySignal = useRef<AbortSignal | null>(null);

    const fetchListing = useCallback(async () => {
        const signal = querySignal.current;
        if (signal?.aborted) {
            return;
        }
        const search: GlobalAttributeListingSearch = {
            term: debouncedTerm || undefined,
            source,
            resource_type: resourceType,
        };
        const requestId = ++latestRequestId.current;
        setLoading(true);

        try {
            const response = await Client4.searchGlobalAttributes(search);
            if (signal?.aborted || requestId !== latestRequestId.current) {
                return;
            }

            // Row fields land in Redux so the delete reducer and the other
            // consumers of cached property fields see them.
            dispatch({type: PropertyTypes.RECEIVED_PROPERTY_FIELDS, data: {fields: response.rows.map((row) => row.field)}});
            setRows(response.rows);
            setApplied({term: debouncedTerm, source, resourceType});
            setError(false);
            setLoading(false);
        } catch (err) {
            if (signal?.aborted || requestId !== latestRequestId.current) {
                return;
            }
            console.error('useGlobalAttributesListing: ', err); // eslint-disable-line no-console
            setError(true);
            setLoading(false);
        }
    }, [debouncedTerm, source, resourceType, dispatch]);

    useEffect(() => {
        const controller = new AbortController();
        querySignal.current = controller.signal;
        fetchListing();
        return () => controller.abort();
    }, [fetchListing]);

    const scheduleRefetch = useDebounce(fetchListing, LISTING_DEBOUNCE_MS);
    const knownGroupId = useLatest(rows?.[0]?.field.group_id);
    useEffect(() => subscribeToAttributeFieldChanges((groupId) => {
        // Rows only ever belong to one group, so another group's change is not ours.
        if (groupId && knownGroupId.current && groupId !== knownGroupId.current) {
            return;
        }
        scheduleRefetch();
    }), [knownGroupId, scheduleRefetch]);

    const termTrimmed = term.trim();
    const querySynced = !loading &&
        applied !== null &&
        applied.term === termTrimmed &&
        applied.source === source &&
        applied.resourceType === resourceType;
    const hasUnfilteredListing = applied !== null &&
        !applied.term &&
        !applied.source &&
        !applied.resourceType;

    // Apply a listing from a PUT response without a round-trip read. Bumping
    // latestRequestId drops any in-flight fetch (replica lag cannot overwrite).
    // If the query is currently filtered the PUT body is the full listing and
    // would replace the filtered view, so trigger a refetch instead.
    const setDirectListing = useCallback((incomingRows: GlobalAttributeListingRow[]) => {
        if (querySignal.current?.aborted) {
            return;
        }
        if (debouncedTerm || source || resourceType) {
            scheduleRefetch();
            return;
        }
        latestRequestId.current++;
        dispatch({type: PropertyTypes.RECEIVED_PROPERTY_FIELDS, data: {fields: incomingRows.map((row) => row.field)}});
        setRows(incomingRows);
        setApplied({term: debouncedTerm, source, resourceType});
        setLoading(false);
        setError(false);
    }, [debouncedTerm, source, resourceType, dispatch, scheduleRefetch]);

    return {
        rows: rows ?? [],
        loaded: rows !== null,
        loading,
        error,
        querySynced,
        hasUnfilteredListing,
        refetch: fetchListing,
        setDirectListing,
    };
}
