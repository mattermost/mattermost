// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState} from 'react';
import {flushSync} from 'react-dom';

import {useLatest} from 'hooks/useLatest';

import {MAX_VISIBLE_CHIPS, fitChips} from './utils';
import type {ChipMeasurements} from './utils';

// Class of the "+N" badge. The measuring pass finds the badge among the row's
// children by it, so the component that renders the badge uses the same name.
export const OVERFLOW_CHIP_CLASS = 'PostAttributesChips__overflow';

// A chip that grew by less than this since it was measured is not worth a new
// measuring pass: sub-pixel layout rounding.
const GROWTH_TOLERANCE = 1;

type Measured = ChipMeasurements & {

    // What the chips said when they were measured; see `measureKey`.
    key: string;
};

function widthOf(element: Element): number {
    return element.getBoundingClientRect().width;
}

// The header a post's chips sit in.
const HEADER_SELECTOR = '.post__header';

function headerAndColumn(frame: HTMLElement): {header?: Element; column?: Element} {
    const header = frame.closest(HEADER_SELECTOR) ?? undefined;

    return {header, column: header?.parentElement ?? undefined};
}

// Where an element's content ends: its right edge less the border and padding.
function contentRight(element: Element): number {
    const style = window.getComputedStyle(element);

    return element.getBoundingClientRect().right - (parseFloat(style.paddingRight) || 0) - (parseFloat(style.borderRightWidth) || 0);
}

/**
 * The room the chips have: from the frame's left edge to where the content of
 * the header that holds it ends, or to the frame's own end when the frame
 * reaches past it into the header's padding. Where the header gives the
 * frame the rest of its own width, that is the frame's width. In compact
 * display the header is floated, so it (and the frame in it) is only as wide
 * as its chips and says nothing about the room: there the room runs to the
 * end of the content of the column that holds the header, and the message
 * text flows after the chips.
 * Outside a post's header the frame's width is the room.
 */
function roomOf(frame: HTMLElement): number {
    const {header, column} = headerAndColumn(frame);
    if (!header) {
        return widthOf(frame);
    }

    const {float} = window.getComputedStyle(header);
    const floated = float === 'left' || float === 'right';
    const {left, right} = frame.getBoundingClientRect();
    if (floated) {
        return Math.max(0, contentRight(column ?? header) - left);
    }

    // A frame on a line of its own may reach into the header's padding, as in
    // search results, where the padding keeps the name's line clear of the post
    // menu: then the room runs to the frame's own end.
    return Math.max(0, Math.max(contentRight(header), right) - left);
}

function chipsOf(row: HTMLElement): {chips: HTMLElement[]; badge?: HTMLElement} {
    const children = Array.from(row.children) as HTMLElement[];
    const badge = children.find((child) => child.classList.contains(OVERFLOW_CHIP_CLASS));

    return {chips: children.filter((child) => child !== badge), badge};
}

/**
 * How many of a post's attribute chips fit on one line, measured from the
 * browser's own layout and kept up to date as the line's width changes.
 *
 * The caller renders in two modes. While `measuring` is true it draws the first
 * `MAX_VISIBLE_CHIPS` chips and one badge in the row, all at their natural
 * width, and this hook reads their widths in a layout effect, so the browser
 * never paints that frame. Otherwise it draws the first `count` chips and, when
 * `overflow` is above zero, the badge. Measuring the chips that are already on
 * the page, instead of a hidden second copy, means every chip's text and test id
 * appears once in the document.
 *
 * Widths are measured again only when what the chips say changes (`contentKey`)
 * or when a chip on the line has grown, for instance once a person's name loads.
 * A change to the line's own width needs no new measuring pass: the stored
 * widths are fitted to the new width.
 *
 * `frameRef` goes on the element whose width is the room the line has, which
 * has to be independent of its contents (see `roomOf` for the one case where
 * it is not). `rowRef` goes on the row that holds the chips.
 */
export function useChipFit(total: number, contentKey: string) {
    const [frame, setFrame] = useState<HTMLElement | null>(null);
    const frameRef = useCallback((node: HTMLElement | null) => setFrame(node), []);
    const rowRef = useRef<HTMLDivElement>(null);

    const [available, setAvailable] = useState(0);
    const [measured, setMeasured] = useState<Measured | null>(null);
    const [pass, setPass] = useState(0);

    // Changes whenever the stored widths stop being the widths of what is drawn.
    const measureKey = `${pass}:${contentKey}`;
    const measuring = measured?.key !== measureKey;

    const latest = useLatest({measured, measureKey, available});

    // Layout effect: the widths are read, and the state set, before the browser
    // paints the measuring frame.
    useLayoutEffect(() => {
        if (!measuring || !frame || !rowRef.current) {
            return;
        }

        const row = rowRef.current;
        const {chips, badge} = chipsOf(row);

        setAvailable(roomOf(frame));
        setMeasured({
            key: measureKey,
            chips: chips.map(widthOf),
            overflow: badge ? widthOf(badge) : 0,
            gap: parseFloat(window.getComputedStyle(row).columnGap) || 0,
        });
    }, [measuring, measureKey, frame]);

    useEffect(() => {
        if (!frame) {
            return undefined;
        }

        // The callback runs after layout and before paint. Whatever it changes is
        // committed synchronously, so the browser never paints a line fitted to the
        // old room, for instance when the name before the chips widens.
        const observer = new ResizeObserver(() => {
            const {measured: stored, measureKey: key, available: previous} = latest.current;
            const room = roomOf(frame);

            // A chip that is wider than it was measured, such as a name that has
            // just loaded, needs a new measuring pass.
            const row = rowRef.current;
            let grown = false;
            if (stored && stored.key === key && row) {
                grown = chipsOf(row).chips.some((chip, index) => widthOf(chip) > (stored.chips[index] ?? 0) + GROWTH_TOLERANCE);
            }

            if (room === previous && !grown) {
                return;
            }

            flushSync(() => {
                setAvailable(room);
                if (grown) {
                    setPass((value) => value + 1);
                }
            });
        });

        observer.observe(frame);
        if (rowRef.current) {
            observer.observe(rowRef.current);
        }

        // The room runs to the header's right edge, or the column's when the header
        // is floated, so either changing width changes it. Observed whatever the
        // header floats now, since a media query can float it later.
        const {header, column} = headerAndColumn(frame);
        if (header) {
            observer.observe(header);
        }
        if (column) {
            observer.observe(column);
        }

        return () => observer.disconnect();
    }, [frame, latest]);

    const {count, overflow} = useMemo(() => {
        if (!measured) {
            const count = Math.min(total, MAX_VISIBLE_CHIPS);
            return {count, overflow: total - count};
        }

        return fitChips(total, measured, available);
    }, [total, measured, available]);

    return {frameRef, rowRef, measuring, count, overflow};
}
