// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test} from '@mattermost/playwright-lib';

import {randomLetters} from '../autocomplete/helpers';
import type {SearchUser} from '../autocomplete/helpers';

import {createTownSquareOpener, elasticsearchAutocompleteTags, expectUsersInChannelSwitcher} from './helpers';

const prefix = randomLetters(3);

const openTownSquareAsAdmin = createTownSquareOpener(prefix);

type Case = {id: string; title: string; query: string; expected: string[]};

const groups: Array<{name: string; cases: Case[]}> = [
    {
        name: 'by @username',
        cases: [
            {id: 'MM-T2506_1', title: 'Full username returns single user', query: 'ironman', expected: ['ironman']},
            {
                id: 'MM-T2506_2',
                title: 'Unique partial username returns single user',
                query: 'doc',
                expected: ['doctorstrange'],
            },
            {
                id: 'MM-T2506_3',
                title: 'Partial username returns all users that match',
                query: 'i',
                expected: ['ironman'],
            },
        ],
    },
    {
        name: 'by @firstname',
        cases: [
            {id: 'MM-T3860_1', title: 'Full first name returns single user', query: 'tony', expected: ['ironman']},
            {
                id: 'MM-T3860_2',
                title: 'Unique partial first name returns single user',
                query: 'wa',
                expected: ['deadpool'],
            },
            {
                id: 'MM-T3860_3',
                title: 'Partial first name returns all users that match',
                query: 'ste',
                expected: ['captainamerica', 'doctorstrange'],
            },
        ],
    },
    {
        name: 'by @lastname',
        cases: [
            {id: 'MM-T3861_1', title: 'Full last name returns single user', query: 'stark', expected: ['ironman']},
            {id: 'MM-T3861_2', title: 'Unique partial last name returns single user', query: 'ban', expected: ['hulk']},
            {
                id: 'MM-T3861_3',
                title: 'Partial last name returns all users that match',
                query: 'ba',
                expected: ['hawkeye', 'hulk'],
            },
        ],
    },
    {
        name: 'by @nickname',
        cases: [
            {id: 'MM-T3862_1', title: 'Full nickname returns single user', query: 'ronin', expected: ['hawkeye']},
            {id: 'MM-T3862_2', title: 'Unique partial nickname returns single user', query: 'gam', expected: ['hulk']},
            {
                id: 'MM-T3862_3',
                title: 'Partial nickname returns all users that match',
                query: 'pro',
                expected: ['captainamerica', 'ironman'],
            },
        ],
    },
    {
        name: 'special characters in usernames are returned',
        cases: [
            {id: 'MM-T3856_1', title: 'Username with dot', query: 'dot.dot', expected: ['dot']},
            {id: 'MM-T3856_2', title: 'Username with dash', query: 'dash-dash', expected: ['dash']},
            {id: 'MM-T3856_3', title: 'Username with underscore', query: 'under_score', expected: ['underscore']},
        ],
    },
];

test.describe('Autocomplete with Elasticsearch - search for user in channel switcher', () => {
    for (const group of groups) {
        for (const testCase of group.cases) {
            /**
             * @objective Verify the channel switcher returns the matching users when it is
             * backed by Elasticsearch.
             *
             * @precondition
             * A licensed server with an Elasticsearch cluster reachable at ElasticsearchSettings.ConnectionURL.
             */
            test(
                `${testCase.id} ${group.name}: ${testCase.title}`,
                {tag: elasticsearchAutocompleteTags},
                async ({pw}) => {
                    const {channelsPage, users} = await openTownSquareAsAdmin(pw);
                    const expected: SearchUser[] = testCase.expected.map((key) => users[key]);

                    // # Open the channel switcher and search for the user
                    // * Verify the expected users are listed
                    await expectUsersInChannelSwitcher(channelsPage, `@${prefix}${testCase.query}`, ...expected);
                },
            );
        }
    }
});
