// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useId, useState} from 'react';

import {ChevronRightIcon} from '@mattermost/compass-icons/components';
import {Icon} from '@mattermost/compass-ui/components/icon';

type Props = {
    title: React.ReactNode;
    detail?: React.ReactNode;
    onOpen?: () => void;
    children: React.ReactNode;
};

// Compass has no collapsible component yet, so this follows its written spec.
export default function Collapsible({title, detail, onOpen, children}: Props) {
    const id = useId();
    const [open, setOpen] = useState(false);

    const toggle = () => {
        if (!open) {
            onOpen?.();
        }
        setOpen(!open);
    };

    return (
        <div className='PluginApprovalsCollapsible'>
            <button
                type='button'
                className='PluginApprovalsCollapsible__header'
                aria-expanded={open}
                aria-controls={id}
                onClick={toggle}
            >
                <span className={open ? 'PluginApprovalsCollapsible__chevron PluginApprovalsCollapsible__chevron--open' : 'PluginApprovalsCollapsible__chevron'}>
                    <Icon
                        size='16'
                        glyph={<ChevronRightIcon/>}
                    />
                </span>
                <span className='PluginApprovalsCollapsible__title'>{title}</span>
                {detail && <span className='PluginApprovalsCollapsible__detail'>{detail}</span>}
            </button>
            <div
                id={id}
                className={open ? 'PluginApprovalsCollapsible__region PluginApprovalsCollapsible__region--open' : 'PluginApprovalsCollapsible__region'}
                inert={!open}
            >
                <div className='PluginApprovalsCollapsible__clip'>
                    <div className='PluginApprovalsCollapsible__body'>{children}</div>
                </div>
            </div>
        </div>
    );
}
