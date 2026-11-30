// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useId} from 'react';
import {defineMessages, FormattedMessage, useIntl} from 'react-intl';

import {BellOffOutlineIcon, ChevronRightIcon, ChevronUpIcon, ClockOutlineIcon, ServerOutlineIcon} from '@mattermost/compass-icons/components';
import type {HealthFinding} from '@mattermost/types/health';

import {getHealthFindingSection, isHealthFindingMuted, isHealthFindingNodeLeft} from 'mattermost-redux/utils/health_utils';

import {AreaIcon, AreaLabel} from './area';
import FindingDetail from './finding_detail';
import MuteButton from './mute_button';
import MutedBy from './muted_by';
import {severityMessages, ToneIcon} from './severity';
import Trend from './trend';

type Props = {
    finding: HealthFinding;
    now: number;
    expanded: boolean;
    onToggle: (fingerprint: string) => void;
    onMute?: (fingerprint: string) => void;
    onUnmute?: (fingerprint: string) => void;
    hideArea?: boolean;
    hideSeverity?: boolean;
};

const stateBadges = defineMessages({
    unknown: {id: 'admin.health_dashboard.finding.unknown', defaultMessage: 'Unknown'},
    resolved: {id: 'admin.health_dashboard.finding.resolved', defaultMessage: 'Resolved'},
    nodeLeft: {id: 'admin.health_dashboard.finding.node_left', defaultMessage: 'Server no longer present'},
});

function getBadgeMessage(finding: HealthFinding) {
    if (isHealthFindingNodeLeft(finding)) {
        return stateBadges.nodeLeft;
    }
    switch (finding.state) {
    case 'unknown':
        return stateBadges.unknown;
    case 'resolved':
        return stateBadges.resolved;
    default:
        return severityMessages[finding.severity];
    }
}

const FindingRow = ({finding, now, expanded, onToggle, onMute, onUnmute, hideArea = false, hideSeverity = false}: Props) => {
    const {formatMessage} = useIntl();
    const detailId = useId();

    const tone = getHealthFindingSection(finding);
    const title = finding.title || finding.code;
    const muted = isHealthFindingMuted(finding);
    const nodeLeft = isHealthFindingNodeLeft(finding);

    let message = finding.message;
    if (!message && finding.state === 'unknown') {
        message = formatMessage({
            id: 'admin.health_dashboard.finding.unknown_fallback',
            defaultMessage: 'This check could not run, so its result is unknown.',
        });
    }

    const Chevron = expanded ? ChevronUpIcon : ChevronRightIcon;

    return (
        <li
            className={classNames('HealthFinding', `HealthFinding--${tone}`, {
                'HealthFinding--expanded': expanded,
                'HealthFinding--muted': muted,
                'HealthFinding--nodeLeft': nodeLeft,
            })}
            data-testid={`healthFinding-${finding.fingerprint}`}
        >
            <div className='HealthFinding__summary'>
                <button
                    type='button'
                    className='HealthFinding__header'
                    aria-expanded={expanded}
                    aria-controls={detailId}
                    onClick={() => onToggle(finding.fingerprint)}
                >
                    <span className='HealthFinding__icon'>
                        {nodeLeft ? (
                            <ServerOutlineIcon
                                size={18}
                                color='currentColor'
                                aria-hidden={true}
                            />
                        ) : (
                            <ToneIcon
                                tone={tone}
                                size={18}
                            />
                        )}
                    </span>
                    <span className='HealthFinding__body'>
                        <span className='HealthFinding__title'>
                            {finding.scope ? (
                                <FormattedMessage
                                    id='admin.health_dashboard.finding.title_on_node'
                                    defaultMessage='{title} on {node}'
                                    values={{title, node: finding.scope}}
                                />
                            ) : title}
                        </span>
                        {message && <span className='HealthFinding__message'>{message}</span>}
                        <span className='HealthFinding__meta'>
                            {/* The section heading names the state, but not that the server is gone. */}
                            {(!hideSeverity || nodeLeft) && (
                                <span
                                    className='HealthFinding__badge'
                                    data-testid='healthFindingBadge'
                                >
                                    <FormattedMessage {...getBadgeMessage(finding)}/>
                                </span>
                            )}
                            {!hideArea && (
                                <span
                                    className='HealthFinding__tag'
                                    data-testid='healthFindingArea'
                                >
                                    <AreaIcon
                                        area={finding.area}
                                        size={14}
                                    />
                                    <AreaLabel area={finding.area}/>
                                </span>
                            )}
                            <span className='HealthFinding__tag'>
                                <ClockOutlineIcon
                                    size={14}
                                    color='currentColor'
                                    aria-hidden={true}
                                />
                                <Trend
                                    finding={finding}
                                    now={now}
                                />
                            </span>
                            {muted && (
                                <span
                                    className='HealthFinding__tag'
                                    data-testid='healthFindingMutedBy'
                                >
                                    <BellOffOutlineIcon
                                        size={14}
                                        color='currentColor'
                                        aria-hidden={true}
                                    />
                                    <MutedBy finding={finding}/>
                                </span>
                            )}
                        </span>
                    </span>
                    <Chevron
                        className='HealthFinding__chevron'
                        size={18}
                        color='currentColor'
                        aria-hidden={true}
                    />
                </button>
                {onMute && onUnmute && (
                    <span className='HealthFinding__action'>
                        <MuteButton
                            finding={finding}
                            onMute={onMute}
                            onUnmute={onUnmute}
                        />
                    </span>
                )}
            </div>
            <FindingDetail
                id={detailId}
                finding={finding}
                hidden={!expanded}
            />
        </li>
    );
};

export default React.memo(FindingRow);
