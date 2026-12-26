// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

export type Search = {
    terms: string;
    isOrSearch: boolean;
};

// The search last run for a team, as current[teamId] holds it. File searches keep their own parameters, and
// truncated from the server is stored as pagingCapped.
export type CurrentSearch = {
    params?: SearchParameter;
    filesParams?: SearchParameter;
    isEnd?: boolean;
    isFilesEnd?: boolean;
    hasNextReported?: boolean;
    pagingCapped?: boolean;
    filesPagingCapped?: boolean;
};

export type SearchState = {
    current: Record<string, CurrentSearch>;
    results: string[];
    fileResults: string[];
    flagged: string[];
    pinned: Record<string, string[]>;
    isSearchingTerm: boolean;
    isSearchGettingMore: boolean;
    isLimitedResults: number;
    matches: {
        [x: string]: string[];
    };
    truncationInfo?: {
        posts: number;
        files: number;
    };
};

export type SearchParameter = {
    terms: string;
    is_or_search: boolean;
    time_zone_offset?: number;
    page: number;
    per_page: number;
    include_deleted_channels: boolean;
};
