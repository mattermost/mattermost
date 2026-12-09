// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {SidebarItem} from 'selectors/views/sidebar_items';

export type SidebarDropResult =

    // Plain move of channels into a category: the move of a channel that is not in a space, of a channel inside its own
    // space's block, or of several selected channels.
    | {kind: 'reorder'; categoryId: string; channelIds: string[]; index: number} |

    // A channel that is not a child of the space becomes one, and moves to the space's category at index. When it was
    // the child of another space, leaveSpaceId is that space, which it leaves first.
    {kind: 'join'; spaceId: string; channelId: string; categoryId: string; index: number; leaveSpaceId?: string} |

    // A child leaves its space and moves to categoryId at index.
    {kind: 'leave'; spaceId: string; channelId: string; categoryId: string; index: number} |

    // A space moves with its channels, which follow it in the order the sidebar shows them.
    {kind: 'moveBlock'; categoryId: string; channelIds: string[]; index: number} |

    // A channel was dropped inside a space's block without the permissions to join it. It goes just below the block, as a
    // reorder (index counts the same way), and the caller can say why it did not join.
    {kind: 'rejectedToBelow'; spaceId: string; categoryId: string; channelIds: string[]; index: number} |

    // Nothing changes.
    {kind: 'snapBack'};

export type SidebarDropParams = {
    sourceCategoryId: string;

    // The rows of the category the drag started in, as the sidebar renders them.
    sourceItems: SidebarItem[];
    destCategoryId: string;

    // The rows of the category the drop landed in, as the sidebar renders them. For a drop within one category, these are
    // the same rows as sourceItems, with the dragged row still in them.
    destItems: SidebarItem[];

    // The channel_ids of the destination category, including the channels the sidebar does not show there (archived
    // channels, the channels of a space that another row shows).
    destCategoryChannelIds: string[];

    // The id of the row that was dragged: a channel or a space.
    draggedId: string;

    // With channels selected, the ids that move together, in the order the sidebar shows them. It includes draggedId.
    draggedIds?: string[];

    // @hello-pangea/dnd's destination.index: where the dragged row lands among the destination's rows without it.
    destinationIndex: number;

    // The id of the row the dragged row was dropped onto, for a drop that combines the two.
    combineTargetId?: string;

    // Whether the user may change the space membership of the channel: add it to a space and remove it from one. This
    // reads the permissions of the channel, and of the space, so the caller asks for each.
    canManage: (channelId: string) => boolean;
};

// resolveSidebarDrop decides what a drop in the sidebar does. The sidebar is a flat list in which a space is followed by
// its channels, so a drop is a place in that list, and a place inside a space's block (between its row and its last
// channel) means something other than a place outside it:
// - a channel that is not in the space, dropped inside the block, joins the space; a channel of the space dropped
//   outside it leaves; a channel moved within its block is reordered. The place under the last channel of a block counts
//   as inside for the channels of that space, and as outside for any other channel
// - a space moves together with its channels
//
// The index of the result counts the destination category's channel_ids without the channels that move, so it is what
// moveChannelsToCategory takes. The channels a space shows from other categories and the ones a header shows are not
// all in the category, so the index is worked out from the neighbours of the drop that are.
export function resolveSidebarDrop(params: SidebarDropParams): SidebarDropResult {
    const {sourceCategoryId, sourceItems, destCategoryId, destItems, destCategoryChannelIds, draggedId, canManage} = params;

    const dragged = sourceItems.find((item) => item.id === draggedId);
    if (!dragged || dragged.kind === 'spaceHeader') {
        return {kind: 'snapBack'};
    }

    const draggedIds = params.draggedIds && params.draggedIds.length > 0 ? params.draggedIds : [draggedId];
    const isMulti = draggedIds.length > 1;
    const destChannelIdSet = new Set(destCategoryChannelIds);

    let movedIds = draggedIds;
    if (!isMulti && dragged.kind === 'space') {
        const children = sourceItems.filter((item) => item.kind === 'child' && item.spaceId === dragged.id).map((item) => item.id);
        movedIds = [dragged.id, ...children];
    }
    const movedSet = new Set(movedIds);

    const sourceIndex = sourceItems.findIndex((item) => item.id === draggedId);
    if (!isMulti && !params.combineTargetId && sourceCategoryId === destCategoryId && params.destinationIndex === sourceIndex) {
        return {kind: 'snapBack'};
    }

    const withoutDragged = destItems.filter((item) => item.id !== draggedId);
    const position = Math.max(0, Math.min(params.destinationIndex, withoutDragged.length));
    const rest = withoutDragged.filter((item) => !movedSet.has(item.id));
    const restPosition = withoutDragged.slice(0, position).filter((item) => !movedSet.has(item.id)).length;

    const indexAfter = (anchorId: string | undefined) => {
        if (!anchorId) {
            return 0;
        }
        const ids = destCategoryChannelIds.filter((id) => !movedSet.has(id));
        const index = ids.indexOf(anchorId);
        return index === -1 ? 0 : index + 1;
    };
    const indexBefore = (anchorId: string) => {
        const ids = destCategoryChannelIds.filter((id) => !movedSet.has(id));
        const index = ids.indexOf(anchorId);
        return index === -1 ? 0 : index;
    };

    // The row that a drop between two top-level rows goes after: the channel, space or header row above the drop, which a
    // block's rows stand for. A header is not in the category, its first channel is.
    const topLevelAnchorBefore = (end: number) => {
        for (let i = end - 1; i >= 0; i--) {
            const item = rest[i];
            if (item.kind === 'child') {
                continue;
            }
            if (item.kind === 'spaceHeader') {
                const first = rest[i + 1];
                if (first && first.kind === 'child' && first.spaceId === item.spaceId) {
                    return first.id;
                }
                continue;
            }
            return item.id;
        }
        return undefined;
    };

    const indexAfterBlock = (spaceId: string) => {
        const headIndex = rest.findIndex((item) => item.spaceId === spaceId && item.kind !== 'child');
        let end = headIndex + 1;
        while (end < rest.length && rest[end].kind === 'child' && rest[end].spaceId === spaceId) {
            end++;
        }
        return indexAfter(topLevelAnchorBefore(end));
    };

    // The block that the drop is inside of: the drop is between the block's head and its last channel.
    let blockSpaceId: string | undefined;
    const next = rest[restPosition];
    const prev = rest[restPosition - 1];
    if (next?.kind === 'child' && prev && prev.spaceId === next.spaceId) {
        blockSpaceId = next.spaceId;
    } else if (dragged.kind === 'child' && prev && prev.spaceId === dragged.spaceId) {
        // The place under the last channel of a block is also the place where the block ends. A channel of the space that is
        // dropped there stays in it, as there is no telling the two apart and moving a channel to the end of its space is
        // the more common move. It leaves the space by going further than the row below the block.
        blockSpaceId = dragged.spaceId;
    }

    // Where a drop inside a block goes in the category: after the closest channel of the block that is in the category above
    // the drop, or the space; for a header, which is not a channel, before the channel under the drop.
    const indexInsideBlock = (spaceId: string) => {
        for (let i = restPosition - 1; i >= 0; i--) {
            const item = rest[i];
            if (item.spaceId !== spaceId) {
                break;
            }
            if (item.kind === 'space' || (item.kind === 'child' && destChannelIdSet.has(item.id))) {
                return indexAfter(item.id);
            }
        }
        return rest[restPosition] ? indexBefore(rest[restPosition].id) : indexAfter(undefined);
    };

    const joinOrLeave = (channelId: string, fromSpaceId: string | undefined, toSpaceId: string, index: number): SidebarDropResult => {
        if (fromSpaceId === toSpaceId) {
            return {kind: 'reorder', categoryId: destCategoryId, channelIds: [channelId], index};
        }

        if (!canManage(toSpaceId) || !canManage(channelId)) {
            return {kind: 'snapBack'};
        }

        return {kind: 'join', spaceId: toSpaceId, channelId, categoryId: destCategoryId, index, leaveSpaceId: fromSpaceId};
    };

    const draggedSpaceId = dragged.kind === 'child' ? dragged.spaceId : undefined;

    if (params.combineTargetId) {
        const target = destItems.find((item) => item.id === params.combineTargetId);
        if (isMulti || !target || dragged.kind === 'space') {
            return {kind: 'snapBack'};
        }

        let targetSpaceId: string | undefined;
        if (target.kind === 'space' || target.kind === 'spaceHeader' || target.kind === 'child') {
            targetSpaceId = target.spaceId;
        }
        if (!targetSpaceId || targetSpaceId === draggedSpaceId) {
            return {kind: 'snapBack'};
        }

        // Joined last, after the space's other channels in this category.
        const spaceRows = rest.filter((item) => item.spaceId === targetSpaceId);
        const anchor = [...spaceRows].reverse().find((item) => item.kind === 'space' || (item.kind === 'child' && destChannelIdSet.has(item.id)));
        let index = indexAfter(anchor?.id);
        if (!anchor) {
            const firstChild = spaceRows.find((item) => item.kind === 'child');
            index = firstChild ? indexBefore(firstChild.id) : indexAfter(topLevelAnchorBefore(rest.findIndex((item) => item.spaceId === targetSpaceId)));
        }

        return joinOrLeave(draggedId, draggedSpaceId, targetSpaceId, index);
    }

    if (isMulti) {
        if (blockSpaceId) {
            return {kind: 'rejectedToBelow', spaceId: blockSpaceId, categoryId: destCategoryId, channelIds: movedIds, index: indexAfterBlock(blockSpaceId)};
        }
        return {kind: 'reorder', categoryId: destCategoryId, channelIds: movedIds, index: indexAfter(topLevelAnchorBefore(restPosition))};
    }

    if (dragged.kind === 'space') {
        const index = blockSpaceId ? indexAfterBlock(blockSpaceId) : indexAfter(topLevelAnchorBefore(restPosition));
        return {kind: 'moveBlock', categoryId: destCategoryId, channelIds: movedIds, index};
    }

    // The children of a header are ordered together where the first of them is, because the header goes where the first one
    // is. Moving one alone could carry the header past the channels between them.
    const reorderHeaderGroup = (spaceId: string): SidebarDropResult => {
        const group = rest.filter((item) => item.kind === 'child' && item.spaceId === spaceId).map((item) => item.id);
        const before = rest.slice(0, restPosition).filter((item) => item.kind === 'child' && item.spaceId === spaceId).length;
        const channelIds = [...group.slice(0, before), draggedId, ...group.slice(before)];

        const groupSet = new Set(channelIds);
        const anchor = destCategoryChannelIds.findIndex((id) => groupSet.has(id));
        return {kind: 'reorder', categoryId: destCategoryId, channelIds, index: Math.max(0, anchor)};
    };

    if (blockSpaceId) {
        if (dragged.kind === 'child' && blockSpaceId === draggedSpaceId) {
            if (rest.some((item) => item.kind === 'spaceHeader' && item.spaceId === blockSpaceId)) {
                return reorderHeaderGroup(blockSpaceId);
            }
            return {kind: 'reorder', categoryId: destCategoryId, channelIds: [draggedId], index: indexInsideBlock(blockSpaceId)};
        }

        if (dragged.kind === 'child') {
            return joinOrLeave(draggedId, draggedSpaceId, blockSpaceId, indexInsideBlock(blockSpaceId));
        }

        if (!canManage(blockSpaceId) || !canManage(draggedId)) {
            return {kind: 'rejectedToBelow', spaceId: blockSpaceId, categoryId: destCategoryId, channelIds: [draggedId], index: indexAfterBlock(blockSpaceId)};
        }
        return {kind: 'join', spaceId: blockSpaceId, channelId: draggedId, categoryId: destCategoryId, index: indexInsideBlock(blockSpaceId)};
    }

    const index = indexAfter(topLevelAnchorBefore(restPosition));
    if (dragged.kind === 'child' && draggedSpaceId) {
        if (!canManage(draggedSpaceId) && !canManage(draggedId)) {
            return {kind: 'snapBack'};
        }
        return {kind: 'leave', spaceId: draggedSpaceId, channelId: draggedId, categoryId: destCategoryId, index};
    }

    return {kind: 'reorder', categoryId: destCategoryId, channelIds: [draggedId], index};
}
