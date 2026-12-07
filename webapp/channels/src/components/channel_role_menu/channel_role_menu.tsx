// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useCallback, useState} from 'react';
import type {ReactNode} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {AlertOutlineIcon, CheckIcon, DotsVerticalIcon} from '@mattermost/compass-icons/components';
import {Dropdown} from '@mattermost/compass-ui/components/dropdown';
import {ErrorMessage} from '@mattermost/compass-ui/components/error-message';
import {Icon} from '@mattermost/compass-ui/components/icon';

import * as Menu from 'components/menu';

import {roleLabels} from './channel_roles';
import type {ChannelRole} from './channel_roles';

import './channel_role_menu.scss';

export type ChannelRoleMenuItem = {
    role: ChannelRole;

    /** Secondary line under the role. For an unavailable option this is the reason it can't be chosen. */
    hint: ReactNode;
    selected: boolean;
    unavailable?: boolean;

    /** Consequence of choosing this option, shown as a warning under the hint. */
    warning?: ReactNode;
};

export type ChannelRoleMenuRemoveItem = {
    label: ReactNode;
    testId: string;
    onSelect: () => Promise<string | undefined>;
};

type Props = {
    id: string;

    /** `role` shows the current role on the trigger. `actions` is an icon-only menu that holds just the remove item. */
    variant?: 'role' | 'actions';
    value?: ChannelRole;
    items?: ChannelRoleMenuItem[];
    triggerAriaLabel: string;
    menuAriaLabel: string;
    disabled?: boolean;
    onSelect?: (role: ChannelRole) => Promise<string | undefined>;
    remove?: ChannelRoleMenuRemoveItem;
};

const ActionsMenuTrigger = Menu.createMenuIconButtonTrigger({size: 'small', padding: 'compact'});

function RoleMenuTrigger({children, className, ...props}: Menu.MenuButtonComponentProps) {
    const expanded = props['aria-expanded'] === true || props['aria-expanded'] === 'true';

    return (
        <Dropdown
            {...props}
            className={classNames('ChannelRoleMenu__trigger', className) || undefined}
            size='small'
            padding='compact'
            isOpen={expanded}
        >
            {children}
        </Dropdown>
    );
}

/**
 * Single-choice role picker. The trigger shows the current role; the menu lists each role with a one-line hint,
 * checks the selected one and keeps unavailable roles focusable with the reason they can't be chosen.
 * An option can carry a warning, which is part of the option's text so screen readers read it with the role.
 * The menu stays open while a change is saved and shows the error when it fails.
 */
export default function ChannelRoleMenu({id, variant = 'role', value, items = [], triggerAriaLabel, menuAriaLabel, disabled, onSelect, remove}: Props) {
    const {formatMessage} = useIntl();
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState<string>();

    // Closing is requested by flipping the controlled flag to false and released as soon as the user reopens the menu.
    const [closeRequest, setCloseRequest] = useState<false | undefined>(undefined);

    const run = useCallback(async (action: () => Promise<string | undefined>) => {
        if (busy) {
            return;
        }

        setBusy(true);
        setError(undefined);
        const message = await action();
        setBusy(false);

        if (message) {
            setError(message);
            return;
        }
        setCloseRequest(false);
    }, [busy]);

    const handleToggle = useCallback((open: boolean) => {
        if (open) {
            setCloseRequest(undefined);
            setError(undefined);
        }
    }, []);

    const menuItems = items.map((item) => {
        const label = formatMessage(roleLabels[item.role]);

        return (
            <Menu.Item
                key={item.role}
                id={`${id}-${item.role}`}
                data-testid={`channelRoleOption-${item.role}`}
                role='menuitemradio'
                aria-checked={item.selected}
                aria-disabled={item.unavailable ? true : undefined}
                selected={item.selected}
                labels={(
                    <>
                        <span className={classNames({ChannelRoleMenu__unavailable: item.unavailable})}>{label}</span>
                        <span className='ChannelRoleMenu__secondary'>
                            <span>{item.hint}</span>
                            {item.warning && (
                                <span className='ChannelRoleMenu__warning'>
                                    <span
                                        className='ChannelRoleMenu__warningIcon'
                                        aria-hidden={true}
                                    >
                                        <Icon
                                            glyph={<AlertOutlineIcon/>}
                                            size='12'
                                        />
                                    </span>
                                    <span className='ChannelRoleMenu__warningText'>{item.warning}</span>
                                </span>
                            )}
                        </span>
                    </>
                )}
                trailingElements={item.selected ? <Icon glyph={<CheckIcon/>}/> : undefined}
                onClick={item.unavailable ? undefined : () => {
                    if (item.selected) {
                        setCloseRequest(false);
                        return;
                    }
                    run(() => onSelect!(item.role));
                }}
            />
        );
    });

    if (remove) {
        if (menuItems.length > 0) {
            menuItems.push(<Menu.Separator key='separator'/>);
        }
        menuItems.push(
            <Menu.Item
                key='remove'
                id={`${id}-remove`}
                data-testid={remove.testId}
                isDestructive={true}
                disableCloseOnSelect={true}
                labels={<span>{remove.label}</span>}
                onClick={() => run(remove.onSelect)}
            />,
        );
    }

    const isActionsMenu = variant === 'actions';

    return (
        <Menu.Container
            menuButton={{
                id,
                as: isActionsMenu ? ActionsMenuTrigger : RoleMenuTrigger,
                disabled,
                'aria-label': triggerAriaLabel,
                children: isActionsMenu ? <Icon glyph={<DotsVerticalIcon/>}/> : <FormattedMessage {...roleLabels[value!]}/>,
            }}
            menuButtonTooltip={isActionsMenu ? {text: triggerAriaLabel} : undefined}
            menu={{
                id: `${id}-menu`,
                'aria-label': menuAriaLabel,
                compass: true,
                isMenuOpen: closeRequest,
                onToggle: handleToggle,
                disabledItemsFocusable: true,
            }}
            menuFooter={error ? (
                <div className='ChannelRoleMenu__error'>
                    <ErrorMessage
                        role='alert'
                        message={error}
                    />
                </div>
            ) : undefined}
            anchorOrigin={{vertical: 'bottom', horizontal: 'right'}}
            transformOrigin={{vertical: 'top', horizontal: 'right'}}
        >
            {menuItems}
        </Menu.Container>
    );
}
