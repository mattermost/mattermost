// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {defineMessage, FormattedMessage} from 'react-intl';
import type {IntlShape, MessageValue} from 'react-intl';

import {Button} from '@mattermost/compass-ui/components/button';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';

import type {ActionResult} from 'mattermost-redux/types/actions';
import {isEmail} from 'mattermost-redux/utils/helpers';

import BackButton from 'components/common/back_button';
import Input from 'components/widgets/inputs/input/input';

import {injectIntl} from 'utils/inject_intl';

export interface Props {
    intl: IntlShape;
    siteName?: string;
    actions: {
        sendPasswordResetEmail: (email: string) => Promise<ActionResult>;
    };
}

interface State {
    error: React.ReactNode;
    updateText: React.ReactNode;
}

export class PasswordResetSendLink extends React.PureComponent<Props, State> {
    state = {
        error: null,
        updateText: null,
    };
    resetForm = React.createRef<HTMLFormElement>();
    emailInput = React.createRef<HTMLInputElement>();

    componentDidMount() {
        const {intl, siteName} = this.props;
        document.title = intl.formatMessage<{readonly siteName: MessageValue}>(
            {
                id: 'password_form.pageTitle',
                defaultMessage: 'Password Reset | {siteName}',
            },
            {siteName: siteName || 'Mattermost'},
        );
    }

    handleSendLink = async (e: React.FormEvent) => {
        e.preventDefault();

        const email = this.emailInput.current!.value.trim().toLowerCase();
        if (!email || !isEmail(email)) {
            this.setState({
                error: (
                    <FormattedMessage
                        id='password_send.error'
                        defaultMessage='Please enter a valid email address.'
                    />
                ),
            });
            return;
        }

        // End of error checking clear error
        this.setState({error: null});

        const {data, error} = await this.props.actions.sendPasswordResetEmail(email);
        if (data) {
            this.setState({
                error: null,
                updateText: (
                    <div
                        id='passwordResetEmailSent'
                        className='reset-form'
                    >
                        <SectionNotice
                            type='success'
                            title={
                                <FormattedMessage
                                    id='password_send.link'
                                    defaultMessage='If the account exists, a password reset email will be sent to:'
                                />
                            }
                            description={
                                <>
                                    <div>
                                        <b>{email}</b>
                                    </div>
                                    <FormattedMessage
                                        id='password_send.checkInbox'
                                        defaultMessage='Please check your inbox.'
                                    />
                                </>
                            }
                        />
                    </div>
                ),
            });
            if (this.resetForm.current) {
                this.resetForm.current.hidden = true;
            }
        } else if (error) {
            this.setState({
                error: error.message,
                updateText: null,
            });
        }
    };

    render() {
        let error = null;
        if (this.state.error) {
            error = (
                <div className='form-group has-error'>
                    <label className='control-label'>{this.state.error}</label>
                </div>
            );
        }

        let formClass = 'form-group';
        if (error) {
            formClass += ' has-error';
        }

        return (
            <div>
                <BackButton/>
                <div className='col-sm-12'>
                    <div className='signup-team__container'>
                        <FormattedMessage
                            id='password_send.title'
                            tagName='h1'
                            defaultMessage='Password Reset'
                        />
                        {this.state.updateText}
                        <form
                            onSubmit={this.handleSendLink}
                            ref={this.resetForm}
                        >
                            <p>
                                <FormattedMessage
                                    id='password_send.description'
                                    defaultMessage='To reset your password, enter the email address you used to sign up'
                                />
                            </p>
                            <div className={formClass}>
                                <Input
                                    id='passwordResetEmailInput'
                                    type='email'
                                    name='email'
                                    label={defineMessage({
                                        id: 'password_send.email',
                                        defaultMessage: 'Email',
                                    })}
                                    placeholder={defineMessage({
                                        id: 'password_send.email.placeholder',
                                        defaultMessage: 'Enter the email address you used to sign up',
                                    })}
                                    ref={this.emailInput}
                                    spellCheck='false'
                                    autoFocus={true}
                                />
                            </div>
                            {error}
                            <Button
                                id='passwordResetButton'
                                type='submit'
                                emphasis='primary'
                            >
                                <FormattedMessage
                                    id='password_send.reset'
                                    defaultMessage='Reset my password'
                                />
                            </Button>
                        </form>
                    </div>
                </div>
            </div>
        );
    }
}

export default injectIntl(PasswordResetSendLink);
