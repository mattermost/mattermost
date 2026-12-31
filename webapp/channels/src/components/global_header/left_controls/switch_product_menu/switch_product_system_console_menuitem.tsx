// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect} from 'react';
import {FormattedMessage} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';
import {useHistory} from 'react-router-dom';

import {ApplicationCogIcon} from '@mattermost/compass-icons/components';

import {fetchDelegatedAdminActions} from 'mattermost-redux/actions/render_permissions';
import {Permissions} from 'mattermost-redux/constants';
import {getInt} from 'mattermost-redux/selectors/entities/preferences';
import {areDelegatedAdminActionsLoaded, hasAnyDelegatedAdminAction} from 'mattermost-redux/selectors/entities/render_permissions';
import {haveISystemPermission} from 'mattermost-redux/selectors/entities/roles_helpers';

import * as Menu from 'components/menu';
import {OnboardingTaskCategory, OnboardingTasksName, TaskNameMapToSteps, useHandleOnBoardingTaskData, VisitSystemConsoleTour} from 'components/onboarding_tasks';

import type {GlobalState} from 'types/store';

export default function ProductSwitcherSystemConsoleMenuItem() {
    const dispatch = useDispatch();
    const history = useHistory();

    const hasSysconsoleReadPermission = useSelector((state: GlobalState) =>
        Permissions.SYSCONSOLE_READ_PERMISSIONS.some((permission) => haveISystemPermission(state, {permission})),
    );
    const delegatedAdminActionsLoaded = useSelector(areDelegatedAdminActionsLoaded);
    const hasDelegatedAdminAction = useSelector(hasAnyDelegatedAdminAction);

    const step = useSelector((state: GlobalState) => getInt(state, OnboardingTaskCategory, OnboardingTasksName.VISIT_SYSTEM_CONSOLE, 0));
    const showTour = step === TaskNameMapToSteps[OnboardingTasksName.VISIT_SYSTEM_CONSOLE].STARTED;

    const handleOnBoardingTaskData = useHandleOnBoardingTaskData();

    useEffect(() => {
        if (!hasSysconsoleReadPermission && !delegatedAdminActionsLoaded) {
            dispatch(fetchDelegatedAdminActions());
        }
    }, [dispatch, hasSysconsoleReadPermission, delegatedAdminActionsLoaded]);

    if (!hasSysconsoleReadPermission && !hasDelegatedAdminAction) {
        return null;
    }

    function handleClick() {
        history.push('/admin_console');

        if (showTour) {
            const steps = TaskNameMapToSteps[OnboardingTasksName.VISIT_SYSTEM_CONSOLE];
            handleOnBoardingTaskData(OnboardingTasksName.VISIT_SYSTEM_CONSOLE, steps.FINISHED);
            localStorage.setItem(OnboardingTaskCategory, 'true');
        }
    }

    return (
        <Menu.Item
            leadingElement={<ApplicationCogIcon size={18}/>}
            labels={
                <FormattedMessage
                    id='globalHeader.productSwitcherMenu.systemConsoleMenuItem.label'
                    defaultMessage='System Console'
                />
            }
            trailingElements={showTour && (<VisitSystemConsoleTour/>)}
            onClick={handleClick}
        />
    );
}
