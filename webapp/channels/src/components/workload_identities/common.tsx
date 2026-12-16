// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {createContext, useContext, useEffect, useId, useState} from 'react';

import {ArrowLeftIcon, CheckIcon, ChevronDownIcon, ChevronRightIcon, ContentCopyIcon} from '@mattermost/compass-icons/components';
import {AdminPanel} from '@mattermost/compass-ui/components/admin-panel';
import type {AdminPanelExpandedState} from '@mattermost/compass-ui/components/admin-panel';
import {Button} from '@mattermost/compass-ui/components/button';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {IconButton} from '@mattermost/compass-ui/components/icon-button';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import {SegmentedControl as CompassSegmentedControl} from '@mattermost/compass-ui/components/segmented-control';
import {Spinner} from '@mattermost/compass-ui/components/spinner';
import {Tabs} from '@mattermost/compass-ui/components/tabs';
import {Tag} from '@mattermost/compass-ui/components/tag';
import {TextInput} from '@mattermost/compass-ui/components/text-input';

import ConfirmModal from 'components/confirm_modal';
import AdminHeader from 'components/widgets/admin_console/admin_header';

import {searchUsersAutocomplete} from './api';
import type {UserOption} from './api';
import type {IdentityStatus} from './types';
import {useT} from './util';

import './workload.css';

export {Tabs};

export const WIConsoleContext = createContext(false);

export const RequiredLabel: React.FC<{text: string}> = ({text}) => (
    <>
        {text}
        <span aria-hidden='true'>{' *'}</span>
    </>
);

export const Page: React.FC<{
    title: string;
    subtitle?: string;
    onBack?: () => void;
    trailing?: React.ReactNode;
    children: React.ReactNode;
}> = ({title, subtitle, onBack, trailing, children}) => {
    const t = useT();
    const inConsole = useContext(WIConsoleContext);

    if (inConsole) {
        return (
            <div
                className='wrapper--fixed wi-console-root'
                data-testid='wi-page'
            >
                <AdminHeader withBackButton={Boolean(onBack)}>
                    <div className='wi-console-header-left'>
                        {onBack && (
                            <IconButton
                                size='small'
                                icon={<Icon glyph={<ArrowLeftIcon/>}/>}
                                aria-label={t('wi.common.back')}
                                title={t('wi.common.back')}
                                onClick={onBack}
                            />
                        )}
                        <hgroup className='wi-console-header-group'>
                            <h1>{title}</h1>
                            {subtitle && <p>{subtitle}</p>}
                        </hgroup>
                    </div>
                    {trailing && <div className='wi-actions'>{trailing}</div>}
                </AdminHeader>
                <div className='admin-console__wrapper'>
                    <div className='admin-console__content wi-console-content'>
                        {children}
                    </div>
                </div>
            </div>
        );
    }

    return (
        <div
            className='wi-page'
            data-testid='wi-page'
        >
            <div className='wi-header'>
                <div className='wi-header-left'>
                    {onBack && (
                        <IconButton
                            size='small'
                            icon={<Icon glyph={<ArrowLeftIcon/>}/>}
                            aria-label={t('wi.common.back')}
                            title={t('wi.common.back')}
                            onClick={onBack}
                        />
                    )}
                    <div>
                        <h2 className='wi-header-title'>{title}</h2>
                        {subtitle && <p className='wi-header-subtitle'>{subtitle}</p>}
                    </div>
                </div>
                {trailing && <div className='wi-actions'>{trailing}</div>}
            </div>
            <div className='wi-page-body'>{children}</div>
        </div>
    );
};

export const Panel: React.FC<{
    title?: string;
    subtitle?: string;
    actions?: React.ReactNode;
    headerActions?: React.ReactNode;
    footer?: React.ReactNode;
    expandable?: boolean;
    defaultExpandedState?: AdminPanelExpandedState;
    loading?: boolean;
    children: React.ReactNode;
}> = ({title, subtitle, actions, headerActions, footer, expandable, defaultExpandedState, loading, children}) => {
    const body = loading ? (
        <div className='wi-panel-loading'>
            <Spinner/>
        </div>
    ) : (
        <div className='wi-panel-body'>{children}</div>
    );

    if (!title) {
        return (
            <AdminPanel
                className='wi-panel'
                footer={footer}
            >
                {body}
            </AdminPanel>
        );
    }

    return (
        <AdminPanel
            className='wi-panel'
            title={title}
            subtitle={subtitle}
            headerActions={headerActions ?? actions}
            footer={footer}
            expandable={expandable}
            defaultExpandedState={defaultExpandedState}
        >
            {body}
        </AdminPanel>
    );
};

const statusTagType: Record<IdentityStatus, 'success' | 'warning' | 'danger' | 'default'> = {
    active: 'success',
    degraded: 'warning',
    suspended: 'danger',
    disabled: 'default',
};

export const StatusTag: React.FC<{status: IdentityStatus}> = ({status}) => {
    const t = useT();
    return (
        <Tag
            label={t(`wi.status.${status}` as 'wi.status.active')}
            type={statusTagType[status]}
            size='small'
        />
    );
};

export const Notice: React.FC<{
    title: string;
    description?: string;
    type?: 'info' | 'warning' | 'danger' | 'success';
    onDismiss?: () => void;
    primaryButtonLabel?: string;
    onPrimaryAction?: () => void;
}> = ({title, description, type = 'info', onDismiss, primaryButtonLabel, onPrimaryAction}) => (
    <SectionNotice
        title={title}
        description={description}
        type={type}
        onDismiss={onDismiss}
        primaryButtonLabel={primaryButtonLabel}
        onPrimaryAction={onPrimaryAction}
    />
);

export const Table: React.FC<{headers: string[]; cols?: string[]; className?: string; children: React.ReactNode; testId?: string}> = ({headers, cols, className = '', children, testId}) => {
    const t = useT();
    return (
        <div className='wi-table-wrap'>
            <table
                className={`wi-table ${cols ? 'wi-table--fixed' : ''} ${className}`.trim()}
                data-testid={testId}
            >
                {cols && (
                    <colgroup>
                        {cols.map((w, idx) => (
                            <col
                                key={idx}
                                style={{width: w}}
                            />
                        ))}
                    </colgroup>
                )}
                <thead>
                    <tr>
                        {headers.map((h, idx) => (
                            <th key={`${h}-${idx}`}>
                                {h || <span className='wi-sr-only'>{t('wi.common.actions')}</span>}
                            </th>
                        ))}
                    </tr>
                </thead>
                <tbody>{children}</tbody>
            </table>
        </div>
    );
};

export const Field: React.FC<{label: string; hint?: string; children: React.ReactNode}> = ({label, hint, children}) => (
    <div className='wi-field'>
        <div className='wi-field-title'>{label}</div>
        {children}
        {hint && <p className='wi-muted'>{hint}</p>}
    </div>
);

export const Collapsible: React.FC<{
    title: string;
    summary?: string;
    open: boolean;
    onToggle: () => void;
    testId?: string;
    children: React.ReactNode;
}> = ({title, summary, open, onToggle, testId, children}) => {
    const contentId = useId();
    return (
        <div
            className='wi-collapsible'
            data-testid={testId}
        >
            <button
                type='button'
                className='wi-collapsible-header'
                aria-expanded={open}
                aria-controls={contentId}
                onClick={onToggle}
            >
                <span className='wi-collapsible-title'>
                    <Icon glyph={open ? <ChevronDownIcon/> : <ChevronRightIcon/>}/>
                    <span>{title}</span>
                </span>
                {summary && <span className='wi-collapsible-summary'>{summary}</span>}
            </button>
            {open && (
                <div
                    id={contentId}
                    className='wi-collapsible-body'
                >
                    {children}
                </div>
            )}
        </div>
    );
};

export const FormFooter: React.FC<{children: React.ReactNode}> = ({children}) => (
    <div className='wi-form-footer'>{children}</div>
);

export interface SegmentedOption {
    key: string;
    label: string;
}

export const SegmentedControl: React.FC<{
    options: SegmentedOption[];
    value: string;
    onChange: (key: string) => void;
    role?: 'radiogroup' | 'tablist';
    'aria-label'?: string;
}> = ({options, value, onChange, role = 'radiogroup', 'aria-label': ariaLabel}) => (
    <CompassSegmentedControl
        options={options}
        value={value}
        onChange={onChange}
        role={role}
        size='small'
        aria-label={ariaLabel}
    />
);

export const CopyButton: React.FC<{value: string; label?: string; testId?: string}> = ({value, label, testId}) => {
    const t = useT();
    const [copied, setCopied] = useState(false);

    const handleCopy = async () => {
        try {
            await navigator.clipboard?.writeText(value);
            setCopied(true);
            window.setTimeout(() => setCopied(false), 2000);
        } catch {
            // Clipboard unavailable in non-secure context; ignore silently.
        }
    };

    return (
        <Button
            emphasis='quaternary'
            size='small'
            compact={true}
            leadingIcon={<Icon glyph={copied ? <CheckIcon/> : <ContentCopyIcon/>}/>}
            onClick={handleCopy}
            data-testid={testId}
        >
            {copied ? t('wi.common.copied') : (label || t('wi.common.copy'))}
        </Button>
    );
};

export const ConfirmDialog: React.FC<{
    show: boolean;
    title: string;
    message: string;
    confirmLabel: string;
    destructive?: boolean;
    onConfirm: () => void;
    onCancel: () => void;
}> = ({show, title, message, confirmLabel, destructive = true, onConfirm, onCancel}) => {
    const t = useT();
    return (
        <ConfirmModal
            show={show}
            title={title}
            message={message}
            confirmButtonText={confirmLabel}
            destructive={destructive}
            cancelButtonText={t('wi.common.cancel')}
            onConfirm={onConfirm}
            onCancel={onCancel}
        />
    );
};

export const OwnerAutocompleteInput: React.FC<{
    label?: string;
    placeholder?: string;
    message?: string;
    value: string;
    onChange: (value: string) => void;
    onSelectUser?: (user: UserOption) => void;
    multi?: boolean;
    testId?: string;
}> = ({label, placeholder, message, value, onChange, onSelectUser, multi = false, testId}) => {
    const [suggestions, setSuggestions] = useState<UserOption[]>([]);
    const [open, setOpen] = useState(false);
    const [activeIndex, setActiveIndex] = useState(-1);
    const listId = useId();

    const activeTerm = multi ? (value.split(',').pop() || '').trim() : value.trim();

    useEffect(() => {
        if (!activeTerm || activeTerm.length < 2) {
            setSuggestions([]);
            setActiveIndex(-1);
            return undefined;
        }
        let cancelled = false;
        const timer = window.setTimeout(() => {
            searchUsersAutocomplete(activeTerm).
                then((users) => {
                    if (!cancelled) {
                        setSuggestions(users);
                        setOpen(users.length > 0);
                        setActiveIndex(users.length > 0 ? 0 : -1);
                    }
                }).
                catch(() => {
                    if (!cancelled) {
                        setSuggestions([]);
                        setActiveIndex(-1);
                    }
                });
        }, 180);
        return () => {
            cancelled = true;
            window.clearTimeout(timer);
        };
    }, [activeTerm]);

    const pick = (u: UserOption) => {
        if (multi) {
            const parts = value.split(',').slice(0, -1).map((s) => s.trim()).filter(Boolean);
            if (!parts.includes(u.username)) {
                parts.push(u.username);
            }
            onChange(parts.join(', '));
        } else {
            onChange(u.username);
        }
        setOpen(false);
        setSuggestions([]);
        setActiveIndex(-1);
        onSelectUser?.(u);
    };

    const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
        if (!open || suggestions.length === 0) {
            return;
        }
        if (e.key === 'ArrowDown') {
            e.preventDefault();
            setActiveIndex((idx) => (idx + 1) % suggestions.length);
        } else if (e.key === 'ArrowUp') {
            e.preventDefault();
            setActiveIndex((idx) => (idx <= 0 ? suggestions.length - 1 : idx - 1));
        } else if (e.key === 'Enter' && activeIndex >= 0 && suggestions[activeIndex]) {
            e.preventDefault();
            pick(suggestions[activeIndex]);
        } else if (e.key === 'Escape') {
            e.preventDefault();
            setOpen(false);
        }
    };

    const showList = open && suggestions.length > 0;

    return (
        <div className='wi-autocomplete'>
            <TextInput
                label={label}
                placeholder={placeholder}
                message={message}
                messageTone={message ? 'info' : undefined}
                value={value}
                role='combobox'
                aria-expanded={showList}
                aria-controls={showList ? listId : undefined}
                aria-activedescendant={showList && activeIndex >= 0 ? `${listId}-${activeIndex}` : undefined}
                aria-autocomplete='list'
                onChange={(e) => {
                    onChange(e.target.value);
                    setOpen(true);
                }}
                onKeyDown={handleKeyDown}
                onBlur={() => window.setTimeout(() => setOpen(false), 150)}
                data-testid={testId}
            />
            {showList && (
                <div
                    id={listId}
                    className='wi-autocomplete-list'
                    role='listbox'
                >
                    {suggestions.map((u, idx) => {
                        const fullName = `${u.first_name || ''} ${u.last_name || ''}`.trim();
                        const active = idx === activeIndex;
                        return (
                            <button
                                key={u.id}
                                id={`${listId}-${idx}`}
                                type='button'
                                role='option'
                                aria-selected={active}
                                className={`wi-autocomplete-item${active ? ' wi-autocomplete-item--active' : ''}`}
                                onMouseEnter={() => setActiveIndex(idx)}
                                onMouseDown={(e) => {
                                    e.preventDefault();
                                    pick(u);
                                }}
                            >
                                <span className='wi-primary'>{`@${u.username}`}</span>
                                {fullName && <span className='wi-sub'>{fullName}</span>}
                            </button>
                        );
                    })}
                </div>
            )}
        </div>
    );
};
