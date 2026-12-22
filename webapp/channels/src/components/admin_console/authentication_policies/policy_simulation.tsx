// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';
import {defineMessages, FormattedMessage, useIntl} from 'react-intl';

import {Button} from '@mattermost/compass-ui/components/button';
import {TextInput} from '@mattermost/compass-ui/components/text-input';
import type {
    AuthenticationPolicy,
    AuthenticationPolicySimulation,
    AuthenticationPolicySimulationUserResult,
} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

import {errorText} from './labels';

type Props = {

    // The policy as it is edited. Without one the saved policies are tested.
    draft?: Partial<AuthenticationPolicy>;
    draftName: string;
};

type Result = {
    simulation: AuthenticationPolicySimulation;
    usernames: Record<string, string>;
    policyNames: Record<string, string>;
    notFound: string[];
};

const outcomes = defineMessages({
    provider_not_allowed: {id: 'admin.auth_policies.simulation.provider_not_allowed', defaultMessage: 'Refused: their sign-in provider is not allowed'},
    condition_refused: {id: 'admin.auth_policies.simulation.condition_refused', defaultMessage: 'Refused by an extra condition'},
    mfa_method_missing: {id: 'admin.auth_policies.simulation.mfa_method_missing', defaultMessage: 'Refused: no MFA method set up'},
    set_up: {id: 'admin.auth_policies.simulation.set_up', defaultMessage: 'Asked to set up an authenticator app'},
    mfa: {id: 'admin.auth_policies.simulation.mfa', defaultMessage: 'Signs in with MFA'},
    allowed: {id: 'admin.auth_policies.simulation.allowed', defaultMessage: 'Signs in'},
});

const warnings = defineMessages({
    never_applies: {id: 'admin.auth_policies.simulation.warning.never_applies', defaultMessage: '{policy} applies to none of the people tested.'},
    hidden: {id: 'admin.auth_policies.simulation.warning.hidden', defaultMessage: '{policy} decides for none of the people tested, because {other} comes first.'},
    hides_stricter: {id: 'admin.auth_policies.simulation.warning.hides_stricter', defaultMessage: '{other} decides for {count, plural, one {# person} other {# people}} before the stricter {policy}.'},
    admins_locked_out: {id: 'admin.auth_policies.simulation.warning.admins_locked_out', defaultMessage: '{count, plural, one {# of the system admins tested} other {# of the system admins tested}} could not sign in.'},
    no_emergency_account_ready: {id: 'admin.auth_policies.simulation.warning.no_emergency_account_ready', defaultMessage: 'No emergency access account is ready to use.'},
});

function outcomeOf(user: AuthenticationPolicySimulationUserResult) {
    if (user.refusal) {
        return outcomes[user.refusal];
    }
    if (user.set_up) {
        return outcomes.set_up;
    }
    return user.verdict?.mfa_required ? outcomes.mfa : outcomes.allowed;
}

export default function PolicySimulation({draft, draftName}: Props) {
    const {formatMessage} = useIntl();
    const [input, setInput] = useState('');
    const [running, setRunning] = useState(false);
    const [result, setResult] = useState<Result | null>(null);
    const [error, setError] = useState<string | null>(null);

    const run = async () => {
        const names = Array.from(new Set(input.split(/[\s,]+/).map((name) => name.replace(/^@/, '').toLowerCase()).filter(Boolean)));
        if (names.length === 0) {
            return;
        }
        setRunning(true);
        setError(null);
        setResult(null);
        try {
            const users = await Client4.getProfilesByUsernames(names);
            const found = new Set(users.map((user) => user.username));
            const notFound = names.filter((name) => !found.has(name));
            if (users.length === 0) {
                setError(formatMessage({id: 'admin.auth_policies.simulation.nobody', defaultMessage: 'None of these usernames exist.'}));
                return;
            }
            const [simulation, policies] = await Promise.all([
                Client4.simulateAuthenticationPolicies({policy: draft, user_ids: users.map((user) => user.id)}),
                Client4.getAuthenticationPolicies(),
            ]);
            setResult({
                simulation,
                notFound,
                usernames: Object.fromEntries(users.map((user) => [user.id, user.username])),
                policyNames: Object.fromEntries(policies.map((policy) => [policy.id, policy.id === draft?.id ? draftName : policy.name])),
            });
        } catch (err: unknown) {
            setError(errorText(err, formatMessage({id: 'admin.auth_policies.simulation.failed', defaultMessage: 'The test could not be run.'})));
        } finally {
            setRunning(false);
        }
    };

    // A draft that was never saved gets an id only the server knows.
    const policyName = (id = '') => result?.policyNames[id] ?? (draftName.trim() || formatMessage({id: 'admin.auth_policies.simulation.this_policy', defaultMessage: 'This policy'}));

    const isDraft = (id = '') => id === draft?.id || !result?.policyNames[id];
    const shownWarnings = result?.simulation.warnings.filter((warning) => warning.kind !== 'never_applies' || isDraft(warning.policy_id)) ?? [];

    return (
        <div className='AuthConsoleSetting--compact'>
            <div className='AuthConsoleSimBar'>
                <TextInput
                    aria-label={formatMessage({id: 'admin.auth_policies.simulation.users', defaultMessage: 'Usernames to test'})}
                    placeholder={formatMessage({id: 'admin.auth_policies.simulation.users_placeholder', defaultMessage: 'Usernames, separated by commas'})}
                    size='small'
                    value={input}
                    onChange={(e) => setInput(e.target.value)}
                />
                <Button
                    emphasis='tertiary'
                    size='small'
                    disabled={running}
                    onClick={run}
                >
                    <FormattedMessage
                        id='admin.auth_policies.simulation.run'
                        defaultMessage='Test'
                    />
                </Button>
            </div>
            <div
                role='status'
                data-testid='simulation-results'
            >
                {error && <p>{error}</p>}
                {result && (
                    <>
                        {result.notFound.length > 0 && (
                            <p>
                                <FormattedMessage
                                    id='admin.auth_policies.simulation.not_found'
                                    defaultMessage='Not found: {names}'
                                    values={{names: result.notFound.join(', ')}}
                                />
                            </p>
                        )}
                        <table className='AuthConsoleGrid'>
                            <thead>
                                <tr>
                                    <th scope='col'>
                                        <FormattedMessage
                                            id='admin.auth_policies.simulation.col.person'
                                            defaultMessage='Person'
                                        />
                                    </th>
                                    <th scope='col'>
                                        <FormattedMessage
                                            id='admin.auth_policies.simulation.col.policy'
                                            defaultMessage='Policy that decides'
                                        />
                                    </th>
                                    <th scope='col'>
                                        <FormattedMessage
                                            id='admin.auth_policies.simulation.col.outcome'
                                            defaultMessage='Outcome'
                                        />
                                    </th>
                                </tr>
                            </thead>
                            <tbody>
                                {result.simulation.users.map((user) => (
                                    <tr key={user.user_id}>
                                        <td className='AuthConsoleGrid__strong'>{`@${result.usernames[user.user_id] ?? user.user_id}`}</td>
                                        <td>{user.verdict?.policy_name || '-'}</td>
                                        <td>
                                            {user.error || !user.verdict || user.verdict.error ? (
                                                <FormattedMessage
                                                    id='admin.auth_policies.simulation.error'
                                                    defaultMessage='Refused: the policy could not be evaluated'
                                                />
                                            ) : formatMessage(outcomeOf(user))}
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                        {shownWarnings.length > 0 && (
                            <ul>
                                {shownWarnings.map((warning) => (
                                    <li key={`${warning.kind}-${warning.policy_id}-${warning.other_policy_id}`}>
                                        {formatMessage(warnings[warning.kind], {
                                            policy: policyName(warning.policy_id),
                                            other: policyName(warning.other_policy_id),
                                            count: warning.count,
                                        })}
                                    </li>
                                ))}
                            </ul>
                        )}
                        {!result.simulation.conditions_checked && (
                            <p className='AuthConsoleSetting__help'>
                                <FormattedMessage
                                    id='admin.auth_policies.simulation.conditions_not_checked'
                                    defaultMessage='Extra conditions depend on the sign-in and were not checked.'
                                />
                            </p>
                        )}
                    </>
                )}
            </div>
        </div>
    );
}
