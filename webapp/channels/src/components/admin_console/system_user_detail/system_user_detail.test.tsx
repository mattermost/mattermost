// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import '@testing-library/jest-dom';

import {fireEvent} from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import React from 'react';
import type {IntlShape} from 'react-intl';
import type {RouteComponentProps} from 'react-router-dom';

import type {UserPropertyField} from '@mattermost/types/properties_user';
import type {UserProfile} from '@mattermost/types/users';

import SystemUserDetail, {getUserAuthenticationTextField} from 'components/admin_console/system_user_detail/system_user_detail';
import type {Params, Props} from 'components/admin_console/system_user_detail/system_user_detail';
import {clearPropertyFieldOptionWalks, pageAllAccessControlFieldOptions} from 'components/property_fields/graph/page_all_access_control_field_options';
import {clearGraphOptionNameCache} from 'components/property_fields/graph/use_graph_option_names';
import {chipRemove} from 'components/property_fields/hierarchical_value_menu/hierarchical_value_menu_test_helpers';

import type {MockIntl} from 'tests/helpers/intl-test-helper';
import {act, renderWithContext, screen, waitFor, waitForElementToBeRemoved, within} from 'tests/react_testing_utils';
import Constants from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

jest.mock('components/property_fields/graph/page_all_access_control_field_options', () => ({
    ...jest.requireActual('components/property_fields/graph/page_all_access_control_field_options'),

    pageAllAccessControlFieldOptions: jest.fn(),
}));

const mockPageAll = jest.mocked(pageAllAccessControlFieldOptions);

// Mock user profile data
const user = Object.assign(TestHelper.getUserMock(), {auth_service: ''}) as UserProfile;
const ldapUser = {...user, auth_service: Constants.LDAP_SERVICE} as UserProfile;

// Mock getUser action result
const getUserMock = jest.fn().mockResolvedValue({data: user, error: null});
const getLdapUserMock = jest.fn().mockResolvedValue({data: ldapUser, error: null});

describe('SystemUserDetail', () => {
    const defaultProps: Props = {
        currentUserId: 'current_user_id',
        showManageUserSettings: false,
        showLockedManageUserSettings: false,
        mfaEnabled: false,
        maxFileSize: 1024 * 1024,
        ldapPictureAttributeSet: false,
        customProfileAttributeEnabled: true,
        customProfileAttributeFields: [],
        canEditAdminManaged: true,
        patchUser: jest.fn(),
        updateUserAuth: jest.fn(),
        updateUserMfa: jest.fn(),
        verifyUserEmailWithoutToken: jest.fn(),
        getUser: getUserMock,
        updateUserActive: jest.fn(),
        setNavigationBlocked: jest.fn(),
        addUserToTeam: jest.fn(),
        openModal: jest.fn(),
        getUserPreferences: jest.fn(),
        getCustomProfileAttributeFields: jest.fn().mockResolvedValue({data: []}),
        getCustomProfileAttributeValues: jest.fn().mockResolvedValue({data: {}}),
        saveCustomProfileAttribute: jest.fn().mockResolvedValue({data: {}}),
        uploadProfileImage: jest.fn().mockResolvedValue({data: true}),
        setDefaultProfileImage: jest.fn().mockResolvedValue({data: true}),
        intl: {
            formatMessage: jest.fn().mockImplementation(({defaultMessage}) => defaultMessage),
        } as MockIntl,
        ...({
            match: {
                params: {
                    user_id: 'user_id',
                },
            },
        } as RouteComponentProps<Params>),
    };

    const waitForLoadingToFinish = async () => {
        await waitForElementToBeRemoved(screen.queryAllByRole('status', {name: 'Loading Icon'}));
        await waitFor(() => expect(screen.queryByText('No teams found')).toBeInTheDocument());
    };

    test('should render', async () => {
        const props = defaultProps;
        renderWithContext(<SystemUserDetail {...props}/>);

        await waitForLoadingToFinish();
    });

    test('should show the activate user button as disabled when user is LDAP', async () => {
        const props = {
            ...defaultProps,
            getUser: getLdapUserMock,
        };

        const {container} = renderWithContext(<SystemUserDetail {...props}/>);

        await waitForLoadingToFinish();

        const activateButton = container.querySelector('button[disabled]');
        expect(activateButton).toHaveTextContent('Deactivate (Managed By LDAP)');
    });

    describe('email verification', () => {
        const unverifiedUser = {...user, email_verified: false} as UserProfile;
        const verifiedUser = {...user, email_verified: true} as UserProfile;

        test('should show the Verified badge and no verify button for a verified user', async () => {
            const props = {...defaultProps, getUser: jest.fn().mockResolvedValue({data: verifiedUser})};
            renderWithContext(<SystemUserDetail {...props}/>);
            await waitForLoadingToFinish();

            expect(screen.getByText('Verified')).toBeInTheDocument();
            expect(screen.queryByText('Not verified')).not.toBeInTheDocument();
            expect(screen.queryByRole('button', {name: 'Verify email'})).not.toBeInTheDocument();
        });

        test('should show the Not verified badge and verify button for an unverified user', async () => {
            const props = {...defaultProps, getUser: jest.fn().mockResolvedValue({data: unverifiedUser})};
            renderWithContext(<SystemUserDetail {...props}/>);
            await waitForLoadingToFinish();

            expect(screen.getByText('Not verified')).toBeInTheDocument();
            expect(screen.queryByText('Verified')).not.toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Verify email'})).toBeInTheDocument();
        });

        test('should show neither the badge nor the verify button without permission', async () => {
            // The server only includes email_verified for users with MANAGE_SYSTEM, so the field is always
            // missing here and we can't tell whether the email is verified.
            expect(user.email_verified).toBeUndefined();
            const props = {...defaultProps, canEditAdminManaged: false, getUser: jest.fn().mockResolvedValue({data: user})};
            renderWithContext(<SystemUserDetail {...props}/>);
            await waitForLoadingToFinish();

            expect(screen.queryByText('Not verified')).not.toBeInTheDocument();
            expect(screen.queryByText('Verified')).not.toBeInTheDocument();
            expect(screen.queryByRole('button', {name: 'Verify email'})).not.toBeInTheDocument();
        });

        test('should call the action and flip the UI when the verify button is clicked', async () => {
            const verifyUserEmailWithoutToken = jest.fn().mockResolvedValue({data: verifiedUser});
            const props = {...defaultProps, verifyUserEmailWithoutToken, getUser: jest.fn().mockResolvedValue({data: unverifiedUser})};
            renderWithContext(<SystemUserDetail {...props}/>);
            await waitForLoadingToFinish();

            await userEvent.click(screen.getByRole('button', {name: 'Verify email'}));

            expect(verifyUserEmailWithoutToken).toHaveBeenCalledWith(unverifiedUser.id, unverifiedUser.email);
            await waitFor(() => expect(screen.getByText('Verified')).toBeInTheDocument());
            expect(screen.queryByText('Not verified')).not.toBeInTheDocument();
            expect(screen.queryByRole('button', {name: 'Verify email'})).not.toBeInTheDocument();
        });

        test('should show an error and keep the UI unchanged when verification fails', async () => {
            const consoleSpy = jest.spyOn(console, 'error').mockImplementation(() => {});
            const verifyUserEmailWithoutToken = jest.fn().mockResolvedValue({error: {message: 'Verify failed'}});
            const props = {...defaultProps, verifyUserEmailWithoutToken, getUser: jest.fn().mockResolvedValue({data: unverifiedUser})};
            renderWithContext(<SystemUserDetail {...props}/>);
            await waitForLoadingToFinish();

            await userEvent.click(screen.getByRole('button', {name: 'Verify email'}));

            expect(await screen.findByText('Verify failed')).toBeInTheDocument();
            expect(screen.getByText('Not verified')).toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Verify email'})).toBeInTheDocument();
            consoleSpy.mockRestore();
        });

        test('should show a specific message and keep the badge unchanged when the email changed (409)', async () => {
            const consoleSpy = jest.spyOn(console, 'error').mockImplementation(() => {});
            const verifyUserEmailWithoutToken = jest.fn().mockResolvedValue({error: {message: 'The user\'s email address does not match', status_code: 409}});
            const props = {...defaultProps, verifyUserEmailWithoutToken, getUser: jest.fn().mockResolvedValue({data: unverifiedUser})};
            renderWithContext(<SystemUserDetail {...props}/>);
            await waitForLoadingToFinish();

            await userEvent.click(screen.getByRole('button', {name: 'Verify email'}));

            expect(await screen.findByText('This user\'s email address has changed since this page was loaded. Reload the page to see the current address before verifying.')).toBeInTheDocument();
            expect(verifyUserEmailWithoutToken).toHaveBeenCalledWith(unverifiedUser.id, unverifiedUser.email);
            expect(screen.getByText('Not verified')).toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Verify email'})).toBeInTheDocument();
            consoleSpy.mockRestore();
        });

        test('should only flip the badge and not overwrite other state with the verify response', async () => {
            // position is rendered straight from the user held in state, so it shows whether the response was merged in
            const staleResponse = {...verifiedUser, position: 'Stale position'} as UserProfile;
            const verifyUserEmailWithoutToken = jest.fn().mockResolvedValue({data: staleResponse});
            const props = {...defaultProps, verifyUserEmailWithoutToken, getUser: jest.fn().mockResolvedValue({data: {...unverifiedUser, position: 'Original position'}})};
            renderWithContext(<SystemUserDetail {...props}/>);
            await waitForLoadingToFinish();

            await userEvent.click(screen.getByRole('button', {name: 'Verify email'}));

            await waitFor(() => expect(screen.getByText('Verified')).toBeInTheDocument());
            expect(screen.queryByText('Stale position')).not.toBeInTheDocument();
            expect(screen.getByText('Original position')).toBeInTheDocument();
        });

        test('should disable the verify button while the request is pending', async () => {
            let resolveVerify: (value: {data: UserProfile}) => void = () => {};
            const verifyUserEmailWithoutToken = jest.fn().mockReturnValue(new Promise((resolve) => {
                resolveVerify = resolve;
            }));
            const props = {...defaultProps, verifyUserEmailWithoutToken, getUser: jest.fn().mockResolvedValue({data: unverifiedUser})};
            renderWithContext(<SystemUserDetail {...props}/>);
            await waitForLoadingToFinish();

            await userEvent.click(screen.getByRole('button', {name: 'Verify email'}));

            await waitFor(() => expect(screen.getByRole('button', {name: 'Verify email'})).toBeDisabled());
            await userEvent.click(screen.getByRole('button', {name: 'Verify email'}));
            expect(verifyUserEmailWithoutToken).toHaveBeenCalledTimes(1);

            // Saving is blocked until the verification settles so the two responses can't interleave
            await userEvent.type(screen.getByPlaceholderText('Enter first name'), 'x');
            expect(screen.getByRole('button', {name: 'Save'})).toBeDisabled();

            await act(async () => {
                resolveVerify({data: verifiedUser});
            });
            await waitFor(() => expect(screen.getByText('Verified')).toBeInTheDocument());
            expect(screen.getByRole('button', {name: 'Save'})).toBeEnabled();
        });

        test('should hide the badge and disable the verify button while the email is edited', async () => {
            const props = {...defaultProps, getUser: jest.fn().mockResolvedValue({data: unverifiedUser})};
            renderWithContext(<SystemUserDetail {...props}/>);
            await waitForLoadingToFinish();

            const emailInput = screen.getByLabelText('Email');
            await userEvent.type(emailInput, 'x');

            expect(screen.queryByText('Not verified')).not.toBeInTheDocument();
            expect(screen.queryByText('Verified')).not.toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Verify email'})).toBeDisabled();

            await userEvent.type(emailInput, '{backspace}');

            expect(screen.getByText('Not verified')).toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Verify email'})).toBeEnabled();
        });
    });

    test('should not fetch CPA data if disabled', async () => {
        const getCustomProfileAttributeFields = jest.fn().mockResolvedValue({data: []});
        const getCustomProfileAttributeValues = jest.fn().mockResolvedValue({data: {}});

        const props = {
            ...defaultProps,
            customProfileAttributeEnabled: false,
            getCustomProfileAttributeFields,
            getCustomProfileAttributeValues,
        };
        renderWithContext(<SystemUserDetail {...props}/>);

        await waitForLoadingToFinish();

        expect(getCustomProfileAttributeFields).not.toHaveBeenCalled();
        expect(getCustomProfileAttributeValues).not.toHaveBeenCalled();
    });

    const cachedCpaField = {
        id: 'cpa-cached',
        name: 'department',
        type: 'text',
        group_id: 'custom_profile_attributes',
        create_at: 0,
        update_at: 0,
        delete_at: 0,
        created_by: '',
        updated_by: '',
        target_id: '',
        target_type: '',
        object_type: 'user',
        attrs: {sort_order: 0, visibility: 'when_set', value_type: ''},
    } as UserPropertyField;

    // Attribute Management mirrors its own writes into the CPA slice in the
    // originating tab and property_field_* events keep other sessions current,
    // so a populated cache is trustworthy: fetch only when nothing is cached,
    // and leave an existing list untouched.
    test.each([
        ['nothing is cached', [] as UserPropertyField[], 1],
        ['definitions are already cached', [cachedCpaField], 0],
    ])('should fetch CPA definitions on mount only when %s', async (_label, customProfileAttributeFields, expectedCalls) => {
        const getCustomProfileAttributeFields = jest.fn().mockResolvedValue({data: []});

        renderWithContext(
            <SystemUserDetail
                {...defaultProps}
                customProfileAttributeFields={customProfileAttributeFields}
                getCustomProfileAttributeFields={getCustomProfileAttributeFields}
            />,
        );

        await waitForLoadingToFinish();

        expect(getCustomProfileAttributeFields).toHaveBeenCalledTimes(expectedCalls);
    });

    describe('change detection', () => {
        test('should detect email changes and enable save', async () => {
            const userEventInstance = userEvent.setup();
            renderWithContext(<SystemUserDetail {...defaultProps}/>);

            await waitForElementToBeRemoved(() => screen.queryAllByTestId('loadingSpinner'));

            const emailInput = screen.getByLabelText('Email');
            await userEventInstance.clear(emailInput);
            await userEventInstance.type(emailInput, 'newemail@example.com');
            expect(defaultProps.setNavigationBlocked).toHaveBeenCalledWith(true);
        });

        test('should detect username changes and enable save', async () => {
            const userEventInstance = userEvent.setup();
            renderWithContext(<SystemUserDetail {...defaultProps}/>);

            await waitForElementToBeRemoved(() => screen.queryAllByTestId('loadingSpinner'));

            const usernameInput = screen.getByPlaceholderText('Enter username');
            await userEventInstance.clear(usernameInput);
            await userEventInstance.type(usernameInput, 'newusername');
            expect(defaultProps.setNavigationBlocked).toHaveBeenCalledWith(true);
        });

        test.each([
            ['first name', 'Enter first name'],
            ['last name', 'Enter last name'],
        ])('should detect %s changes and enable save', async (_fieldName, placeholder) => {
            const userEventInstance = userEvent.setup();
            const setNavigationBlocked = jest.fn();
            renderWithContext(
                <SystemUserDetail
                    {...defaultProps}
                    setNavigationBlocked={setNavigationBlocked}
                />,
            );

            await waitForElementToBeRemoved(() => screen.queryAllByTestId('loadingSpinner'));

            const input = screen.getByPlaceholderText(placeholder);
            await userEventInstance.clear(input);
            await userEventInstance.type(input, 'New Name');

            expect(screen.getByRole('button', {name: 'Save'})).toBeEnabled();
            expect(setNavigationBlocked).toHaveBeenCalledWith(true);
        });
    });

    describe('name editing', () => {
        const nameUser = {
            ...user,
            first_name: 'Old First',
            last_name: 'Old Last',
        };

        test('should show name changes, trim values, and patch the user on save', async () => {
            const userEventInstance = userEvent.setup();
            const getNameUser = jest.fn().mockResolvedValue({data: nameUser, error: null});
            const patchUser = jest.fn().mockImplementation((updatedUser: UserProfile) => Promise.resolve({data: updatedUser, error: null}));
            renderWithContext(
                <SystemUserDetail
                    {...defaultProps}
                    getUser={getNameUser}
                    patchUser={patchUser}
                />,
            );

            await waitForElementToBeRemoved(() => screen.queryAllByTestId('loadingSpinner'));

            const firstNameInput = screen.getByPlaceholderText('Enter first name');
            const lastNameInput = screen.getByPlaceholderText('Enter last name');
            await userEventInstance.clear(firstNameInput);
            await userEventInstance.type(firstNameInput, '  New First  ');
            await userEventInstance.clear(lastNameInput);
            await userEventInstance.type(lastNameInput, '  New Last  ');
            await userEventInstance.click(screen.getByRole('button', {name: 'Save'}));

            const changesList = await screen.findByTestId('changesList');
            expect(changesList).toHaveTextContent('First Name: Old First → New First');
            expect(changesList).toHaveTextContent('Last Name: Old Last → New Last');

            await userEventInstance.click(screen.getByRole('button', {name: 'Save Changes'}));

            await waitFor(() => {
                expect(patchUser).toHaveBeenCalledWith(expect.objectContaining({
                    first_name: 'New First',
                    last_name: 'New Last',
                }));
            });
        });

        test('should translate empty values in the name change summary', async () => {
            const userEventInstance = userEvent.setup();
            const getNameUser = jest.fn().mockResolvedValue({data: nameUser, error: null});
            renderWithContext(
                <SystemUserDetail
                    {...defaultProps}
                    getUser={getNameUser}
                />,
                {},
                {
                    intlMessages: {
                        'admin.userDetail.saveChangesModal.empty': '(translated empty)',
                    },
                },
            );

            await waitForElementToBeRemoved(() => screen.queryAllByTestId('loadingSpinner'));

            await userEventInstance.clear(screen.getByPlaceholderText('Enter first name'));
            await userEventInstance.click(screen.getByRole('button', {name: 'Save'}));

            expect(await screen.findByTestId('changesList')).toHaveTextContent('First Name: Old First → (translated empty)');
        });

        test('should reset first and last names on cancel', async () => {
            const userEventInstance = userEvent.setup();
            const getNameUser = jest.fn().mockResolvedValue({data: nameUser, error: null});
            renderWithContext(
                <SystemUserDetail
                    {...defaultProps}
                    getUser={getNameUser}
                />,
            );

            await waitForElementToBeRemoved(() => screen.queryAllByTestId('loadingSpinner'));

            const firstNameInput = screen.getByPlaceholderText('Enter first name');
            const lastNameInput = screen.getByPlaceholderText('Enter last name');
            await userEventInstance.clear(firstNameInput);
            await userEventInstance.type(firstNameInput, 'New First');
            await userEventInstance.clear(lastNameInput);
            await userEventInstance.type(lastNameInput, 'New Last');
            await userEventInstance.click(screen.getByRole('button', {name: 'Cancel'}));

            expect(firstNameInput).toHaveValue('Old First');
            expect(lastNameInput).toHaveValue('Old Last');
            expect(screen.getByRole('button', {name: 'Save'})).toBeDisabled();
        });
    });

    describe('profile picture editing', () => {
        test('should upload a selected profile picture on behalf of the user and enable removal', async () => {
            const uploadProfileImage = jest.fn().mockResolvedValue({data: true});
            renderWithContext(
                <SystemUserDetail
                    {...defaultProps}
                    uploadProfileImage={uploadProfileImage}
                />,
            );

            await waitForElementToBeRemoved(() => screen.queryAllByTestId('loadingSpinner'));

            const file = new File(['image-bytes'], 'avatar.png', {type: 'image/png'});
            fireEvent.change(screen.getByTestId('adminUserCardPictureInput'), {target: {files: [file]}});

            await waitFor(() => {
                expect(uploadProfileImage).toHaveBeenCalledWith(user.id, file);
            });

            // After a successful upload the user now has a custom picture, so removal becomes available.
            await userEvent.click(screen.getByTestId('adminUserCardPictureButton'));
            expect(await screen.findByText('Remove Picture')).toBeInTheDocument();
        });

        test('should surface a server error when the upload fails', async () => {
            const uploadProfileImage = jest.fn().mockResolvedValue({error: {message: 'Server rejected image'}});
            renderWithContext(
                <SystemUserDetail
                    {...defaultProps}
                    uploadProfileImage={uploadProfileImage}
                />,
            );

            await waitForElementToBeRemoved(() => screen.queryAllByTestId('loadingSpinner'));

            const file = new File(['image-bytes'], 'avatar.png', {type: 'image/png'});
            fireEvent.change(screen.getByTestId('adminUserCardPictureInput'), {target: {files: [file]}});

            expect(await screen.findByText('Server rejected image')).toBeInTheDocument();

            // The edit control should be usable again after the failure.
            expect(screen.getByTestId('adminUserCardPictureButton')).toBeEnabled();
        });

        test('should reject an unsupported image type without uploading', async () => {
            const uploadProfileImage = jest.fn().mockResolvedValue({data: true});
            renderWithContext(
                <SystemUserDetail
                    {...defaultProps}
                    uploadProfileImage={uploadProfileImage}
                />,
            );

            await waitForElementToBeRemoved(() => screen.queryAllByTestId('loadingSpinner'));

            const file = new File(['image-bytes'], 'avatar.gif', {type: 'image/gif'});
            fireEvent.change(screen.getByTestId('adminUserCardPictureInput'), {target: {files: [file]}});

            expect(await screen.findByText('Only BMP, JPG, JPEG, or PNG images are supported.')).toBeInTheDocument();
            expect(uploadProfileImage).not.toHaveBeenCalled();
        });

        test('should reject a file that exceeds the maximum size without uploading', async () => {
            const uploadProfileImage = jest.fn().mockResolvedValue({data: true});
            renderWithContext(
                <SystemUserDetail
                    {...defaultProps}
                    maxFileSize={4}
                    uploadProfileImage={uploadProfileImage}
                />,
            );

            await waitForElementToBeRemoved(() => screen.queryAllByTestId('loadingSpinner'));

            const file = new File(['too-many-bytes'], 'avatar.png', {type: 'image/png'});
            fireEvent.change(screen.getByTestId('adminUserCardPictureInput'), {target: {files: [file]}});

            expect(await screen.findByText(/File is too large/)).toBeInTheDocument();
            expect(uploadProfileImage).not.toHaveBeenCalled();
        });

        test('should reset the picture to default when removing and hide the removal option', async () => {
            const userWithPicture = {...user, last_picture_update: 12345};
            const getUserWithPicture = jest.fn().mockResolvedValue({data: userWithPicture, error: null});
            const setDefaultProfileImage = jest.fn().mockResolvedValue({data: true});
            renderWithContext(
                <SystemUserDetail
                    {...defaultProps}
                    getUser={getUserWithPicture}
                    setDefaultProfileImage={setDefaultProfileImage}
                />,
            );

            await waitForElementToBeRemoved(() => screen.queryAllByTestId('loadingSpinner'));

            await userEvent.click(screen.getByTestId('adminUserCardPictureButton'));
            await userEvent.click(screen.getByText('Remove Picture'));

            await waitFor(() => {
                expect(setDefaultProfileImage).toHaveBeenCalledWith(user.id);
            });

            // The user no longer has a custom picture, so removal is no longer offered.
            await userEvent.click(screen.getByTestId('adminUserCardPictureButton'));
            expect(await screen.findByText('Upload Picture')).toBeInTheDocument();
            expect(screen.queryByText('Remove Picture')).not.toBeInTheDocument();
        });

        test('should surface a server error when removal fails', async () => {
            const userWithPicture = {...user, last_picture_update: 12345};
            const getUserWithPicture = jest.fn().mockResolvedValue({data: userWithPicture, error: null});
            const setDefaultProfileImage = jest.fn().mockResolvedValue({error: {message: 'Server rejected removal'}});
            renderWithContext(
                <SystemUserDetail
                    {...defaultProps}
                    getUser={getUserWithPicture}
                    setDefaultProfileImage={setDefaultProfileImage}
                />,
            );

            await waitForElementToBeRemoved(() => screen.queryAllByTestId('loadingSpinner'));

            await userEvent.click(screen.getByTestId('adminUserCardPictureButton'));
            await userEvent.click(screen.getByText('Remove Picture'));

            expect(await screen.findByText('Server rejected removal')).toBeInTheDocument();

            // The edit control should be usable again after the failure.
            expect(screen.getByTestId('adminUserCardPictureButton')).toBeEnabled();
        });

        test('should not offer picture editing for provider-managed pictures', async () => {
            const getLdapUser = jest.fn().mockResolvedValue({data: ldapUser, error: null});
            renderWithContext(
                <SystemUserDetail
                    {...defaultProps}
                    getUser={getLdapUser}
                    ldapPictureAttributeSet={true}
                />,
            );

            await waitForLoadingToFinish();

            expect(screen.queryByTestId('adminUserCardPictureButton')).not.toBeInTheDocument();
        });

        test('should offer picture editing for provider users when the picture is not synced', async () => {
            const getLdapUser = jest.fn().mockResolvedValue({data: ldapUser, error: null});
            renderWithContext(
                <SystemUserDetail
                    {...defaultProps}
                    getUser={getLdapUser}
                    ldapPictureAttributeSet={false}
                />,
            );

            await waitForLoadingToFinish();

            expect(screen.getByTestId('adminUserCardPictureButton')).toBeInTheDocument();
        });
    });

    describe('email validation', () => {
        test('should handle email validation and still set navigation blocking', async () => {
            const userEventInstance = userEvent.setup();
            renderWithContext(<SystemUserDetail {...defaultProps}/>);

            await waitForElementToBeRemoved(() => screen.queryAllByTestId('loadingSpinner'));

            const emailInput = screen.getByLabelText('Email');
            await userEventInstance.clear(emailInput);
            await userEventInstance.type(emailInput, 'invalid-email');

            // Navigation should still be blocked even with invalid email
            expect(defaultProps.setNavigationBlocked).toHaveBeenCalledWith(true);
        });

        test('should not show validation error for valid email', async () => {
            const userEventInstance = userEvent.setup();
            renderWithContext(<SystemUserDetail {...defaultProps}/>);

            await waitForElementToBeRemoved(() => screen.queryAllByTestId('loadingSpinner'));

            const emailInput = screen.getByLabelText('Email');
            await userEventInstance.clear(emailInput);
            await userEventInstance.type(emailInput, 'valid@email.com');

            await waitFor(() => {
                expect(screen.queryByText('Invalid email address')).not.toBeInTheDocument();
            });
        });

        test('should show validation error for empty email', async () => {
            const userEventInstance = userEvent.setup();
            renderWithContext(<SystemUserDetail {...defaultProps}/>);

            await waitForElementToBeRemoved(() => screen.queryAllByTestId('loadingSpinner'));

            const emailInput = screen.getByLabelText('Email');
            await userEventInstance.clear(emailInput);
            await userEventInstance.type(emailInput, '  ');

            await waitFor(() => {
                expect(screen.getByText('Email cannot be empty')).toBeInTheDocument();
            });
        });
    });

    describe('username validation', () => {
        test('should show validation error for empty username', async () => {
            const userEventInstance = userEvent.setup();
            renderWithContext(<SystemUserDetail {...defaultProps}/>);

            await waitForElementToBeRemoved(() => screen.queryAllByTestId('loadingSpinner'));

            const usernameInput = screen.getByPlaceholderText('Enter username');
            await userEventInstance.clear(usernameInput);
            await userEventInstance.type(usernameInput, '  ');

            await waitFor(() => {
                expect(screen.getByText('Username cannot be empty')).toBeInTheDocument();
            });
        });
    });

    describe('authData validation', () => {
        const samlUser = {...user, auth_service: Constants.SAML_SERVICE, auth_data: 'test-auth-data'} as UserProfile;
        const getSamlUserMock = jest.fn().mockResolvedValue({data: samlUser, error: null});

        test('should show validation error for empty authData', async () => {
            const userEventInstance = userEvent.setup();
            const props = {
                ...defaultProps,
                getUser: getSamlUserMock,
            };
            renderWithContext(<SystemUserDetail {...props}/>);

            await waitForElementToBeRemoved(() => screen.queryAllByTestId('loadingSpinner'));

            const authDataInput = screen.getByPlaceholderText('Enter auth data');
            await userEventInstance.clear(authDataInput);
            await userEventInstance.type(authDataInput, '  ');

            await waitFor(() => {
                expect(screen.getByText('Auth Data cannot be empty')).toBeInTheDocument();
            });
        });

        test('should show validation error for authData exceeding 128 characters', async () => {
            const userEventInstance = userEvent.setup();
            const props = {
                ...defaultProps,
                getUser: getSamlUserMock,
            };
            renderWithContext(<SystemUserDetail {...props}/>);

            await waitForElementToBeRemoved(() => screen.queryAllByTestId('loadingSpinner'));

            const authDataInput = screen.getByPlaceholderText('Enter auth data');
            const longAuthData = 'a'.repeat(129); // 129 characters, exceeds max
            await userEventInstance.clear(authDataInput);
            await userEventInstance.type(authDataInput, longAuthData);

            await waitFor(() => {
                expect(screen.getByText('Auth Data must be 128 characters or less')).toBeInTheDocument();
            });
        });

        test('should not show validation error for valid authData', async () => {
            const userEventInstance = userEvent.setup();
            const props = {
                ...defaultProps,
                getUser: getSamlUserMock,
            };
            renderWithContext(<SystemUserDetail {...props}/>);

            await waitForElementToBeRemoved(() => screen.queryAllByTestId('loadingSpinner'));

            const authDataInput = screen.getByPlaceholderText('Enter auth data');
            const validAuthData = 'a'.repeat(128); // Exactly 128 characters
            await userEventInstance.clear(authDataInput);
            await userEventInstance.type(authDataInput, validAuthData);

            await waitFor(() => {
                expect(screen.queryByText('Auth Data must be 128 characters or less')).not.toBeInTheDocument();
                expect(screen.queryByText('Auth Data cannot be empty')).not.toBeInTheDocument();
            });
        });
    });

    describe('error handling', () => {
        test('should handle getUser error correctly', async () => {
            // Suppress expected console errors
            const consoleSpy = jest.spyOn(console, 'error').mockImplementation(() => {});

            const getUserErrorMock = jest.fn().mockResolvedValue({
                data: null,
                error: {message: 'User not found'},
            });

            const props = {
                ...defaultProps,
                getUser: getUserErrorMock,
            };

            renderWithContext(<SystemUserDetail {...props}/>);

            await waitFor(() => {
                expect(screen.getByText('Cannot load User')).toBeInTheDocument();
            });

            consoleSpy.mockRestore();
        });

        test('should handle updateUserActive error correctly', async () => {
            const userEventInstance = userEvent.setup();

            // Suppress expected console errors
            const consoleSpy = jest.spyOn(console, 'error').mockImplementation(() => {});

            const updateUserActiveMock = jest.fn().mockResolvedValue({
                data: null,
                error: {message: 'Activation failed'},
            });
            const getUserDeactivatedMock = jest.fn().mockResolvedValue({
                data: {...user, delete_at: 123456789}, // Deactivated user
                error: null,
            });

            const props = {
                ...defaultProps,
                getUser: getUserDeactivatedMock,
                updateUserActive: updateUserActiveMock,
            };

            renderWithContext(<SystemUserDetail {...props}/>);

            await waitForElementToBeRemoved(() => screen.queryAllByTestId('loadingSpinner'));

            // Find and click activate button
            const activateButton = screen.getByText('Activate');
            await userEventInstance.click(activateButton);

            await waitFor(() => {
                expect(screen.getByText('Activation failed')).toBeInTheDocument();
            });

            consoleSpy.mockRestore();
        });
    });

    describe('CPA field labels', () => {
        const buildCPAField = (overrides: Partial<UserPropertyField['attrs']> = {}): UserPropertyField => ({
            id: 'cpa-1',
            name: 'department',
            type: 'text',
            group_id: 'custom_profile_attributes',
            create_at: 0,
            update_at: 0,
            delete_at: 0,
            created_by: '',
            updated_by: '',
            target_id: '',
            target_type: '',

            // The picker short-circuits to its missing-identity error without
            // this, and every "the field is editable" assertion below would pass
            // for the wrong reason.
            object_type: 'user',
            attrs: {
                sort_order: 0,
                visibility: 'when_set',
                value_type: '',
                ...overrides,
            },
        });

        test('should render CPA label using display_name', async () => {
            const cpaField = buildCPAField({display_name: 'Engineering Department'});
            const props = {
                ...defaultProps,
                customProfileAttributeFields: [cpaField],
                getCustomProfileAttributeFields: jest.fn().mockResolvedValue({data: [cpaField]}),
            };

            renderWithContext(<SystemUserDetail {...props}/>);

            await waitForLoadingToFinish();

            const labelEl = await screen.findByTestId('user-detail-custom-attribute-label-cpa-1');
            expect(labelEl).toHaveTextContent('Engineering Department');
            expect(labelEl).not.toHaveTextContent('department');
        });

        test('should fall back to name when display_name is empty', async () => {
            const cpaField = buildCPAField({display_name: ''});
            const props = {
                ...defaultProps,
                customProfileAttributeFields: [cpaField],
                getCustomProfileAttributeFields: jest.fn().mockResolvedValue({data: [cpaField]}),
            };

            renderWithContext(<SystemUserDetail {...props}/>);

            await waitForLoadingToFinish();

            const labelEl = await screen.findByTestId('user-detail-custom-attribute-label-cpa-1');
            expect(labelEl).toHaveTextContent('department');
        });

        test('should show owner management indicator for owner-managed CPA field', async () => {
            const cpaField = buildCPAField({
                owners: [{id: 'com.mattermost.scim', type: 'plugin', scopes: ['entra']}],
            });
            const props = {
                ...defaultProps,
                customProfileAttributeFields: [cpaField],
                getCustomProfileAttributeFields: jest.fn().mockResolvedValue({data: [cpaField]}),
            };

            renderWithContext(<SystemUserDetail {...props}/>);

            await waitForLoadingToFinish();

            expect(screen.getByTestId('user-detail-cpa-field__owner-department-com.mattermost.scim')).toHaveTextContent('com.mattermost.scim: entra');
            expect(screen.getByText('Synced with:')).toBeInTheDocument();

            const input = screen.getByTestId('user-detail-custom-attribute-label-cpa-1').querySelector('input');
            expect(input).toBeDisabled();
        });

        test('should show an OpenID Connect chip and lock the input for an OpenID Connect-synced CPA field', async () => {
            const cpaField = buildCPAField({openid: 'org.department'});
            const props = {
                ...defaultProps,
                customProfileAttributeFields: [cpaField],
                getCustomProfileAttributeFields: jest.fn().mockResolvedValue({data: [cpaField]}),
            };

            renderWithContext(<SystemUserDetail {...props}/>);

            await waitForLoadingToFinish();

            expect(screen.getByTestId('user-detail-cpa-field__openid-department')).toHaveTextContent('OpenID Connect: org.department');
            expect(screen.getByText('Synced with:')).toBeInTheDocument();

            const input = screen.getByTestId('user-detail-custom-attribute-label-cpa-1').querySelector('input');
            expect(input).toBeDisabled();
        });

        test('should render a graph field\'s stored option ids as names', async () => {
            const graphField = {
                ...buildCPAField({
                    options: [
                        {id: 'opt-1', name: 'Alpha'},
                        {id: 'opt-2', name: 'Beta'},
                    ],
                }),
                type: 'graph',
            } as UserPropertyField;
            const props = {
                ...defaultProps,
                customProfileAttributeFields: [graphField],
                getCustomProfileAttributeFields: jest.fn().mockResolvedValue({data: [graphField]}),
                getCustomProfileAttributeValues: jest.fn().mockResolvedValue({data: {[graphField.id]: ['opt-1', 'opt-2']}}),
            };

            renderWithContext(<SystemUserDetail {...props}/>);

            await waitForLoadingToFinish();

            const fieldContainer = screen.getByTestId('user-detail-custom-attribute-label-cpa-1');
            expect(fieldContainer).toHaveTextContent('Alpha');
            expect(fieldContainer).toHaveTextContent('Beta');
            expect(fieldContainer).not.toHaveTextContent('opt-1');
            expect(fieldContainer).not.toHaveTextContent('opt-2');
        });

        test('should resolve graph field option ids to names in the change summary', async () => {
            const options = [
                {id: 'opt-1', name: 'Alpha'},
                {id: 'opt-2', name: 'Beta'},
                {id: 'opt-3', name: 'Gamma'},
            ];
            mockPageAll.mockResolvedValue(options);
            const graphField = {
                ...buildCPAField({options}),
                type: 'graph',
                object_type: 'user',
            } as UserPropertyField;
            const props = {
                ...defaultProps,
                customProfileAttributeFields: [graphField],
                getCustomProfileAttributeFields: jest.fn().mockResolvedValue({data: [graphField]}),
                getCustomProfileAttributeValues: jest.fn().mockResolvedValue({data: {[graphField.id]: ['opt-1', 'opt-2']}}),
            };

            renderWithContext(<SystemUserDetail {...props}/>);

            await waitForLoadingToFinish();

            await userEvent.click(screen.getByTestId('cpa-graph-select-cpa-1'));
            await userEvent.click(await screen.findByRole('menuitemcheckbox', {name: 'Gamma'}));
            await userEvent.keyboard('{Escape}');
            await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());

            await userEvent.click(screen.getByRole('button', {name: 'Save'}));

            const changesList = await screen.findByTestId('changesList');
            expect(changesList).toHaveTextContent('Alpha and Beta → Alpha, Beta, and Gamma');
            expect(changesList).not.toHaveTextContent('opt-1');
            expect(changesList).not.toHaveTextContent('opt-2');
            expect(changesList).not.toHaveTextContent('opt-3');
        });

        describe('CPA validation and locks', () => {
            const REQUIRED = 'This attribute is required.';
            const INVALID_EMAIL = 'Invalid email address';
            const ADMIN_MANAGED = 'This field can only be changed by an administrator.';

            const renderWithField = (field: UserPropertyField, value?: string | string[], overrides: Partial<Props> = {}) => renderWithContext(
                <SystemUserDetail
                    {...defaultProps}
                    customProfileAttributeFields={[field]}
                    getCustomProfileAttributeFields={jest.fn().mockResolvedValue({data: [field]})}
                    getCustomProfileAttributeValues={jest.fn().mockResolvedValue({data: value === undefined ? {} : {[field.id]: value}})}
                    {...overrides}
                />,
            );
            const cpaField = () => screen.getByTestId('user-detail-custom-attribute-label-cpa-1');
            const cpaInput = () => cpaField().querySelector('input') as HTMLInputElement;
            const fieldAlert = () => within(cpaField()).getByRole('alert');
            const saveButton = () => screen.getByRole('button', {name: 'Save'});

            test('shows a required error when a required value is cleared', async () => {
                renderWithField(buildCPAField({required: true} as Partial<UserPropertyField['attrs']>), 'Eng');
                await waitForLoadingToFinish();

                await userEvent.clear(cpaInput());

                expect(fieldAlert()).toHaveTextContent(REQUIRED);
                expect(saveButton()).toBeDisabled();
            });

            test('shows a required error for a cleared required select', async () => {
                const field = {
                    ...buildCPAField({required: true, options: [{id: 'opt-1', name: 'One'}]} as Partial<UserPropertyField['attrs']>),
                    type: 'select',
                } as UserPropertyField;
                renderWithField(field, 'opt-1');
                await waitForLoadingToFinish();

                await userEvent.click(screen.getByTestId('user-detail-custom-attribute-combobox-cpa-1-clear'));

                expect(fieldAlert()).toHaveTextContent(REQUIRED);
                expect(saveButton()).toBeDisabled();
            });

            test('shows a required error for a required multiselect cleared to no values', async () => {
                const field = {
                    ...buildCPAField({required: true, options: [{id: 'opt-1', name: 'One'}]} as Partial<UserPropertyField['attrs']>),
                    type: 'multiselect',
                } as UserPropertyField;
                renderWithField(field, ['opt-1']);
                await waitForLoadingToFinish();

                expect(within(cpaField()).queryByRole('alert')).not.toBeInTheDocument();
                await userEvent.click(cpaField().querySelector<HTMLElement>('[data-chip-remove]')!);

                expect(fieldAlert()).toHaveTextContent(REQUIRED);
                expect(saveButton()).toBeDisabled();
            });

            test('clears the error when a field is reverted to its original value', async () => {
                renderWithField(buildCPAField({value_type: 'email'}), 'legacy');
                await waitForLoadingToFinish();

                fireEvent.change(cpaInput(), {target: {value: 'legacy2'}});
                expect(fieldAlert()).toHaveTextContent(INVALID_EMAIL);
                expect(saveButton()).toBeDisabled();

                fireEvent.change(cpaInput(), {target: {value: 'legacy'}});
                expect(within(cpaField()).queryByRole('alert')).not.toBeInTheDocument();
                expect(saveButton()).toBeDisabled();
            });

            test('accepts a padded email and an optional whitespace-only value', async () => {
                renderWithField(buildCPAField({value_type: 'email'}));
                await waitForLoadingToFinish();

                fireEvent.change(cpaInput(), {target: {value: ' a@b.co '}});
                expect(within(cpaField()).queryByRole('alert')).not.toBeInTheDocument();

                fireEvent.change(cpaInput(), {target: {value: '   '}});
                expect(within(cpaField()).queryByRole('alert')).not.toBeInTheDocument();
                expect(saveButton()).toBeEnabled();
            });

            test('allows clearing an optional email', async () => {
                renderWithField(buildCPAField({value_type: 'email'}), 'a@b.co');
                await waitForLoadingToFinish();

                await userEvent.clear(cpaInput());

                expect(screen.queryByText(INVALID_EMAIL)).not.toBeInTheDocument();
                expect(saveButton()).toBeEnabled();
            });

            test('still rejects an invalid email', async () => {
                renderWithField(buildCPAField({value_type: 'email'}));
                await waitForLoadingToFinish();

                await userEvent.type(cpaInput(), 'nope');

                expect(fieldAlert()).toHaveTextContent(INVALID_EMAIL);
                expect(cpaInput()).toHaveAttribute('aria-invalid', 'true');
                expect(saveButton()).toBeDisabled();
            });

            test('clears the error once the value is fixed', async () => {
                renderWithField(buildCPAField({value_type: 'email'}));
                await waitForLoadingToFinish();

                fireEvent.change(cpaInput(), {target: {value: 'nope'}});
                expect(fieldAlert()).toHaveTextContent(INVALID_EMAIL);

                fireEvent.change(cpaInput(), {target: {value: 'a@b.co'}});
                expect(within(cpaField()).queryByRole('alert')).not.toBeInTheDocument();
                expect(saveButton()).toBeEnabled();
            });

            test('locks an admin-managed field without manage_system', async () => {
                renderWithField(buildCPAField({managed: 'admin'}), 'Eng', {canEditAdminManaged: false});
                await waitForLoadingToFinish();

                expect(cpaInput()).toBeDisabled();
                expect(screen.getByText(ADMIN_MANAGED)).toBeInTheDocument();
            });

            test('keeps an admin-managed field editable with manage_system', async () => {
                renderWithField(buildCPAField({managed: 'admin'}), 'Eng');
                await waitForLoadingToFinish();

                expect(cpaInput()).toBeEnabled();
                expect(screen.queryByText(ADMIN_MANAGED)).not.toBeInTheDocument();
            });

            test('does not validate an untouched pre-existing invalid value', async () => {
                renderWithField(buildCPAField({value_type: 'email'}), 'legacy');
                await waitForLoadingToFinish();

                expect(cpaInput()).toHaveValue('legacy');
                expect(screen.queryByText(INVALID_EMAIL)).not.toBeInTheDocument();
                expect(saveButton()).toBeDisabled();
            });
        });

        describe('graph omit-unlock', () => {
            const OMITTED_COPY = 'This field has too many options to be edited here.';

            const graphOption = (id: string, name: string, parents: string[] = []) => ({
                id, name, parents, create_at: 1,
            });

            // Regime 1: a small field that inlines every option.
            const REGIME_1 = [
                graphOption('opt-1', 'Alpha'),
                graphOption('opt-2', 'Beta'),
                graphOption('opt-3', 'Gamma'),
                graphOption('opt-4', 'Delta'),
                graphOption('opt-5', 'Epsilon'),
            ];

            // Regime 2: 201-1000 options, still inlined in full, carrying
            // neither options_omitted nor options_count.
            const REGIME_2 = Array.from(
                {length: 300},
                (_, index) => graphOption(`big-${index}`, `Big ${index}`),
            );

            const buildGraphField = (overrides: Partial<UserPropertyField['attrs']> = {}) => ({
                ...buildCPAField(overrides),
                type: 'graph',
            } as UserPropertyField);

            const renderDetail = (
                field: UserPropertyField,
                values: string | string[] | undefined,
                {propOverrides = {}}: {propOverrides?: Partial<Props>} = {},
            ) => {
                const props = {
                    ...defaultProps,
                    customProfileAttributeFields: [field],
                    getCustomProfileAttributeFields: jest.fn().mockResolvedValue({data: [field]}),
                    getCustomProfileAttributeValues: jest.fn().mockResolvedValue({
                        data: values ? {[field.id]: values} : {},
                    }),
                    ...propOverrides,
                };

                return renderWithContext(<SystemUserDetail {...props}/>);
            };

            const fieldContainer = () => screen.getByTestId('user-detail-custom-attribute-label-cpa-1');
            const trigger = () => screen.getByTestId('cpa-graph-select-cpa-1');

            const openMenu = async () => {
                await userEvent.click(trigger());
                await screen.findByRole('menu');
            };

            // The open popover is a MUI Modal, which aria-hides the rest of the
            // page. Anything outside the menu has to wait for it to close.
            const closeMenu = async () => {
                await userEvent.keyboard('{Escape}');
                await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());
            };

            beforeEach(() => {
                // The pager keeps its in-flight walks in module state.
                clearPropertyFieldOptionWalks();
                clearGraphOptionNameCache();

                // A test that forgets to stub the walk must fail loudly rather
                // than fall through to the real Client4 and node-fetch.
                mockPageAll.mockImplementation(() => {
                    throw new Error('pageAllAccessControlFieldOptions called without an explicit mock for this test');
                });
            });

            test('G1: renders an omitted graph field as an editable picker, not a disabled id input', async () => {
                mockPageAll.mockResolvedValue(REGIME_1);
                renderDetail(buildGraphField({options_omitted: true, options_count: 1010}), ['opt-1', 'opt-2']);

                await waitForLoadingToFinish();

                await waitFor(() => expect(trigger()).toHaveTextContent('Alpha'));
                expect(trigger()).toHaveTextContent('Beta');
                expect(trigger()).not.toHaveTextContent('opt-1');
                expect(fieldContainer().querySelector('input:disabled')).toBeNull();
                expect(fieldContainer()).not.toHaveTextContent(OMITTED_COPY);
            });

            test('G1b: preserves a scalar graph id as the current selection', async () => {
                mockPageAll.mockResolvedValue(REGIME_1);
                renderDetail(buildGraphField({options: REGIME_1}), 'opt-1');

                await waitForLoadingToFinish();

                await waitFor(() => expect(trigger()).toHaveTextContent('Alpha'));
                expect(trigger()).not.toHaveTextContent('opt-1');
            });

            test('G2: prefetches an omitted graph field\'s options once on mount', async () => {
                mockPageAll.mockResolvedValue(REGIME_1);
                renderDetail(buildGraphField({options_omitted: true}), ['opt-1']);

                await waitForLoadingToFinish();

                await waitFor(() => expect(mockPageAll).toHaveBeenCalledTimes(1));
                expect(mockPageAll).toHaveBeenCalledWith(
                    {id: 'cpa-1', object_type: 'user'},
                    expect.anything(),
                );
            });

            test('G3: does not prefetch a hydrated graph field whose options name every held value', async () => {
                mockPageAll.mockResolvedValue(REGIME_1);
                renderDetail(buildGraphField({options: REGIME_1}), ['opt-1', 'opt-3']);

                await waitForLoadingToFinish();
                await waitFor(() => expect(trigger()).toHaveTextContent('Alpha'));

                expect(mockPageAll).not.toHaveBeenCalled();
            });

            test('G3b: does not prefetch a 300-option graph field with no omission markers', async () => {
                mockPageAll.mockResolvedValue(REGIME_2);
                renderDetail(buildGraphField({options: REGIME_2}), ['big-7']);

                await waitForLoadingToFinish();
                await waitFor(() => expect(trigger()).toHaveTextContent('Big 7'));

                expect(mockPageAll).not.toHaveBeenCalled();
            });

            test('G4: prefetches a hydrated graph field holding an id its options do not name', async () => {
                mockPageAll.mockResolvedValue(REGIME_1);
                renderDetail(buildGraphField({options: REGIME_1}), ['opt-1', 'ghost']);

                await waitForLoadingToFinish();

                await waitFor(() => expect(mockPageAll).toHaveBeenCalledTimes(1));
            });

            test('G5: shows an error with Retry when the option walk fails, and does not fall back to a disabled id input', async () => {
                mockPageAll.mockRejectedValue(new Error('boom'));
                renderDetail(buildGraphField({options_omitted: true}), ['opt-1', 'opt-2']);

                await waitForLoadingToFinish();
                await openMenu();

                expect(await screen.findByText('These values could not be loaded.')).toBeInTheDocument();
                expect(fieldContainer().querySelector('input:disabled')).toBeNull();
                expect(fieldContainer()).not.toHaveTextContent(OMITTED_COPY);

                const callsBeforeRetry = mockPageAll.mock.calls.length;
                mockPageAll.mockResolvedValue(REGIME_1);
                await userEvent.click(screen.getByRole('button', {name: 'Retry'}));

                expect(await screen.findByRole('menuitemcheckbox', {name: 'Alpha'})).toBeInTheDocument();
                expect(mockPageAll.mock.calls.length).toBe(callsBeforeRetry + 1);
            });

            test('G6: keeps a read_only option selectable', async () => {
                mockPageAll.mockResolvedValue(REGIME_1.map((option) => ({...option, read_only: true})));
                renderDetail(buildGraphField({options_omitted: true}), []);

                await waitForLoadingToFinish();
                await openMenu();

                const row = await screen.findByRole('menuitemcheckbox', {name: 'Gamma'});
                expect(row).toHaveAttribute('aria-checked', 'false');

                await userEvent.click(row);

                expect(screen.getByRole('menuitemcheckbox', {name: 'Gamma'})).toHaveAttribute('aria-checked', 'true');
                expect(trigger()).toHaveTextContent('Gamma');
            });

            test('clicking a branch row expands it; checking requires the checkbox', async () => {
                const options = [
                    graphOption('opt-air', 'Air'),
                    graphOption('opt-fighter', 'Fighter', ['Air']),
                ];
                mockPageAll.mockResolvedValue(options);
                renderDetail(buildGraphField({options}), []);

                await waitForLoadingToFinish();
                await openMenu();

                const airRow = await screen.findByRole('menuitemcheckbox', {name: 'Air'});
                await userEvent.click(airRow);

                expect(airRow).toHaveAttribute('aria-checked', 'false');
                expect(screen.getByRole('menuitemcheckbox', {name: 'Fighter'})).toBeInTheDocument();
                expect(trigger()).not.toHaveTextContent('Air');

                await userEvent.click(airRow.querySelector('[data-hit="select"]')!);

                expect(screen.getByRole('menuitemcheckbox', {name: 'Air'})).toHaveAttribute('aria-checked', 'true');
                expect(trigger()).toHaveTextContent('Air');
                expect(screen.getByRole('menu')).toBeInTheDocument();
            });

            test('G7: writes option ids, not names, when the picker selection changes', async () => {
                const saveCustomProfileAttribute = jest.fn().mockResolvedValue({data: {}});
                mockPageAll.mockResolvedValue(REGIME_1);
                renderDetail(buildGraphField({options_omitted: true}), ['opt-1'], {
                    propOverrides: {saveCustomProfileAttribute},
                });

                await waitForLoadingToFinish();
                await openMenu();
                await userEvent.click(await screen.findByRole('menuitemcheckbox', {name: 'Gamma'}));
                await closeMenu();

                await userEvent.click(screen.getByRole('button', {name: 'Save'}));
                await userEvent.click(await screen.findByRole('button', {name: 'Save Changes'}));

                await waitFor(() => expect(saveCustomProfileAttribute).toHaveBeenCalledWith(
                    user.id,
                    'cpa-1',
                    ['opt-1', 'opt-3'],
                ));
            });

            test('G8: shows resolved names in the change summary for an omitted graph field', async () => {
                mockPageAll.mockResolvedValue(REGIME_1);
                renderDetail(buildGraphField({options_omitted: true}), ['opt-1', 'opt-2']);

                await waitForLoadingToFinish();
                await openMenu();
                await userEvent.click(await screen.findByRole('menuitemcheckbox', {name: 'Gamma'}));
                await closeMenu();

                await userEvent.click(screen.getByRole('button', {name: 'Save'}));

                const changesList = await screen.findByTestId('changesList');
                expect(changesList).toHaveTextContent('Alpha and Beta → Alpha, Beta, and Gamma');
                expect(changesList).not.toHaveTextContent('opt-');
            });

            test('G11: still locks a synced graph field with omitted options', async () => {
                mockPageAll.mockResolvedValue(REGIME_1);
                renderDetail(buildGraphField({options_omitted: true, ldap: 'dept'}), ['opt-1']);

                await waitForLoadingToFinish();

                expect(trigger()).toHaveAttribute('aria-disabled', 'true');
                expect(screen.getByText('Synced with:')).toBeInTheDocument();
                expect(fieldContainer()).not.toHaveTextContent(OMITTED_COPY);
            });

            test('G12: still locks a protected graph field, including shared_only', async () => {
                mockPageAll.mockResolvedValue([]);
                renderDetail(
                    buildGraphField({protected: true, access_mode: 'shared_only', source_plugin_id: 'plugin.x'}),
                    ['opt-1'],
                );

                await waitForLoadingToFinish();

                expect(trigger()).toHaveAttribute('aria-disabled', 'true');
                expect(fieldContainer()).toHaveTextContent('Managed by plugin');
            });

            test('G13: still locks an owner-managed graph field', async () => {
                mockPageAll.mockResolvedValue(REGIME_1);
                renderDetail(
                    buildGraphField({options_omitted: true, owners: [{id: 'plugin.x', type: 'plugin', scopes: []}]}),
                    ['opt-1'],
                );

                await waitForLoadingToFinish();

                expect(trigger()).toHaveAttribute('aria-disabled', 'true');
                expect(screen.getByText('Synced with:')).toBeInTheDocument();
            });

            test('G14: leaves an admin-managed graph field editable', async () => {
                mockPageAll.mockResolvedValue(REGIME_1);
                renderDetail(buildGraphField({options_omitted: true, managed: 'admin'}), ['opt-1']);

                await waitForLoadingToFinish();

                expect(trigger()).not.toHaveAttribute('aria-disabled', 'true');
                await waitFor(() => expect(trigger()).toHaveTextContent('Alpha'));
            });

            test('G15: keeps a multiselect field with omitted options locked', async () => {
                renderDetail(
                    {...buildCPAField({options_omitted: true}), type: 'multiselect'} as UserPropertyField,
                    ['opt-1', 'opt-2'],
                );

                await waitForLoadingToFinish();

                expect(fieldContainer().querySelector('input')).toHaveValue('opt-1, opt-2');
                expect(fieldContainer().querySelector('input')).toBeDisabled();
                expect(fieldContainer()).toHaveTextContent(OMITTED_COPY);
                expect(mockPageAll).not.toHaveBeenCalled();
            });

            test('G16: keeps a select field with omitted options locked', async () => {
                renderDetail(
                    {...buildCPAField({options_omitted: true}), type: 'select'} as UserPropertyField,
                    'opt-1',
                );

                await waitForLoadingToFinish();

                expect(fieldContainer().querySelector('input')).toHaveValue('opt-1');
                expect(fieldContainer().querySelector('input')).toBeDisabled();
                expect(fieldContainer()).toHaveTextContent(OMITTED_COPY);
                expect(mockPageAll).not.toHaveBeenCalled();
            });

            test('a synced multiselect shows its values without remove buttons', async () => {
                const options = [{id: 'opt-1', name: 'Alpha'}, {id: 'opt-2', name: 'Beta'}];
                renderDetail(
                    {...buildCPAField({options, openid: 'clearances'}), type: 'multiselect'} as UserPropertyField,
                    ['opt-1'],
                );

                await waitForLoadingToFinish();

                const chips = Array.from(fieldContainer().querySelectorAll('[data-chip]'));
                expect(chips.map((chip) => chip.textContent)).toEqual(['Alpha']);
                expect(fieldContainer().querySelector('[data-chip-remove]')).toBeNull();
                expect(within(fieldContainer()).getByRole('combobox')).toBeDisabled();
            });

            test('an editable multiselect keeps its remove buttons', async () => {
                const options = [{id: 'opt-1', name: 'Alpha'}, {id: 'opt-2', name: 'Beta'}];
                renderDetail({...buildCPAField({options}), type: 'multiselect'} as UserPropertyField, ['opt-1']);

                await waitForLoadingToFinish();

                const chip = Array.from(fieldContainer().querySelectorAll('[data-chip]')).find((el) => el.textContent === 'Alpha');
                expect(chip?.querySelector('[data-chip-remove]')).toBeInTheDocument();
                expect(within(fieldContainer()).getByRole('combobox')).toBeEnabled();
            });

            test('G17: opens the menu when the field label is clicked', async () => {
                // The field name is a <label htmlFor> pointing at the trigger,
                // with a click forwarder because the Menu trigger is a div
                // (chip-remove lives inside it). The picker itself is not wrapped
                // in that label: a wrapping <label> would steal chip-remove clicks.
                mockPageAll.mockResolvedValue(REGIME_1);
                renderDetail(buildGraphField({options_omitted: true}), ['opt-1']);

                await waitForLoadingToFinish();
                expect(screen.queryByRole('menu')).not.toBeInTheDocument();

                await userEvent.click(screen.getByText('department'));

                expect(await screen.findByRole('menu')).toBeInTheDocument();
            });

            test('the chip X removes a selected graph option', async () => {
                mockPageAll.mockResolvedValue(REGIME_1);
                renderDetail(buildGraphField({options: REGIME_1}), ['opt-1']);

                await waitForLoadingToFinish();
                expect(trigger()).toHaveTextContent('Alpha');

                await userEvent.click(chipRemove(screen.getByRole('button', {name: 'Remove Alpha'})));

                expect(screen.queryByRole('button', {name: 'Remove Alpha'})).toBeNull();
                expect(trigger()).not.toHaveTextContent('Alpha');
            });

            test('the chip X removes a graph option selected in this session', async () => {
                mockPageAll.mockResolvedValue(REGIME_1);
                renderDetail(buildGraphField({options: REGIME_1}), []);

                await waitForLoadingToFinish();
                await openMenu();
                await userEvent.click(await screen.findByRole('menuitemcheckbox', {name: 'Alpha'}));
                expect(trigger()).toHaveTextContent('Alpha');

                // Menu stays open after select, so the trigger (and its chip X)
                // is aria-hidden behind the popover. The X must still work.
                await userEvent.click(chipRemove(screen.getByRole('button', {name: 'Remove Alpha', hidden: true})));

                expect(screen.queryByRole('button', {name: 'Remove Alpha', hidden: true})).toBeNull();
                expect(trigger()).not.toHaveTextContent('Alpha');
            });

            test('G18: names the picker trigger after the field, not the placeholder', async () => {
                // A wrapping <label> forwards clicks to a <button> but does not
                // contribute to its accessible name, so without the explicit
                // ariaLabel every graph trigger on the page announces as
                // "Select values...". Every other test addresses the trigger by
                // test id, which would not notice the prop being dropped.
                mockPageAll.mockResolvedValue(REGIME_1);
                renderDetail(buildGraphField({options_omitted: true}), ['opt-1']);

                await waitForLoadingToFinish();

                expect(screen.getByRole('button', {name: 'department'})).toBe(trigger());
            });

            test('G23: marks the picker invalid and links it to the error when a required graph field is cleared', async () => {
                mockPageAll.mockResolvedValue(REGIME_1);
                renderDetail(
                    buildGraphField({options: REGIME_1, required: true} as Partial<UserPropertyField['attrs']>),
                    ['opt-1'],
                );

                await waitForLoadingToFinish();
                await waitFor(() => expect(trigger()).toHaveTextContent('Alpha'));
                expect(trigger()).not.toHaveClass('hierarchical-value-menu__button--invalid');
                expect(trigger()).not.toHaveAttribute('aria-describedby');

                await userEvent.click(chipRemove(trigger()));

                const alert = within(fieldContainer()).getByRole('alert');
                expect(alert).toHaveTextContent('This attribute is required.');
                expect(alert).toHaveAttribute('id', 'cpa-1-error');
                expect(trigger()).toHaveClass('hierarchical-value-menu__button--invalid');
                expect(trigger()).toHaveAttribute('aria-describedby', 'cpa-1-error');
                expect(trigger()).not.toHaveAttribute('aria-invalid');

                // Closed before the assertions: an open popover aria-hides the alert.
                await openMenu();
                await userEvent.click(await screen.findByRole('menuitemcheckbox', {name: 'Alpha'}));
                await closeMenu();

                expect(within(fieldContainer()).queryByRole('alert')).not.toBeInTheDocument();
                expect(trigger()).not.toHaveClass('hierarchical-value-menu__button--invalid');
                expect(trigger()).not.toHaveAttribute('aria-describedby');
            });

            test('G19: says "Value unavailable" on both surfaces when the walk failed', async () => {
                // The convergence, asserted from both ends. A failed read knows
                // nothing about these ids, so neither the chip nor the change
                // summary may print one, and both take their wording from the
                // same message descriptor -- there is no second copy to drift.
                //
                // Both halves are asserted so this fails if either surface
                // regresses: the chips going back to ids, or the summary doing so.
                // G20 pins the OTHER path into the same fallback, where showing
                // the id is correct, so a blanket rule cannot satisfy both.
                mockPageAll.mockRejectedValue(new Error('boom'));
                renderDetail(buildGraphField({options_omitted: true}), ['opt-1', 'opt-2']);

                await waitForLoadingToFinish();
                await waitFor(() => expect(mockPageAll).toHaveBeenCalledTimes(1));

                // The chip's remove control lives inside the trigger button and
                // stays available in the error state, which is what makes the
                // modal reachable with nothing resolved.
                const removes = await screen.findAllByRole('button', {name: 'Remove value'});
                expect(removes).toHaveLength(2);
                await userEvent.click(chipRemove(removes[0]));

                // Checked before Save: the confirm modal aria-hides the page
                // behind it, so the chips stop being reachable by role once it
                // is open.
                expect(screen.getAllByRole('button', {name: 'Remove value'})).toHaveLength(1);
                expect(trigger()).toHaveTextContent('Value unavailable');
                expect(trigger()).not.toHaveTextContent('opt-2');

                await userEvent.click(screen.getByRole('button', {name: 'Save'}));

                const changesList = await screen.findByTestId('changesList');
                expect(changesList).toHaveTextContent('Value unavailable');
                expect(changesList).not.toHaveTextContent('opt-1');
                expect(changesList).not.toHaveTextContent('opt-2');
            });

            test('G20: prints the id on both surfaces for a stale id the walk succeeded without', async () => {
                // The second, quieter path into `?? id`, and the reason the tail
                // cannot simply be swapped for "Value unavailable". Here the walk
                // SUCCEEDS and just does not mention one held id -- a deleted
                // option. The cache is populated, so a lookup miss is specific to
                // that id rather than to the read.
                //
                // On this path the widget shows the raw id too, deliberately:
                // Dara's labelForId keeps the id for a stale value because it is
                // the only true thing left to say about a value that really is
                // still assigned. So modal and chip already agree, and a blanket
                // change to the tail would break that agreement in the other
                // direction -- "Value unavailable" in the summary beside a chip
                // reading `ghost-1`.
                mockPageAll.mockResolvedValue(REGIME_1);
                renderDetail(buildGraphField({options_omitted: true}), ['opt-1', 'ghost-1']);

                await waitForLoadingToFinish();
                await waitFor(() => expect(trigger()).toHaveTextContent('Alpha'));

                // Checked before Save, as in G19: the modal aria-hides the page.
                // The chip is 'named' with the id as its name, so the id reaches
                // the accessible label too -- "Remove ghost-1", not the
                // "Remove value" that an unavailable chip gets. That is the
                // cheapest available proof of which branch produced this chip.
                expect(trigger()).toHaveTextContent('ghost-1');
                expect(await screen.findByRole('button', {name: 'Remove ghost-1'})).toBeInTheDocument();

                await userEvent.click(chipRemove(screen.getByRole('button', {name: 'Remove Alpha'})));
                await userEvent.click(screen.getByRole('button', {name: 'Save'}));

                const changesList = await screen.findByTestId('changesList');
                expect(changesList).toHaveTextContent('ghost-1');
                expect(changesList).not.toHaveTextContent('Value unavailable');
            });

            test('G21: says the ids when a successful walk named none of them', async () => {
                // The state that makes the picker's empty report load-bearing.
                // Every held id here is stale, so a successful read names none of
                // them and the name map arrives empty. That is G20's case, not
                // G19's -- the read worked -- so both surfaces must show ids.
                //
                // Were the picker to skip reporting an empty map, this field
                // would be indistinguishable from the failed read in G19 and the
                // summary would say "Value unavailable" beside chips reading
                // `ghost-1`. This test is what fails if that skip comes back.
                mockPageAll.mockResolvedValue(REGIME_1);
                renderDetail(buildGraphField({options_omitted: true}), ['ghost-1', 'ghost-2']);

                await waitForLoadingToFinish();
                await waitFor(() => expect(mockPageAll).toHaveBeenCalledTimes(1));
                await waitFor(() => expect(trigger()).toHaveTextContent('ghost-1'));
                expect(trigger()).not.toHaveTextContent('Value unavailable');

                await userEvent.click(chipRemove(screen.getByRole('button', {name: 'Remove ghost-1'})));
                await userEvent.click(screen.getByRole('button', {name: 'Save'}));

                const changesList = await screen.findByTestId('changesList');
                expect(changesList).toHaveTextContent('ghost-2');
                expect(changesList).not.toHaveTextContent('Value unavailable');
            });

            // The two field kinds that share resolveOptionNames' array branch
            // without ever mounting a picker. For them an empty name map means
            // "nobody was ever going to write one", not "the read failed", so
            // the unavailable wording would be a lie -- and both printed the id
            // before the graph picker existed, which is what flag-off has to
            // keep doing.
            const staleOptions = [
                {id: 'opt-1', name: 'Alpha'},
                {id: 'opt-3', name: 'Gamma'},
            ];

            const addGammaAndSave = async () => {
                const picker = within(fieldContainer()).getByRole('combobox');
                await userEvent.click(picker);
                await userEvent.click(await screen.findByRole('option', {name: 'Gamma'}));
                await userEvent.click(screen.getByRole('button', {name: 'Save'}));
                return screen.findByTestId('changesList');
            };

            test('G22: prints the id for a stale multiselect value, with no picker in sight', async () => {
                const field = {
                    ...buildCPAField({options: staleOptions}),
                    type: 'multiselect',
                } as UserPropertyField;

                renderDetail(field, ['opt-1', 'ghost-1']);
                await waitForLoadingToFinish();

                const changesList = await addGammaAndSave();
                expect(changesList).toHaveTextContent('ghost-1');
                expect(changesList).not.toHaveTextContent('Value unavailable');

                // Not a graph field, so nothing should have gone looking.
                expect(mockPageAll).not.toHaveBeenCalled();
            });

            test('G22b: adding a live option to a stale multiselect still emits the ghost id', async () => {
                // G22 only fences confirm-modal wording (print the id, not
                // "Value unavailable"). It is green even when the control
                // drops the ghost from the *new* side -- Jules R1, qa_stale_multi.
                // This is the keep: chip, new-side summary, and PATCH must
                // still name ghost-1 after a live option is added.
                const field = {
                    ...buildCPAField({options: staleOptions}),
                    type: 'multiselect',
                } as UserPropertyField;
                const saveCustomProfileAttribute = jest.fn().mockResolvedValue({data: {}});

                renderDetail(field, ['opt-1', 'ghost-1'], {propOverrides: {saveCustomProfileAttribute}});
                await waitForLoadingToFinish();

                expect(fieldContainer()).toHaveTextContent('Alpha');
                expect(fieldContainer()).toHaveTextContent('ghost-1');

                const changesList = await addGammaAndSave();
                expect(changesList).toHaveTextContent('Alpha, ghost-1 → Alpha, ghost-1, Gamma');
                expect(changesList).not.toHaveTextContent('Value unavailable');

                await userEvent.click(await screen.findByRole('button', {name: 'Save Changes'}));
                await waitFor(() => expect(saveCustomProfileAttribute).toHaveBeenCalledWith(
                    user.id,
                    'cpa-1',
                    ['opt-1', 'ghost-1', 'opt-3'],
                ));
            });
        });
    });
});

describe('getUserAuthenticationTextField', () => {
    const intl = {formatMessage: ({defaultMessage}: {defaultMessage: string}) => defaultMessage} as IntlShape;

    it('should return empty string if user is not provided', () => {
        const result = getUserAuthenticationTextField(intl, false, undefined);
        expect(result).toEqual('');
    });

    it('should return email if user has no auth service and MFA is not enabled', () => {
        const result = getUserAuthenticationTextField(intl, false, {auth_service: '', mfa_active: false} as UserProfile);
        expect(result).toEqual('Email');
    });

    it('should return auth service in uppercase if it is LDAP or SAML', () => {
        const result = getUserAuthenticationTextField(intl, false, {auth_service: 'ldap', mfa_active: false} as UserProfile);
        expect(result).toEqual('LDAP');
    });

    it('should return auth service in title case if it is not LDAP or SAML', () => {
        const result = getUserAuthenticationTextField(intl, true, {auth_service: 'oauth', mfa_active: false} as UserProfile);
        expect(result).toEqual('Oauth');
    });

    it('should name OpenID Connect and GitLab as their products', () => {
        expect(getUserAuthenticationTextField(intl, false, {auth_service: 'openid', mfa_active: false} as UserProfile)).toEqual('OpenID Connect');
        expect(getUserAuthenticationTextField(intl, false, {auth_service: 'gitlab', mfa_active: false} as UserProfile)).toEqual('GitLab');
    });

    it('should include MFA if user has MFA enabled', () => {
        const result = getUserAuthenticationTextField(intl, true, {auth_service: 'oauth', mfa_active: true} as UserProfile);
        expect(result).toEqual('Oauth, MFA');
    });
});
