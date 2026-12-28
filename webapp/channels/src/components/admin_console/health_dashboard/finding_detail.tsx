// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {defineMessages, FormattedMessage} from 'react-intl';
import type {MessageDescriptor} from 'react-intl';
import {Link, useHistory} from 'react-router-dom';

import {
    ArrowRightIcon,
    BookOutlineIcon,
    ChevronRightIcon,
    CogOutlineIcon,
    InformationOutlineIcon,
    OpenInNewIcon,
} from '@mattermost/compass-icons/components';
import type {HealthFinding} from '@mattermost/types/health';

import {isHealthFindingNodeLeft} from 'mattermost-redux/utils/health_utils';

import ExternalLink from 'components/external_link';

import FindingText from './finding_text';
import {ExactTime} from './relative_time';
import {severityMessages} from './severity';

const timeMessages = defineMessages({
    firstSeen: {id: 'admin.health_dashboard.detail.first_seen', defaultMessage: 'First detected'},
    firing: {id: 'admin.health_dashboard.detail.firing_since', defaultMessage: 'Open since'},
    unknown: {id: 'admin.health_dashboard.detail.unknown_since', defaultMessage: "Couldn't run since"},
    resolved: {id: 'admin.health_dashboard.detail.resolved_at', defaultMessage: 'Resolved'},
    lastSeen: {id: 'admin.health_dashboard.detail.last_seen', defaultMessage: 'Last seen'},
    muted: {id: 'admin.health_dashboard.detail.muted_at', defaultMessage: 'Muted'},
});

type Props = {
    id: string;
    finding: HealthFinding;
    hidden: boolean;
};

const iconProps = {size: 18, color: 'currentColor', 'aria-hidden': true} as const;

const FindingDetail = ({id, finding, hidden}: Props) => {
    const history = useHistory();
    const details = Object.entries(finding.details ?? {}).sort(([a], [b]) => a.localeCompare(b));
    const consolePath = finding.console_path;
    const hasLinks = Boolean(consolePath || finding.docs_url);

    // state_since resets on every state change, so a firing finding first seen earlier was in another state before.
    const seenEarlier = finding.state === 'firing' && finding.first_seen_at !== finding.state_since;

    // A firing finding's severity is already on its badge or section header.
    const showSeverity = finding.state !== 'firing';

    // The exact times behind the row's relative times and durations, for keyboard and screen
    // reader users who can't open their tooltips.
    const times: Array<[MessageDescriptor, number]> = [];
    if (seenEarlier) {
        times.push([timeMessages.firstSeen, finding.first_seen_at]);
    }
    if (isHealthFindingNodeLeft(finding)) {
        times.push([timeMessages.lastSeen, finding.last_seen_at]);
    } else {
        times.push([timeMessages[finding.state], finding.state_since]);
    }
    if (finding.muted_at) {
        times.push([timeMessages.muted, finding.muted_at]);
    }

    return (
        <div
            id={id}
            className='HealthFinding__detail'
            hidden={hidden}
        >
            {isHealthFindingNodeLeft(finding) && (
                <p className='HealthFinding__detailSection HealthFinding__note'>
                    <InformationOutlineIcon {...iconProps}/>
                    <FormattedMessage
                        id='admin.health_dashboard.detail.node_left'
                        defaultMessage='No running server reports this hostname any more, for example because the server was renamed, replaced or removed. The check no longer runs here, so this does not mean the problem was fixed.'
                    />
                </p>
            )}
            {finding.remediation && (
                <section className='HealthFinding__detailSection'>
                    <h4 className='HealthFinding__detailTitle'>
                        <FormattedMessage
                            id='admin.health_dashboard.detail.remediation'
                            defaultMessage='How to fix it'
                        />
                    </h4>
                    <p><FindingText text={finding.remediation}/></p>
                </section>
            )}
            {hasLinks && (
                <section className='HealthFinding__detailSection'>
                    <h4 className='HealthFinding__detailTitle'>
                        <FormattedMessage
                            id='admin.health_dashboard.detail.resolve'
                            defaultMessage='Resolve here'
                        />
                    </h4>
                    {consolePath && (
                        <Link
                            to={consolePath}
                            className='HealthFinding__link'
                        >
                            <span className='HealthFinding__linkIcon'>
                                <CogOutlineIcon {...iconProps}/>
                            </span>
                            <span className='HealthFinding__linkText'>
                                <FormattedMessage
                                    id='admin.health_dashboard.detail.open_setting'
                                    defaultMessage='Open this setting in the System Console'
                                />
                            </span>
                            <ChevronRightIcon {...iconProps}/>
                        </Link>
                    )}
                    {finding.docs_url && (
                        <ExternalLink
                            href={finding.docs_url}
                            location='health_dashboard_finding_detail'
                            className='HealthFinding__link'
                        >
                            <span className='HealthFinding__linkIcon'>
                                <BookOutlineIcon {...iconProps}/>
                            </span>
                            <span className='HealthFinding__linkText'>
                                <FormattedMessage
                                    id='admin.health_dashboard.detail.read_docs'
                                    defaultMessage='Read the documentation'
                                />
                            </span>
                            <OpenInNewIcon {...iconProps}/>
                        </ExternalLink>
                    )}
                </section>
            )}
            <section className='HealthFinding__detailSection'>
                <h4 className='HealthFinding__detailTitle'>
                    <FormattedMessage
                        id='admin.health_dashboard.detail.details'
                        defaultMessage='Details'
                    />
                </h4>
                <dl className='HealthFinding__details'>
                    {showSeverity && (
                        <>
                            <dt>
                                <FormattedMessage
                                    id='admin.health_dashboard.detail.severity'
                                    defaultMessage='Severity'
                                />
                            </dt>
                            <dd><FormattedMessage {...severityMessages[finding.severity]}/></dd>
                        </>
                    )}
                    {times.map(([label, value]) => (
                        <React.Fragment key={label.id}>
                            <dt><FormattedMessage {...label}/></dt>
                            <dd>
                                <ExactTime
                                    value={value}
                                    useSemanticOutput={true}
                                />
                            </dd>
                        </React.Fragment>
                    ))}
                    {finding.scope && (
                        <>
                            <dt>
                                <FormattedMessage
                                    id='admin.health_dashboard.detail.node'
                                    defaultMessage='Node'
                                />
                            </dt>
                            <dd>{finding.scope}</dd>
                        </>
                    )}
                    {details.map(([key, value]) => (
                        <React.Fragment key={key}>
                            <dt><code>{key}</code></dt>
                            <dd>{value}</dd>
                        </React.Fragment>
                    ))}
                </dl>
            </section>
            {consolePath && (
                <div className='HealthFinding__actions'>
                    <button
                        type='button'
                        className='btn btn-primary'
                        onClick={() => history.push(consolePath)}
                    >
                        <FormattedMessage
                            id='admin.health_dashboard.detail.go_to_setting'
                            defaultMessage='Go to setting'
                        />
                        <ArrowRightIcon {...iconProps}/>
                    </button>
                </div>
            )}
        </div>
    );
};

export default FindingDetail;
