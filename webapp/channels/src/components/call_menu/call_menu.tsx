// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import omit from 'lodash/omit';
import React, {createContext, useCallback, useContext, useMemo, useRef, useState} from 'react';
import type {Ref} from 'react';
import {useIntl} from 'react-intl';
import {useSelector} from 'react-redux';

import PhoneIcon from '@mattermost/compass-icons/components/phone';
import PhoneInTalkIcon from '@mattermost/compass-icons/components/phone-in-talk';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {IconButton} from '@mattermost/compass-ui/components/icon-button';
import {SplitButtonTrigger, SplitIconButton} from '@mattermost/compass-ui/components/split-button';
import {WithTooltip} from '@mattermost/shared/components/tooltip';
import type {Channel} from '@mattermost/types/channels';

import {getOtherPluginsCallButtonAction} from 'selectors/calls';

import * as Menu from 'components/menu';
import type {MenuButtonComponentProps} from 'components/menu/menu';

import {useReadout} from 'hooks/useReadout';
import {copyPendingTextToClipboard} from 'utils/utils';

import type {CallButtonAction} from 'types/store/plugins';

import {CallLinkCopyToast, callLinkCopyMessages} from './call_link_copy_toast';
import {getCallMenuItems, getCallMenuListProps} from './call_menu_items';
import type {CallMenuRows} from './call_menu_items';
import {getOtherPluginItems, usePluginCallRows} from './call_menu_items_other_plugins';
import useCall from './use_call';
import usePhoneCall from './use_phone_call';
import type {DialablePhone} from './use_phone_call';

import './call_menu.scss';

const SIZE = 'small';

type Props = {
    menuId: string;
    buttonId: string;

    /** The channel whose call the button shows. Missing for a DM that doesn't exist yet. */
    channel?: Channel | null;

    /**
     * Gets the DM to copy a call link for, creating it if it doesn't exist yet. Defaults to `channel`. Copy call link
     * uses it.
     */
    getDMChannel?: () => Promise<Channel | null | undefined>;

    /**
     * The other person in a DM, whose phone numbers are offered as rows. A call can't be started with them once
     * they're deactivated.
     */
    dmUserId?: string;

    /** Starts or joins a call with the chosen plugin. The caller passes the plugin the channel and membership. */
    onStartCall: (button: CallButtonAction) => void;

    /**
     * Leaves out Mattermost Calls where test mode keeps this user from starting a call, for a container whose click
     * has a side effect before Calls can explain test mode, such as the profile popover creating the DM.
     */
    hideCallsWhenTestModeBlocksStart?: boolean;

    /**
     * Why a permission policy refuses to start the conversation, for a DM that doesn't exist yet. Start call shows it
     * and ignores clicks, and the rows that would create the DM, Copy call link and other calling plugins, are left
     * out. Phone calls stay, as they don't need the DM.
     */
    startDeniedReason?: string;

    /**
     * Closes the container, such as the profile popover, before a call, phone call or settings row runs.
     * Not called for Copy call link, so its toast stays visible.
     */
    closeContainer?: () => void;
};

// getCallLinkForChannel is the call link for the channel, or for the DM, which may have to be created first.
async function getCallLinkForChannel(getLink: (channel: Channel) => string, channel?: Channel | null, getDMChannel?: Props['getDMChannel']) {
    const resolvedChannel = getDMChannel ? await getDMChannel() : channel;
    if (!resolvedChannel) {
        throw new Error('No channel to link to');
    }
    return getLink(resolvedChannel);
}

/**
 * The call menu, as in the channel header and the profile popover: a split button whose phone starts or joins the
 * call in this channel or DM and, when there is more to offer, whose chevron opens the menu of other ways to call;
 * and the toast that confirms Copy call link.
 */
export const CallMenu = (props: Props) => {
    const {formatMessage} = useIntl();
    const [splitGroup, setSplitGroup] = useState<HTMLDivElement | null>(null);

    // The phone, or without Mattermost Calls the one button, keeps keyboard focus when it is replaced.
    const keepFocus = useKeepFocusAcrossRemount();

    // Mattermost Calls, v1 or v2, fills the "Mattermost Calls" group. Every other calling plugin gets its own row under
    // "Others", even when it is the only one installed.
    const otherCallingPlugins = useSelector(getOtherPluginsCallButtonAction);
    const {
        plugin: mattermostCallsPlugin,
        callStatus,
        connecting,
        canJoin,
        canStartNewCall,
        canStartPhoneCall,
        startUnavailableReason,
        unavailableReason,
        label,
    } = useCall(props.channel, props.dmUserId, props.hideCallsWhenTestModeBlocksStart, props.startDeniedReason);
    const getCallLink = mattermostCallsPlugin?.getCallLink;
    const openCallSettings = mattermostCallsPlugin?.callSettingsAction;

    const phones = usePhoneCall(props.dmUserId, Boolean(props.dmUserId && mattermostCallsPlugin?.startPhoneCallAction) && canStartPhoneCall);

    // Whether the last Copy call link worked, while its toast shows. Each copy gets a new id, which remounts the toast
    // so its time starts over even when the result is the same as last time.
    const [callLinkToast, setCallLinkToast] = useState<{copied: boolean; id: number}>();
    const [toastAnchor, setToastAnchor] = useState<HTMLSpanElement | null>(null);
    const readAloud = useReadout();

    const handleStartCall = useCallback((button: CallButtonAction) => {
        props.closeContainer?.();
        props.onStartCall(button);
    }, [props.closeContainer, props.onStartCall]);

    // Only plugins whose markup has a label get a row, so the button, the chevron and "Others" count those alone.
    const {portals: pluginPortals, rows: pluginRows} = usePluginCallRows(otherCallingPlugins);

    // Other plugins call into the DM, so none is offered where starting it is refused.
    const pluginItems = useMemo(() => (props.startDeniedReason ? [] : getOtherPluginItems(props.menuId, pluginRows, handleStartCall)), [props.startDeniedReason, props.menuId, pluginRows, handleStartCall]);

    const handleMattermostCall = useCallback(() => {
        if (mattermostCallsPlugin) {
            handleStartCall(mattermostCallsPlugin);
        }
    }, [mattermostCallsPlugin, handleStartCall]);

    const handlePhoneCall = useCallback((phone: DialablePhone) => {
        if (!props.dmUserId) {
            return;
        }
        props.closeContainer?.();
        mattermostCallsPlugin?.startPhoneCallAction?.({number: phone.number, userId: props.dmUserId, label: phone.label, fieldId: phone.fieldId});
    }, [props.dmUserId, props.closeContainer, mattermostCallsPlugin]);

    const handleCopyCallLink = useCallback(async () => {
        if (!getCallLink) {
            return;
        }
        let copied = false;
        try {
            // Starts the copy before the DM is created, passing the link as a promise. The menu runs the row once it has
            // closed, about 100ms after the click, which browsers still count as part of it for a clipboard write.
            await copyPendingTextToClipboard(getCallLinkForChannel(getCallLink, props.channel, props.getDMChannel));
            copied = true;
        } catch {
            // Report link and clipboard failures through the same toast.
        }
        setCallLinkToast((previous) => ({copied, id: (previous?.id ?? 0) + 1}));

        // The toast's status region is new for each copy, so a screen reader may skip it. The app's own live region
        // stays on the page, so it is read every time.
        readAloud(formatMessage(copied ? callLinkCopyMessages.copied : callLinkCopyMessages.failed));
    }, [getCallLink, props.channel, props.getDMChannel, readAloud, formatMessage]);

    // Stable, so the toast's timer doesn't restart when this menu re-renders.
    const hideCallLinkToast = useCallback(() => setCallLinkToast(undefined), []);

    const handleOpenCallSettings = useCallback(() => {
        if (!openCallSettings) {
            return;
        }
        props.closeContainer?.();
        openCallSettings();
    }, [openCallSettings, props.closeContainer]);

    const rows = useMemo((): CallMenuRows => ({
        phones,
        pluginItems,
        onPhoneCall: handlePhoneCall,

        // A link isn't offered where a call can't be started, such as an archived channel: it couldn't be used.
        onCopyCallLink: getCallLink && !startUnavailableReason ? handleCopyCallLink : undefined,
        onOpenCallSettings: openCallSettings ? handleOpenCallSettings : undefined,
    }), [
        phones,
        pluginItems,
        handlePhoneCall,
        getCallLink,
        startUnavailableReason,
        handleCopyCallLink,
        openCallSettings,
        handleOpenCallSettings,
    ]);

    // The plugins' markup stays rendered, at the same place in the tree, while nothing else is: their rows are read
    // from it.
    if (!mattermostCallsPlugin && !pluginItems.length) {
        return <>{pluginPortals}</>;
    }

    const items = getCallMenuItems(props.menuId, rows);
    const reasonId = `${props.buttonId}-startUnavailableReason`;
    const callOptionsLabel = formatMessage({
        id: 'call_menu.call_options',
        defaultMessage: 'Call options',
        description: 'Accessible name and tooltip of the chevron button, beside the call button in the channel header and profile popover, that opens the menu of other ways to call.',
    });

    // While connecting, in a call, or with no call to start or join, the phone ignores clicks.
    const onCall = canJoin || canStartNewCall ? handleMattermostCall : undefined;
    const callOngoing = callStatus === 'connected' || canJoin;

    // The phone stays natively enabled, so it keeps keyboard focus as it becomes unavailable: it is aria-disabled,
    // which Compass styles as disabled, and while connecting, loading draws the spinner, sets aria-busy and ignores
    // clicks without disabling the chevron.
    const phone = (
        <WithTooltip title={unavailableReason || label}>
            <IconButton
                ref={keepFocus}
                id={props.buttonId}
                size={SIZE}
                aria-label={label}
                aria-disabled={onCall ? undefined : true}
                aria-describedby={unavailableReason ? reasonId : undefined}
                icon={<Icon glyph={callOngoing ? <PhoneInTalkIcon/> : <PhoneIcon/>}/>}
                loading={connecting}
                onClick={onCall}
            />
        </WithTooltip>
    );

    // Without Mattermost Calls there is no call of its own to start, only other plugins' rows: one icon button, marked
    // with a chevron, opens them. With nothing else to offer, the phone stands alone as a plain icon button. Otherwise
    // it is the split button's first half, and its chevron opens the menu.
    let callButton;
    if (!mattermostCallsPlugin) {
        callButton = (
            <Menu.Container
                menuButton={{
                    id: props.buttonId,
                    as: CallOptionsMenuTrigger,
                    'aria-label': callOptionsLabel,
                    children: <Icon glyph={<PhoneIcon/>}/>,
                }}
                menuButtonTooltip={{text: callOptionsLabel}}
                menu={getCallMenuListProps(props.menuId, callOptionsLabel)}
                anchorOrigin={{vertical: 'bottom', horizontal: 'right'}}
                transformOrigin={{vertical: 'top', horizontal: 'right'}}
            >
                {items}
            </Menu.Container>
        );
    } else if (items.length === 0) {
        callButton = phone;
    } else {
        callButton = (
            <SplitIconButton
                ref={setSplitGroup}
                size={SIZE}
            >
                {phone}
                <Menu.Container
                    menuButton={{
                        id: `${props.buttonId}-options`,
                        as: CallOptionsTrigger,
                        'aria-label': callOptionsLabel,
                    }}
                    menuButtonTooltip={{text: callOptionsLabel}}
                    anchorEl={splitGroup}
                    menu={getCallMenuListProps(props.menuId, callOptionsLabel)}
                    anchorOrigin={{vertical: 'bottom', horizontal: 'right'}}
                    transformOrigin={{vertical: 'top', horizontal: 'right'}}
                >
                    {items}
                </Menu.Container>
            </SplitIconButton>
        );
    }

    return (
        <>
            {pluginPortals}
            <span
                ref={setToastAnchor}
                className='CallMenu'
            >
                <KeepFocusRefContext.Provider value={keepFocus}>
                    {callButton}
                </KeepFocusRefContext.Provider>
                {unavailableReason && (
                    <span
                        id={reasonId}
                        hidden={true}
                    >
                        {unavailableReason}
                    </span>
                )}
                {callLinkToast && (
                    <CallLinkCopyToast
                        key={callLinkToast.id}
                        anchor={toastAnchor}
                        copied={callLinkToast.copied}
                        onHide={hideCallLinkToast}
                    />
                )}
            </span>
        </>
    );
};

/**
 * useKeepFocusAcrossRemount returns a ref for the call button that keeps keyboard focus on it when it is replaced: the
 * phone moving in or out of the split button as the chevron comes or goes, or the phone and the one button shown
 * without Mattermost Calls taking each other's place. Only one of them is on the page at a time. React detaches the old
 * one while it is still on the page and focused, then attaches the new one, which takes focus back. It does so only while focus is still on
 * the page's body, where the removal dropped it: if the user has moved on while the phone was gone, focus stays put.
 */
function useKeepFocusAcrossRemount() {
    const current = useRef<HTMLButtonElement | null>(null);
    const hadFocus = useRef(false);

    return useCallback((node: HTMLButtonElement | null) => {
        if (node) {
            const focusDropped = !document.activeElement || document.activeElement === document.body;
            if (hadFocus.current && focusDropped) {
                node.focus();
            }
            hadFocus.current = false;
        } else {
            hadFocus.current = Boolean(current.current) && current.current === document.activeElement;
        }
        current.current = node;
    }, []);
}

// The split button's chevron, as the menu's trigger. SplitButtonTrigger sets aria-expanded from open, so pass the
// menu's open state through. It draws its own chevron.
// Drops children and count, which SplitButtonTrigger takes none of.
function CallOptionsTrigger(props: MenuButtonComponentProps) {
    const open = props['aria-expanded'] === true || props['aria-expanded'] === 'true';
    return (
        <SplitButtonTrigger
            {...omit(props, ['children', 'count'])}
            open={open}
        />
    );
}

// The one button shown without Mattermost Calls, which opens the menu of other plugins' rows.
const CallOptionsMenuIconButton = Menu.createMenuIconButtonTrigger({size: SIZE, menu: true});

// The ref that keeps keyboard focus on the call button when it is replaced, for the trigger the menu renders itself.
const KeepFocusRefContext = createContext<((node: HTMLButtonElement | null) => void) | undefined>(undefined);

// CallOptionsMenuTrigger is the one button shown without Mattermost Calls. It takes focus over from the phone when
// Mattermost Calls goes away while the phone has it, and hands it back when Calls returns, as the phone does when the
// chevron comes or goes.
function CallOptionsMenuTrigger(props: MenuButtonComponentProps) {
    const keepFocus = useContext(KeepFocusRefContext);
    const setRef = useCallback((node: HTMLButtonElement | null) => {
        setRefValue(props.ref, node);
        keepFocus?.(node);
    }, [props.ref, keepFocus]);

    return (
        <CallOptionsMenuIconButton
            {...omit(props, ['ref'])}
            ref={setRef}
        />
    );
}

function setRefValue<T>(ref: Ref<T> | undefined, value: T | null) {
    if (typeof ref === 'function') {
        ref(value);
    } else if (ref) {
        ref.current = value;
    }
}
