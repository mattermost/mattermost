// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {useIntl} from 'react-intl';

import type {Feedback} from '@mattermost/types/cloud';

import FeedbackModal from 'components/feedback_modal/feedback';
import type {FeedbackOption} from 'components/feedback_modal/feedback';

type Props = {
    onSubmit: (downgradeFeedback: Feedback) => void;
};

const DowngradeFeedbackModal = (props: Props) => {
    const intl = useIntl();
    const downgradeFeedbackModalTitle = intl.formatMessage({
        id: 'feedback.downgradeWorkspace.feedbackTitle',
        defaultMessage: 'Please share your reason for downgrading',
    });

    const placeHolder = intl.formatMessage({
        id: 'feedback.downgradeWorkspace.tellUsWhy',
        defaultMessage: 'Please tell us why you are downgrading',
    });

    const downgradeButtonText = intl.formatMessage({
        id: 'feedback.downgradeWorkspace.downgrade',
        defaultMessage: 'Downgrade',
    });

    const downgradeFeedbackOptions: FeedbackOption[] = [
        {
            translatedMessage: intl.formatMessage({
                id: 'feedback.downgradeWorkspace.technicalIssues',
                defaultMessage: 'Experienced technical issues',
            }),
            submissionValue: 'Experienced technical issues',
        },
        {
            translatedMessage: intl.formatMessage({
                id: 'feedback.downgradeWorkspace.noLongerNeeded',
                defaultMessage: 'No longer need Cloud Professional features',
            }),
            submissionValue: 'No longer need Cloud Professional features',
        },
        {
            translatedMessage: intl.formatMessage({
                id: 'feedback.downgradeWorkspace.exploringOptions',
                defaultMessage: 'Exploring other solutions',
            }),
            submissionValue: 'Exploring other solutions',
        },
        {
            translatedMessage: intl.formatMessage({
                id: 'feedback.downgradeWorkspace.tooExpensive',
                defaultMessage: 'Too expensive',
            }),
            submissionValue: 'Too expensive',
        },
    ];

    return (
        <FeedbackModal
            title={downgradeFeedbackModalTitle}
            feedbackOptions={downgradeFeedbackOptions}
            freeformTextPlaceholder={placeHolder}
            submitText={downgradeButtonText}
            onSubmit={props.onSubmit}
        />
    );
};

export default DowngradeFeedbackModal;
