// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {Team} from '@mattermost/types/teams';

import {ActivityPage} from './activity_page';
import {WIConsoleContext} from './common';
import {IdentitiesPage} from './identities_page';
import {IssuersPage} from './issuers_page';
import {PoliciesPage} from './policies_page';

export {ActivityPage} from './activity_page';
export {IdentitiesPage} from './identities_page';
export {IssuersPage} from './issuers_page';
export {PoliciesPage} from './policies_page';

export const IdentitiesBackstagePage: React.FC<{team: Team}> = ({team}) => (
    <div className='backstage-content wi-backstage'>
        <IdentitiesPage
            teamId={team.id}
            teamName={team.name}
        />
    </div>
);

export const IdentitiesConsolePage: React.FC = () => (
    <WIConsoleContext.Provider value={true}>
        <IdentitiesPage/>
    </WIConsoleContext.Provider>
);

export const IssuersConsolePage: React.FC = () => (
    <WIConsoleContext.Provider value={true}>
        <IssuersPage/>
    </WIConsoleContext.Provider>
);

export const PoliciesConsolePage: React.FC = () => (
    <WIConsoleContext.Provider value={true}>
        <PoliciesPage/>
    </WIConsoleContext.Provider>
);

export const ActivityConsolePage: React.FC = () => (
    <WIConsoleContext.Provider value={true}>
        <ActivityPage/>
    </WIConsoleContext.Provider>
);
