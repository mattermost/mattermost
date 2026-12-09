// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState, useCallback, useEffect, useRef, useMemo, type JSX} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';
import type {RouterProps} from 'react-router-dom';

import type {ClientError} from '@mattermost/client';
import type {Team} from '@mattermost/types/teams';

import {GeneralTypes} from 'mattermost-redux/action_types';
import {getConfig as getAdminConfig, getEnvironmentConfig} from 'mattermost-redux/actions/admin';
import {getFirstAdminSetupComplete as getFirstAdminSetupCompleteAction} from 'mattermost-redux/actions/general';
import {sendEmailInvitesToTeamGracefully} from 'mattermost-redux/actions/teams';
import {Client4} from 'mattermost-redux/client';
import {General} from 'mattermost-redux/constants';
import {getFirstAdminSetupComplete, getConfig, getLicense} from 'mattermost-redux/selectors/entities/general';
import {getIsOnboardingFlowEnabled, getTheme} from 'mattermost-redux/selectors/entities/preferences';
import {getCurrentTeam, getMyTeams} from 'mattermost-redux/selectors/entities/teams';
import {isFirstAdmin} from 'mattermost-redux/selectors/entities/users';
import type {ActionResult} from 'mattermost-redux/types/actions';

import LogoSvg from 'components/common/svg_images_components/logo_dark_blue_svg';

import Constants from 'utils/constants';
import {makeNewTeam} from 'utils/team_utils';
import {getSiteURL, teamNameToUrl} from 'utils/url';
import {applyTheme, resetTheme} from 'utils/utils';

import InviteMembers from './invite_members';
import InviteMembersIllustration from './invite_members_illustration';
import LaunchingWorkspace, {START_TRANSITIONING_OUT} from './launching_workspace';
import Organization from './organization';
import Plugins from './plugins';
import Progress from './progress';
import SiteUrl from './site_url';
import {invalidSiteUrlMessage} from './site_url_status';
import {WizardSteps, Animations, emptyForm, PLUGIN_NAME_TO_ID_MAP} from './steps';
import type {WizardStep, AnimationReason, Form} from './steps';

import './preparing_workspace.scss';

const SubmissionStates = {
    Presubmit: 'Presubmit',
    UserRequested: 'UserRequested',
    Submitting: 'Submitting',
    SubmitFail: 'SubmitFail',
} as const;

type SubmissionState = (typeof SubmissionStates)[keyof typeof SubmissionStates];

// We want an apparent total wait of at least two seconds
// START_TRANSITIONING_OUT is how long the other side of the transitioning screen
const WAIT_FOR_REDIRECT_TIME = 2000 - START_TRANSITIONING_OUT;

export type Actions = {
    createTeam: (team: Team) => Promise<ActionResult>;
    updateTeam: (team: Team) => Promise<ActionResult>;
    checkIfTeamExists: (teamName: string) => Promise<ActionResult<boolean>>;
    getProfiles: (page: number, perPage: number, options: Record<string, any>) => Promise<ActionResult>;
};

type Props = RouterProps & {
    background?: JSX.Element | string;
    actions: Actions;
};

const PreparingWorkspace = ({actions, history, background}: Props) => {
    const dispatch = useDispatch();
    const intl = useIntl();
    const genericSubmitError = intl.formatMessage({
        id: 'onboarding_wizard.submit_error.generic',
        defaultMessage: 'Something went wrong. Please try again.',
    });
    const isUserFirstAdmin = useSelector(isFirstAdmin);
    const onboardingFlowEnabled = useSelector(getIsOnboardingFlowEnabled);
    const currentTheme = useSelector(getTheme);

    const currentTeam = useSelector(getCurrentTeam);
    const myTeams = useSelector(getMyTeams);

    // In cloud instances created from portal,
    // new admin user has a team in myTeams but not in currentTeam.
    const team = currentTeam || myTeams?.[0];

    const config = useSelector(getConfig);
    const pluginsEnabled = config.PluginsEnabled === 'true';
    const showOnMountTimeout = useRef<NodeJS.Timeout>(undefined);
    const configSiteUrl = config.SiteURL;
    const isConfigSiteUrlDefault = Boolean(config.SiteURL && config.SiteURL === Constants.DEFAULT_SITE_URL);
    const isSelfHosted = useSelector(getLicense).Cloud !== 'true';
    const isConfigSiteUrlUnset = !configSiteUrl || isConfigSiteUrlDefault;
    const [showSiteUrlStep, setShowSiteUrlStep] = useState(false);

    const stepOrder = [
        isSelfHosted && WizardSteps.Organization,
        showSiteUrlStep && WizardSteps.SiteUrl,
        pluginsEnabled && WizardSteps.Plugins,
        WizardSteps.InviteMembers,
        WizardSteps.LaunchingWorkspace,
    ].filter((x) => Boolean(x)) as WizardStep[];

    // first steporder that is not false
    const firstShowablePage = stepOrder[0];

    const firstAdminSetupComplete = useSelector(getFirstAdminSetupComplete);

    const [[mostRecentStep, currentStep], setStepHistory] = useState<[WizardStep, WizardStep]>([stepOrder[0], stepOrder[0]]);
    const [submissionState, setSubmissionState] = useState<SubmissionState>(SubmissionStates.Presubmit);
    const browserSiteUrl = useMemo(() => getSiteURL(), []);
    const [form, setForm] = useState({
        ...emptyForm,
        url: browserSiteUrl,
    });

    // Only send the Site URL if the admin saw the step and didn't skip it.
    const siteUrlToSend = stepOrder.includes(WizardSteps.SiteUrl) && !form.urlSkipped ? form.url : undefined;

    const currentStepRef = useRef(currentStep);
    currentStepRef.current = currentStep;

    // Show the Site URL step only if the admin can actually set the Site URL. It needs the admin and
    // environment configs, so it is added once they load, and only while the admin is still on the
    // Organization step, so that the steps never change behind the admin. If either request fails,
    // the step stays hidden, and the admin can set the Site URL in the System Console later.
    useEffect(() => {
        if (!isSelfHosted || !isConfigSiteUrlUnset) {
            return;
        }
        Promise.all([dispatch(getEnvironmentConfig()), dispatch(getAdminConfig())]).then(([envConfig, adminConfig]) => {
            if (envConfig.error || adminConfig.error || currentStepRef.current !== WizardSteps.Organization) {
                return;
            }
            const setByEnv = Boolean(envConfig.data?.ServiceSettings?.SiteURL);
            const restricted = Boolean(adminConfig.data?.ExperimentalSettings?.RestrictSystemAdmin);
            setShowSiteUrlStep(!setByEnv && !restricted);
        });
    }, []);

    // Apply denim theme on mount, restore user theme on unmount
    useEffect(() => {
        resetTheme();

        return () => {
            applyTheme(currentTheme);
        };
    }, []);

    useEffect(() => {
        if (!pluginsEnabled) {
            if (!form.plugins.skipped) {
                setForm({
                    ...form,
                    plugins: {
                        skipped: false,
                    },
                });
            }
            if (currentStep === WizardSteps.Plugins) {
                const mostRecentStepIndex = stepOrder.indexOf(mostRecentStep);
                setStepHistory([mostRecentStep, stepOrder[Math.max(mostRecentStepIndex - 1, 0)]]);
            }
        }
    }, [pluginsEnabled, currentStep, mostRecentStep]);

    const [showFirstPage, setShowFirstPage] = useState(false);
    const [submitError, setSubmitError] = useState<string | null>(null);

    useEffect(() => {
        showOnMountTimeout.current = setTimeout(() => setShowFirstPage(true), 40);
        actions.getProfiles(0, General.PROFILE_CHUNK_SIZE, {roles: General.SYSTEM_ADMIN_ROLE});
        dispatch(getFirstAdminSetupCompleteAction());
        document.body.classList.add('admin-onboarding');
        return () => {
            document.body.classList.remove('admin-onboarding');
            if (showOnMountTimeout.current) {
                clearTimeout(showOnMountTimeout.current);
            }
        };
    }, []);

    const shouldShowPage = (step: WizardStep) => {
        if (currentStep !== step) {
            return false;
        }
        const isFirstPage = stepOrder.indexOf(step) === 0;
        if (isFirstPage) {
            return showFirstPage;
        }
        return true;
    };
    const makeNext = useCallback(
        (currentStep: WizardStep) => {
            return function innerMakeNext() {
                const stepIndex = stepOrder.indexOf(currentStep);
                if (stepIndex === -1 || stepIndex >= stepOrder.length) {
                    return;
                }
                setStepHistory([currentStep, stepOrder[stepIndex + 1]]);
                setSubmitError(null);
            };
        },
        [stepOrder],
    );

    const redirectWithError = useCallback((redirectTo: WizardStep, error: string) => {
        setStepHistory([WizardSteps.LaunchingWorkspace, redirectTo]);
        setSubmissionState(SubmissionStates.SubmitFail);
        setSubmitError(error);
    }, []);

    const createTeam = async (OrganizationName: string): Promise<{error: string | null; newTeam: Team | undefined | null}> => {
        const data = await actions.createTeam(makeNewTeam(OrganizationName, teamNameToUrl(OrganizationName || '').url));
        if (data.error) {
            return {error: genericSubmitError, newTeam: null};
        }
        return {error: null, newTeam: data.data};
    };

    const updateTeam = async (teamToUpdate: Team): Promise<{error: string | null; updatedTeam: Team | null}> => {
        const data = await actions.updateTeam(teamToUpdate);
        if (data.error) {
            return {error: genericSubmitError, updatedTeam: null};
        }
        return {error: null, updatedTeam: data.data};
    };

    const sendForm = async () => {
        const sendFormStart = Date.now();
        setSubmissionState(SubmissionStates.Submitting);

        if (!form.teamMembers.skipped && !isConfigSiteUrlDefault && !isSelfHosted) {
            try {
                const inviteResult = await dispatch(sendEmailInvitesToTeamGracefully(team.id, form.teamMembers.invites));
                if ((inviteResult as ActionResult).error) {
                    redirectWithError(WizardSteps.InviteMembers, genericSubmitError);
                    return;
                }
            } catch {
                redirectWithError(WizardSteps.InviteMembers, genericSubmitError);
                return;
            }
        }

        // send plugins
        const {skipped: skippedPlugins, ...pluginChoices} = form.plugins;
        let pluginsToSetup: string[] = [];

        if (!skippedPlugins) {
            pluginsToSetup = Object.entries(pluginChoices).reduce(
                (acc: string[], [k, v]): string[] => (v ? [...acc, PLUGIN_NAME_TO_ID_MAP[k as keyof Omit<Form['plugins'], 'skipped'>]] : acc),
                [],
            );
        }

        // This endpoint sets setup complete state, so we need to make this request
        // even if admin skipped submitting plugins.
        const completeSetupRequest = {
            organization: form.organization,
            install_plugins: pluginsToSetup,
            site_url: siteUrlToSend,
        };

        try {
            await Client4.completeSetup(completeSetupRequest);
            dispatch({type: GeneralTypes.FIRST_ADMIN_COMPLETE_SETUP_RECEIVED, data: true});
        } catch (error) {
            if ((error as ClientError).server_error_id === 'api.error_invalid_site_url_provided_for_onboarding') {
                redirectWithError(WizardSteps.SiteUrl, intl.formatMessage(invalidSiteUrlMessage));
                return;
            }
            redirectWithError(WizardSteps.Plugins, genericSubmitError);
            return;
        }

        const goToChannels = () => {
            dispatch({type: GeneralTypes.SHOW_LAUNCHING_WORKSPACE, open: true});
            history.push(`/${team.name}/channels/${Constants.DEFAULT_CHANNEL}`);
        };

        const sendFormEnd = Date.now();
        const timeToWait = WAIT_FOR_REDIRECT_TIME - (sendFormEnd - sendFormStart);

        if (timeToWait > 0) {
            setTimeout(goToChannels, timeToWait);
        } else {
            goToChannels();
        }
    };

    useEffect(() => {
        if (submissionState !== SubmissionStates.UserRequested) {
            return;
        }
        sendForm();
    }, [submissionState]);

    const adminRevisitedPage = firstAdminSetupComplete && submissionState === SubmissionStates.Presubmit;
    const shouldRedirect = !isUserFirstAdmin || adminRevisitedPage || !onboardingFlowEnabled;

    useEffect(() => {
        if (shouldRedirect) {
            history.push('/');
        }
    }, [shouldRedirect]);

    const getTransitionDirection = (step: WizardStep): AnimationReason => {
        const stepIndex = stepOrder.indexOf(step);
        const currentStepIndex = stepOrder.indexOf(currentStep);
        const mostRecentStepIndex = stepOrder.indexOf(mostRecentStep);
        if (stepIndex === -1 || currentStepIndex === -1 || mostRecentStepIndex === -1) {
            return Animations.Reasons.EnterFromBefore;
        }
        if (currentStep === step) {
            return currentStepIndex >= mostRecentStepIndex ? Animations.Reasons.EnterFromBefore : Animations.Reasons.EnterFromAfter;
        }
        return stepIndex > currentStepIndex ? Animations.Reasons.ExitToBefore : Animations.Reasons.ExitToAfter;
    };

    const goPrevious = useCallback(
        (e?: React.KeyboardEvent | React.MouseEvent) => {
            if (e && (e as React.KeyboardEvent).key) {
                const key = (e as React.KeyboardEvent).key;
                if (key !== Constants.KeyCodes.ENTER[0] && key !== Constants.KeyCodes.SPACE[0]) {
                    return;
                }
            }
            if (submissionState !== SubmissionStates.Presubmit && submissionState !== SubmissionStates.SubmitFail) {
                return;
            }
            const stepIndex = stepOrder.indexOf(currentStep);
            if (stepIndex <= 0) {
                return;
            }
            setStepHistory([currentStep, stepOrder[stepIndex - 1]]);
        },
        [currentStep],
    );

    const skipPlugins = useCallback(
        (skipped: boolean) => {
            if (skipped === form.plugins.skipped) {
                return;
            }
            setForm({
                ...form,
                plugins: {
                    ...form.plugins,
                    skipped,
                },
            });
        },
        [form],
    );

    const skipTeamMembers = useCallback(
        (skipped: boolean) => {
            if (skipped === form.teamMembers.skipped) {
                return;
            }
            setForm({
                ...form,
                teamMembers: {
                    ...form.teamMembers,
                    skipped,
                },
            });
        },
        [form],
    );

    const getInviteMembersAnimationClass = useCallback(() => {
        if (currentStep === WizardSteps.InviteMembers) {
            return 'enter';
        } else if (mostRecentStep === WizardSteps.InviteMembers) {
            return 'exit';
        }
        return '';
    }, [currentStep]);

    let previous: React.ReactNode = (
        <div
            onClick={goPrevious}
            onKeyUp={goPrevious}
            tabIndex={0}
            className='PreparingWorkspace__previous'
        >
            <i className='icon-chevron-up' />
            <FormattedMessage
                id={'onboarding_wizard.previous'}
                defaultMessage='Previous'
            />
        </div>
    );
    if (currentStep === firstShowablePage) {
        previous = null;
    }

    return (
        <div className='PreparingWorkspace PreparingWorkspaceContainer'>
            {submissionState === SubmissionStates.SubmitFail && submitError && (
                <div className='PreparingWorkspace__submit-error'>
                    <i className='icon icon-alert-outline' />
                    <span className='PreparingWorkspace__submit-error-message'>{submitError}</span>
                    <i
                        className='icon icon-close'
                        onClick={() => setSubmitError(null)}
                    />
                </div>
            )}
            {background}
            <div className='PreparingWorkspace__logo'>
                <LogoSvg />
            </div>
            <Progress
                step={currentStep}
                stepOrder={stepOrder}
                transitionSpeed={Animations.PAGE_SLIDE}
            />
            <div className='PreparingWorkspacePageContainer'>
                <Organization
                    show={shouldShowPage(WizardSteps.Organization)}
                    next={makeNext(WizardSteps.Organization)}
                    transitionDirection={getTransitionDirection(WizardSteps.Organization)}
                    organization={form.organization || ''}
                    setOrganization={(organization: Form['organization']) => {
                        setForm({
                            ...form,
                            organization,
                        });
                    }}
                    setInviteId={(inviteId: string) => {
                        // Called after the team request returns, when the admin may have changed the form on the next steps.
                        setForm((prev: Form) => ({
                            ...prev,
                            teamMembers: {
                                ...prev.teamMembers,
                                inviteId,
                            },
                        }));
                    }}
                    className='child-page'
                    createTeam={createTeam}
                    updateTeam={updateTeam}
                />

                <SiteUrl
                    show={shouldShowPage(WizardSteps.SiteUrl)}
                    next={makeNext(WizardSteps.SiteUrl)}
                    skip={() => {
                        setForm((prev: Form) => ({...prev, urlSkipped: true}));
                        makeNext(WizardSteps.SiteUrl)();
                    }}
                    previous={previous}
                    transitionDirection={getTransitionDirection(WizardSteps.SiteUrl)}
                    url={form.url}
                    setUrl={(url: string) => setForm((prev: Form) => ({...prev, url, urlSkipped: false}))}
                    className='child-page'
                />

                <Plugins
                    isSelfHosted={isSelfHosted}
                    previous={previous}
                    next={() => {
                        makeNext(WizardSteps.Plugins)();
                        skipPlugins(false);
                    }}
                    skip={() => {
                        makeNext(WizardSteps.Plugins)();
                        skipPlugins(true);
                    }}
                    options={form.plugins}
                    setOption={(option: keyof Form['plugins']) => {
                        setForm({
                            ...form,
                            plugins: {
                                ...form.plugins,
                                [option]: !form.plugins[option],
                            },
                        });
                    }}
                    show={shouldShowPage(WizardSteps.Plugins)}
                    transitionDirection={getTransitionDirection(WizardSteps.Plugins)}
                    className='child-page'
                    handleVisitMarketPlaceClick={() => {}}
                />
                <InviteMembers
                    next={() => {
                        skipTeamMembers(false);
                        setSubmissionState(SubmissionStates.UserRequested);
                        makeNext(WizardSteps.InviteMembers)();
                    }}
                    skip={() => {
                        skipTeamMembers(true);
                        setSubmissionState(SubmissionStates.UserRequested);
                        makeNext(WizardSteps.InviteMembers)();
                    }}
                    previous={previous}
                    show={shouldShowPage(WizardSteps.InviteMembers)}
                    transitionDirection={getTransitionDirection(WizardSteps.InviteMembers)}
                    disableEdits={submissionState !== SubmissionStates.Presubmit && submissionState !== SubmissionStates.SubmitFail}
                    className='child-page'
                    teamInviteId={team?.invite_id || form.teamMembers.inviteId}
                    configSiteUrl={configSiteUrl}
                    formUrl={siteUrlToSend}
                    browserSiteUrl={browserSiteUrl}
                    emails={form.teamMembers.invites}
                    setEmails={(emails: string[]) => {
                        setForm({
                            ...form,
                            teamMembers: {
                                ...form.teamMembers,
                                invites: emails,
                            },
                        });
                    }}
                    inferredProtocol={form.inferredProtocol}
                    isSelfHosted={isSelfHosted}
                />
                <LaunchingWorkspace
                    show={currentStep === WizardSteps.LaunchingWorkspace}
                    transitionDirection={getTransitionDirection(WizardSteps.LaunchingWorkspace)}
                />
            </div>
            <div className={`PreparingWorkspace__invite-members-illustration ${getInviteMembersAnimationClass()}`}>
                <InviteMembersIllustration />
            </div>
        </div>
    );
};

export default PreparingWorkspace;
