// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useEffect} from 'react';
import {useDispatch, useSelector} from 'react-redux';
import {useHistory, useLocation} from 'react-router-dom';

import {getCurrentTeamId} from 'mattermost-redux/selectors/entities/teams';

import {openModal} from 'actions/views/modals';

import InvitationModal from 'components/invitation_modal';
import UserSettingsModal from 'components/user_settings/modal';

import {ModalIdentifiers} from 'utils/constants';

import type {ModalData} from 'types/actions';

interface ActionMap {
    [key: string]: ModalData<any>;
}

function QueryParamActionController() {
    const location = useLocation();
    const dispatch = useDispatch();
    const history = useHistory();
    const currentTeamId = useSelector(getCurrentTeamId);

    const actionMap: ActionMap = {
        open_invitation_modal: {
            modalId: ModalIdentifiers.INVITATION,
            dialogType: InvitationModal,
        },
        open_security_settings: {
            modalId: ModalIdentifiers.USER_SETTINGS,
            dialogType: UserSettingsModal,
            dialogProps: {
                isContentProductSettings: false,
                activeTab: 'security',
            },
        },
    };

    useEffect(() => {
        // A <Redirect> rendered alongside this controller navigates before this effect runs. Stripping the action
        // then would replace the new URL's query string; the action is left for wherever that URL leads.
        if (history.location.pathname !== location.pathname || history.location.search !== location.search) {
            return;
        }

        const searchParams = new URLSearchParams(location.search);
        const action = searchParams.get('action');

        // InvitationModal renders nothing without a team but would still be marked open, so skip it
        if (action === 'open_invitation_modal' && !currentTeamId) {
            return;
        }

        if (action && actionMap[action]) {
            dispatch(openModal(actionMap[action]));

            // Delete the action after it's been invoked so that it's not locked for subsequent refreshes
            searchParams.delete('action');
            history.replace({
                search: searchParams.toString(),
            });
        }
    }, [location, actionMap, currentTeamId]);

    return null;
}

export default QueryParamActionController;
