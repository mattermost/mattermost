// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/* eslint-disable @typescript-eslint/no-require-imports */

import type {JSX} from 'react';
import * as reactJSXDevRuntime from 'react/jsx-dev-runtime';
import * as reactJSXRuntime from 'react/jsx-runtime';
import * as reactIntl from 'react-intl';

import type {PublishedComponents, PublishedEditorUtils, PublishedIsolatedFrameUtils, PublishedModalId, PublishedModalIdCandidate, PublishedModalProps, PublishedModalUtils} from '@mattermost/shared/types/global';

import {favoriteChannel, unfavoriteChannel} from 'mattermost-redux/actions/channels';
import {isFavoriteChannel} from 'mattermost-redux/selectors/entities/channels';

import {notifyMe} from 'actions/notification_actions';
import {openModal} from 'actions/views/modals';
import {closeRightHandSide, selectPostById} from 'actions/views/rhs';
import {getSelectedPostId, getIsRhsOpen} from 'selectors/rhs';

import AdvancedTextEditor from 'components/advanced_text_editor/advanced_text_editor';
import ChannelInviteModal from 'components/channel_invite_modal';
import ChannelMembersModal from 'components/channel_members_modal';
import ChannelNotificationsModal from 'components/channel_notifications_modal';
import DatePicker from 'components/date_picker/date_picker';
import EditChannelHeaderModal from 'components/edit_channel_header_modal';
import * as Menu from 'components/menu';
import {useNotifyAdmin} from 'components/notify_admin_cta/notify_admin_cta';
import PostMessagePreview from 'components/post_view/post_message_preview';
import StartTrialFormModal from 'components/start_trial_form_modal';
import ThreadViewer from 'components/threading/thread_viewer';
import Timestamp from 'components/timestamp';
import BotTag from 'components/widgets/tag/bot_tag';
import Avatar from 'components/widgets/users/avatar';

import {getHistory} from 'utils/browser_history';
import {ModalIdentifiers} from 'utils/constants';
import DesktopApp from 'utils/desktop_api';
import {injectIntl} from 'utils/inject_intl';
import messageHtmlToComponent from 'utils/message_html_to_component';
import * as NotificationSounds from 'utils/notification_sounds';
import {sendToParent, onMessageFromParent, isPopoutWindow, canPopout, popoutRhsPlugin} from 'utils/popouts/popout_windows';
import {formatText} from 'utils/text_formatting';
import {useWebSocket, useWebSocketClient, WebSocketContext} from 'utils/use_websocket';
import {imageURLForUser} from 'utils/utils';

import {AccessControlCELEditor, AccessControlTableEditor} from './access_control_editors';
import {openInteractiveDialog} from './interactive_dialog'; // This import has intentional side effects. Do not remove without research.
import {publishedComponents} from './published_components';
import {publishedEditorUtils} from './published_editor';
import {publishedIsolatedFrameUtils} from './published_isolated_frames';
import {canOpenPublishedModal, openPublishedModal} from './published_modals';
import {wrapReactDOMRoot} from './react_dom_compatibility';
import {loadSharedDependency} from './shared_dependencies';
import Textbox from './textbox';

// Note: We can't directly use the hook here, but we can create a function that opens the external pricing page
// For plugins, we'll always try to open the external page and let the browser handle if it's blocked
const openPricingModalForPlugins = () => {
    (window as any).open('https://mattermost.com/pricing', '_blank', 'noopener,noreferrer');
};

interface WindowWithLibraries {
    React: typeof import('react');
    ReactJSXRuntime: typeof import('react/jsx-runtime');
    ReactJSXDevRuntime: typeof import('react/jsx-dev-runtime');
    ReactDOM: typeof import('react-dom') & typeof import('react-dom/client');
    ReactIntl: typeof import('react-intl') & {injectIntl: typeof injectIntl};
    Redux: typeof import('redux');
    ReactRedux: typeof import('react-redux');
    ReactBootstrap: typeof import('react-bootstrap');
    ReactRouterDom: typeof import('react-router-dom');
    PropTypes: typeof import('prop-types');
    Luxon: typeof import('luxon');
    PostUtils: {
        formatText: typeof formatText;
        messageHtmlToComponent: (html: string, ...args: any[]) => JSX.Element;
    };
    openInteractiveDialog: typeof openInteractiveDialog;
    useNotifyAdmin: typeof useNotifyAdmin;
    WebappUtils: {
        modals: PublishedModalUtils & {
            openModal: typeof openModal;
            ModalIdentifiers: typeof ModalIdentifiers;
        };
        notificationSounds: {
            ring: typeof NotificationSounds.ring;
            stopRing: typeof NotificationSounds.stopRing;
        };
        sendDesktopNotificationToMe: typeof notifyMe;
        openUserSettings: (dialogProps: any) => void;
        browserHistory: ReturnType<typeof getHistory>;
        channels: {
            favoriteChannel: typeof favoriteChannel;
            unfavoriteChannel: typeof unfavoriteChannel;
            isFavoriteChannel: typeof isFavoriteChannel;
        };
        popouts: {
            sendToParent: typeof sendToParent;
            onMessageFromParent: typeof onMessageFromParent;
            isPopoutWindow: typeof isPopoutWindow;
            canPopout: typeof canPopout;
            popoutRhsPlugin: typeof popoutRhsPlugin;
        };
        editor: PublishedEditorUtils;
        components: PublishedComponents;
        isolatedFrames: PublishedIsolatedFrameUtils;
    };
    loadSharedDependency(request: string): unknown;
    openPricingModal: () => void;
    Components: {
        Textbox: typeof Textbox;
        Timestamp: typeof Timestamp;
        ChannelInviteModal: typeof ChannelInviteModal;
        ChannelMembersModal: typeof ChannelMembersModal;
        ChannelNotificationsModal: typeof ChannelNotificationsModal;
        EditChannelHeaderModal: typeof EditChannelHeaderModal;
        Avatar: typeof Avatar;
        imageURLForUser: typeof imageURLForUser;
        BotBadge: typeof BotTag;
        StartTrialFormModal: typeof StartTrialFormModal;
        ThreadViewer: typeof ThreadViewer;
        PostMessagePreview: typeof PostMessagePreview;
        AdvancedTextEditor: typeof AdvancedTextEditor;
        DatePicker: typeof DatePicker;
        MenuItem: typeof Menu.Item;
        MenuSeparator: typeof Menu.Separator;
        AccessControlTableEditor: typeof AccessControlTableEditor;
        AccessControlCELEditor: typeof AccessControlCELEditor;
    };
    ProductApi: {
        useWebSocket: typeof useWebSocket;
        useWebSocketClient: typeof useWebSocketClient;
        WebSocketProvider: typeof WebSocketContext;
        closeRhs: typeof closeRightHandSide;
        selectRhsPost: typeof selectPostById;
        getRhsSelectedPostId: typeof getSelectedPostId;
        getIsRhsOpen: typeof getIsRhsOpen;
    };
    DesktopApp: typeof DesktopApp;
}
declare let window: WindowWithLibraries;

// Common libraries exposed on window for plugins to use as Webpack externals.
window.React = require('react');

// Production React 19 leaves jsxDEV undefined; use the host's jsx/jsxs helpers while preserving keys.
const jsxDEV: typeof reactJSXDevRuntime.jsxDEV = reactJSXDevRuntime.jsxDEV ?? ((type, props, key, isStaticChildren) => (
    isStaticChildren ? reactJSXRuntime.jsxs(type, props, key) : reactJSXRuntime.jsx(type, props, key)
));

window.ReactJSXRuntime = reactJSXRuntime;
window.ReactJSXDevRuntime = {...reactJSXDevRuntime, jsxDEV};

const reactDom = require('react-dom');
const reactDomClient = require('react-dom/client');
const {__SECRET_INTERNALS_DO_NOT_USE_OR_YOU_WILL_BE_FIRED: legacyClientInternals} = reactDom;

// React 19 serves createRoot and hydrateRoot only from react-dom/client, but plugins built against
// React 18 reach them through react-dom's root entry, so keep exposing both surfaces as one object.
window.ReactDOM = {
    ...reactDom,
    ...reactDomClient,
    createRoot: wrapReactDOMRoot('createRoot', reactDomClient.createRoot),
    hydrateRoot: wrapReactDOMRoot('hydrateRoot', reactDomClient.hydrateRoot),

    // React 18 development client shims toggle this flag around root creation.
    __SECRET_INTERNALS_DO_NOT_USE_OR_YOU_WILL_BE_FIRED: legacyClientInternals ?? {
        usingClientEntryPoint: false,
    },
};
window.ReactIntl = {
    ...reactIntl,

    // react-intl 10 removed injectIntl, but plugins built against an earlier version still call it.
    injectIntl,
};
window.Redux = require('redux');
window.ReactRedux = require('react-redux');
window.ReactBootstrap = require('react-bootstrap');
window.ReactRouterDom = require('react-router-dom');
window.PropTypes = require('prop-types');
window.Luxon = require('luxon');

// Functions exposed on window for plugins to use.
window.PostUtils = {
    formatText,
    messageHtmlToComponent: (html: string, ...otherArgs: any[]) => {
        // Previously, this function took an extra isRHS argument as the second parameter. For backwards compatibility,
        // support calling this as either messageHtmlToComponent(html, options) or messageHtmlToComponent(html, isRhs, options)

        let options;
        if (otherArgs.length === 2) {
            options = otherArgs[1];
        } else if (otherArgs.length === 1 && typeof otherArgs[0] === 'object') {
            options = otherArgs[0];
        }

        return messageHtmlToComponent(html, options);
    },
};
window.openInteractiveDialog = openInteractiveDialog;
window.useNotifyAdmin = useNotifyAdmin;

window.WebappUtils = {
    get browserHistory() {
        return getHistory();
    },
    modals: {
        openModal,
        ModalIdentifiers,
        openModalById: <K extends PublishedModalId>(modalId: K, dialogProps?: PublishedModalProps[K]) => openPublishedModal(modalId, dialogProps),
        canOpenModalId: (modalId: PublishedModalIdCandidate) => canOpenPublishedModal(modalId),
    },
    notificationSounds: {ring: NotificationSounds.ring, stopRing: NotificationSounds.stopRing},
    sendDesktopNotificationToMe: notifyMe,
    openUserSettings: (dialogProps) => openPublishedModal('user_settings', dialogProps),
    channels: {favoriteChannel, unfavoriteChannel, isFavoriteChannel},
    popouts: {
        sendToParent,
        onMessageFromParent,
        isPopoutWindow,
        canPopout,
        popoutRhsPlugin,
    },
    editor: publishedEditorUtils,
    components: publishedComponents,
    isolatedFrames: publishedIsolatedFrameUtils,
};
window.loadSharedDependency = loadSharedDependency;

// For plugins, we provide a simple function that always tries to open the external pricing page
// This won't respect air-gapped status, but plugins shouldn't be calling this in air-gapped environments
window.openPricingModal = openPricingModalForPlugins;

// Components exposed on window FOR INTERNAL PLUGIN USE ONLY. These components may have breaking changes in the future
// outside of major releases. They will be replaced by common components once that project is more mature and able to
// guarantee better compatibility.
window.Components = {
    Textbox,
    Timestamp,
    ChannelInviteModal,
    ChannelMembersModal,
    ChannelNotificationsModal,
    EditChannelHeaderModal,
    Avatar,
    imageURLForUser,
    BotBadge: BotTag,
    StartTrialFormModal,
    ThreadViewer,
    PostMessagePreview,
    AdvancedTextEditor,
    DatePicker,
    MenuItem: Menu.Item,
    MenuSeparator: Menu.Separator,
    AccessControlTableEditor,
    AccessControlCELEditor,
};

// This is a prototype of the Product API for use by internal plugins only while we transition to the proper architecture
// for them using module federation.
window.ProductApi = {
    useWebSocket,
    useWebSocketClient,
    WebSocketProvider: WebSocketContext,
    closeRhs: closeRightHandSide,
    selectRhsPost: selectPostById,
    getRhsSelectedPostId: getSelectedPostId,
    getIsRhsOpen,
};

// Desktop App module containing the app info and a series of helpers to work with legacy code
window.DesktopApp = DesktopApp;
