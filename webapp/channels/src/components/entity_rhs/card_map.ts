// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {EntityCard} from '@mattermost/types/posts';

export function cardHasMap(card: EntityCard): boolean {
    const map = card.map;
    return Boolean(map && (map.points?.length || map.overlays?.length || map.geojson));
}
