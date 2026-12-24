// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {HelpCircleOutlineIcon} from '@mattermost/compass-icons/components';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {IconButton} from '@mattermost/compass-ui/components/icon-button';
import {WithTooltip} from '@mattermost/shared/components/tooltip';

import KeyboardShortcutsModal from 'components/keyboard_shortcuts/keyboard_shortcuts_modal/keyboard_shortcuts_modal';
import Menu from 'components/widgets/menu/menu';
import MenuWrapper from 'components/widgets/menu/menu_wrapper';

import {ModalIdentifiers} from 'utils/constants';
import {injectIntl} from 'utils/inject_intl';
import type {WrappedComponentProps} from 'utils/inject_intl';

import type {PropsFromRedux} from './index';

// Bundled docs live at /_documentation/ and only resolve when Mattermost is
// installed at the root of the host. A SiteURL subpath falls back to the public site.
// The help menu uses them only when the public site is unreachable.
export const MATTERMOST_DOCS_URL = 'https://docs.mattermost.com';

export function getMattermostDocumentationURL(siteURL: string): string {
    try {
        const {origin, pathname} = new URL(siteURL);
        if (pathname === '/') {
            return `${origin}/_documentation/`;
        }
    } catch {
        // new URL throws for an empty or unparseable SiteURL.
    }

    return MATTERMOST_DOCS_URL;
}

const DOCS_SITE_PROBE_TIMEOUT_MS = 3000;

// Opaque no-cors response: resolves when the site answers, rejects when the network can't reach it.
export async function isMattermostDocsSiteReachable(): Promise<boolean> {
    const controller = new AbortController();
    const timeout = setTimeout(() => controller.abort(), DOCS_SITE_PROBE_TIMEOUT_MS);
    try {
        await fetch(MATTERMOST_DOCS_URL, {method: 'HEAD', mode: 'no-cors', cache: 'no-store', signal: controller.signal});
        return true;
    } catch {
        return false;
    } finally {
        clearTimeout(timeout);
    }
}

const trainingResourcesLink = 'https://academy.mattermost.com/';
const askTheCommunityUrl = 'https://mattermost.com/pl/default-ask-mattermost-community/';

type Props = WrappedComponentProps & PropsFromRedux;

type State = {
    buttonActive: boolean;
    docsSiteReachable: boolean;
};

class UserGuideDropdown extends React.PureComponent<Props, State> {
    private docsSiteProbeId = 0;

    constructor(props: Props) {
        super(props);
        this.state = {
            buttonActive: false,
            docsSiteReachable: false,
        };
    }

    // Prefer the public site so in-product UTM tracking is kept; bundled docs are the offline fallback.
    checkDocsSiteReachable = async () => {
        const probeId = ++this.docsSiteProbeId;
        const docsSiteReachable = await isMattermostDocsSiteReachable();
        if (probeId === this.docsSiteProbeId) {
            this.setState({docsSiteReachable});
        }
    };

    openKeyboardShortcutsModal = (e: MouseEvent) => {
        e.preventDefault();
        this.props.actions.openModal({
            modalId: ModalIdentifiers.KEYBOARD_SHORTCUTS_MODAL,
            dialogType: KeyboardShortcutsModal,
        });
    };

    buttonToggleState = (menuActive: boolean) => {
        this.setState({
            buttonActive: menuActive,
        });
        if (menuActive) {
            this.checkDocsSiteReachable();
        }
    };

    renderDropdownItems = (): React.ReactNode => {
        const {
            intl,
            pluginMenuItems,
        } = this.props;

        const pluginItems = pluginMenuItems?.map((item) => {
            return (
                <Menu.ItemAction
                    id={item.id + '_pluginmenuitem'}
                    iconClassName='icon-thumbs-up-down'
                    key={item.id + '_pluginmenuitem'}
                    onClick={item.action}
                    text={item.text}
                />
            );
        });

        return (
            <Menu.Group>
                <Menu.ItemExternalLink
                    id='mattermostUserGuideLink'
                    iconClassName='icon-file-text-outline'
                    url={this.state.docsSiteReachable ? MATTERMOST_DOCS_URL : getMattermostDocumentationURL(this.props.siteURL)}
                    text={intl.formatMessage({id: 'userGuideHelp.mattermostUserGuide', defaultMessage: 'Mattermost documentation'})}
                />
                {this.props.helpLink && (
                    <Menu.ItemExternalLink
                        id='trainingResourcesLink'
                        iconClassName='icon-lightbulb-outline'
                        url={trainingResourcesLink}
                        text={intl.formatMessage({id: 'userGuideHelp.trainingResources', defaultMessage: 'Training resources'})}
                    />
                )}
                {this.props.enableAskCommunityLink === 'true' && (
                    <Menu.ItemExternalLink
                        id='askTheCommunityLink'
                        iconClassName='icon-help'
                        url={askTheCommunityUrl}
                        text={intl.formatMessage({id: 'userGuideHelp.askTheCommunity', defaultMessage: 'Ask the community'})}
                    />
                )}
                {this.props.reportAProblemLink && (
                    <Menu.ItemExternalLink
                        id='reportAProblemLink'
                        iconClassName='icon-alert-outline'
                        url={this.props.reportAProblemLink}
                        text={intl.formatMessage({id: 'userGuideHelp.reportAProblem', defaultMessage: 'Report a problem'})}
                    />
                )}
                <Menu.ItemAction
                    id='keyboardShortcuts'
                    iconClassName='icon-keyboard-return'
                    onClick={this.openKeyboardShortcutsModal}
                    text={intl.formatMessage({id: 'userGuideHelp.keyboardShortcuts', defaultMessage: 'Keyboard shortcuts'})}
                />
                {pluginItems}
            </Menu.Group>
        );
    };

    render() {
        const {intl} = this.props;

        return (
            <MenuWrapper
                id='helpMenuPortal'
                className='userGuideHelp'
                onToggle={this.buttonToggleState}
            >
                <WithTooltip
                    title={intl.formatMessage({id: 'channel_header.userHelpGuide', defaultMessage: 'Help'})}
                    forcedPlacement='bottom'
                >
                    <IconButton
                        style='inverted'
                        size='small'
                        padding='compact'
                        icon={<Icon glyph={<HelpCircleOutlineIcon/>}/>}
                        aria-controls='userHelpGuide'
                        aria-label={intl.formatMessage({id: 'channel_header.userHelpGuide', defaultMessage: 'Help'})}
                        active={this.state.buttonActive}
                        aria-expanded={this.state.buttonActive}
                        aria-haspopup={true}
                    />
                </WithTooltip>
                <Menu
                    id='userHelpGuide'
                    ariaLabel={intl.formatMessage({id: 'channel_header.userHelpGuide.menuAriaLabel', defaultMessage: 'Help menu'})}
                    openLeft={false}
                    openUp={false}
                >
                    {this.renderDropdownItems()}
                </Menu>
            </MenuWrapper>
        );
    }
}

export default injectIntl(UserGuideDropdown);
