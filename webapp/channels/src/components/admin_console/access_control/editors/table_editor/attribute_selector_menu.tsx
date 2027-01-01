// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useMemo, useState, useEffect, useCallback, useRef} from 'react';
import {useIntl} from 'react-intl';

import {
    AccountOutlineIcon,
    CheckIcon,
    ChevronRightIcon,
    MenuVariantIcon,
    ChevronDownCircleOutlineIcon,
    EmailOutlineIcon,
    FormatListBulletedIcon,
    LinkVariantIcon,
    PoundIcon,
    InformationOutlineIcon,
    SyncIcon,
    ShieldAlertOutlineIcon,
    SortAscendingIcon,
    SitemapIcon,
} from '@mattermost/compass-icons/components';
import type IconProps from '@mattermost/compass-icons/components/props';
import {WithTooltip} from '@mattermost/shared/components/tooltip';
import type {UserPropertyField} from '@mattermost/types/properties_user';
import {SESSION_ATTRIBUTES_OBJECT_TYPE, isSessionAttributeField} from '@mattermost/types/properties_user';

import {isPropertyFieldSynced} from 'mattermost-redux/utils/property_utils';

import {PLATFORM_ICONS, platformLabels} from 'components/admin_console/session_attributes/platform_icons';
import {getSessionAttrs} from 'components/admin_console/session_attributes/utils';
import * as Menu from 'components/menu';

import {getUserPropertyFieldLabel} from 'utils/properties';

import {partyLabelMessages, SelectedTargetLabel} from './selected_target_label';

import type {Party} from '../recipient';
import {hasControlledAttributeValues} from '../shared';

import './selector_menus.scss';

type AttributeLabelProps = {
    displayName: string;
    name: string;
};

const AttributeLabel = ({displayName, name}: AttributeLabelProps) => (
    <span className='attribute-selector-label'>
        <span className='attribute-selector-label__display-name'>{displayName}</span>
        <span className='attribute-selector-label__unique-name'>{name}</span>
    </span>
);

// Define AttributeIcon outside the main component
export const AttributeIcon = (props: IconProps & {attribute?: UserPropertyField}) => {
    const {attribute, ...iconProps} = props;
    if (attribute) {
        const valueType = attribute.attrs?.value_type;
        if (valueType === 'email') {
            return <EmailOutlineIcon {...iconProps}/>;
        }
        if (valueType === 'url') {
            return <LinkVariantIcon {...iconProps}/>;
        }
        if (valueType === 'phone') {
            return <PoundIcon {...iconProps}/>;
        }

        // If no specific value_type, check the field type
        switch (attribute.type) {
        case 'select':
            return <ChevronDownCircleOutlineIcon {...iconProps}/>;
        case 'rank':
            return <SortAscendingIcon {...iconProps}/>;
        case 'graph':
            return <SitemapIcon {...iconProps}/>;
        case 'multiselect':
            return <FormatListBulletedIcon {...iconProps}/>;
        case 'text':
        default:
            return <MenuVariantIcon {...iconProps}/>;
        }
    }
    return <MenuVariantIcon {...iconProps}/>;
};

interface AttributeSelectorProps {
    currentAttribute: string;
    currentAttributeObjectType?: string;
    availableAttributes: UserPropertyField[];

    /** Subset of availableAttributes the menu lists. The current value's label
     *  and icon still resolve from availableAttributes, so a row on an attribute
     *  outside this subset keeps its label. Defaults to availableAttributes. */
    selectableAttributes?: UserPropertyField[];
    disabled: boolean;
    onChange: (attributeId: string, party: Party) => void;
    menuId: string;
    buttonId: string;
    autoOpen?: boolean;
    onMenuOpened?: () => void;
    enableUserManagedAttributes: boolean;

    /** Whose attribute the row reads: the user's (default) or the recipient's. */
    currentParty?: Party;

    /** The recipient's attributes, offered in a "Recipient" submenu. Undefined
     *  hides the submenu: only direct and group message policies can read the
     *  other participant. */
    recipientAttributes?: UserPropertyField[];

    /** Why recipient attributes can't be picked here (for example the policy
     *  grants a channel permission). Shows the submenu entry disabled, with the
     *  reason. */
    recipientUnavailableReason?: string;

    /** Shows a user row as a "User: X" chip, matching recipient rows, when a
     *  policy can name both parties. */
    showUserParty?: boolean;
}

// A CPA attribute and a session attribute can share the same name, so the
// current selection is matched on both name and namespace.
const matchesSelection = (attr: UserPropertyField, name: string, objectType?: string): boolean => {
    return attr.name === name && (attr.object_type || 'user') === (objectType || 'user');
};

const AttributeSelectorMenu = ({currentAttribute, currentAttributeObjectType, availableAttributes, selectableAttributes, disabled, onChange, menuId, buttonId, autoOpen = false, onMenuOpened, enableUserManagedAttributes, currentParty = 'user', recipientAttributes, recipientUnavailableReason, showUserParty = false}: AttributeSelectorProps) => {
    const {formatMessage} = useIntl();
    const [filter, setFilter] = useState('');
    const prevAutoOpen = useRef(false);

    const onFilterChange = useCallback((e: React.ChangeEvent<HTMLInputElement>) => {
        setFilter(e.target.value);
    }, []); // setFilter is stable

    const matchesFilter = useCallback((attr: UserPropertyField) => {
        const q = filter.toLowerCase();
        return (
            attr.name.toLowerCase().includes(q) ||
            getUserPropertyFieldLabel(attr).toLowerCase().includes(q)
        );
    }, [filter]);

    const options = useMemo(() => {
        return (selectableAttributes ?? availableAttributes).filter(matchesFilter);
    }, [selectableAttributes, availableAttributes, matchesFilter]);

    const recipientLabel = formatMessage({id: 'admin.access_control.table_editor.selector.recipient', defaultMessage: 'Recipient'});
    const recipientLabelMatches = filter !== '' && recipientLabel.toLowerCase().includes(filter.toLowerCase());

    // Searching "recipient" lists every recipient attribute, the way the
    // flat results name them ("Recipient: Program").
    const recipientOptions = useMemo(() => {
        const all = recipientAttributes ?? [];
        return recipientLabelMatches ? all : all.filter(matchesFilter);
    }, [recipientAttributes, matchesFilter, recipientLabelMatches]);

    // Native (built-in) attributes and custom profile attributes are shown in
    // separate sections; session attributes get their own section below both.
    const {nativeOptions, customOptions, sessionOptions} = useMemo(() => {
        const native: UserPropertyField[] = [];
        const custom: UserPropertyField[] = [];
        const session: UserPropertyField[] = [];
        for (const attr of options) {
            if (isSessionAttributeField(attr)) {
                session.push(attr);
            } else if (attr.attrs?.native) {
                native.push(attr);
            } else {
                custom.push(attr);
            }
        }
        return {nativeOptions: native, customOptions: custom, sessionOptions: session};
    }, [options]);

    const handleAttributeChange = React.useCallback((attributeId: string, party: Party) => {
        onChange(attributeId, party);
        setFilter(''); // Reset filter after selection
    }, [onChange]); // setFilter is stable, onChange is a dependency

    const selectedAttributeObject = useMemo(() => {
        return availableAttributes.find((attr) => matchesSelection(attr, currentAttribute, currentAttributeObjectType));
    }, [currentAttribute, currentAttributeObjectType, availableAttributes]);

    let selectedAttributeLabel;
    if (selectedAttributeObject) {
        selectedAttributeLabel = getUserPropertyFieldLabel(selectedAttributeObject);
    } else {
        selectedAttributeLabel = currentAttribute || formatMessage({id: 'admin.access_control.table_editor.selector.select_attribute', defaultMessage: 'Select attribute'});
    }
    const isRecipientRow = currentParty === 'recipient' && Boolean(currentAttribute);
    const isUserPartyRow = !isRecipientRow && showUserParty && Boolean(currentAttribute) && currentAttributeObjectType !== SESSION_ATTRIBUTES_OBJECT_TYPE;
    if (isRecipientRow) {
        selectedAttributeLabel = formatMessage(partyLabelMessages.recipient, {name: selectedAttributeLabel});
    } else if (isUserPartyRow) {
        selectedAttributeLabel = formatMessage(partyLabelMessages.user, {name: selectedAttributeLabel});
    }

    useEffect(() => {
        if (autoOpen && !prevAutoOpen.current) {
            const buttonElement = document.getElementById(buttonId);
            buttonElement?.click();
            if (onMenuOpened) {
                onMenuOpened();
            }
        }
        prevAutoOpen.current = autoOpen;
    }, [autoOpen, buttonId, onMenuOpened]);

    // `withParty` names the party on the item ("Recipient: Program"), for
    // search results listed outside their submenu.
    const renderOption = (option: UserPropertyField, party: Party = 'user', withParty = false) => {
        const {name} = option;
        const withPartyName = (label: string) => (withParty ? formatMessage(partyLabelMessages[party], {name: label}) : label);
        const displayName = option.attrs?.display_name ? withPartyName(option.attrs.display_name) : undefined;

        // hasSpaces checks the CEL identifier (name), not the display label.
        // New fields cannot have spaces in name but leaving this check for backwards compatibility with grandfathered legacy fields.
        const hasSpaces = name.includes(' ');
        const isSessionAttribute = isSessionAttributeField(option);
        const isNative = option.attrs?.native;
        const isSelected = party === currentParty && matchesSelection(option, currentAttribute, currentAttributeObjectType);
        const isSynced = isPropertyFieldSynced(option);
        const allowed = isSessionAttribute || isNative || hasControlledAttributeValues(option) || enableUserManagedAttributes;

        const platforms = isSessionAttribute ? getSessionAttrs(option).platforms : [];

        const menuItem = (
            <Menu.Item
                id={party === 'recipient' ? `recipient-attribute-${option.id}` : `attribute-${option.id}`}
                key={option.id}
                role='menuitemradio'
                forceCloseOnSelect={true}
                aria-checked={isSelected}
                onClick={hasSpaces ? undefined : () => handleAttributeChange(option.id, party)}
                labels={
                    displayName ? (
                        <AttributeLabel
                            displayName={displayName}
                            name={name}
                        />
                    ) : <span>{withPartyName(name)}</span>
                }
                disabled={hasSpaces || !allowed}
                leadingElement={
                    <AttributeIcon
                        attribute={option}
                        size={18}
                    />
                }
                trailingElements={(
                    <>
                        {platforms.map((platform) => {
                            const PlatformIcon = PLATFORM_ICONS[platform];
                            if (!PlatformIcon) {
                                return null;
                            }
                            const platformLabel = formatMessage(platformLabels[platform]);
                            return (
                                <WithTooltip
                                    key={platform}
                                    title={platformLabel}
                                >
                                    <span className='attribute-selector-platform-icon'>
                                        <PlatformIcon
                                            size={16}
                                            color='var(--button-bg)'
                                            aria-label={platformLabel}
                                        />
                                    </span>
                                </WithTooltip>
                            );
                        })}
                        {hasSpaces && (
                            <InformationOutlineIcon
                                size={18}
                            />
                        )}
                        {!allowed && !isSynced && (
                            <ShieldAlertOutlineIcon
                                size={18}
                                color='rgba(var(--center-channel-color-rgb), 0.5)'
                            />
                        )}
                        {isSynced && (
                            <SyncIcon
                                size={18}
                                color='rgba(var(--center-channel-color-rgb), 0.5)'
                            />
                        )}
                        {isSelected &&
                            <CheckIcon/>
                        }
                    </>
                )}
            />
        );

        // Determine tooltip content based on conditions
        let tooltipContent = null;
        if (hasSpaces) {
            tooltipContent = formatMessage({
                id: 'admin.access_control.table_editor.attribute_spaces_not_supported',
                defaultMessage: 'CEL is not compatible with variable names containing spaces',
            });
        } else if (!allowed) {
            tooltipContent = formatMessage({
                id: 'admin.access_control.table_editor.not_safe_to_use',
                defaultMessage: 'Values for this attribute are managed by users and should not be used for access control. Link the attribute to AD/LDAP, SAML or OpenID Connect to use it in access policies.',
            });
        } else if (isSynced) {
            tooltipContent = formatMessage({
                id: 'admin.access_control.table_editor.attribute_synced',
                defaultMessage: 'This attribute is synced from an external source',
            });
        }

        // Wrap in tooltip if needed
        if (tooltipContent) {
            return (
                <WithTooltip
                    key={option.id}
                    title={tooltipContent}
                >
                    <div className='menu-item-tooltip-wrapper'>
                        {menuItem}
                    </div>
                </WithTooltip>
            );
        }

        return menuItem;
    };

    // Recipient sits under its own heading, as a step into the recipient's
    // attributes. While searching, its matches are listed flat instead, so
    // they show without opening the step. An unavailable Recipient shows only
    // when it matches the search, like the items above it.
    const showRecipientGroup = Boolean(recipientAttributes) && (recipientUnavailableReason ? (filter === '' || recipientLabelMatches || recipientOptions.length > 0) : recipientOptions.length > 0);
    const recipientItems: React.ReactNode[] = [];
    if (recipientAttributes && showRecipientGroup) {
        if (options.length > 0) {
            recipientItems.push(<Menu.Separator key='recipient-separator'/>);
        }
        recipientItems.push(
            <Menu.Title
                key='recipient-title'
                role='presentation'
            >
                {formatMessage({id: 'admin.access_control.table_editor.selector.dm_gm_header', defaultMessage: 'Direct and group messages', description: 'Section heading in the attribute menu of the access rule table editor, above the Recipient item (the other people in a direct or group message).'})}
            </Menu.Title>,
        );
        if (recipientUnavailableReason) {
            recipientItems.push(
                <Menu.Item
                    id='attribute-recipient-unavailable'
                    key='attribute-recipient-unavailable'
                    disabled={true}
                    leadingElement={<AccountOutlineIcon size={18}/>}
                    labels={
                        <>
                            <span>{recipientLabel}</span>
                            <span>{recipientUnavailableReason}</span>
                        </>
                    }
                />,
            );
        } else if (filter === '') {
            recipientItems.push(
                <Menu.SubMenu
                    id='attribute-recipient'
                    key='attribute-recipient'
                    menuId={`${menuId}-recipient`}
                    menuAriaLabel={recipientLabel}
                    leadingElement={<AccountOutlineIcon size={18}/>}
                    labels={<span>{recipientLabel}</span>}
                    trailingElements={<ChevronRightIcon size={18}/>}
                >
                    {recipientOptions.map((option) => renderOption(option, 'recipient'))}
                </Menu.SubMenu>,
            );
        } else {
            recipientItems.push(...recipientOptions.map((option) => renderOption(option, 'recipient', true)));
        }
    }

    return (
        <Menu.Container
            menuButton={{
                id: buttonId,
                class: classNames('btn btn-transparent field-selector-menu-button', {
                    disabled,
                }),
                children: (isRecipientRow || isUserPartyRow) ? (

                    // The same chip the value side uses for a person's attribute, so a recipient
                    // reads as a reference to someone else rather than the user's own attribute.
                    <WithTooltip title={selectedAttributeLabel}>
                        <SelectedTargetLabel
                            party={isRecipientRow ? 'recipient' : 'user'}
                            field={selectedAttributeObject}
                            fallbackName={currentAttribute}
                        />
                    </WithTooltip>
                ) : (
                    <>
                        <AttributeIcon attribute={selectedAttributeObject}/>
                        <WithTooltip title={selectedAttributeLabel}>
                            <span className='field-selector-menu-button__label'>{selectedAttributeLabel}</span>
                        </WithTooltip>
                    </>
                ),
                dataTestId: 'attributeSelectorMenuButton',
                disabled,
            }}
            menu={{
                id: menuId,
                'aria-label': 'Select attribute',
                className: 'select-attribute-mui-menu',
            }}
        >
            <Menu.InputItem
                key='filter_attributes'
                id='filter_attributes'
                type='text'
                placeholder={formatMessage({id: 'admin.access_control.table_editor.selector.filter_attributes', defaultMessage: 'Search attributes...'})}
                className='attribute-selector-search'
                value={filter}
                onChange={onFilterChange}
            />
            {nativeOptions.length > 0 && (
                <Menu.Title role='presentation'>
                    {formatMessage({id: 'admin.access_control.table_editor.selector.native_attributes', defaultMessage: 'Built-in attributes'})}
                </Menu.Title>
            )}
            {nativeOptions.map((option) => renderOption(option))}
            {nativeOptions.length > 0 && customOptions.length > 0 && <Menu.Separator/>}
            {customOptions.length > 0 && (
                <Menu.Title role='presentation'>
                    {formatMessage({id: 'admin.access_control.table_editor.selector.custom_attributes', defaultMessage: 'Custom attributes'})}
                </Menu.Title>
            )}
            {customOptions.map((option) => renderOption(option))}
            {(nativeOptions.length + customOptions.length) > 0 && sessionOptions.length > 0 && (
                <Menu.Separator/>
            )}
            {sessionOptions.length > 0 && (
                <Menu.Title role='presentation'>
                    {formatMessage({
                        id: 'admin.access_control.table_editor.selector.session_attributes_header',
                        defaultMessage: 'Session attributes',
                    })}
                </Menu.Title>
            )}
            {sessionOptions.map((option) => renderOption(option))}
            {recipientItems}
        </Menu.Container>
    );
};

export default AttributeSelectorMenu;
