// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useMemo, type JSX} from 'react';
import {useIntl} from 'react-intl';
import {useSelector, useDispatch} from 'react-redux';

import {GenericModal} from '@mattermost/components';

import {getLicense} from 'mattermost-redux/selectors/entities/general';

import {closeModal} from 'actions/views/modals';

import SystemRolesSVG from 'components/admin_console/feature_discovery/features/images/system_roles_svg';
import Carousel from 'components/common/carousel/carousel';
import {BtnStyle} from 'components/common/carousel/carousel_button';
import GuestAccessSvg from 'components/common/svg_images_components/guest_access_svg';
import MonitorImacLikeSVG from 'components/common/svg_images_components/monitor_imaclike_svg';

import {ConsolePages, DocLinks, ModalIdentifiers} from 'utils/constants';

import LearnMoreTrialModalStep from './learn_more_trial_modal_step';
import type {LearnMoreTrialModalStepProps} from './learn_more_trial_modal_step';
import StartTrialBtn from './start_trial_btn';

type Props = {
    onClose?: () => void;
    onExited: () => void;
};

const LearnMoreTrialModal = ({onClose, onExited}: Props): JSX.Element | null => {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();

    // Cloud conditions
    const license = useSelector(getLicense);
    const isCloud = license?.Cloud === 'true';

    // close this modal once start trial btn is clicked and trial has started successfully
    const dismissAction = useCallback(() => {
        dispatch(closeModal(ModalIdentifiers.LEARN_MORE_TRIAL_MODAL));
    }, []);

    const startTrialBtn = <StartTrialBtn onClick={dismissAction} />;

    const handleOnClose = useCallback(() => {
        if (onClose) {
            onClose();
        }

        onExited();
    }, [onClose, onExited]);

    const buttonLabel = formatMessage({id: 'learn_more_trial_modal_step.learnMoreAboutFeature', defaultMessage: 'Learn more about this feature.'});

    const steps: LearnMoreTrialModalStepProps[] = useMemo(
        () => [
            {
                id: 'useSso',
                title: formatMessage({id: 'learn_more_about_trial.modal.useSsoTitle', defaultMessage: 'Use SSO (with OpenID, SAML, Google, O365)'}),
                description: formatMessage({
                    id: 'learn_more_about_trial.modal.useSsoDescription',
                    defaultMessage: 'Sign on quickly and easily with our SSO feature that works with OpenID, SAML, Google, and O365.',
                }),
                svgWrapperClassName: 'guestAccessSvg',
                svgElement: (
                    <GuestAccessSvg
                        width={400}
                        height={180}
                    />
                ),
                pageURL: DocLinks.SETUP_SAML,
                buttonLabel,
            },
            {
                id: 'ldap',
                title: formatMessage({id: 'learn_more_about_trial.modal.ldapTitle', defaultMessage: 'Synchronize your Active Directory/LDAP groups'}),
                description: formatMessage({
                    id: 'learn_more_about_trial.modal.ldapDescription',
                    defaultMessage:
                        'Use AD/LDAP groups to organize and apply actions to multiple users at once. Manage team and channel memberships, permissions and more.',
                }),
                svgWrapperClassName: 'personMacSvg',
                svgElement: (
                    <MonitorImacLikeSVG
                        width={400}
                        height={180}
                    />
                ),
                pageURL: DocLinks.SETUP_LDAP,
                buttonLabel,
            },
            {
                id: 'systemConsole',
                title: formatMessage({
                    id: 'learn_more_about_trial.modal.systemConsoleTitle',
                    defaultMessage: 'Provide controlled access to the System Console',
                }),
                description: formatMessage({
                    id: 'learn_more_about_trial.modal.systemConsoleDescription',
                    defaultMessage: 'Assign customizable admin roles to give designated users read and/or write access to select sections of System Console.',
                }),
                svgWrapperClassName: 'personBoxSvg',
                svgElement: (
                    <SystemRolesSVG
                        width={400}
                        height={180}
                    />
                ),
                pageURL: ConsolePages.LICENSE,
                buttonLabel,
            },
        ],
        [],
    );

    const getSlides = useMemo(
        () =>
            steps.map(({id, ...rest}) => (
                <LearnMoreTrialModalStep
                    {...rest}
                    id={id}
                    key={id}
                />
            )),
        [],
    );

    const headerText = formatMessage({id: 'learn_more_trial_modal.pretitle', defaultMessage: 'With Enterprise, you can...'});

    if (isCloud) {
        // Cloud users shouldn't be able to reach this modal, but in case they do, return nothing.
        return null;
    }

    return (
        <GenericModal
            compassDesign={true}
            className='LearnMoreTrialModal'
            id='learnMoreTrialModal'
            onExited={handleOnClose}
            modalHeaderText={headerText}
        >
            <Carousel
                dataSlides={getSlides}
                id={'learnMoreTrialModalCarousel'}
                infiniteSlide={false}
                btnsStyle={BtnStyle.CHEVRON}
                actionButton={startTrialBtn}
            />
        </GenericModal>
    );
};

export default LearnMoreTrialModal;
