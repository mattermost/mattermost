// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {memo, useEffect, useRef} from 'react';
import {useIntl} from 'react-intl';
import {CSSTransition} from 'react-transition-group';

import MobileRightDrawerItems from './mobile_sidebar_right_items';

import type {PropsFromRedux} from './index';
import './mobile_sidebar_right.scss';

const TRANSITION_TIMEOUT = 300; // in ms

type Props = PropsFromRedux;

const MobileRightDrawer = ({
    isOpen,
    currentUser,
}: Props) => {
    const {formatMessage} = useIntl();
    const sidebarRef = useRef<HTMLDivElement>(null);
    const drawerRef = useRef<HTMLDivElement>(null);

    useEffect(() => {
        if (isOpen && sidebarRef.current) {
            // The drawer is still off-screen as it starts sliding in, so a scrolling focus would scroll
            // .main-wrapper (overflow: hidden, but still scrollable) sideways and leave the drawer off to the left.
            sidebarRef.current.focus({preventScroll: true});
        }
    }, [isOpen]);

    if (!currentUser) {
        return null;
    }

    return (
        <div
            ref={sidebarRef}
            className={classNames('sidebar--menu', {'move--left': isOpen})}
            id='sidebar-menu'
            tabIndex={-1}
            role='dialog'
            aria-modal='true'
            aria-label={formatMessage({id: 'accessibility.mobile_menu', defaultMessage: 'Mobile menu'})}
        >
            <div className='nav-pills__container mobile-main-menu'>
                <CSSTransition
                    in={isOpen}
                    nodeRef={drawerRef}
                    enter={true}
                    exit={true}
                    mountOnEnter={true}
                    unmountOnExit={true}
                    timeout={TRANSITION_TIMEOUT}
                >
                    <div ref={drawerRef}>
                        <MobileRightDrawerItems/>
                    </div>
                </CSSTransition>
            </div>
        </div>
    );
};

export default memo(MobileRightDrawer);
