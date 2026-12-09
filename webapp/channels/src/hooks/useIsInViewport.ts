// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useEffect, useState} from 'react';
import type {RefObject} from 'react';

/**
 * Whether the referenced element intersects the viewport. Starts as true, and stays true
 * when IntersectionObserver is unavailable, so callers that gate protections on it fail closed.
 */
export function useIsInViewport(ref: RefObject<Element | null>, enabled: boolean): boolean {
    const [isInViewport, setIsInViewport] = useState(true);

    useEffect(() => {
        const element = ref.current;
        if (!enabled || !element || typeof IntersectionObserver === 'undefined') {
            return undefined;
        }

        const observer = new IntersectionObserver(([entry]) => {
            setIsInViewport(entry.isIntersecting);
        });
        observer.observe(element);

        return () => {
            observer.disconnect();
            setIsInViewport(true);
        };
    }, [ref, enabled]);

    return enabled && isInViewport;
}
