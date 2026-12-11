// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {IntlProvider} from 'react-intl';

import QuickSwitchModal, {getQuickSwitchSuggestionListMaxHeight, QuickSwitchModal as QuickSwitchModalClass} from 'components/quick_switch_modal/quick_switch_modal';
import ChannelNavigator from 'components/sidebar/channel_navigator/channel_navigator';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';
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
        function setViewportHeight(height: number) {
            Object.defineProperty(window, 'innerHeight', {value: height, configurable: true, writable: true});
        }

        afterEach(() => {
            setViewportHeight(768);
        });

        it('uses a top-anchored modal location', () => {
            const ref = React.createRef<QuickSwitchModalClass>();
            renderWithContext(
                <QuickSwitchModalWithRef
                    {...baseProps}
                    ref={ref}
                />,
            );

            expect(document.querySelector('.channel-switcher.modal-dialog')).toHaveClass('GenericModal__location--top');
        });

        it('uses the increased maximum list height on large viewports', () => {
            setViewportHeight(1200);

            expect(getQuickSwitchSuggestionListMaxHeight()).toBe(Constants.SUGGESTION_LIST_MAXHEIGHT + 300);
        });

        it('clamps the maximum list height on short viewports', () => {
            setViewportHeight(500);

            expect(getQuickSwitchSuggestionListMaxHeight()).toBe(165);
        });

        it('keeps a usable minimum list height on very short viewports', () => {
            for (const height of [240, 265, 275]) {
                setViewportHeight(height);

                expect(getQuickSwitchSuggestionListMaxHeight()).toBe(40);
            }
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
