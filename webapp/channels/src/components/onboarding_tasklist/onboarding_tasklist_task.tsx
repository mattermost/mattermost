// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {type JSX} from 'react';
import styled from 'styled-components';

import {CompletedAnimation} from './onboarding_tasklist_animations';

export interface TaskProps {
    label: React.ReactElement<any>;
    onClick?: () => void;
    completedStatus: boolean;
}

const StyledTask = styled.button`
    display: flex;
    border: none;
    background-color: var(--center-channel-bg);
    cursor: pointer;
    width: 100%;
    padding: 8px 20px;
    font-size: 14px;
    text-align: start;
    align-items: flex-start;
    color: var(--center-channel-color);
    position: relative;

    span {
        div {
            display: flex;
            align-items: flex-start;
            picture {
                display: flex;
                align-items: center;
                margin-right: 10px;
            }
        }
    }

    &.completed {
        color: var(--online-indicator);

        span {
            span {
                text-decoration: underline;
                text-decoration-skip-ink: none;
                text-underline-offset: -0.325em;
            }
        }
    }

    :hover {
        background: rgba(var(--center-channel-color-rgb), 0.08);
    }
    :active {
        background-color: rgba(var(--button-bg-rgb), 0.08);
    }
    :focus {
        box-shadow: inset 0 0 0 2px rgba(255, 255, 255, 0.32),
            inset 0 0 0 2px blue;
    }
    transition: background 250ms ease-in-out, color 250ms ease-in-out,
        box-shadow 250ms ease-in-out;
`;

export const Task = (props: TaskProps): JSX.Element => {
    const {label, completedStatus, onClick} = props;

    const handleOnClick = () => {
        if (onClick) {
            onClick();
        }
    };

    return (
        <StyledTask
            type='button'
            className={completedStatus ? 'completed' : ''}
            onClick={handleOnClick}
        >
            {completedStatus && <CompletedAnimation completed={completedStatus}/>}
            <span>{label}</span>
        </StyledTask>
    );
};
