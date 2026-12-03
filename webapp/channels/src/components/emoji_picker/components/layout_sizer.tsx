// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useLayoutEffect, useRef, useState} from 'react';

type Size = {height: number; width: number};

type Props = {
    children: (size: Size) => React.ReactNode;
};

/**
 * Passes the size of its parent to its children, like react-virtualized-auto-sizer.
 *
 * AutoSizer measures with getBoundingClientRect, which includes CSS transforms. The emoji picker opens inside a
 * popover that scales in, so AutoSizer would size the list to a fraction of the real area and never correct it,
 * since a transform doesn't resize the element. This measures layout size instead.
 */
export default function LayoutSizer({children}: Props) {
    const sizerRef = useRef<HTMLDivElement>(null);
    const [size, setSize] = useState<Size>();

    useLayoutEffect(() => {
        const parent = sizerRef.current?.parentElement;
        if (!parent) {
            return undefined;
        }

        const measure = () => {
            const style = window.getComputedStyle(parent);
            const height = parent.clientHeight - (parseFloat(style.paddingTop) || 0) - (parseFloat(style.paddingBottom) || 0);
            const width = parent.clientWidth - (parseFloat(style.paddingLeft) || 0) - (parseFloat(style.paddingRight) || 0);

            setSize((current) => (current?.height === height && current.width === width ? current : {height, width}));
        };

        measure();

        if (typeof ResizeObserver === 'undefined') {
            return undefined;
        }

        const observer = new ResizeObserver(measure);
        observer.observe(parent);
        return () => observer.disconnect();
    }, []);

    return (
        <div
            ref={sizerRef}
            style={{overflow: 'visible', height: 0, width: 0}}
        >
            {size && size.height > 0 && size.width > 0 && children(size)}
        </div>
    );
}
