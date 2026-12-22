// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

export function formatHours(hours?: number | null, fallback = '-'): string {
    if (hours === undefined || hours === null) {
        return fallback;
    }
    if (hours === 0) {
        return 'Not allowed';
    }
    if (hours >= 24 && hours % 24 === 0) {
        const days = hours / 24;
        return days === 1 ? '1 day' : `${days} days`;
    }
    return hours === 1 ? '1 hour' : `${hours} hours`;
}
