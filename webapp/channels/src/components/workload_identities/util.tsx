// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useRef, useState} from 'react';
import {useIntl} from 'react-intl';

import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';

import {WI_MESSAGES, type WIMessageKey} from './messages';

export function useT() {
    const intl = useIntl();
    return useCallback((id: WIMessageKey, values?: Record<string, string | number>): string => {
        return intl.formatMessage(WI_MESSAGES[id], values);
    }, [intl]);
}

export function useLoader<T>(load: () => Promise<T>, deps: unknown[] = []) {
    const [data, setData] = useState<T | undefined>(undefined);
    const [error, setError] = useState<string>('');
    const [loading, setLoading] = useState(true);
    const [tick, setTick] = useState(0);
    const loadRef = useRef(load);
    loadRef.current = load;
    const depKey = JSON.stringify(deps);

    const reload = useCallback(() => {
        setTick((n) => n + 1);
    }, []);

    useEffect(() => {
        let cancelled = false;
        setLoading(true);
        loadRef.current().
            then((value) => {
                if (!cancelled) {
                    setData(value);
                    setError('');
                }
            }).
            catch((err: Error) => {
                if (!cancelled) {
                    setError(err.message);
                }
            }).
            finally(() => {
                if (!cancelled) {
                    setLoading(false);
                }
            });
        return () => {
            cancelled = true;
        };
    }, [depKey, tick]);

    return {data, error, loading, reload, setData};
}

type StackGap = 'xs' | 'm' | 'l' | 'xl' | 'xxl' | 8 | 12 | 16 | 20 | 24;

const gapClassMap: Record<StackGap, string> = {
    xs: 'wi-stack--xs',
    m: 'wi-stack--m',
    l: 'wi-stack--l',
    xl: 'wi-stack--xl',
    xxl: 'wi-stack--xxl',
    8: 'wi-stack--xs',
    12: 'wi-stack--m',
    16: 'wi-stack--l',
    20: 'wi-stack--xl',
    24: 'wi-stack--xxl',
};

export const Stack: React.FC<{gap?: StackGap; children: React.ReactNode; className?: string}> = ({gap = 'xl', children, className}) => (
    <div className={`wi-stack ${gapClassMap[gap] || 'wi-stack--xl'} ${className || ''}`.trim()}>
        {children}
    </div>
);

export const TimeCell: React.FC<{millis: number}> = ({millis}) => {
    if (!millis) {
        return <>{'—'}</>;
    }
    const d = new Date(millis);
    return (
        <time
            className='wi-time'
            dateTime={d.toISOString()}
            title={d.toLocaleString()}
        >
            <span>{d.toLocaleTimeString()}</span>
            <span className='wi-sub'>{d.toLocaleDateString(undefined, {month: 'short', day: 'numeric', year: 'numeric'})}</span>
        </time>
    );
};

export const ErrorText: React.FC<{message?: string}> = ({message}) => (message ? (
    <SectionNotice
        type='danger'
        title={message}
        role='alert'
    />
) : null);

export const Muted: React.FC<{children: React.ReactNode}> = ({children}) => <p className='wi-muted'>{children}</p>;

export function formatTime(millis: number): string {
    if (!millis) {
        return '—';
    }
    return new Date(millis).toLocaleString();
}

export function relativeTime(millis: number, neverLabel = 'Never'): string {
    if (!millis) {
        return neverLabel;
    }
    const minutes = Math.round((millis - Date.now()) / 60000);
    const rtf = new Intl.RelativeTimeFormat(undefined, {numeric: 'auto'});
    if (Math.abs(minutes) < 60) {
        return rtf.format(minutes, 'minute');
    }
    if (Math.abs(minutes) < 60 * 24) {
        return rtf.format(Math.round(minutes / 60), 'hour');
    }
    return rtf.format(Math.round(minutes / (60 * 24)), 'day');
}
