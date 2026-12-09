// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import {defineMessages} from 'react-intl';
import type {IntlShape} from 'react-intl';

import type {StatusBadgeSize, StatusBadgeStatus} from '@mattermost/compass-ui/components/status-badge';

import type {TAvatarSizeToken} from 'components/widgets/users/avatar';

const statusLabels = defineMessages({
    online: {id: 'mobile.set_status.online.icon', defaultMessage: 'Online'},
    away: {id: 'mobile.set_status.away.icon', defaultMessage: 'Away'},
    dnd: {id: 'mobile.set_status.dnd.icon', defaultMessage: 'Do Not Disturb'},
    offline: {id: 'mobile.set_status.offline.icon', defaultMessage: 'Offline'},
});

/**
 * Avatar sizes a StatusBadge can be placed on: the Mattermost avatar size tokens, the 120px profile popover avatar
 * (which has no token of its own) and `icon`, a standalone 16px badge that is not on an avatar (status pickers).
 */
export type StatusBadgeAvatarSize = TAvatarSizeToken | '120' | 'icon';

type BadgePlacement = {
    /** StatusBadge size prop */
    size: StatusBadgeSize;

    /** CSS right/bottom value in px; positive values inset the badge from the avatar's corner */
    offset: 0 | 2 | 4 | 7;

    /** Width in px of the ring (box-shadow) that separates the badge from the avatar */
    ring: 1 | 1.5 | 2;
};

/**
 * Badge size, corner offset and ring for each avatar size, mirroring compass-ui UserAvatar (0.1.0-alpha.37):
 *   under 20px -> no badge
 *   20-28px -> xx-small, drawn as a 10px box (ring 1px)
 *   32-40px -> x-small (ring 1px)
 *   48-72px -> small (ring 1.5px; offset 2 at 56-72px)
 *   96-120px -> medium, drawn as a 20px box (ring 2px; offset 4 at 96px, 7 at 120px)
 *   128px -> large (offset 4, ring 2px)
 */
const avatarBadgePlacement: Partial<Record<StatusBadgeAvatarSize, BadgePlacement>> = {
    // xxs (16px): too small for a badge
    xs: {size: 'xx-small', offset: 0, ring: 1}, // 20px
    sm: {size: 'xx-small', offset: 0, ring: 1}, // 24px
    md: {size: 'x-small', offset: 0, ring: 1}, // 32px
    lg: {size: 'x-small', offset: 0, ring: 1}, // 36px
    xl: {size: 'small', offset: 0, ring: 1.5}, // 50px
    'xl-custom-GM': {size: 'small', offset: 2, ring: 1.5}, // 72px
    'xl-custom-DM': {size: 'medium', offset: 4, ring: 2}, // 96px
    120: {size: 'medium', offset: 7, ring: 2}, // 120px (profile popover)
    xxl: {size: 'large', offset: 4, ring: 2}, // 128px
    inherit: {size: 'x-small', offset: 0, ring: 1}, // compact posts
    icon: {size: 'small', offset: 0, ring: 1},
};

/**
 * Class names that place a StatusBadge on the corner of an avatar of the given size, with the ring that separates
 * it from the avatar. Use inside a `.status-wrapper` that wraps the avatar. See `.user-status-badge` in
 * sass/components/_status-icon.scss.
 */
export function getStatusBadgeClassName(avatarSize: StatusBadgeAvatarSize = 'inherit', extraClassName?: string): string {
    const placement = avatarBadgePlacement[avatarSize];
    if (!placement) {
        return classNames('user-status-badge', extraClassName);
    }

    const {size, offset, ring} = placement;
    return classNames(
        'user-status-badge',
        `user-status-badge--offset-${offset}`,
        `user-status-badge--ring-${String(ring).replace('.', '-')}`,
        {
            'user-status-badge--xx-small': size === 'xx-small',
            'user-status-badge--medium': size === 'medium',
        },
        extraClassName,
    );
}

/**
 * Maps a Mattermost user status ('online' | 'away' | 'dnd' | 'offline' | anything else) to the
 * Compass StatusBadge status prop. Unknown values render as offline.
 */
export function getStatusBadgeStatus(status: string): StatusBadgeStatus {
    switch (status) {
        case 'online':
        case 'away':
            return status;
        case 'dnd':
            return 'do-not-disturb';
        default:
            return 'offline';
    }
}

/**
 * Returns the `status`, `size` and translated `label` props for a Compass StatusBadge shown on an avatar of
 * the given size, or undefined when there is no status to show (e.g. bots) or the avatar is too small for a
 * badge (16px), so callers can render the badge conditionally.
 */
export function getStatusBadgeProps(status: string | undefined, formatMessage: IntlShape['formatMessage'], avatarSize: StatusBadgeAvatarSize = 'inherit') {
    const placement = avatarBadgePlacement[avatarSize];
    if (!status || !placement) {
        return undefined;
    }

    const message = statusLabels[status as keyof typeof statusLabels] ?? statusLabels.offline;
    return {
        status: getStatusBadgeStatus(status),
        size: placement.size,
        label: formatMessage(message),
    };
}
