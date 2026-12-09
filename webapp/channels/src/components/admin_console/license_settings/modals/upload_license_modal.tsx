// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useCallback, type JSX} from 'react';
import {defineMessage, FormattedDate, FormattedMessage, useIntl} from 'react-intl';
import {useSelector, useDispatch} from 'react-redux';

import {Button} from '@mattermost/compass-ui/components/button';
import {GenericModal} from '@mattermost/components';
import type {ClientLicense, License} from '@mattermost/types/config';

import {previewLicense, uploadLicense} from 'mattermost-redux/actions/admin';
import {getLicenseConfig} from 'mattermost-redux/actions/general';
import {getLicense} from 'mattermost-redux/selectors/entities/general';

import {closeModal} from 'actions/views/modals';
import {getCurrentLocale} from 'selectors/i18n';
import {isModalOpen} from 'selectors/views/modals';

import AlertBanner from 'components/alert_banner';
import SuccessSvg from 'components/common/svg_images_components/success_svg';
import LoadingWrapper from 'components/widgets/loading/loading_wrapper';

import {ModalIdentifiers} from 'utils/constants';
import {getMonthLong} from 'utils/i18n';
import {getSkuDisplayName} from 'utils/subscription';

import type {GlobalState} from 'types/store';

import LicenseDiffView from './license_diff_view';

import './upload_license_modal.scss';

type Props = {
    onExited?: () => void;
    fileObjFromProps: File | null;
};

type ModalStep = 'loading' | 'preview' | 'success';

const UploadLicenseModal = (props: Props): JSX.Element | null => {
    const dispatch = useDispatch();
    const intl = useIntl();

    const [fileObj] = React.useState<File | null>(props.fileObjFromProps);
    const [isLoading, setIsLoading] = React.useState(false);
    const [serverError, setServerError] = React.useState<string | null>(null);
    const [step, setStep] = React.useState<ModalStep>('loading');
    const [previewedLicense, setPreviewedLicense] = React.useState<License | null>(null);

    const currentLicense: ClientLicense = useSelector(getLicense);
    const locale = useSelector(getCurrentLocale);
    const show = useSelector((state: GlobalState) => isModalOpen(state, ModalIdentifiers.UPLOAD_LICENSE));

    const {onExited} = props;
    const handleOnClose = useCallback(() => {
        if (isLoading) {
            return;
        }

        // After a successful upload, re-fetch the client license one more time
        // before closing. The post-upload getLicenseConfig() inside
        // handleConfirmUpload occasionally lost the race against server-side
        // license propagation on fresh instances, leaving the parent License
        // Settings view stale. A second fetch on close picks up the new value.
        if (step === 'success') {
            dispatch(getLicenseConfig());
        }
        if (onExited) {
            onExited();
        }
        dispatch(closeModal(ModalIdentifiers.UPLOAD_LICENSE));
    }, [isLoading, onExited, dispatch, step]);

    // Automatically preview the license when the modal opens with a file
    useEffect(() => {
        const doPreview = async () => {
            if (!fileObj || !show) {
                setIsLoading(false);
                return;
            }

            setIsLoading(true);
            setServerError(null);

            try {
                const {data, error} = await dispatch(previewLicense(fileObj));

                if (error || !data) {
                    setServerError(
                        error?.message ??
                            intl.formatMessage({
                                id: 'admin.license.preview_error',
                                defaultMessage: 'Failed to preview license',
                            }),
                    );
                    setIsLoading(false);
                    return;
                }

                setPreviewedLicense(data);
                setIsLoading(false);
                setStep('preview');
            } catch (err) {
                setServerError(
                    (err as Error)?.message ??
                        intl.formatMessage({
                            id: 'admin.license.preview_error',
                            defaultMessage: 'Failed to preview license',
                        }),
                );
                setIsLoading(false);
            }
        };

        doPreview();
    }, [fileObj, show, dispatch, intl]);

    if (!show) {
        return null;
    }

    const handleConfirmUpload = async (e: React.MouseEvent<HTMLButtonElement>) => {
        e.preventDefault();
        if (fileObj === null || isLoading) {
            return;
        }

        setIsLoading(true);
        try {
            const {error} = await dispatch(uploadLicense(fileObj));

            if (error) {
                setServerError(error.message);
                setIsLoading(false);
                return;
            }

            await dispatch(getLicenseConfig());
            setServerError(null);
            setIsLoading(false);
            setStep('success');
        } catch (err) {
            setServerError(
                (err as Error)?.message ??
                    intl.formatMessage({
                        id: 'admin.license.apply_error',
                        defaultMessage: 'Failed to apply license',
                    }),
            );
            setIsLoading(false);
        }
    };

    let uploadLicenseContent: JSX.Element;

    if (step === 'loading') {
        uploadLicenseContent = serverError ? (
            <>
                <div className='content-body'>
                    <div className='title'>
                        <FormattedMessage
                            id='admin.license.upload-modal.error.title'
                            defaultMessage='License validation failed'
                        />
                    </div>
                    <AlertBanner
                        mode='danger'
                        message={serverError}
                    />
                </div>
                <div className='content-footer'>
                    <div className='btn-upload-wrapper'>
                        <Button
                            emphasis='primary'
                            onClick={handleOnClose}
                            id='close-button'
                        >
                            <FormattedMessage
                                id='admin.license.modal.close'
                                defaultMessage='Close'
                            />
                        </Button>
                    </div>
                </div>
            </>
        ) : (
            <>
                <div className='content-body'>
                    <div className='title'>
                        <FormattedMessage
                            id='admin.license.upload-modal.loading.title'
                            defaultMessage='Validating License'
                        />
                    </div>
                    <div className='subtitle'>
                        <FormattedMessage
                            id='admin.license.upload-modal.loading.subtitle'
                            defaultMessage='Please wait while we validate your license file...'
                        />
                    </div>
                </div>
                <div className='content-footer'>
                    <div className='btn-upload-wrapper'>
                        <LoadingWrapper
                            loading={true}
                            text={defineMessage({id: 'admin.license.modal.validating', defaultMessage: 'Validating'})}
                        >
                            <span />
                        </LoadingWrapper>
                    </div>
                </div>
            </>
        );
    } else if (step === 'preview' && previewedLicense) {
        uploadLicenseContent = (
            <>
                <div className='content-body'>
                    <div className='title'>
                        <FormattedMessage
                            id='admin.license.upload-modal.preview.title'
                            defaultMessage='Review License Changes'
                        />
                    </div>
                    <div className='subtitle'>
                        <FormattedMessage
                            id='admin.license.upload-modal.preview.subtitle'
                            defaultMessage='Please review the changes before applying the new license.'
                        />
                    </div>
                    <LicenseDiffView
                        currentLicense={currentLicense}
                        newLicense={previewedLicense}
                        locale={locale}
                    />
                    {serverError && (
                        <div className='serverError'>
                            <i className='icon icon-alert-outline' />
                            <span className='server-error-text'>{serverError}</span>
                        </div>
                    )}
                </div>
                <div className='content-footer preview-footer'>
                    <Button
                        emphasis='tertiary'
                        onClick={handleOnClose}
                        id='cancel-button'
                    >
                        <FormattedMessage
                            id='admin.license.modal.cancel'
                            defaultMessage='Cancel'
                        />
                    </Button>
                    <Button
                        emphasis='primary'
                        onClick={handleConfirmUpload}
                        disabled={isLoading}
                        loading={Boolean(isLoading)}
                        id='confirm-button'
                    >
                        {isLoading ? (
                            <FormattedMessage
                                id='admin.license.modal.applying'
                                defaultMessage='Applying'
                            />
                        ) : (
                            <FormattedMessage
                                id='admin.license.modal.apply'
                                defaultMessage='Apply License'
                            />
                        )}
                    </Button>
                </div>
            </>
        );
    } else {
        // Success step. Source display fields from previewedLicense (the
        // license that was just applied) rather than currentLicense (a redux
        // value that depends on a post-upload refetch we can't fully trust to
        // have propagated). previewedLicense is the same license bytes the
        // server just applied, so it always matches what's now active.
        const appliedStartsAt = previewedLicense?.starts_at ?? parseInt(currentLicense.StartsAt, 10);
        const appliedExpiresAt = previewedLicense?.expires_at ?? parseInt(currentLicense.ExpiresAt, 10);
        const appliedUsers = previewedLicense?.features?.users ?? Number(currentLicense.Users);
        const appliedSkuShortName = previewedLicense?.sku_short_name ?? currentLicense.SkuShortName;
        const appliedIsGovSku = previewedLicense?.is_gov_sku ?? currentLicense.IsGovSku === 'true';

        const startsAt = (
            <FormattedDate
                value={new Date(appliedStartsAt)}
                day='2-digit'
                month={getMonthLong(locale)}
                year='numeric'
            />
        );
        const expiresAt = (
            <FormattedDate
                value={new Date(appliedExpiresAt)}
                day='2-digit'
                month={getMonthLong(locale)}
                year='numeric'
            />
        );

        const licensedUsersNum = appliedUsers;
        const skuName = getSkuDisplayName(appliedSkuShortName, appliedIsGovSku);
        uploadLicenseContent = (
            <>
                <div className='content-body'>
                    <div className='svg-image hands-svg'>
                        <SuccessSvg
                            width={162}
                            height={103.5}
                        />
                    </div>
                    <div className='title'>
                        <FormattedMessage
                            id='admin.license.upload-modal.successfulUpgrade'
                            defaultMessage='New license successfully applied'
                        />
                    </div>
                    <div className='subtitle'>
                        <FormattedMessage
                            id='admin.license.upload-modal.successfulUpgradeText'
                            defaultMessage='You are now on the {skuName} plan for {licensedUsersNum, number} seats. This is effective from {startsAt} until {expiresAt}.'
                            values={{
                                expiresAt,
                                startsAt,
                                licensedUsersNum,
                                skuName,
                            }}
                        />
                    </div>
                </div>
                <div className='content-footer'>
                    <div className='btn-upload-wrapper'>
                        <Button
                            emphasis='primary'
                            onClick={handleOnClose}
                            id='done-button'
                        >
                            <FormattedMessage
                                id='admin.license.modal.done'
                                defaultMessage='Done'
                            />
                        </Button>
                    </div>
                </div>
            </>
        );
    }

    return (
        <GenericModal
            className={'UploadLicenseModal'}
            show={show}
            id='UploadLicenseModal'
            compassDesign={true}
            onExited={handleOnClose}
        >
            {uploadLicenseContent}
        </GenericModal>
    );
};

export default UploadLicenseModal;
