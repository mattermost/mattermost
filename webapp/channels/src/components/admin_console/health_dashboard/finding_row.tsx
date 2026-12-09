// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useId} from 'react';
import {defineMessages, FormattedMessage, useIntl} from 'react-intl';

import {BellOffOutlineIcon, ChevronDownIcon, ChevronUpIcon, ClockOutlineIcon} from '@mattermost/compass-icons/components';
import type {HealthFinding} from '@mattermost/types/health';

import {getHealthFindingTone, isHealthFindingMuted} from 'mattermost-redux/utils/health_utils';

import {AreaIcon, AreaLabel} from './area';
import FindingDetail from './finding_detail';
import FindingText from './finding_text';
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

const badges = {
    ...severityMessages,
    ...defineMessages({
        unknown: {id: 'admin.health_dashboard.finding.unknown', defaultMessage: "Couldn't run"},
        resolved: {id: 'admin.health_dashboard.finding.resolved', defaultMessage: 'Resolved'},
        nodeLeft: {id: 'admin.health_dashboard.finding.node_left', defaultMessage: 'Server no longer present'},
    }),
};

const FindingRow = ({finding, now, expanded, onToggle, onMute, onUnmute, hideArea = false, hideSeverity = false}: Props) => {
    const {formatMessage} = useIntl();
    const detailId = useId();

    const tone = getHealthFindingTone(finding);
    const title = finding.title || finding.code;
    const muted = isHealthFindingMuted(finding);

    let message = finding.message;
    if (!message && finding.state === 'unknown') {
        message = formatMessage({
            id: 'admin.health_dashboard.finding.unknown_fallback',
            defaultMessage: "This check couldn't run, and the server didn't say why.",
        });
    }

    const Chevron = expanded ? ChevronUpIcon : ChevronDownIcon;

    return (
        <li
            className={classNames('HealthFinding', `HealthFinding--${tone}`, {
                'HealthFinding--expanded': expanded,
                'HealthFinding--muted': muted,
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
                        <ToneIcon
                            tone={tone}
                            size={18}
                        />
                    </span>
                    <span className='HealthFinding__body'>
                        <span className='HealthFinding__title'>
                            {finding.scope ? (
                                <FormattedMessage
                                    id='admin.health_dashboard.finding.title_on_node'
                                    defaultMessage='{title} on {node}'
                                    values={{title, node: finding.scope}}
                                />
                            ) : (
                                title
                            )}
                        </span>
                        {message && (
                            <span className='HealthFinding__message'>
                                <FindingText
                                    text={message}
                                    links={false}
                                />
                            </span>
                        )}
                        <span className='HealthFinding__meta'>
                            {/* The section heading names the state, but not that the server is gone. */}
                            {(!hideSeverity || tone === 'nodeLeft') && (
                                <span
                                    className='HealthFinding__badge'
                                    data-testid='healthFindingBadge'
                                >
                                    <FormattedMessage {...badges[tone]} />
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
                                    <AreaLabel area={finding.area} />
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
                                    <MutedBy finding={finding} />
                                </span>
                            )}
                        </span>
                    </span>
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

                {/* Mute can't be nested in the header button, so the chevron after it is a pointer-only copy of that toggle. */}
                <button
                    type='button'
                    className='HealthFinding__chevron'
                    tabIndex={-1}
                    aria-hidden={true}
                    onClick={() => onToggle(finding.fingerprint)}
                >
                    <Chevron
                        size={18}
                        color='currentColor'
                    />
                </button>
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
