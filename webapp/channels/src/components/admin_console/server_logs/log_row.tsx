// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, memo} from 'react';
import type {MessageDescriptor} from 'react-intl';
import {FormattedMessage, defineMessage, useIntl} from 'react-intl';
import {useSelector} from 'react-redux';
import {Link} from 'react-router-dom';

import {CheckIcon, ContentCopyIcon} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {LogLevelEnum, LogNodeKey} from '@mattermost/types/admin';

import useCopyText from 'components/common/hooks/useCopyText';
import {useUser} from 'components/common/hooks/useUser';
import Avatar from 'components/widgets/users/avatar';

import {getDisplayNameByUser, imageURLForUser} from 'utils/utils';

import type {GlobalState} from 'types/store';

import type {LogObjectWithAdditionalInfo} from './types';
import {formatLogRowTime, formatLogValue, levelGroup} from './utils';

import './log_list.scss';

type Props = {
    log: LogObjectWithAdditionalInfo;
    isExpanded: boolean;
    isFocused: boolean;

    // Arrived in the latest live tail update
    isNew?: boolean;
    onToggleExpand: (log: LogObjectWithAdditionalInfo) => void;
    onFocus: (log: LogObjectWithAdditionalInfo) => void;
    searchTerm: string;
    wrapText: boolean;
    showNode: boolean;

    // The admin's display timezone
    timezone: string;

    // From logRowTimeFormat, shared by every row so the time column keeps one width
    timeFormat: string;
};

// The deprecated silly level has no label, so it shows by name like any level the server doesn't define
const LEVEL_LABELS: Partial<Record<string, MessageDescriptor>> = {
    [LogLevelEnum.PANIC]: defineMessage({id: 'admin.logs.level.panic', defaultMessage: 'Panic'}),
    [LogLevelEnum.FATAL]: defineMessage({id: 'admin.logs.level.fatal', defaultMessage: 'Fatal'}),
    [LogLevelEnum.CRITICAL]: defineMessage({id: 'admin.logs.level.critical', defaultMessage: 'Critical'}),
    [LogLevelEnum.ERROR]: defineMessage({id: 'admin.logs.level.error', defaultMessage: 'Error'}),
    [LogLevelEnum.WARN]: defineMessage({id: 'admin.logs.level.warn', defaultMessage: 'Warn'}),
    [LogLevelEnum.INFO]: defineMessage({id: 'admin.logs.level.info', defaultMessage: 'Info'}),
    [LogLevelEnum.STDLOG]: defineMessage({id: 'admin.logs.level.stdlog', defaultMessage: 'Stdlog'}),
    [LogLevelEnum.DEBUG]: defineMessage({id: 'admin.logs.level.debug', defaultMessage: 'Debug'}),
    [LogLevelEnum.TRACE]: defineMessage({id: 'admin.logs.level.trace', defaultMessage: 'Trace'}),
};

// Fields that link to admin console pages
const ADMIN_LINK_FIELDS: Record<string, string> = {
    team_id: '/admin_console/user_management/teams/',
    channel_id: '/admin_console/user_management/channels/',
};

// Fields where a copy button is useful
const COPYABLE_FIELDS = new Set([
    'user_id', 'team_id', 'channel_id', 'post_id', 'request_id',
    'job_id', 'session_id', 'token_id', 'caller', 'url',
]);

const USER_ID_FIELDS = new Set(['user_id', 'sender_id', 'creator_id', 'bot_id']);

function isUserIdField(key: string): boolean {
    return USER_ID_FIELDS.has(key) || key.endsWith('_user_id');
}

// Mattermost IDs are always 26 lowercase alphanumeric characters
const MM_ID_PATTERN = /^[a-z0-9]{26}$/;

function highlightSearchTerm(text: string, searchTerm: string): React.ReactNode {
    if (!searchTerm) {
        return text;
    }

    const lowerSearch = searchTerm.toLowerCase();
    const parts: React.ReactNode[] = [];
    let remaining = text;
    let key = 0;

    while (remaining.length > 0) {
        const index = remaining.toLowerCase().indexOf(lowerSearch);
        if (index === -1) {
            parts.push(<span key={key++}>{remaining}</span>);
            break;
        }
        if (index > 0) {
            parts.push(<span key={key++}>{remaining.slice(0, index)}</span>);
        }
        parts.push(
            <mark
                key={key++}
                className='LogRow__highlight'
            >
                {remaining.slice(index, index + searchTerm.length)}
            </mark>,
        );
        remaining = remaining.slice(index + searchTerm.length);
    }

    return parts.length === 1 ? parts[0] : <>{parts}</>;
}

const KNOWN_KEYS = new Set(['timestamp', 'level', 'msg', 'caller']);

const COPY_FEEDBACK_TIMEOUT = 2000;

function CopyButton({value}: {value: string}) {
    const intl = useIntl();
    const {copiedRecently, copy} = useCopyText({successCopyTimeout: COPY_FEEDBACK_TIMEOUT});

    const handleCopy = useCallback((e: React.MouseEvent) => {
        e.stopPropagation();
        e.preventDefault();
        copy(value);
    }, [copy, value]);

    return (
        <button
            type='button'
            className='LogRow__copy-btn btn btn-icon btn-xs btn-compact'
            onClick={handleCopy}
            aria-label={intl.formatMessage({id: 'admin.logs.copyToClipboard', defaultMessage: 'Copy to clipboard'})}
        >
            <i className={copiedRecently ? 'icon icon-check' : 'icon icon-content-copy'}/>
        </button>
    );
}

function UserIdValue({value}: {value: string}) {
    const intl = useIntl();
    const user = useUser(value);
    const displayName = useSelector((state: GlobalState) => getDisplayNameByUser(state, user));

    return (
        <span className='LogRow__detail-value LogRow__detail-value--mono'>
            {value}
            <CopyButton value={value}/>
            {user && (
                <span className='LogRow__user'>
                    {'('}
                    <Link
                        className='LogRow__detail-link'
                        to={`/admin_console/user_management/user/${user.id}`}
                        onClick={(e) => e.stopPropagation()}
                        title={intl.formatMessage({id: 'admin.logs.viewInAdmin', defaultMessage: 'View in admin console'})}
                    >
                        <Avatar
                            size='xxs'
                            url={imageURLForUser(user.id, user.last_picture_update)}
                            alt=''
                        />
                        {displayName === user.username ? `@${user.username}` : displayName}
                    </Link>
                    {')'}
                </span>
            )}
        </span>
    );
}

// Value renderer: handles copy buttons and admin deep links
function DetailValue({fieldKey, value}: {fieldKey: string; value: string}) {
    const intl = useIntl();
    if (isUserIdField(fieldKey) && MM_ID_PATTERN.test(value)) {
        return <UserIdValue value={value}/>;
    }

    const isCopyable = COPYABLE_FIELDS.has(fieldKey) || fieldKey.endsWith('_id');
    const adminPath = ADMIN_LINK_FIELDS[fieldKey];
    const isLinkable = adminPath && MM_ID_PATTERN.test(value);

    return (
        <span className='LogRow__detail-value LogRow__detail-value--mono'>
            {isLinkable ? (
                <Link
                    className='LogRow__detail-link'
                    to={adminPath + value}
                    onClick={(e) => e.stopPropagation()}
                    title={intl.formatMessage({id: 'admin.logs.viewInAdmin', defaultMessage: 'View in admin console'})}
                >
                    {value}
                    <i className='icon icon-open-in-new LogRow__detail-link-icon'/>
                </Link>
            ) : (
                value
            )}
            {isCopyable && value && (
                <CopyButton value={value}/>
            )}
        </span>
    );
}

function LogRow({log, isExpanded, isFocused, isNew, onToggleExpand, onFocus, searchTerm, wrapText, showNode, timezone, timeFormat}: Props) {
    const {copiedRecently: copyJsonSuccess, copy: copyJson} = useCopyText({successCopyTimeout: COPY_FEEDBACK_TIMEOUT});
    const {copiedRecently: copyLineSuccess, copy: copyLine} = useCopyText({successCopyTimeout: COPY_FEEDBACK_TIMEOUT});
    const levelLabel = LEVEL_LABELS[log.level];

    // Levels such as fatal or stdlog take their group's color
    const group = levelGroup(log.level);
    const levelClassName = `LogRow__level--${group ?? 'debug'}`;

    const handleClick = useCallback((e: React.MouseEvent<HTMLElement>) => {
        // Finishing a text selection in the row ends with a click, which shouldn't toggle it
        const selection = window.getSelection();
        if (selection && !selection.isCollapsed && e.currentTarget.contains(selection.anchorNode)) {
            return;
        }
        onToggleExpand(log);
    }, [log, onToggleExpand]);

    const handleFocus = useCallback(() => {
        onFocus(log);
    }, [log, onFocus]);

    const handleCopyJson = useCallback((e: React.MouseEvent) => {
        e.stopPropagation();
        copyJson(JSON.stringify(log, undefined, 2));
    }, [copyJson, log]);

    const handleCopyLine = useCallback((e: React.MouseEvent) => {
        e.stopPropagation();
        copyLine(`${log.timestamp} [${log.level?.toUpperCase()}] ${log.msg} (${log.caller})`);
    }, [copyLine, log]);

    const handleKeyDown = useCallback((e: React.KeyboardEvent) => {
        // Ignore events from interactive descendants (buttons, links)
        const target = e.target as HTMLElement;
        if (target !== e.currentTarget && (target.tagName === 'BUTTON' || target.tagName === 'A' || target.tagName === 'INPUT')) {
            return;
        }
        if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            onToggleExpand(log);
        }
        if (e.key === 'c' && !e.ctrlKey && !e.metaKey) {
            copyJson(JSON.stringify(log, undefined, 2));
        }
    }, [copyJson, log, onToggleExpand]);

    const rowClasses = [
        'LogRow',
        'LogRow--compact',
        isExpanded ? 'LogRow--expanded' : '',
        isFocused ? 'LogRow--focused' : '',
        isNew ? 'LogRow--new' : '',
        group === 'error' ? 'LogRow--error-bg' : '',
        group === 'warn' ? 'LogRow--warn-bg' : '',
        wrapText || isExpanded ? 'LogRow--wrap' : 'LogRow--nowrap',
        showNode ? 'LogRow--with-node' : '',
    ].filter(Boolean).join(' ');

    // Collect extra fields (not timestamp, level, msg, caller)
    const extraFields: Array<[string, string]> = [];
    for (const [key, value] of Object.entries(log)) {
        if (!KNOWN_KEYS.has(key) && value != null) {
            extraFields.push([key, formatLogValue(value)]);
        }
    }

    return (
        <div
            className={rowClasses}
            onFocus={handleFocus}
            role='listitem'
            data-level={log.level}
        >
            {/* The row summary is the disclosure control for the details below it */}
            <div
                className='LogRow__main'
                onClick={handleClick}
                onKeyDown={handleKeyDown}
                role='button'
                tabIndex={0}
                aria-expanded={isExpanded}
            >
                <span className={`LogRow__level ${levelClassName}`}>
                    {levelLabel ? <FormattedMessage {...levelLabel}/> : log.level}
                </span>
                <span
                    className='LogRow__timestamp'
                    title={log.timestamp}
                >
                    {formatLogRowTime(log, timezone, timeFormat)}
                </span>
                {showNode && (
                    <span
                        className='LogRow__node'
                        title={log[LogNodeKey]}
                    >
                        {log[LogNodeKey]}
                    </span>
                )}
                <span className='LogRow__message'>
                    {highlightSearchTerm(log.msg || '', searchTerm)}
                </span>
                <span
                    className='LogRow__caller'
                    title={log.caller}
                >
                    {log.caller}
                </span>
                <i
                    className={`icon ${isExpanded ? 'icon-chevron-down' : 'icon-chevron-right'} LogRow__expand-indicator`}
                    aria-hidden='true'
                />
            </div>
            {isExpanded && (
                <div
                    className='LogRow__details'
                    onClick={(e) => e.stopPropagation()}
                >
                    <div className='LogRow__details-core'>
                        <div className='LogRow__detail-item'>
                            <span className='LogRow__detail-label'>
                                <FormattedMessage
                                    id='admin.logs.detail.timestamp'
                                    defaultMessage='Timestamp'
                                />
                            </span>
                            <span className='LogRow__detail-value LogRow__detail-value--mono'>{log.timestamp}</span>
                        </div>
                        <div className='LogRow__detail-item'>
                            <span className='LogRow__detail-label'>
                                <FormattedMessage
                                    id='admin.logs.detail.caller'
                                    defaultMessage='Caller'
                                />
                            </span>
                            <span className='LogRow__detail-value LogRow__detail-value--mono'>
                                {log.caller}
                                <CopyButton value={log.caller}/>
                            </span>
                        </div>
                    </div>

                    {extraFields.length > 0 && (
                        <div className='LogRow__details-extra'>
                            <div className='LogRow__details-grid'>
                                {extraFields.map(([key, value]) => (
                                    <div
                                        className='LogRow__detail-item'
                                        key={key}
                                    >
                                        <span className='LogRow__detail-label'>{key}</span>
                                        <DetailValue
                                            fieldKey={key}
                                            value={value}
                                        />
                                    </div>
                                ))}
                            </div>
                        </div>
                    )}

                    <div className='LogRow__details-actions'>
                        <Button
                            emphasis='tertiary'
                            size='small'
                            onClick={handleCopyJson}
                            leadingIcon={<Icon glyph={copyJsonSuccess ? <CheckIcon/> : <ContentCopyIcon/>}/>}
                        >
                            {copyJsonSuccess ? (
                                <FormattedMessage
                                    id='admin.logs.copied'
                                    defaultMessage='Copied!'
                                />
                            ) : (
                                <FormattedMessage
                                    id='admin.logs.copyJson'
                                    defaultMessage='Copy JSON'
                                />
                            )}
                        </Button>
                        <Button
                            emphasis='tertiary'
                            size='small'
                            onClick={handleCopyLine}
                            leadingIcon={<Icon glyph={copyLineSuccess ? <CheckIcon/> : <ContentCopyIcon/>}/>}
                        >
                            {copyLineSuccess ? (
                                <FormattedMessage
                                    id='admin.logs.copied'
                                    defaultMessage='Copied!'
                                />
                            ) : (
                                <FormattedMessage
                                    id='admin.logs.copyLine'
                                    defaultMessage='Copy log line'
                                />
                            )}
                        </Button>
                    </div>
                </div>
            )}
        </div>
    );
}

export default memo(LogRow);
