// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useRef} from 'react';
import {useIntl} from 'react-intl';

import {WithTooltip} from '@mattermost/shared/components/tooltip';

import {useLatest} from 'hooks/useLatest';

export type ResizableColumn = 'timestamp' | 'node' | 'caller';

export type ColumnWidths = Partial<Record<ResizableColumn, number>>;

export const COLUMN_WIDTH_BOUNDS: Record<ResizableColumn, {min: number; max: number; fallback: number}> = {

    // The longest format, "YYYY-MM-DD h:mm:ss.SSS A", is 26 chars at 8px = 208px; wider only takes room from
    // Node, Message and Caller
    timestamp: {min: 48, max: 240, fallback: 96},
    node: {min: 64, max: 600, fallback: 120},
    caller: {min: 60, max: 600, fallback: 200},
};

export function clampColumnWidth(column: ResizableColumn, width: number): number {
    const {min, max} = COLUMN_WIDTH_BOUNDS[column];
    return Math.min(max, Math.max(min, Math.round(width)));
}

type Props = {
    column: ResizableColumn;

    // The committed or live custom width; undefined while the column has its default width
    width: number | undefined;

    // The handle sits on the column's right edge, or on its left edge for a right-aligned column
    edge: 'start' | 'end';

    // Called on every pointer move with the live width
    onResize: (column: ResizableColumn, width: number) => void;

    // Called on release with the width to keep
    onCommit: (column: ResizableColumn, width: number) => void;

    // Removes the custom width
    onReset: (column: ResizableColumn) => void;

    // Drops only the live width, leaving the stored one as it is
    onCancel: (column: ResizableColumn) => void;
};

type Drag = {
    pointerId: number;
    startX: number;
    startWidth: number;
    width: number;
    moved: boolean;
};

// A pointer-only control: the columns resize by dragging, and a double-click resets one. It isn't focusable and is
// hidden from assistive tech, as resizing only changes how the log is laid out, not what it shows
export default function ColumnResizeHandle({column, width, edge, onResize, onCommit, onReset, onCancel}: Props) {
    const intl = useIntl();
    const ref = useRef<HTMLDivElement>(null);
    const drag = useRef<Drag | null>(null);
    const {fallback} = COLUMN_WIDTH_BOUNDS[column];

    // The cell's rendered width, as the timestamp's default depends on the time format
    const measure = useCallback(() => {
        const cell = ref.current?.parentElement;
        const rendered = cell ? cell.getBoundingClientRect().width : 0;
        return rendered > 0 ? rendered : fallback;
    }, [fallback]);

    // The width the column is sized from. Node and caller default to their stylesheet basis, which flex may shrink
    // below, so dragging from the rendered width would shrink a column on the first move. The timestamp never
    // shrinks, so its rendered width is its basis
    const basis = useCallback(() => {
        return width ?? (column === 'timestamp' ? measure() : fallback);
    }, [width, column, measure, fallback]);

    // Unmounted mid-drag, as when the list reloads, keeps the width so the viewer doesn't stay in its resizing state
    const latest = useLatest({column, onCommit, onCancel});
    useEffect(() => () => {
        const current = drag.current;
        if (current?.moved) {
            const {column: col, onCommit: commit, onCancel: cancel} = latest.current;
            if (current.width === current.startWidth) {
                cancel(col);
            } else {
                commit(col, current.width);
            }
        }
    }, [latest]);

    // +1 grows the column when dragged right
    const direction = edge === 'end' ? 1 : -1;

    const handlePointerDown = useCallback((e: React.PointerEvent<HTMLDivElement>) => {
        // The time header is next to a sort button, and a handle press isn't a click on it
        e.stopPropagation();
        if (e.button !== undefined && e.button !== 0) {
            return;
        }
        e.preventDefault();

        // A second pointer, as in a multi-touch gesture, doesn't take over the drag
        if (drag.current) {
            return;
        }
        const startWidth = basis();
        drag.current = {pointerId: e.pointerId, startX: e.clientX, startWidth, width: startWidth, moved: false};

        // jsdom and old browsers have no pointer capture
        try {
            e.currentTarget.setPointerCapture?.(e.pointerId);
        } catch {
            // ignore
        }
    }, [basis]);

    const endDrag = useCallback((e: React.PointerEvent<HTMLDivElement>) => {
        const current = drag.current;
        if (!current || current.pointerId !== e.pointerId) {
            return;
        }
        drag.current = null;
        try {
            e.currentTarget.releasePointerCapture?.(e.pointerId);
        } catch {
            // ignore
        }

        // A plain click keeps the width the column has
        if (current.moved) {
            // Dragged back to where it started, so nothing changed: an automatic column stays automatic, and nothing
            // is written over a width another tab may have saved meanwhile
            if (current.width === current.startWidth) {
                onCancel(column);
            } else {
                onCommit(column, current.width);
            }
        }
    }, [column, onCommit, onCancel]);

    const handlePointerMove = useCallback((e: React.PointerEvent<HTMLDivElement>) => {
        const current = drag.current;
        if (!current || current.pointerId !== e.pointerId) {
            return;
        }

        // Released outside the handle without a pointerup reaching it, as when capture failed
        if (e.buttons === 0) {
            endDrag(e);
            return;
        }
        const next = clampColumnWidth(column, current.startWidth + ((e.clientX - current.startX) * direction));
        if (next !== current.width) {
            current.width = next;
            current.moved = true;
            onResize(column, next);
        }
    }, [column, direction, onResize, endDrag]);

    const stop = useCallback((e: React.SyntheticEvent) => e.stopPropagation(), []);

    const handleDoubleClick = useCallback((e: React.MouseEvent) => {
        e.stopPropagation();
        onReset(column);
    }, [column, onReset]);

    return (
        <WithTooltip title={intl.formatMessage({id: 'admin.logs.header.resizeHandleHint', defaultMessage: 'Drag to resize. Double-click to reset.'})}>
            <div
                ref={ref}
                className={`LogViewer__resize-handle LogViewer__resize-handle--${edge}`}
                aria-hidden='true'
                onPointerDown={handlePointerDown}
                onPointerMove={handlePointerMove}
                onPointerUp={endDrag}
                onPointerCancel={endDrag}
                onLostPointerCapture={endDrag}
                onClick={stop}
                onDoubleClick={handleDoubleClick}
            />
        </WithTooltip>
    );
}
