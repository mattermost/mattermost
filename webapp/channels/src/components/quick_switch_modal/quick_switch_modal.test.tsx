// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {IntlProvider} from 'react-intl';

import {START_DENIED_ERROR, START_DENIED_FOR_USERS_ERROR} from 'actions/channel_actions';

import QuickSwitchModal, {QuickSwitchModal as QuickSwitchModalClass} from 'components/quick_switch_modal/quick_switch_modal';
import ChannelNavigator from 'components/sidebar/channel_navigator/channel_navigator';

import {act, renderWithContext, screen, userEvent} from 'tests/react_testing_utils';
import Constants from 'utils/constants';
import {injectIntl} from 'utils/inject_intl';

// Wrap the class component with injectIntl + forwardRef so refs work
const QuickSwitchModalWithRef = injectIntl(QuickSwitchModalClass, {forwardRef: true});

describe('components/QuickSwitchModal', () => {
    const baseProps = {
        focusOriginElement: 'anyId',
        onExited: jest.fn(),
        showTeamSwitcher: false,
        isMobileView: false,
        actions: {
            joinChannelById: jest.fn().mockResolvedValue({data: true}),
            switchToChannel: jest.fn().mockImplementation(() => {
                const error = {
                    message: 'Failed',
                };
                return Promise.resolve({error});
            }),
            closeRightHandSide: jest.fn(),
            openRequestJoinModal: jest.fn(),
            withdrawJoinRequest: jest.fn().mockResolvedValue({data: true}),
        },
    };

    describe('layout', () => {
        it('does not apply the generic top inset to the channel switcher', () => {
            const ref = React.createRef<QuickSwitchModalClass>();
            renderWithContext(
                <QuickSwitchModalWithRef
                    {...baseProps}
                    ref={ref}
                />,
            );

            const dialog = document.querySelector('.channel-switcher.modal-dialog');
            expect(dialog).toBeInTheDocument();
            expect(dialog).not.toHaveClass('GenericModal__location--top');
        });
    });

    describe('handleSubmit', () => {
        it('should do nothing if nothing selected', () => {
            const props = {...baseProps};
            const ref = React.createRef<QuickSwitchModalClass>();
            renderWithContext(
                <QuickSwitchModalWithRef
                    {...props}
                    ref={ref}
                />,
            );
            const instance = ref.current!;

            instance.handleSubmit();
            expect(props.onExited).not.toHaveBeenCalled();
            expect(props.actions.switchToChannel).not.toHaveBeenCalled();
        });

        it('should fail to switch to a channel', (done) => {
            const props = {...baseProps};
            const ref = React.createRef<QuickSwitchModalClass>();
            renderWithContext(
                <QuickSwitchModalWithRef
                    {...props}
                    ref={ref}
                />,
            );
            const instance = ref.current!;

            const channel = {id: 'channel_id', userId: 'user_id', type: Constants.DM_CHANNEL};
            instance.handleSubmit({channel});
            expect(props.actions.switchToChannel).toHaveBeenCalledWith(channel);

            process.nextTick(() => {
                expect(props.onExited).not.toHaveBeenCalled();
                done();
            });
        });

        it('should switch to a channel', (done) => {
            const props = {
                ...baseProps,
                actions: {
                    ...baseProps.actions,
                    switchToChannel: jest.fn().mockImplementation(() => {
                        const data = true;
                        return Promise.resolve({data});
                    }),
                },
            };

            const ref = React.createRef<QuickSwitchModalClass>();
            renderWithContext(
                <QuickSwitchModalWithRef
                    {...props}
                    ref={ref}
                />,
            );
            const instance = ref.current!;

            const channel = {id: 'channel_id', userId: 'user_id', type: Constants.DM_CHANNEL};
            instance.handleSubmit({channel});
            expect(props.actions.switchToChannel).toHaveBeenCalledWith(channel);

            process.nextTick(() => {
                expect(props.onExited).toHaveBeenCalled();
                done();
            });
        });

        it('should join the channel before switching', (done) => {
            const props = {
                ...baseProps,
                actions: {
                    ...baseProps.actions,
                    switchToChannel: jest.fn().mockImplementation(() => {
                        const data = true;
                        return Promise.resolve({data});
                    }),
                },
            };

            const ref = React.createRef<QuickSwitchModalClass>();
            renderWithContext(
                <QuickSwitchModalWithRef
                    {...props}
                    ref={ref}
                />,
            );
            const instance = ref.current!;

            const channel = {id: 'channel_id', name: 'test', type: Constants.OPEN_CHANNEL};
            const selected = {
                type: Constants.MENTION_MORE_CHANNELS,
                channel,
            };

            instance.handleSubmit(selected);
            expect(props.actions.joinChannelById).toHaveBeenCalledWith(channel.id);

            process.nextTick(() => {
                expect(props.actions.switchToChannel).toHaveBeenCalledWith(channel);
                done();
            });
        });

        it('should not join the channel before switching if channel is DM', (done) => {
            const props = {
                ...baseProps,
                actions: {
                    ...baseProps.actions,
                    switchToChannel: jest.fn().mockImplementation(() => {
                        const data = true;
                        return Promise.resolve({data});
                    }),
                },
            };

            const ref = React.createRef<QuickSwitchModalClass>();
            renderWithContext(
                <QuickSwitchModalWithRef
                    {...props}
                    ref={ref}
                />,
            );
            const instance = ref.current!;

            const channel = {id: 'channel_id', name: 'test', type: Constants.DM_CHANNEL};
            const selected = {
                type: Constants.MENTION_MORE_CHANNELS,
                channel,
            };

            instance.handleSubmit(selected);
            expect(props.actions.joinChannelById).not.toHaveBeenCalled();
            expect(props.actions.switchToChannel).toHaveBeenCalledWith(channel);

            process.nextTick(() => {
                expect(props.onExited).toHaveBeenCalled();
                done();
            });
        });

        it('should open the request-to-join modal for a discoverable non-member channel', () => {
            const props = {...baseProps};
            const ref = React.createRef<QuickSwitchModalClass>();
            renderWithContext(
                <QuickSwitchModalWithRef
                    {...props}
                    ref={ref}
                />,
            );
            const instance = ref.current!;

            const channel = {id: 'channel_id', name: 'test', type: Constants.PRIVATE_CHANNEL};
            const selected = {
                channel,
                discoverableNonMember: true,
                hasPendingJoinRequest: false,
            };

            instance.handleSubmit(selected);
            expect(props.actions.openRequestJoinModal).toHaveBeenCalledWith(channel);
            expect(props.actions.withdrawJoinRequest).not.toHaveBeenCalled();
            expect(props.actions.switchToChannel).not.toHaveBeenCalled();
            expect(props.onExited).toHaveBeenCalled();
        });

        it('should withdraw a pending request for a discoverable non-member channel (keyboard accessible)', async () => {
            const props = {...baseProps};
            const ref = React.createRef<QuickSwitchModalClass>();
            renderWithContext(
                <QuickSwitchModalWithRef
                    {...props}
                    ref={ref}
                />,
            );
            const instance = ref.current!;

            const channel = {id: 'channel_id', name: 'test', type: Constants.PRIVATE_CHANNEL};
            const selected = {
                channel,
                discoverableNonMember: true,
                hasPendingJoinRequest: true,
            };

            await instance.handleSubmit(selected);
            expect(props.actions.withdrawJoinRequest).toHaveBeenCalledWith(channel.id);
            expect(props.actions.openRequestJoinModal).not.toHaveBeenCalled();
            expect(props.actions.switchToChannel).not.toHaveBeenCalled();
            expect(props.onExited).toHaveBeenCalled();
        });

        it('should keep the switcher open when a withdraw fails', async () => {
            const props = {
                ...baseProps,
                actions: {
                    ...baseProps.actions,
                    withdrawJoinRequest: jest.fn().mockResolvedValue({error: {message: 'failed'}}),
                },
            };
            const ref = React.createRef<QuickSwitchModalClass>();
            renderWithContext(
                <QuickSwitchModalWithRef
                    {...props}
                    ref={ref}
                />,
            );
            const instance = ref.current!;

            const channel = {id: 'channel_id', name: 'test', type: Constants.PRIVATE_CHANNEL};
            const selected = {
                channel,
                discoverableNonMember: true,
                hasPendingJoinRequest: true,
            };

            await instance.handleSubmit(selected);
            expect(props.actions.withdrawJoinRequest).toHaveBeenCalledWith(channel.id);
            expect(props.onExited).not.toHaveBeenCalled();
        });

        describe('picking someone the user can\'t start a conversation with', () => {
            const person = {id: 'user_id', name: 'username', userId: 'user_id', type: Constants.DM_CHANNEL};

            const renderSwitcher = (error: unknown) => {
                const props = {
                    ...baseProps,
                    onExited: jest.fn(),
                    actions: {
                        ...baseProps.actions,
                        switchToChannel: jest.fn().mockResolvedValue({error}),
                    },
                };
                const ref = React.createRef<QuickSwitchModalClass>();
                renderWithContext(
                    <QuickSwitchModalWithRef
                        {...props}
                        ref={ref}
                    />,
                );
                return {props, instance: ref.current!};
            };

            it('should stay open and say so until the user types again', async () => {
                const {props, instance} = renderSwitcher(START_DENIED_ERROR);

                await act(() => instance.handleSubmit({channel: person}));

                expect(screen.getByRole('alert')).toHaveTextContent('You can\'t start a conversation with this person.');
                expect(screen.getByRole('combobox', {name: 'quick switch input'})).toHaveAttribute('aria-invalid', 'true');
                expect(screen.getByRole('combobox', {name: 'quick switch input'})).toHaveAttribute('aria-describedby', 'quickSwitchError');
                expect(screen.getByRole('combobox', {name: 'quick switch input'})).toHaveValue('username');
                expect(props.onExited).not.toHaveBeenCalled();

                // Under the input, not above it
                const input = screen.getByRole('combobox', {name: 'quick switch input'});
                expect(input.compareDocumentPosition(screen.getByRole('alert')) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();

                await userEvent.type(screen.getByRole('combobox', {name: 'quick switch input'}), 'a');

                expect(screen.queryByRole('alert')).not.toBeInTheDocument();
            });

            it('should say so in the direct messages modal\'s words when a rule about the person refuses it', async () => {
                const {instance} = renderSwitcher(START_DENIED_FOR_USERS_ERROR);

                await act(() => instance.handleSubmit({channel: person}));

                expect(screen.getByRole('alert')).toHaveTextContent('You can\'t start a conversation with these people.');
            });

            it('should not show it for other failures', async () => {
                const {props, instance} = renderSwitcher({message: 'Failed'});

                await act(() => instance.handleSubmit({channel: person}));

                expect(screen.queryByRole('alert')).not.toBeInTheDocument();
                expect(props.onExited).not.toHaveBeenCalled();
            });
        });
    });

    describe('accessibility', () => {
        it('should restore focus to button', async () => {
            const channelNavigatorProps = {
                showUnreadsCategory: false,
                isQuickSwitcherOpen: false,
                actions: {
                    openModal: jest.fn(),
                    closeModal: jest.fn(),
                },
            };

            renderWithContext(
                <IntlProvider locale='en'>
                    <>
                        <ChannelNavigator {...channelNavigatorProps}/>
                        <QuickSwitchModal {...baseProps}/>
                    </>
                </IntlProvider>,
            );

            await userEvent.click(await screen.getByTestId('SidebarChannelNavigatorButton'));
            await userEvent.keyboard('{escape}');

            expect(screen.getByTestId('SidebarChannelNavigatorButton')).toHaveFocus();
        });
    });
});
