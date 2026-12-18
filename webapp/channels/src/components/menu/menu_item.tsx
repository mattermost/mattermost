// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import MuiMenuItem from '@mui/material/MenuItem';
import type {MenuItemProps as MuiMenuItemProps} from '@mui/material/MenuItem';
import MuiMenuList from '@mui/material/MenuList';
import {styled} from '@mui/material/styles';
import cloneDeep from 'lodash/cloneDeep';
import React, {
    Children,
    forwardRef,
    isValidElement,
    useContext,
    useRef,
} from 'react';
import type {
    ReactElement,
    ReactNode,
    KeyboardEvent,
    MouseEvent,
    AriaRole,
} from 'react';
import {useSelector} from 'react-redux';

import {MenuItem as CompassMenuItem} from '@mattermost/compass-ui/components/menu-item';

import {getIsMobileView} from 'selectors/views/browser';

import Constants, {EventTypes} from 'utils/constants';
import {isKeyPressed} from 'utils/keyboard';

import {InsideMenuListContext, MenuContext, SubMenuContext} from './menu_context';

export interface Props extends MuiMenuItemProps {

    /**
     * To support quick recognition of menu item. Could be icon, avatar or emoji.
     */
    leadingElement?: ReactNode;

    /**
     * There can be two labels for a menu item - primaryLabel and secondaryLabel.
     * If only one element is passed, it will be primaryLabel. And if another element is passed, it will be secondaryLabel.
     * @example
     * <Menu.Item labels={<FormattedMessage id="primary.label" defaultMessage="primary Label"/>}/>
     *
     * @example
     * <Menu.Item labels={
     *  <>
     *   <FormattedMessage id="primary.label" defaultMessage="primary Label"/>
     *   <FormattedMessage id="secondary.label" defaultMessage="secondary Label"/>
     * </>
     * }/>
     *
     * @note
     * Wraps the labels with element such as span, div etc. to support styling instead of passing text node directly.
     */
    labels: ReactElement<any>;

    /**
     * for some cases we have explicit requirement for labels to be in row instead of stack
     */
    isLabelsRowLayout?: boolean;

    /**
     * The meta data element to display extra information about menu item. Could be chevron, shortcut or badge.
     * It is formed with subMenuDetail and trailingElement. If only one is passed, it will be tailingElement. If two are
     * passed, first will be subMenuDetail and second will be trailingElement.
     *
     * @example
     * <Menu.Item trailingElements={<ChevronRightIcon/>}/>
     *
     * @example
     * <Menu.Item trailingElements={
     *  <>
     *   <FormattedMessage id="submenu.detail" defaultMessage="submenu detail"/>
     *   <ChevronRightIcon/>
     * </>
     * }/>
     */
    trailingElements?: ReactNode;

    /**
     * For actions of menu item that are destructive in nature and harder to undo.
     */
    isDestructive?: boolean;

    onClick?: (event: MouseEvent<HTMLLIElement> | KeyboardEvent<HTMLLIElement>) => void;

    role?: AriaRole;

    forceCloseOnSelect?: boolean;

    /**
     * When true, selecting this item will not close the menu.
     * Inverse of forceCloseOnSelect for non-checkbox/radio roles.
     */
    disableCloseOnSelect?: boolean;

    /**
     * Used when rendering as an external link (component={ExternalLink}).
     */
    href?: string;
    location?: string;

    /**
     * ONLY to support submenus. Avoid passing children to this component. Support for children is only added to support submenus.
     */
    children?: ReactNode;
}

/**
 * The props for the first menu item to be passed in.
 * @example
 * <Menu.Container>
 *     <WrapperOfMenuFirstItem/> <-- Container passes the props to the first item
 *     <Menu.Item/>
 * </Menu.Container>
 */
export type FirstMenuItemProps = Omit<
    Props,
    'onClick' |
    'leadingElement' |
    'labels' |
    'trailingElements' |
    'isDestructive' |
    'isLabelsRowLayout' |
    'children'
>;

/**
 * To be used as a child of Menu component.
 * Checkout Compass's Menu Item(compass.mattermost.com) for terminology, styling and usage guidelines.
 *
 * @example <caption>Using a menu in a component</caption>
 * <Menu.Container>
 *     <Menu.Item/>
 * </Menu.Container>
 * @example <caption>Wrapping a menu item in another component</caption>
 * // Remember to pass all unused props into the Menu.Item to ensure MUI props for a11y are passed properly
 * const ConsoleLogItem = ({message, ...otherProps}) => ({
 *     <Menu.Item
 *         onClick={() => console.log(message)}
 *         {...otherProps}
 *     />
 * });
 *
 */
export const MenuItem = forwardRef<HTMLLIElement, Props>((props, ref) => {
    const {
        leadingElement,
        labels,
        trailingElements,
        isDestructive,
        isLabelsRowLayout,
        children,
        onClick,
        role = 'menuitem',
        forceCloseOnSelect = false,
        disableCloseOnSelect = false,
        ...otherProps
    } = props;

    const menuContext = useContext(MenuContext);
    const subMenuContext = useContext(SubMenuContext);
    const insideMenuList = useContext(InsideMenuListContext);

    const isMobileView = useSelector(getIsMobileView);

    // MUI ButtonBase calls both onKeyDown and onClick with the same
    // keydown event for Enter, so handleClick runs twice per activation.
    // Dedupe by native event identity — no timing hacks needed, and the
    // ref is naturally cleared when a new event comes through.
    const lastHandledEventRef = useRef<Event | null>(null);

    function handleClick(event: MouseEvent<HTMLElement> | KeyboardEvent<HTMLElement>) {
        if (isCorrectKeyPressedOnMenuItem(event)) {
            // Closing on keydown unmounts an <a> before the browser can follow href.
            // Activate the link first; the resulting click event closes the menu.
            if (event.type === EventTypes.KEY_DOWN && event.currentTarget instanceof HTMLAnchorElement && event.currentTarget.hasAttribute('href')) {
                event.preventDefault();
                event.currentTarget.click();
                return;
            }

            // If the menu item is a checkbox or radio button, we don't want to close the menu when it is clicked.
            // unless forceCloseOnSelect is set to true.
            // see https://www.w3.org/WAI/ARIA/apg/patterns/menubar/
            if (disableCloseOnSelect || (isRoleCheckboxOrRadio(role) && !forceCloseOnSelect)) {
                event.stopPropagation();
            } else {
                // close submenu first if it is open
                if (subMenuContext.close) {
                    subMenuContext.close();
                }

                // And then close the menu
                if (menuContext.close) {
                    menuContext.close();
                }
            }

            if (onClick && event.nativeEvent !== lastHandledEventRef.current) {
                lastHandledEventRef.current = event.nativeEvent;

                // Execute immediately when the menu isn't closing on select
                // (mobile modal, checkbox/radio, or disableCloseOnSelect). Compass menus
                // are popovers on a phone as well, so they close like on desktop.
                // Otherwise defer to after the close animation.
                if ((isMobileView && !menuContext.compass) || isRoleCheckboxOrRadio(role) || disableCloseOnSelect) {
                    onClick(event as MouseEvent<HTMLLIElement>);
                } else {
                    // Clone the event since we delay the click handler until after the menu has closed.
                    const clonedEvent = cloneDeep(event);

                    menuContext.addOnClosedListener(() => {
                        onClick(clonedEvent as MouseEvent<HTMLLIElement>);
                    });
                }
            }
        }
    }

    // When both primary and secondary labels are passed, we need to apply minor changes to the styling. Check below in styled component for more details.
    // we count after converting to array as it removes falsy values from labels.props.children
    const hasSecondaryLabel = labels &&
        labels.props &&
        labels.props.children &&
        Children.count(Children.toArray(labels.props.children)) === 2;

    if (menuContext.compass) {
        return renderCompassMenuItem({
            labels,
            hasSecondaryLabel,
            leadingElement,
            trailingElements,
            isDestructive,
            role,
            otherProps,
            children,
            onKeyDown: (event) => {
                if (otherProps.onKeyDown) {
                    otherProps.onKeyDown(event as unknown as KeyboardEvent<HTMLLIElement>);
                    return;
                }

                // A native button also clicks on Enter/Space. Handle it once here,
                // and keep Space from being treated as menu typeahead.
                if (isKeyPressed(event, Constants.KeyCodes.ENTER) || isKeyPressed(event, Constants.KeyCodes.SPACE)) {
                    event.preventDefault();
                    event.stopPropagation();
                }
                handleClick(event);
            },
            onClick: handleClick,
            ref,
        });
    }

    const menuItem = (
        <MenuItemStyled
            ref={ref}
            disableRipple={true}
            disableTouchRipple={true}
            isDestructive={isDestructive}
            hasSecondaryLabel={hasSecondaryLabel}
            isLabelsRowLayout={isLabelsRowLayout}
            onClick={handleClick}
            onKeyDown={handleClick}
            role={role}
            {...otherProps}
        >
            {leadingElement && <div className='leading-element'>{leadingElement}</div>}
            <div className='label-elements'>{labels}</div>
            {trailingElements && <div className='trailing-elements'>{trailingElements}</div>}
            {children}
        </MenuItemStyled>
    );

    if (insideMenuList) {
        return menuItem;
    }

    return (
        <InsideMenuListContext.Provider value={true}>
            <MuiMenuList
                component='div'
                role='none'
                disablePadding={true}
            >
                {menuItem}
            </MuiMenuList>
        </InsideMenuListContext.Provider>
    );
});
MenuItem.displayName = 'MenuItem';

interface MenuItemStyledProps extends MuiMenuItemProps {
    isDestructive?: boolean;
    hasSecondaryLabel?: boolean;
    isLabelsRowLayout?: boolean;
}

export const MenuItemStyled = styled(MuiMenuItem, {
    shouldForwardProp: (prop) => prop !== 'isDestructive' &&
        prop !== 'hasSecondaryLabel' && prop !== 'isLabelsRowLayout',
})<MenuItemStyledProps>(
    ({isDestructive = false, hasSecondaryLabel = false, isLabelsRowLayout = false}) => {
        const hasOnlyPrimaryLabel = !hasSecondaryLabel;
        const isRegular = !isDestructive;

        return ({
            '&.MuiMenuItem-root': {
                fontFamily: '"Open Sans", sans-serif',
                color: isRegular ? 'var(--center-channel-color)' : 'var(--error-text)',
                padding: '6px 20px',
                display: 'flex',
                flexDirection: 'row',
                flexWrap: 'nowrap',
                justifyContent: 'flex-start',
                alignItems: hasOnlyPrimaryLabel || isLabelsRowLayout ? 'center' : 'flex-start',
                minHeight: '36px',

                // aria expanded to add the active styling on parent sub menu item
                '&.Mui-active, &[aria-expanded="true"]': {
                    'background-color': isRegular ? 'rgba(var(--button-bg-rgb), 0.08)' : 'background-color: rgba(var(--error-text-color-rgb), 0.16)',
                },

                '&:hover': {
                    backgroundColor: isRegular ? 'rgba(var(--center-channel-color-rgb), 0.08)' : 'var(--error-text)',
                    color: isDestructive && 'var(--button-color)',
                },

                '&.Mui-disabled': {
                    color: 'rgba(var(--center-channel-color-rgb), 0.32)',
                },

                // MUI never marks a disabled item Mui-focusVisible, but a menu with disabledItemsFocusable lets the
                // arrow keys land on one. It still needs the focus ring: WCAG 2.4.7 asks that "each item receiving
                // focus has a visible indicator", and 1.4.11 exempts inactive components from contrast, not their
                // focus indicator.
                // - https://www.w3.org/WAI/WCAG22/Understanding/focus-visible.html
                // - https://www.w3.org/WAI/WCAG22/Understanding/non-text-contrast.html
                // MUI dims a disabled item with opacity, which would dim its focus ring too; its text is already dimmed
                // by color.
                '&.Mui-disabled:focus-visible': {
                    opacity: 1,
                    boxShadow: isRegular ? '0 0 0 2px var(--sidebar-text-active-border) inset' : '0 0 0 2px rgba(var(--button-color-rgb), 0.16) inset',
                },

                '&.Mui-focusVisible': {
                    boxShadow: isRegular ? '0 0 0 2px var(--sidebar-text-active-border) inset' : '0 0 0 2px rgba(var(--button-color-rgb), 0.16) inset',
                    backgroundColor: isRegular ? 'var(--center-channel-bg)' : 'var(--error-text)',
                    color: isDestructive && 'var(--button-color)',
                },
                '&.Mui-focusVisible .label-elements>:last-child, &.Mui-focusVisible .label-elements>:first-child, &.Mui-focusVisible .label-elements>:only-child': {
                    color: isDestructive && 'var(--button-color)',
                },
                '&.Mui-focusVisible .leading-element, &.Mui-focusVisible .trailing-elements': {
                    color: isDestructive && 'var(--button-color)',
                },

                '&>.leading-element': {
                    width: '18px',
                    height: '18px',
                    marginInlineEnd: '10px',
                    color: isRegular ? 'rgba(var(--center-channel-color-rgb), 0.64)' : 'var(--error-text)',
                },
                '&:hover .leading-element': {
                    color: isRegular ? 'rgba(var(--center-channel-color-rgb), 0.8)' : 'var(--button-color)',
                },

                '&>.label-elements': {
                    display: 'flex',
                    flex: '1 0 auto',
                    flexDirection: 'column',
                    justifyContent: 'center',
                    alignItems: 'flex-start',
                    flexWrap: 'nowrap',
                    alignSelf: 'stretch',
                    fontWeight: 400,
                    textAlign: 'start',
                    gap: '4px',
                    lineHeight: '16px',
                },

                '&>.label-elements>:last-child': {
                    fontSize: '12px',
                    color: isRegular ? 'rgba(var(--center-channel-color-rgb), 0.75)' : 'var(--error-text)',
                },
                '&:hover .label-elements>:last-child': {
                    color: isDestructive && 'var(--button-color)',
                },

                '&>.label-elements>:first-child, &>.label-elements>:only-child': {
                    fontSize: '14px',
                    color: isRegular ? 'var(--center-channel-color)' : 'var(--error-text)',
                },
                '&:hover .label-elements>:first-child, &:hover .label-elements>:only-child': {
                    color: isDestructive && 'var(--button-color)',
                },

                '&>.trailing-elements': {
                    display: 'flex',
                    flexDirection: 'row',
                    flexWrap: 'nowrap',
                    justifyContent: 'flex-end',
                    color: isRegular ? 'rgba(var(--center-channel-color-rgb), 0.75)' : 'var(--error-text)',
                    marginInlineStart: '24px',
                    gap: '4px',
                    fontSize: '12px',
                    lineHeight: '16px',
                    alignItems: 'center',
                },
                '&:hover .trailing-elements': {
                    color: isRegular ? 'rgba(var(--center-channel-color-rgb), 0.75)' : 'var(--button-color)',
                },
            },
        });
    },
);

/**
 * Checks if the menu item was activated per WAI-ARIA guidelines.
 * Returns true for primary mouse click or Enter/Space keydown.
 */
function isCorrectKeyPressedOnMenuItem(event: MouseEvent<HTMLElement> | KeyboardEvent<HTMLElement>) {
    if (event.type === EventTypes.KEY_DOWN) {
        const keyboardEvent = event as KeyboardEvent<HTMLElement>;
        return isKeyPressed(keyboardEvent, Constants.KeyCodes.ENTER) || isKeyPressed(keyboardEvent, Constants.KeyCodes.SPACE);
    }
    if (event.type === EventTypes.CLICK) {
        return (event as MouseEvent<HTMLElement>).button === 0;
    }
    return false;
}

const COMPASS_PASSTHROUGH = new Set([
    'id',
    'className',
    'autoFocus',
    'onMouseEnter',
    'onMouseLeave',
    'onMouseDown',
    'onFocus',
    'onBlur',
    'title',
]);

function renderCompassMenuItem({
    labels,
    hasSecondaryLabel,
    leadingElement,
    trailingElements,
    isDestructive,
    role,
    otherProps,
    children,
    onKeyDown,
    onClick,
    ref,
}: {
    labels?: ReactElement<{children?: ReactNode}>;
    hasSecondaryLabel: boolean;
    leadingElement?: ReactNode;
    trailingElements?: ReactNode;
    isDestructive?: boolean;
    role: AriaRole;
    otherProps: Omit<Props, 'leadingElement' | 'labels' | 'trailingElements' | 'isDestructive' | 'isLabelsRowLayout' | 'children' | 'onClick' | 'role' | 'forceCloseOnSelect' | 'disableCloseOnSelect'>;
    children?: ReactNode;
    onKeyDown: (event: KeyboardEvent<HTMLButtonElement>) => void;
    onClick: (event: MouseEvent<HTMLElement>) => void;
    ref: React.ForwardedRef<HTMLLIElement>;
}) {
    let primaryLabel: ReactNode = labels;
    let secondaryLabel: ReactNode;
    if (hasSecondaryLabel && labels) {
        const parts = Children.toArray(labels.props.children);
        primaryLabel = parts[0];
        secondaryLabel = parts[1];
    }

    const passthrough: Partial<React.ComponentProps<typeof CompassMenuItem>> = {};
    for (const [key, value] of Object.entries(otherProps)) {
        if (key.startsWith('aria-') || key.startsWith('data-') || COMPASS_PASSTHROUGH.has(key)) {
            (passthrough as Record<string, unknown>)[key] = value;
        }
    }

    const expanded = otherProps['aria-expanded'];
    const item = (
        <CompassMenuItem
            {...passthrough}
            ref={ref as React.Ref<HTMLButtonElement>}
            role={role}
            tabIndex={otherProps.tabIndex ?? -1}
            label={primaryLabel ?? ''}
            secondaryLabel={secondaryLabel}
            leadingElement={isValidElement(leadingElement)}
            leadingVisual={isValidElement(leadingElement) ? leadingElement : undefined}
            trailingElement={isValidElement(trailingElements)}
            trailingVisual={isValidElement(trailingElements) ? trailingElements : undefined}
            destructive={isDestructive}
            active={expanded === true || expanded === 'true'}
            disabled={otherProps.disabled ? true : undefined}
            aria-disabled={otherProps.disabled ? true : undefined}
            onClick={onClick}
            onKeyDown={onKeyDown}
        />
    );

    if (!children) {
        return item;
    }

    return (
        <>
            {item}
            {children}
        </>
    );
}

function isRoleCheckboxOrRadio(role: AriaRole) {
    return role === 'menuitemcheckbox' || role === 'menuitemradio';
}

