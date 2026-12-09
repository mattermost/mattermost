// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {combineReducers} from 'redux';

import type {JobType, Job, JobsByType} from '@mattermost/types/jobs';
import type {IDMappedObjects} from '@mattermost/types/utilities';

import type {MMReduxAction} from 'mattermost-redux/action_types';
import {JobTypes} from 'mattermost-redux/action_types';

function jobs(state: IDMappedObjects<Job> = {}, action: MMReduxAction): IDMappedObjects<Job> {
    switch (action.type) {
        case JobTypes.RECEIVED_JOB: {
            const nextState = {...state};
            nextState[action.data.id] = action.data;
            return nextState;
        }
        case JobTypes.RECEIVED_JOBS: {
            const nextState = {...state};
            for (const job of action.data) {
                nextState[job.id] = job;
            }
            return nextState;
        }
        default:
            return state;
    }
}

function jobsByTypeList(state: JobsByType = {}, action: MMReduxAction): JobsByType {
    switch (action.type) {
        case JobTypes.RECEIVED_JOBS_BY_TYPE: {
            const nextState = {...state};
            if (action.data && action.data.length && action.data.length > 0) {
                nextState[action.data[0].type as JobType] = action.data;
            }
            return nextState;
        }
        case JobTypes.RECEIVED_JOB: {
            const job = action.data as Job;
            const typeList = state[job.type as JobType];
            if (!typeList) {
                // An empty history response never creates a type entry, so seed it from the event.
                return {...state, [job.type as JobType]: [job]};
            }
            const idx = typeList.findIndex((j) => j.id === job.id);
            if (idx === -1) {
                // New job for a known type — prepend so the list stays newest-first
                return {...state, [job.type as JobType]: [job, ...typeList]};
            }
            const nextList = [...typeList];
            nextList[idx] = job;
            return {...state, [job.type as JobType]: nextList};
        }
        default:
            return state;
    }
}

export default combineReducers({
    // object where every key is the job id and has an object with the job details
    jobs,

    // object where every key is a job type and contains a list of jobs.
    jobsByTypeList,
});
