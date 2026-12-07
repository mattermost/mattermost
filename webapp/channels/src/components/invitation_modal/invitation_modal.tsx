// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {defineMessages} from 'react-intl';

import {GenericModal} from '@mattermost/components';
import type {Channel} from '@mattermost/types/channels';
import type {LockProfileFieldsSetting} from '@mattermost/types/config';
import type {MemberInviteProfile, Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';

import {debounce} from 'mattermost-redux/actions/helpers';
import {Client4} from 'mattermost-redux/client';
import type {ActionResult} from 'mattermost-redux/types/actions';
import deepFreeze from 'mattermost-redux/utils/deep_freeze';
import {isEmail} from 'mattermost-redux/utils/helpers';
import {isGuest} from 'mattermost-redux/utils/user_utils';

import {focusElement} from 'utils/a11y_utils';
import {isMembershipPolicyEnforced} from 'utils/channel_utils';
import {Constants} from 'utils/constants';
import {getEmailsToPreset, getProfileForEmail, setProfileForEmail, suggestMemberInviteProfile} from 'utils/member_invite_profiles';
import {getDisplayName} from 'utils/utils';

import {InviteType} from './invite_as';
import InviteView, {initializeInviteState} from './invite_view';
import type {InviteState} from './invite_view';
import NoPermissionsView from './no_permissions_view';
import ResultView, {defaultResultState} from './result_view';
import type {ResultState, InviteResults} from './result_view';
import {guestBlockedResultMessage} from './who_can_add_members';
import type {WhoCanAddMembers} from './who_can_add_members';

import './invitation_modal.scss';

// 'static' means backdrop clicks do not close
// true means backdrop clicks do close
// false means no backdrop
type Backdrop = 'static' | boolean;

const messages = defineMessages({
    notValidChannel: {
        id: 'invitation-modal.confirm.not-valid-channel',
        defaultMessage: 'Does not match a valid channel name.',
    },
    notValidUserOrEmail: {
        id: 'invitation-modal.confirm.not-valid-user-or-email',
        defaultMessage: 'Does not match a valid user or email.',
    },
});

export type Props = {
    actions: {
        searchChannels: (teamId: string, term: string) => Promise<ActionResult<Channel[]>>;
        regenerateTeamInviteId: (teamId: string) => void;

        searchProfiles: (term: string, options?: Record<string, string>) => Promise<ActionResult<UserProfile[]>>;
        sendGuestsInvites: (
            currentTeamId: string,
            channels: Channel[],
            users: UserProfile[],
            emails: string[],
            message: string,
            guestMagicLink: boolean,
        ) => Promise<ActionResult<InviteResults>>;
        sendMembersInvites: (
            teamId: string,
            users: UserProfile[],
            emails: string[],
            profiles?: Record<string, MemberInviteProfile>,
        ) => Promise<ActionResult<InviteResults>>;
        sendMembersInvitesToChannels: (
            teamId: string,
            channels: Channel[],
            users: UserProfile[],
            emails: string[],
            message: string,
            profiles?: Record<string, MemberInviteProfile>,
        ) => Promise<ActionResult<InviteResults>>;
    };
    currentTeam?: Team;
    currentChannel?: Channel;
    townSquareDisplayName: string;
    invitableChannels: Channel[];
    emailInvitationsEnabled: boolean;
    lockProfileFieldsForEmailUsers: LockProfileFieldsSetting;
    isAdmin: boolean;
    isCloud: boolean;
    canAddUsers: boolean;
    canInviteGuests: boolean;
    whoCanAdd?: WhoCanAddMembers;
    canInviteGuestsWithMagicLink: boolean;
    onExited: () => void;
    channelToInvite?: Channel;
    initialValue?: string;
    inviteAsGuest?: boolean;
    focusOriginElement?: string;
};

export const View = {
    INVITE: 'INVITE',
    RESULT: 'RESULT',
} as const;

type View = typeof View[keyof typeof View];

type State = {
    view: View;
    invite: InviteState;
    result: ResultState;
    termWithoutResults: string | null;
    show: boolean;
    useGuestMagicLink: boolean;
};

export default class InvitationModal extends React.PureComponent<Props, State> {
    defaultState: State = deepFreeze({
        view: View.INVITE,
        termWithoutResults: null,
        invite: initializeInviteState(this.props.initialValue || '', this.props.inviteAsGuest, this.props.canInviteGuestsWithMagicLink),
        result: defaultResultState,
        show: true,
        useGuestMagicLink: false,
    });
    constructor(props: Props) {
        super(props);

        const defaultStateChannels = this.defaultState.invite.inviteChannels.channels;

        this.state = {
            ...this.defaultState,
            invite: {
                ...this.defaultState.invite,
                inviteType: (!props.canAddUsers && props.canInviteGuests) ? InviteType.GUEST : this.defaultState.invite.inviteType,
                inviteChannels: {
                    ...this.defaultState.invite.inviteChannels,
                    channels: props.channelToInvite ? [...defaultStateChannels, props.channelToInvite] : defaultStateChannels,
                },
            },
        };
    }

    isTeamMembershipGoverned = (): boolean => {
        return Boolean(this.props.currentTeam?.policy_enforced);
    };

    // Public team (open invite) governance is advisory; everything else is
    // strict. Mirrors the server's privacy test, which keys on allow_open_invite
    // alone (master's open-directory model).
    isStrictlyFilteredTeam = (): boolean => {
        return this.isStrictlyFilteredProp(this.props);
    };

    isStrictlyFilteredProp = (props: Props): boolean => {
        const team = props.currentTeam;
        if (!team?.policy_enforced) {
            return false;
        }
        return !team.allow_open_invite;
    };

    handleHide = () => {
        this.setState({show: false});
    };

    handleExit = () => {
        if (this.props.focusOriginElement) {
            focusElement(this.props.focusOriginElement, true);
        }
        this.props.onExited?.();
    };

    toggleCustomMessage = () => {
        this.setState((state) => ({
            ...state,
            invite: {
                ...state.invite,
                customMessage: {
                    ...state.invite.customMessage,
                    open: !state.invite.customMessage.open,
                },
            },
        }));
    };

    setCustomMessage = (message: string) => {
        this.setState((state) => ({
            ...state,
            invite: {
                ...state.invite,
                customMessage: {
                    ...state.invite.customMessage,
                    message,
                },
            },
        }));
    };

    setInviteAs = (inviteType: InviteType) => {
        this.setState((state) => {
            if (state.invite.inviteType === inviteType) {
                return null;
            }

            // Existing members cannot be invited as guests. Drop them when the
            // choice changes so a member chip cannot ride along into a guest invite.
            const usersEmails = inviteType === InviteType.GUEST ? state.invite.usersEmails.filter((userOrEmail) => {
                return typeof userOrEmail === 'string' || isGuest(userOrEmail.roles);
            }) : state.invite.usersEmails;

            return {
                invite: {
                    ...state.invite,
                    inviteType,
                    usersEmails,
                },
            };
        });
    };

    toggleGuestMagicLink = () => {
        this.setState((state) => ({
            ...state,
            useGuestMagicLink: !state.useGuestMagicLink,
        }));
    };

    invite = async () => {
        if (!this.props.currentTeam) {
            return;
        }
        const inviteAs = this.state.invite.inviteType;

        const users: UserProfile[] = [];
        const emails: string[] = [];
        for (const userOrEmail of this.state.invite.usersEmails) {
            if (typeof userOrEmail === 'string' && isEmail(userOrEmail)) {
                emails.push(userOrEmail);
            } else if (typeof userOrEmail !== 'string') {
                users.push(userOrEmail);
            }
        }
        let guestUsers = users;
        let invites: InviteResults = {notSent: [], sent: []};
        if (inviteAs === InviteType.GUEST) {
            guestUsers = [];
            for (const user of users) {
                if (isGuest(user.roles)) {
                    guestUsers.push(user);
                    continue;
                }
                invites.notSent.push({
                    text: getDisplayName(user),
                    reason: guestBlockedResultMessage(this.props.canAddUsers, this.props.whoCanAdd ?? 'admins'),
                });
            }
        }
        if (inviteAs === InviteType.MEMBER) {
            const profiles = this.presetProfilesEnabled() ? this.state.invite.profiles : undefined;
            if (this.props.channelToInvite) {
                // this call is to invite as member but to (a) channel(s) directly
                const result = await this.props.actions.sendMembersInvitesToChannels(
                    this.props.currentTeam.id,
                    this.state.invite.inviteChannels.channels,
                    users,
                    emails,
                    this.state.invite.customMessage.open ? this.state.invite.customMessage.message : '',
                    profiles,
                );
                invites = result.data!;
            } else {
                const result = await this.props.actions.sendMembersInvites(this.props.currentTeam.id, users, emails, profiles);
                invites = result.data!;
            }
        } else if (inviteAs === InviteType.GUEST && (guestUsers.length > 0 || emails.length > 0)) {
            const result = await this.props.actions.sendGuestsInvites(
                this.props.currentTeam.id,
                this.state.invite.inviteChannels.channels,
                guestUsers,
                emails,
                this.state.invite.customMessage.open ? this.state.invite.customMessage.message : '',
                this.state.useGuestMagicLink,
            );
            const sentInvites = result.data!;
            invites = {
                sent: sentInvites.sent,
                notSent: [...invites.notSent, ...sentInvites.notSent],
            };
        }

        if (this.state.invite.usersEmailsSearch !== '') {
            invites.notSent.push({
                text: this.state.invite.usersEmailsSearch,
                reason: messages.notValidUserOrEmail,
            });
        }

        if (inviteAs === InviteType.GUEST && this.state.invite.inviteChannels.search !== '') {
            invites.notSent.push({
                text: this.state.invite.inviteChannels.search,
                reason: messages.notValidChannel,
            });
        }

        this.setState((state: State) => ({
            view: View.RESULT,
            result: {
                ...state.result,
                sent: invites.sent,
                notSent: invites.notSent,
            },
        }));
    };

    inviteMore = () => {
        this.setState((state: State) => ({
            view: View.INVITE,
            invite: {
                ...initializeInviteState(),
                inviteType: state.invite.inviteType,
                customMessage: state.invite.customMessage,
                inviteChannels: state.invite.inviteChannels,
            },
            result: defaultResultState,
            termWithoutResults: null,
        }));
    };

    debouncedSearchChannels = debounce((term) => this.props.currentTeam && this.props.actions.searchChannels(this.props.currentTeam.id, term), 150);

    // Filter channels based on the current invite type and search term
    filterChannels = (channels: Channel[], isGuestInvite: boolean, searchTerm: string = '') => {
        return channels.filter((channel) => {
            // For guest invites, filter out channels whose policy gates
            // membership. Permission-only policies (e.g. file upload
            // restrictions) do not block guest invites — the server-side
            // gate in `prepareInviteGuestsToChannels` reads the same bit.
            if (isGuestInvite && isMembershipPolicyEnforced(channel)) {
                return false;
            }

            // If there's a search term, filter by name match
            if (searchTerm) {
                const lowerSearchTerm = searchTerm.toLowerCase();
                return channel.display_name.toLowerCase().includes(lowerSearchTerm) ||
                       channel.name.toLowerCase().includes(lowerSearchTerm);
            }

            return true;
        });
    };

    channelsLoader = async (value: string) => {
        const isGuestInvite = this.state.invite.inviteType === InviteType.GUEST;

        // If there's a search term, search the channels from the server
        if (value) {
            this.debouncedSearchChannels(value);
        }

        // Apply filtering to the channels
        return this.filterChannels(
            this.props.invitableChannels,
            isGuestInvite,
            value,
        );
    };

    onChannelsChange = (channels: Channel[]) => {
        this.setState((state) => ({
            ...state,
            invite: {
                ...state.invite,
                inviteChannels: {
                    ...state.invite.inviteChannels,
                    channels: channels ?? [],
                },
            },
        }));
    };

    onChannelsInputChange = (search: string) => {
        this.setState((state) => ({
            ...state,
            invite: {
                ...state.invite,
                inviteChannels: {
                    ...state.invite.inviteChannels,
                    search,
                },
            },
        }));
    };

    debouncedSearchProfiles = debounce((term: string, callback: (users: UserProfile[]) => void) => {
        this.props.actions.searchProfiles(term).
            then(({data}: ActionResult<UserProfile[]>) => {
                callback(data!);
                if (data!.length === 0) {
                    this.setState({termWithoutResults: term});
                } else {
                    this.setState({termWithoutResults: null});
                }
            }).
            catch(() => {
                callback([]);
            });
    }, 150);

    // Policy-scoped server search for strict teams. Fails closed: on error the
    // callback gets an empty list rather than falling through to unfiltered search.
    debouncedSearchAbacCandidates = debounce((term: string, callback: (users: UserProfile[]) => void) => {
        const teamId = this.props.currentTeam?.id;
        if (!teamId) {
            callback([]);
            return;
        }
        Client4.getProfilesMatchingTeamPolicy(teamId, 100, '', term).
            then((profiles: UserProfile[]) => {
                callback(profiles.slice(0, 20));
                this.setState({termWithoutResults: profiles.length === 0 ? term : null});
            }).
            catch(() => {
                callback([]);
            });
    }, 150);

    usersLoader = (term: string, callback: (users: UserProfile[]) => void): Promise<UserProfile[]> | undefined => {
        // Strict (private + policy) teams: invite only from the server-matched
        // candidate set. Never falls back to the unfiltered profile search.
        if (this.isStrictlyFilteredTeam()) {
            if (
                this.state.termWithoutResults &&
                term.startsWith(this.state.termWithoutResults)
            ) {
                callback([]);
                return;
            }
            try {
                this.debouncedSearchAbacCandidates(term, callback);
            } catch {
                callback([]);
            }
            return;
        }

        if (
            this.state.termWithoutResults &&
            term.startsWith(this.state.termWithoutResults)
        ) {
            callback([]);
            return;
        }
        try {
            this.debouncedSearchProfiles(term, callback);
        } catch {
            callback([]);
        }
    };

    presetProfilesEnabled = () => {
        return this.props.emailInvitationsEnabled &&
            this.props.lockProfileFieldsForEmailUsers !== Constants.LOCK_PROFILE_FIELDS.NONE;
    };

    onChangeUsersEmails = (usersEmails: Array<UserProfile | string>) => {
        this.setState((state: State) => {
            let profiles = state.invite.profiles;
            if (this.presetProfilesEnabled()) {
                // Seed newly added emails with a profile suggested from the email local-part.
                for (const email of getEmailsToPreset(usersEmails)) {
                    if (!getProfileForEmail(profiles, email)) {
                        profiles = setProfileForEmail(profiles, email, suggestMemberInviteProfile(email));
                    }
                }
            }
            return {
                ...state,
                invite: {
                    ...state.invite,
                    usersEmails,
                    profiles,
                },
            };
        });
    };

    onProfileChange = (profile: MemberInviteProfile) => {
        this.setState((state: State) => ({
            ...state,
            invite: {
                ...state.invite,
                profiles: setProfileForEmail(state.invite.profiles, profile.email, profile),
            },
        }));
    };

    onUsersInputChange = (usersEmailsSearch: string) => {
        this.setState((state: State) => ({
            ...state,
            invite: {
                ...state.invite,
                usersEmailsSearch,
            },
        }));
    };

    getBackdrop = (): Backdrop => {
        // 'static' means backdrop clicks do not close
        // true means backdrop clicks do close
        // false means no backdrop
        if (this.state.view === View.RESULT || (!this.props.canAddUsers && !this.props.canInviteGuests)) {
            return true;
        }

        const emptyInvites = this.state.invite.usersEmails.length === 0 && this.state.invite.usersEmailsSearch === '';
        if (!emptyInvites) {
            return 'static';
        } else if (this.state.invite.inviteType === InviteType.GUEST) {
            if (this.state.invite.inviteChannels.channels.length !== 0 ||
                this.state.invite.inviteChannels.search !== ''
            ) {
                return 'static';
            }
        }
        return true;
    };

    render() {
        if (!this.props.currentTeam) {
            return null;
        }

        let view = (
            <InviteView
                setInviteAs={this.setInviteAs}
                invite={this.invite}
                setCustomMessage={this.setCustomMessage}
                channelsLoader={this.channelsLoader}
                toggleCustomMessage={this.toggleCustomMessage}
                regenerateTeamInviteId={this.props.actions.regenerateTeamInviteId}
                currentTeam={this.props.currentTeam}
                onChannelsInputChange={this.onChannelsInputChange}
                onChannelsChange={this.onChannelsChange}
                currentChannel={this.props.currentChannel}
                townSquareDisplayName={this.props.townSquareDisplayName}
                isAdmin={this.props.isAdmin}
                usersLoader={this.usersLoader}
                membershipPolicyEnforced={this.isTeamMembershipGoverned()}
                membershipPolicyStrict={this.isStrictlyFilteredTeam()}
                emailInvitationsEnabled={this.props.emailInvitationsEnabled}
                onChangeUsersEmails={this.onChangeUsersEmails}
                onUsersInputChange={this.onUsersInputChange}
                isCloud={this.props.isCloud}
                canAddUsers={this.props.canAddUsers}
                canInviteGuests={this.props.canInviteGuests}
                headerClass='InvitationModal__header'
                footerClass='InvitationModal__footer'
                onClose={this.handleHide}
                channelToInvite={this.props.channelToInvite}
                useGuestMagicLink={this.state.useGuestMagicLink}
                toggleGuestMagicLink={this.toggleGuestMagicLink}
                lockProfileFieldsForEmailUsers={this.props.lockProfileFieldsForEmailUsers}
                onProfileChange={this.onProfileChange}
                {...this.state.invite}
            />
        );
        if (this.state.view === View.RESULT) {
            view = (
                <ResultView
                    inviteType={this.state.invite.inviteType}
                    currentTeamName={this.props.currentTeam.display_name}
                    onDone={this.handleHide}
                    inviteMore={this.inviteMore}
                    headerClass='InvitationModal__header'
                    footerClass='InvitationModal__footer'
                    {...this.state.result}
                />
            );
        }
        if (!this.props.canInviteGuests && !this.props.canAddUsers) {
            view = (
                <NoPermissionsView
                    footerClass='InvitationModal__footer'
                    onDone={this.handleHide}
                />
            );
        }

        return (
            <GenericModal
                id='invitationModal'
                dataTestId='invitationModal'
                className='InvitationModal a11y__modal modal--overflow'
                show={this.state.show}
                onHide={this.handleHide}
                onExited={this.handleExit}
                backdrop={this.getBackdrop()}
                ariaLabelledby='invitation_modal_title'
                compassDesign={true}
                showCloseButton={false}
                showHeader={false}
            >
                {view}
            </GenericModal>
        );
    }
}
