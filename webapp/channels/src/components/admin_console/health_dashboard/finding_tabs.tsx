// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useRef} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import type {MessageDescriptor} from 'react-intl';

import {HEALTH_FINDING_TABS} from 'mattermost-redux/utils/health_utils';
import type {HealthFindingTab} from 'mattermost-redux/utils/health_utils';

import Constants from 'utils/constants';
import {defineMessage} from 'utils/define_message';
import {isKeyPressed} from 'utils/keyboard';

import {severityMessages, stateMessages, ToneIcon} from './severity';

const {KeyCodes} = Constants;

export function tabId(prefix: string, tab: HealthFindingTab) {
    return `${prefix}-tab-${tab}`;
}

const tabMessages: Record<HealthFindingTab, MessageDescriptor> = {
    open: defineMessage({id: 'admin.health_dashboard.tab.open', defaultMessage: 'Open'}),
    ...severityMessages,
    ...stateMessages,
};

type Props = {
    idPrefix: string;
    panelId: string;

    // Null while the muted findings are shown instead of a tab.
    active: HealthFindingTab | null;
    counts: Record<HealthFindingTab, number>;
    onChange: (tab: HealthFindingTab) => void;
};

const FindingTabs = ({idPrefix, panelId, active, counts, onChange}: Props) => {
    const {formatMessage} = useIntl();
    const buttons = useRef<Partial<Record<HealthFindingTab, HTMLButtonElement | null>>>({});

    const select = (tab: HealthFindingTab) => {
        onChange(tab);
        buttons.current[tab]?.focus();
    };

    const handleKeyDown = (e: React.KeyboardEvent) => {
        const index = active ? HEALTH_FINDING_TABS.indexOf(active) : 0;
        const last = HEALTH_FINDING_TABS.length - 1;

        let next: number;
        if (isKeyPressed(e, KeyCodes.RIGHT)) {
            next = index === last ? 0 : index + 1;
        } else if (isKeyPressed(e, KeyCodes.LEFT)) {
            next = index === 0 ? last : index - 1;
        } else if (isKeyPressed(e, KeyCodes.HOME)) {
            next = 0;
        } else if (isKeyPressed(e, KeyCodes.END)) {
            next = last;
        } else {
            return;
        }

        e.preventDefault();
        select(HEALTH_FINDING_TABS[next]);
    };

    return (
        <div
            role='tablist'
            className='HealthDashboard__tabs'
            aria-label={formatMessage({id: 'admin.health_dashboard.tabs.label', defaultMessage: 'Filter findings'})}
        >
            {HEALTH_FINDING_TABS.map((tab) => {
                const selected = tab === active;
                return (
                    <button
                        key={tab}
                        ref={(element) => {
                            buttons.current[tab] = element;
                        }}
                        id={tabId(idPrefix, tab)}
                        type='button'
                        role='tab'
                        aria-selected={selected}
                        aria-controls={active ? panelId : undefined}
                        tabIndex={selected || (!active && tab === 'open') ? 0 : -1}
                        className={classNames('HealthDashboard__tab', `HealthDashboard__tab--${tab}`, {
                            'HealthDashboard__tab--active': selected,
                            'HealthDashboard__tab--empty': counts[tab] === 0,
                        })}
                        onClick={() => onChange(tab)}
                        onKeyDown={handleKeyDown}
                    >
                        {tab !== 'open' && <ToneIcon tone={tab}/>}
                        <FormattedMessage {...tabMessages[tab]}/>
                        <span className='HealthDashboard__count'>{counts[tab]}</span>
                    </button>
                );
            })}
        </div>
    );
};

export default FindingTabs;
