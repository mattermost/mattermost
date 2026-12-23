// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {memo, useEffect, useRef} from 'react';
import {useIntl} from 'react-intl';
import {useDispatch} from 'react-redux';
import {CSSTransition} from 'react-transition-group';

import {CloseIcon} from '@mattermost/compass-icons/components';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {IconButton} from '@mattermost/compass-ui/components/icon-button';

import {closeMenu} from 'actions/views/rhs';

import Constants from 'utils/constants';
import {isKeyPressed} from 'utils/keyboard';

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
    const dispatch = useDispatch();
    const sidebarRef = useRef<HTMLDivElement>(null);
    const drawerRef = useRef<HTMLDivElement>(null);
    const openerRef = useRef<HTMLElement | null>(null);

    useEffect(() => {
        if (isOpen && sidebarRef.current) {
            openerRef.current = document.activeElement as HTMLElement | null;

            // The drawer is still off-screen as it starts sliding in, so a scrolling focus would scroll
            // .main-wrapper (overflow: hidden, but still scrollable) sideways and leave the drawer off to the left.
            sidebarRef.current.focus({preventScroll: true});
        }
    }, [isOpen]);

    const close = () => {
        dispatch(closeMenu());
        openerRef.current?.focus();
    };

    const handleKeyDown = (e: React.KeyboardEvent<HTMLDivElement>) => {
        if (isOpen && !e.defaultPrevented && isKeyPressed(e, Constants.KeyCodes.ESCAPE)) {
            e.preventDefault();
            close();
        }
    };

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
            onKeyDown={handleKeyDown}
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
                        <div className='sidebar--menu__header'>
                            <IconButton
                                size='medium'
                                style='inverted'
                                icon={<Icon glyph={<CloseIcon/>}/>}
                                onClick={close}
                                aria-label={formatMessage({id: 'generic.close', defaultMessage: 'Close'})}
                            />
                        </div>
                        <MobileRightDrawerItems/>
                    </div>
                </CSSTransition>
            </div>
        </div>
    );
};

export default memo(MobileRightDrawer);
