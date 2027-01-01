// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {type JSX} from 'react';
import {FormattedMessage} from 'react-intl';
import type {MessageDescriptor} from 'react-intl';

import {GenericModal} from '@mattermost/components';
import * as UserAgent from '@mattermost/shared/utils/user_agent';
import type {Channel} from '@mattermost/types/channels';

import type {ActionResult} from 'mattermost-redux/types/actions';

import {START_DENIED_ERROR, START_DENIED_FOR_USERS_ERROR, startDeniedForUsersMessage, startDeniedMessage} from 'actions/channel_actions';

import NoResultsIndicator from 'components/no_results_indicator/no_results_indicator';
import {NoResultsVariant} from 'components/no_results_indicator/types';
import SuggestionBox from 'components/suggestion/suggestion_box';
import type SuggestionBoxComponent from 'components/suggestion/suggestion_box/suggestion_box';
import type {SuggestionBoxElement} from 'components/suggestion/suggestion_box/suggestion_box';
import SuggestionList from 'components/suggestion/suggestion_list';
import {flattenItems, isItemLoaded, type SuggestionResults} from 'components/suggestion/suggestion_results';
import SwitchChannelProvider from 'components/suggestion/switch_channel_provider';

import {focusElement} from 'utils/a11y_utils';
import {getHistory} from 'utils/browser_history';
import Constants, {RHSStates} from 'utils/constants';
import {injectIntl} from 'utils/inject_intl';
import type {WrappedComponentProps} from 'utils/inject_intl';
import * as Utils from 'utils/utils';

import type {RhsState} from 'types/store/rhs';

const CHANNEL_MODE = 'channel';

function QuickSwitchSuggestionList(props: React.ComponentProps<typeof SuggestionList>) {
    return (
        <SuggestionList
            {...props}
            maxHeight='css'
        />
    );
}

export type Props = WrappedComponentProps & {
    onExited: () => void;

    isMobileView: boolean;
    rhsState?: RhsState;
    rhsOpen?: boolean;

    actions: {
        joinChannelById: (channelId: string) => Promise<ActionResult>;
        switchToChannel: (channel: Channel) => Promise<ActionResult>;
        closeRightHandSide: () => void;
        openRequestJoinModal: (channel: Channel) => void;
        withdrawJoinRequest: (channelId: string) => Promise<ActionResult>;
    };
    focusOriginElement: string;
};

type State = {
    text: string;
    mode: string | null;
    hasSuggestions: boolean;
    shouldShowLoadingSpinner: boolean;
    pretext: string;

    // Why the person picked can't be messaged, worded as the direct messages modal words it.
    startDenied: MessageDescriptor | null;
};

export class QuickSwitchModal extends React.PureComponent<Props, State> {
    private channelProviders: SwitchChannelProvider[];
    private switchBox: SuggestionBoxComponent | null;

    constructor(props: Props) {
        super(props);

        this.channelProviders = [new SwitchChannelProvider()];
        this.switchBox = null;

        this.state = {
            text: '',
            mode: CHANNEL_MODE,
            hasSuggestions: true,
            shouldShowLoadingSpinner: true,
            pretext: '',
            startDenied: null,
        };
    }

    private focusTextbox = (): void => {
        if (this.switchBox === null) {
            return;
        }
        const textbox = this.switchBox.getTextbox();
        if (textbox && document.activeElement !== textbox) {
            textbox.focus();
            Utils.placeCaretAtEnd(textbox);
        }
    };

    private setSwitchBoxRef = (input: SuggestionBoxComponent): void => {
        this.switchBox = input;
        this.focusTextbox();
    };

    private hideOnSelect = (): void => {
        this.focusPostTextbox();
        this.setState({
            text: '',
        });
        this.props.onExited();
    };

    private focusPostTextbox = (): void => {
        if (!UserAgent.isMobile()) {
            setTimeout(() => {
                const textbox = document.querySelector('#post_textbox') as HTMLElement;
                if (textbox) {
                    textbox.focus();
                }
            });
        }
    };

    private hideOnCancel = () => {
        this.props.onExited?.();
        focusElement(this.props.focusOriginElement, true);
    };

    private onChange = (e: React.ChangeEvent<SuggestionBoxElement>): void => {
        this.setState({text: e.target.value, shouldShowLoadingSpinner: true, startDenied: null});
    };

    public handleSubmit = async (selected?: any): Promise<void> => {
        if (!selected) {
            return;
        }

        if (this.props.rhsOpen && this.props.rhsState === RHSStates.EDIT_HISTORY) {
            this.props.actions.closeRightHandSide();
        }

        if (this.state.mode === CHANNEL_MODE) {
            const {joinChannelById, switchToChannel, openRequestJoinModal, withdrawJoinRequest} = this.props.actions;
            const selectedChannel = selected.channel;

            if (selected.discoverableNonMember && selectedChannel?.id) {
                // Centralized here so both mouse and keyboard (ENTER) selection
                // request or withdraw consistently.
                if (selected.hasPendingJoinRequest) {
                    // Keep the switcher open if the withdraw fails so the error
                    // isn't silently dismissed and the user can retry.
                    const result = await withdrawJoinRequest(selectedChannel.id);
                    if (!('error' in result)) {
                        this.hideOnSelect();
                    }
                    return;
                }
                openRequestJoinModal(selectedChannel);
                this.hideOnSelect();
                return;
            }

            if (selected.type === Constants.MENTION_MORE_CHANNELS && selectedChannel.type === Constants.OPEN_CHANNEL) {
                await joinChannelById(selectedChannel.id);
            }
            switchToChannel(selectedChannel).then((result: ActionResult) => {
                if ('data' in result) {
                    this.hideOnSelect();
                } else if (result.error === START_DENIED_ERROR || result.error === START_DENIED_FOR_USERS_ERROR) {
                    // Stays open so the user can pick someone else. Picking wrote the row's id into
                    // the input, so it shows the person's username instead.
                    this.setState({
                        startDenied: result.error === START_DENIED_FOR_USERS_ERROR ? startDeniedForUsersMessage : startDeniedMessage,
                        text: selectedChannel.name,
                    });
                }
            });
        } else {
            getHistory().push('/' + selected.name);
            this.hideOnSelect();
        }
    };

    private handleSuggestionsReceived = (suggestions: SuggestionResults): void => {
        const suggestionItems = flattenItems(suggestions);
        const loadingPropPresent = suggestionItems.some((item) => !isItemLoaded(item));
        this.setState({
            shouldShowLoadingSpinner: loadingPropPresent,
            pretext: suggestions.matchedPretext,
            hasSuggestions: suggestionItems.length > 0,
        });
    };

    public render = (): JSX.Element => {
        const providers: SwitchChannelProvider[] = this.channelProviders;

        const header = (
            <h2 id='quickSwitchHeader'>
                <FormattedMessage
                    id='quick_switch_modal.switchChannels'
                    defaultMessage='Find Channels'
                />
            </h2>
        );

        let help: React.ReactNode;
        if (this.props.isMobileView) {
            help = (
                <FormattedMessage
                    id='quick_switch_modal.help_mobile'
                    defaultMessage='Type to find a channel.'
                />
            );
        } else {
            help = (
                <FormattedMessage
                    id='quickSwitchModal.help_no_team'
                    defaultMessage='Type to find a channel. Use <b>UP/DOWN</b> to browse, <b>ENTER</b> to select, <b>ESC</b> to dismiss.'
                    values={{
                        b: (chunks) => <b>{chunks}</b>,
                    }}
                />
            );
        }

        const modalHeaderText = (
            <div className='channel-switcher__header'>
                {header}
            </div>
        );

        // Uses the direct messages modal's error styling, which shows the same message.
        let startDeniedError;
        if (this.state.startDenied) {
            startDeniedError = (
                <div
                    className='multi-select__error'
                    role='alert'
                    id='quickSwitchError'
                >
                    <i className='icon icon-alert-circle-outline'/>
                    <span>
                        <FormattedMessage {...this.state.startDenied}/>
                    </span>
                </div>
            );
        }

        const modalSubheaderText = (
            <div
                className='channel-switcher__hint'
                id='quickSwitchHint'
            >
                {help}
            </div>
        );

        return (
            <GenericModal
                className='a11y__modal channel-switcher'
                id='quickSwitchModal'
                show={true}
                bodyPadding={false}
                enforceFocus={false}
                onExited={this.hideOnCancel}
                onHide={this.hideOnCancel}
                ariaLabel={this.props.intl.formatMessage({id: 'quick_switch_modal.switchChannels', defaultMessage: 'Find Channels'})}
                modalHeaderText={modalHeaderText}
                modalSubheaderText={modalSubheaderText}
                compassDesign={true}
            >
                <div className='channel-switcher__suggestion-box'>
                    <i className='icon icon-magnify icon-16'/>
                    <SuggestionBox
                        // eslint-disable-next-line @typescript-eslint/ban-ts-comment
                        // @ts-ignore
                        ref={this.setSwitchBoxRef}
                        id='quickSwitchInput'
                        aria-label={this.props.intl.formatMessage({id: 'quick_switch_modal.input', defaultMessage: 'quick switch input'})}
                        aria-invalid={Boolean(this.state.startDenied)}
                        aria-describedby={this.state.startDenied ? 'quickSwitchError' : undefined}
                        className='form-control focused'
                        onChange={this.onChange}
                        value={this.state.text}
                        onItemSelected={this.handleSubmit}
                        listComponent={QuickSwitchSuggestionList}
                        listPosition='bottom'
                        maxLength={64}
                        providers={providers}
                        completeOnTab={false}
                        spellCheck='false'
                        openWhenEmpty={true}
                        onSuggestionsReceived={this.handleSuggestionsReceived}
                        forceSuggestionsWhenBlur={true}
                        shouldSearchCompleteText={true}
                        belowInput={startDeniedError}
                    />
                    {
                        !this.state.shouldShowLoadingSpinner &&
                        !this.state.hasSuggestions &&
                        this.state.text &&
                        (
                            <NoResultsIndicator
                                variant={NoResultsVariant.ChannelSearch}
                                titleValues={{channelName: `${this.state.pretext}`}}
                            />
                        )
                    }
                </div>
            </GenericModal>
        );
    };
}

export default injectIntl(QuickSwitchModal);
