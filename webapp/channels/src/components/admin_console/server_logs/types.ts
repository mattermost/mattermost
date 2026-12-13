// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {LogNodeKey, LogObject} from '@mattermost/types/admin';

export type {ScanLimitedLogNode} from 'mattermost-redux/selectors/entities/admin';

export type LogObjectWithAdditionalInfo = LogObject & {
    [LogNodeKey]?: string;
    [key: string]: unknown;
};

// Absolute bounds in epoch milliseconds, both inclusive
export type CustomTimeRange = {
    from: number;
    to: number;
};

// A preset's length in minutes, or an absolute range
export type TimeRange = number | CustomTimeRange | null;

// A plugin the viewer can filter by. One that isn't installed is named by the ID in its entries
export type PluginOption = {
    id: string;
    name: string;
};

// What the Download button downloads. Only one node's log can be downloaded, so there's no URL
// while every node of a cluster is shown or before the nodes are known. The node is named only in a cluster
export type LogDownload = {
    url: string | null;
    filtered: boolean;
    node?: string;
    nodesPending?: boolean;
};
