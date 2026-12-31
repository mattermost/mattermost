// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

export function get30DaysBack(now: Date) {
    const prev = new Date(now);
    prev.setDate(prev.getDate() - 30);
    return prev;
}

export function get6MonthsBack(now: Date) {
    const prev = new Date(now);
    prev.setMonth(prev.getMonth() - 6);
    return prev;
}

export function getBeginningOfLastMonth(now: Date) {
    // Move to the 1st before changing the month. On March 31, setMonth(1) would ask for February 31,
    // which rolls over into March.
    const beginningOfMonth = new Date(now);
    beginningOfMonth.setDate(1);
    beginningOfMonth.setMonth(beginningOfMonth.getMonth() - 1);
    return beginningOfMonth;
}

export function getEndOfLastMonth(now: Date) {
    const endOfMonth = new Date(now);
    endOfMonth.setDate(1);
    endOfMonth.setDate(endOfMonth.getDate() - 1);
    return endOfMonth;
}
