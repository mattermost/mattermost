// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useMemo, useState, useEffect, useCallback, useRef} from 'react';
import {useIntl} from 'react-intl';

import {
    CheckIcon,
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
import {isSessionAttributeField} from '@mattermost/types/properties_user';

import {isPropertyFieldSynced} from 'mattermost-redux/utils/property_utils';

import {PLATFORM_ICONS, platformLabels} from 'components/admin_console/session_attributes/platform_icons';
import {getSessionAttrs} from 'components/admin_console/session_attributes/utils';
import * as Menu from 'components/menu';

import {getUserPropertyFieldLabel} from 'utils/properties';

import {SelectedTargetLabel} from './selected_target_label';

import type {Party} from '../recipient';
import {hasControlledAttributeValues, isFieldForRow} from '../shared';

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

    /** Whether the current attribute is a built-in one, which a custom profile
     *  attribute of the same name is not. */
    currentAttributeIsNative?: boolean;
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
}

const AttributeSelectorMenu = ({currentAttribute, currentAttributeObjectType, currentAttributeIsNative, availableAttributes, selectableAttributes, disabled, onChange, menuId, buttonId, autoOpen = false, onMenuOpened, enableUserManagedAttributes, currentParty = 'user', recipientAttributes, recipientUnavailableReason}: AttributeSelectorProps) => {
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

    const recipientOptions = useMemo(() => {
        return (recipientAttributes ?? []).filter(matchesFilter);
    }, [recipientAttributes, matchesFilter]);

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

    const currentRow = useMemo(() => ({attribute: currentAttribute, attribute_object_type: currentAttributeObjectType, isNative: currentAttributeIsNative}), [currentAttribute, currentAttributeObjectType, currentAttributeIsNative]);
    const selectedAttributeObject = useMemo(() => {
        return availableAttributes.find((attr) => isFieldForRow(attr, currentRow));
    }, [currentRow, availableAttributes]);

    let selectedAttributeLabel;
    if (selectedAttributeObject) {
        selectedAttributeLabel = getUserPropertyFieldLabel(selectedAttributeObject);
    } else {
        selectedAttributeLabel = currentAttribute || formatMessage({id: 'admin.access_control.table_editor.selector.select_attribute', defaultMessage: 'Select attribute'});
    }
    const isRecipientRow = currentParty === 'recipient' && Boolean(currentAttribute);
    if (isRecipientRow) {
        selectedAttributeLabel = formatMessage({id: 'admin.access_control.table_editor.selector.recipient_attribute_label', defaultMessage: 'Recipient: {name}'}, {name: selectedAttributeLabel});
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

    const renderOption = (option: UserPropertyField, party: Party = 'user') => {
        const {name} = option;
        const displayName = option.attrs?.display_name;

        // hasSpaces checks the CEL identifier (name), not the display label.
        // New fields cannot have spaces in name but leaving this check for backwards compatibility with grandfathered legacy fields.
        const hasSpaces = name.includes(' ');
        const isSessionAttribute = isSessionAttributeField(option);
        const isNative = option.attrs?.native;
        const isSelected = party === currentParty && isFieldForRow(option, currentRow);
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
                    ) : <span>{name}</span>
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

    const recipientLabel = formatMessage({id: 'admin.access_control.table_editor.selector.recipient', defaultMessage: 'Recipient'});

    return (
        <Menu.Container
            menuButton={{
                id: buttonId,
                class: classNames('btn btn-transparent field-selector-menu-button', {
                    disabled,
                }),
                children: isRecipientRow ? (

                    // The same chip the value side uses for a person's attribute, so a recipient
                    // reads as a reference to someone else rather than the user's own attribute.
                    <WithTooltip title={selectedAttributeLabel}>
                        <SelectedTargetLabel
                            party='recipient'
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
            {recipientAttributes && options.length > 0 && <Menu.Separator/>}
            {recipientAttributes && recipientUnavailableReason && (
                <Menu.Item
                    id='attribute-recipient-unavailable'
                    disabled={true}
                    labels={
                        <>
                            <span>{recipientLabel}</span>
                            <span>{recipientUnavailableReason}</span>
                        </>
                    }
                />
            )}
            {recipientAttributes && !recipientUnavailableReason && recipientOptions.length > 0 && (
                <Menu.SubMenu
                    id='attribute-recipient'
                    menuId={`${menuId}-recipient`}
                    menuAriaLabel={recipientLabel}
                    labels={<span>{recipientLabel}</span>}
                >
                    {recipientOptions.map((option) => renderOption(option, 'recipient'))}
                </Menu.SubMenu>
            )}
        </Menu.Container>
    );
};

export default AttributeSelectorMenu;
