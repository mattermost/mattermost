// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {getBeginningOfLastMonth, getEndOfLastMonth} from './date_range';

describe('previous month date range', () => {
    test.each([
        ['mid month', new Date(2026, 5, 15, 10), new Date(2026, 4, 1), new Date(2026, 4, 31)],
        ['last day of a month longer than the previous one', new Date(2026, 2, 31, 10), new Date(2026, 1, 1), new Date(2026, 1, 28)],
        ['December 31', new Date(2026, 11, 31, 10), new Date(2026, 10, 1), new Date(2026, 10, 30)],
        ['January', new Date(2026, 0, 31, 10), new Date(2025, 11, 1), new Date(2025, 11, 31)],
    ])('%s', (_, now, start, end) => {
        const beginning = getBeginningOfLastMonth(now);
        const ending = getEndOfLastMonth(now);

        expect([beginning.getFullYear(), beginning.getMonth(), beginning.getDate()]).toEqual([start.getFullYear(), start.getMonth(), start.getDate()]);
        expect([ending.getFullYear(), ending.getMonth(), ending.getDate()]).toEqual([end.getFullYear(), end.getMonth(), end.getDate()]);
    });
});
