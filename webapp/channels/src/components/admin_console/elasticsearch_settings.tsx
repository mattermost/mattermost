// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import type {MessageDescriptor} from 'react-intl';
import {FormattedMessage, defineMessage, defineMessages} from 'react-intl';

import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import type {AdminConfig, ClientLicense} from '@mattermost/types/config';
import type {Job, JobType} from '@mattermost/types/jobs';

import {elasticsearchPurgeIndexes, elasticsearchTest, ping, rebuildChannelsIndex} from 'actions/admin_actions';

import InlineSectionFeatureDiscovery from 'components/admin_console/inline_section_feature_discovery';
import ExternalLink from 'components/external_link';
import AdminSectionPanel from 'components/widgets/admin_console/admin_section_panel';

import {DocLinks, JobStatuses, JobTypes, LicenseSkus} from 'utils/constants';
import {isCloudLicense} from 'utils/license_utils';

import BooleanSetting from './boolean_setting';
import DropdownSetting from './dropdown_setting';
import JobsTable from './jobs';
import OLDAdminSettings from './old_admin_settings';
import type {BaseProps, BaseState} from './old_admin_settings';
import RequestButton from './request_button/request_button';
import SettingSet from './setting_set';
import TextSetting from './text_setting';

interface State extends BaseState {
    connectionUrl: string;
    backend: string;
    skipTLSVerification: boolean;
    ca: string;
    clientCert: string;
    clientKey: string;
    username: string;
    password: string;
    sniff: boolean;
    enableIndexing: boolean;
    enableSearching: boolean;
    enableAutocomplete: boolean;
    enableSearchPublicChannelsWithoutMembership: boolean;
    enableFileIndexing: boolean;
    configTested: boolean;
    canSave: boolean;
    canPurgeAndIndex: boolean;
    ignoredPurgeIndexes: string;
    disableDatabaseSearch: boolean;
    searchBackend: string;
}

type Props = BaseProps & {
    config: AdminConfig;
    license?: ClientLicense;
    isCurrentUserSystemAdmin?: boolean;
};

export const messages = defineMessages({
    title: {id: 'admin.search.title', defaultMessage: 'Search'},
    databaseSearchTitle: {id: 'admin.search.databaseSearch.title', defaultMessage: 'Database search'},
    databaseSearchDescription: {id: 'admin.search.databaseSearch.description', defaultMessage: 'The database serves search queries unless an external search server is enabled for them.'},
    activeSearchBackendTitle: {id: 'admin.database.search_backend.title', defaultMessage: 'Active search backend:'},
    activeSearchBackendDescription: {id: 'admin.database.search_backend.help_text', defaultMessage: 'Shows the currently active backend used for search. Values can be none, database, elasticsearch, opensearch.'},
    disableDatabaseSearchTitle: {id: 'admin.sql.disableDatabaseSearchTitle', defaultMessage: 'Disable database search: '},
    disableDatabaseSearchDescription: {id: 'admin.sql.disableDatabaseSearchDescription', defaultMessage: 'Disables the use of the database to perform searches. Should only be used when other <link>search engines</link> are configured.'},
    externalSearchTitle: {id: 'admin.search.externalSearch.title', defaultMessage: 'External search server'},
    externalSearchDescription: {id: 'admin.search.externalSearch.description', defaultMessage: 'Connect an Elasticsearch or OpenSearch server, self-hosted or Amazon OpenSearch Service, to index and search messages, files, users and channels.'},
    featureDiscoveryTitle: {id: 'admin.search.featureDiscovery.title', defaultMessage: 'Keep search fast at scale with Elasticsearch or OpenSearch'},
    featureDiscoveryDescription: {id: 'admin.search.featureDiscovery.description', defaultMessage: 'With Mattermost Enterprise, you can connect an Elasticsearch or OpenSearch server so that searching messages, files, users and channels stays fast as your workspace grows.'},
    backendTitle: {id: 'admin.elasticsearch.backendTitle', defaultMessage: 'Backend type:'},
    backendDescription: {id: 'admin.elasticsearch.backendDescription', defaultMessage: 'The search server software. Choose OpenSearch for self-hosted OpenSearch and Amazon OpenSearch Service. Changing this setting requires a server restart before taking effect.'},
    enableIndexingTitle: {id: 'admin.elasticsearch.enableIndexingTitle', defaultMessage: 'Enable indexing:'},
    enableIndexingDescription: {id: 'admin.elasticsearch.enableIndexingDescription', defaultMessage: 'When true, indexing of new posts occurs automatically. Search queries will use database search until "Enable for search queries" is enabled. <link>Learn more about search servers in our documentation.</link>'},
    connectionUrlTitle: {id: 'admin.elasticsearch.connectionUrlTitle', defaultMessage: 'Server Connection Address:'},
    connectionUrlDescription: {id: 'admin.elasticsearch.connectionUrlDescription', defaultMessage: 'The address of the search server. <link>Please see documentation with server setup instructions.</link>'},
    skipTLSVerificationTitle: {id: 'admin.elasticsearch.skipTLSVerificationTitle', defaultMessage: 'Skip TLS Verification:'},
    skipTLSVerificationDescription: {id: 'admin.elasticsearch.skipTLSVerificationDescription', defaultMessage: 'When true, Mattermost will not require the search server certificate to be signed by a trusted Certificate Authority.'},
    usernameTitle: {id: 'admin.elasticsearch.usernameTitle', defaultMessage: 'Server Username:'},
    usernameDescription: {id: 'admin.elasticsearch.usernameDescription', defaultMessage: '(Optional) The username to authenticate to the search server.'},
    passwordTitle: {id: 'admin.elasticsearch.passwordTitle', defaultMessage: 'Server Password:'},
    passwordDescription: {id: 'admin.elasticsearch.passwordDescription', defaultMessage: '(Optional) The password to authenticate to the search server.'},
    sniffTitle: {id: 'admin.elasticsearch.sniffTitle', defaultMessage: 'Enable Cluster Sniffing:'},
    sniffDescription: {id: 'admin.elasticsearch.sniffDescription', defaultMessage: 'When true, sniffing finds and connects to all data nodes in your cluster automatically.'},
    sniffWarning: {id: 'admin.elasticsearch.sniffWarning', defaultMessage: 'Do not enable cluster sniffing with cloud-hosted providers such as Elastic Cloud or Amazon OpenSearch Service.'},
    testHelpText: {id: 'admin.elasticsearch.testHelpText', defaultMessage: 'Tests if the Mattermost server can connect to the search server specified. Testing the connection only saves the configuration if the test is successful. A successful test will also re-initialize the client if you have started the search server after starting Mattermost. But this will not restart the workers. To do that, please toggle "Enable indexing".'},
    elasticsearch_test_button: {id: 'admin.elasticsearch.elasticsearch_test_button', defaultMessage: 'Test Connection'},
    bulkIndexingTitle: {id: 'admin.elasticsearch.bulkIndexingTitle', defaultMessage: 'Bulk Indexing:'},
    help: {id: 'admin.elasticsearch.createJob.help', defaultMessage: 'All users, channels and posts in the database will be indexed from oldest to newest. The search server is available during indexing but search results may be incomplete until the indexing job is complete.'},
    rebuildChannelsIndexTitle: {id: 'admin.elasticsearch.rebuildChannelsIndexTitle', defaultMessage: 'Rebuild Channels Index'},
    rebuildChannelIndexHelpText: {id: 'admin.elasticsearch.rebuildChannelsIndex.helpText', defaultMessage: 'This purges the channels index and re-indexes all channels in the database, from oldest to newest. Channel autocomplete is available during indexing but search results may be incomplete until the indexing job is complete.\n\n<b>Note: Please ensure no other indexing job is in progress in the table above.</b>'}, // eslint-disable-line formatjs/no-multiple-whitespaces
    rebuildChannelsIndexButtonText: {id: 'admin.elasticsearch.rebuildChannelsIndex.title', defaultMessage: 'Rebuild Channels Index'},
    purgeIndexesHelpText: {id: 'admin.elasticsearch.purgeIndexesHelpText', defaultMessage: 'Purging will entirely remove the indexes on the search server. Search results may be incomplete until a bulk index of the existing database is rebuilt.'},
    purgeIndexesButton: {id: 'admin.elasticsearch.purgeIndexesButton', defaultMessage: 'Purge Indexes'},
    label: {id: 'admin.elasticsearch.purgeIndexesButton.label', defaultMessage: 'Purge Indexes:'},
    enableSearchingTitle: {id: 'admin.elasticsearch.enableSearchingTitle', defaultMessage: 'Enable for search queries:'},
    enableSearchingDescription: {id: 'admin.elasticsearch.enableSearchingDescription', defaultMessage: 'Requires a successful connection to the search server. When true, the search server will be used for all search queries using the latest index. Search results may be incomplete until a bulk index of the existing post database is finished. When false, database search is used.'},
});

const backendOptions = [
    {value: 'elasticsearch', text: 'Elasticsearch'},
    {value: 'opensearch', text: 'OpenSearch'},
];

export const searchableStrings: Array<string | MessageDescriptor | [MessageDescriptor, {[key: string]: any}]> = [
    [messages.connectionUrlDescription, {link: (msg: string) => msg}],
    [messages.enableIndexingDescription, {link: (msg: string) => msg}],
    [messages.disableDatabaseSearchDescription, {link: (msg: string) => msg}],
    ...backendOptions.map(({text}) => text),
    messages.title,
    messages.databaseSearchTitle,
    messages.databaseSearchDescription,
    messages.activeSearchBackendTitle,
    messages.activeSearchBackendDescription,
    messages.disableDatabaseSearchTitle,
    messages.externalSearchTitle,
    messages.externalSearchDescription,
    messages.backendTitle,
    messages.backendDescription,
    messages.enableIndexingTitle,
    messages.connectionUrlTitle,
    messages.skipTLSVerificationTitle,
    messages.skipTLSVerificationDescription,
    messages.usernameTitle,
    messages.usernameDescription,
    messages.passwordTitle,
    messages.passwordDescription,
    messages.sniffTitle,
    messages.sniffDescription,
    messages.sniffWarning,
    messages.testHelpText,
    messages.elasticsearch_test_button,
    messages.bulkIndexingTitle,
    messages.help,
    messages.purgeIndexesHelpText,
    messages.purgeIndexesButton,
    messages.label,
    messages.enableSearchingTitle,
    messages.enableSearchingDescription,
];

export default class ElasticsearchSettings extends OLDAdminSettings<Props, State> {
    constructor(props: Props) {
        super(props);

        this.state = {
            ...this.state,
            searchBackend: '',
        };
    }

    componentDidMount() {
        ping()().then((res) => {
            this.setState({searchBackend: res.ActiveSearchBackend});
        });
    }

    isLicensedForExternalSearch = () => this.props.license?.Elasticsearch === 'true';

    isCloud = () => Boolean(this.props.license && isCloudLicense(this.props.license));

    getConfigFromState = (config: AdminConfig) => {
        if (!this.isCloud()) {
            config.SqlSettings.DisableDatabaseSearch = this.state.disableDatabaseSearch;
        }

        config.ElasticsearchSettings.ConnectionURL = this.state.connectionUrl;
        config.ElasticsearchSettings.Backend = this.state.backend;
        config.ElasticsearchSettings.SkipTLSVerification = this.state.skipTLSVerification;
        config.ElasticsearchSettings.CA = this.state.ca;
        config.ElasticsearchSettings.ClientCert = this.state.clientCert;
        config.ElasticsearchSettings.ClientKey = this.state.clientKey;
        config.ElasticsearchSettings.Username = this.state.username;
        config.ElasticsearchSettings.Password = this.state.password;
        config.ElasticsearchSettings.Sniff = this.state.sniff;
        config.ElasticsearchSettings.EnableIndexing = this.state.enableIndexing;
        config.ElasticsearchSettings.EnableSearching = this.state.enableSearching;
        config.ElasticsearchSettings.EnableAutocomplete = this.state.enableAutocomplete;
        config.ElasticsearchSettings.IgnoredPurgeIndexes = this.state.ignoredPurgeIndexes;
        config.ElasticsearchSettings.EnableSearchPublicChannelsWithoutMembership = this.state.enableSearchPublicChannelsWithoutMembership;
        config.ElasticsearchSettings.EnableFileIndexing = this.state.enableFileIndexing;

        return config;
    };

    getStateFromConfig(config: AdminConfig) {
        return {
            connectionUrl: config.ElasticsearchSettings.ConnectionURL,
            backend: config.ElasticsearchSettings.Backend,
            skipTLSVerification: config.ElasticsearchSettings.SkipTLSVerification,
            ca: config.ElasticsearchSettings.CA,
            clientCert: config.ElasticsearchSettings.ClientCert,
            clientKey: config.ElasticsearchSettings.ClientKey,
            username: config.ElasticsearchSettings.Username,
            password: config.ElasticsearchSettings.Password,
            sniff: config.ElasticsearchSettings.Sniff,
            enableIndexing: config.ElasticsearchSettings.EnableIndexing,
            enableSearching: config.ElasticsearchSettings.EnableSearching,
            enableAutocomplete: config.ElasticsearchSettings.EnableAutocomplete,
            enableSearchPublicChannelsWithoutMembership: config.ElasticsearchSettings.EnableSearchPublicChannelsWithoutMembership,
            enableFileIndexing: config.ElasticsearchSettings.EnableFileIndexing,
            configTested: true,
            canSave: true,
            canPurgeAndIndex: config.ElasticsearchSettings.EnableIndexing,
            ignoredPurgeIndexes: config.ElasticsearchSettings.IgnoredPurgeIndexes,
            disableDatabaseSearch: config.SqlSettings.DisableDatabaseSearch,
        };
    }

    handleSettingChanged = (id: string, value: boolean | string) => {
        if (id === 'enableIndexing') {
            if (value === false) {
                this.setState({
                    enableSearching: false,
                    enableAutocomplete: false,
                    enableSearchPublicChannelsWithoutMembership: false,
                });
            } else {
                this.setState({
                    canSave: false,
                    configTested: false,
                });
            }
        }

        if (id === 'connectionUrl' || id === 'skipTLSVerification' || id === 'username' || id === 'password' || id === 'sniff' || id === 'ca' || id === 'clientCert' || id === 'clientKey') {
            this.setState({
                configTested: false,
                canSave: false,
            });
        }

        if (id !== 'enableSearching' && id !== 'enableAutocomplete' && id !== 'enableSearchPublicChannelsWithoutMembership' && id !== 'disableDatabaseSearch') {
            this.setState({
                canPurgeAndIndex: false,
            });
        }

        this.handleChange(id, value);
    };

    handleSaved = () => {
        this.setState({
            canPurgeAndIndex: this.state.enableIndexing,
        });
    };

    canSave = () => {
        return this.state.canSave;
    };

    doTestConfig = (success: () => void, error: (error: {message: string; detailed_error?: string}) => void): void => {
        const config = JSON.parse(JSON.stringify(this.props.config));
        this.getConfigFromState(config);

        elasticsearchTest(
            config,
            () => {
                this.setState({
                    configTested: true,
                    canSave: true,
                });
                success();
            },
            (err: {message: string; detailed_error?: string}) => {
                this.setState({
                    configTested: false,
                    canSave: false,
                });
                error(err);
            },
        );
    };

    getExtraInfo(job: Job) {
        let jobSubType = null;
        if (job.data?.sub_type === 'channels_index_rebuild') {
            jobSubType = (
                <span>
                    {'. '}
                    <FormattedMessage
                        id='admin.elasticsearch.channelIndexRebuildJobTitle'
                        defaultMessage='Channels index rebuild job.'
                    />
                </span>
            );
        }

        let jobProgress = null;
        if (job.status === JobStatuses.IN_PROGRESS) {
            jobProgress = (
                <FormattedMessage
                    id='admin.elasticsearch.percentComplete'
                    defaultMessage='{percent}% Complete'
                    values={{percent: Number(job.progress)}}
                />
            );
        }

        return (<span>{jobProgress}{jobSubType}</span>);
    }

    renderTitle() {
        return (
            <FormattedMessage {...messages.title}/>
        );
    }

    renderSettings = () => {
        return (
            <div className='admin-console__wrapper'>
                <div className='admin-console__content'>
                    <div className='admin-console__schema-sections'>
                        <AdminSectionPanel
                            title={messages.databaseSearchTitle}
                            description={messages.databaseSearchDescription}
                            data-testid='databaseSearchSection'
                        >
                            {this.renderDatabaseSearchSettings()}
                        </AdminSectionPanel>
                        {this.isLicensedForExternalSearch() ? (
                            <AdminSectionPanel
                                title={messages.externalSearchTitle}
                                description={messages.externalSearchDescription}
                                data-testid='externalSearchSection'
                            >
                                {this.renderExternalSearchSettings()}
                            </AdminSectionPanel>
                        ) : (
                            <InlineSectionFeatureDiscovery
                                featureName='elasticsearch'
                                title={messages.featureDiscoveryTitle}
                                description={messages.featureDiscoveryDescription}
                                learnMoreURL={DocLinks.ELASTICSEARCH}
                                requiredSku={LicenseSkus.Enterprise}
                            />
                        )}
                    </div>
                </div>
            </div>
        );
    };

    renderDatabaseSearchSettings = () => {
        return (
            <>
                <div className='form-group'>
                    <label
                        className='control-label col-sm-4'
                        htmlFor='activeSearchBackend'
                    >
                        <FormattedMessage {...messages.activeSearchBackendTitle}/>
                    </label>
                    <div className='col-sm-8'>
                        <input
                            id='activeSearchBackend'
                            type='text'
                            className='form-control'
                            value={this.state.searchBackend}
                            disabled={true}
                        />
                        <div className='help-text'>
                            <FormattedMessage {...messages.activeSearchBackendDescription}/>
                        </div>
                    </div>
                </div>
                {!this.isCloud() && (
                    <BooleanSetting
                        id='disableDatabaseSearch'
                        label={<FormattedMessage {...messages.disableDatabaseSearchTitle}/>}
                        helpText={
                            <FormattedMessage
                                {...messages.disableDatabaseSearchDescription}
                                values={{
                                    link: (msg) => (
                                        <ExternalLink
                                            location='elasticsearch_settings'
                                            href={DocLinks.ELASTICSEARCH}
                                        >
                                            {msg}
                                        </ExternalLink>
                                    ),
                                }}
                            />
                        }
                        value={this.state.disableDatabaseSearch}
                        onChange={this.handleSettingChanged}
                        setByEnv={this.isSetByEnv('SqlSettings.DisableDatabaseSearch')}
                        disabled={this.props.isDisabled}
                    />
                )}
            </>
        );
    };

    renderExternalSearchSettings = () => {
        // The backend can be chosen before indexing is enabled: the connection test runs with the backend the server started with.
        const backendDisabled = this.props.isDisabled || !this.props.isCurrentUserSystemAdmin;
        const connectionDisabled = backendDisabled || !this.state.enableIndexing;

        return (
            <>
                <BooleanSetting
                    id='enableIndexing'
                    label={
                        <FormattedMessage {...messages.enableIndexingTitle}/>
                    }
                    helpText={
                        <FormattedMessage
                            {...messages.enableIndexingDescription}
                            values={{
                                link: (chunks) => (
                                    <ExternalLink
                                        location='elasticsearch_settings'
                                        href={DocLinks.ELASTICSEARCH}
                                    >
                                        {chunks}
                                    </ExternalLink>
                                ),
                            }}
                        />
                    }
                    value={this.state.enableIndexing}
                    onChange={this.handleSettingChanged}
                    setByEnv={this.isSetByEnv('ElasticsearchSettings.EnableIndexing')}
                    disabled={this.props.isDisabled}
                />
                <DropdownSetting
                    id='backend'
                    values={backendOptions}
                    label={<FormattedMessage {...messages.backendTitle}/>}
                    helpText={<FormattedMessage {...messages.backendDescription}/>}
                    value={this.state.backend}
                    disabled={backendDisabled}
                    onChange={this.handleSettingChanged}
                    setByEnv={this.isSetByEnv('ElasticsearchSettings.Backend')}
                />
                <TextSetting
                    id='connectionUrl'
                    label={
                        <FormattedMessage {...messages.connectionUrlTitle}/>
                    }
                    placeholder={defineMessage({id: 'admin.elasticsearch.connectionUrlExample', defaultMessage: 'E.g.: "https://elasticsearch.example.org:9200"'})}
                    helpText={
                        <FormattedMessage
                            {...messages.connectionUrlDescription}
                            values={{
                                link: (chunks) => (
                                    <ExternalLink
                                        location='elasticsearch_settings'
                                        href={DocLinks.ELASTICSEARCH}
                                    >
                                        {chunks}
                                    </ExternalLink>
                                ),
                            }}
                        />
                    }
                    value={this.state.connectionUrl}
                    disabled={connectionDisabled}
                    onChange={this.handleSettingChanged}
                    setByEnv={this.isSetByEnv('ElasticsearchSettings.ConnectionURL')}
                />
                <TextSetting
                    id='ca'
                    label={
                        <FormattedMessage
                            id='admin.elasticsearch.caTitle'
                            defaultMessage='CA path:'
                        />
                    }
                    placeholder={defineMessage({id: 'admin.elasticsearch.caExample', defaultMessage: 'E.g.: "./elasticsearch/ca.pem"'})}
                    helpText={
                        <FormattedMessage
                            id='admin.elasticsearch.caDescription'
                            defaultMessage='(Optional) Custom Certificate Authority certificates for the search server. Leave this empty to use the default CAs from the operating system.'
                        />
                    }
                    value={this.state.ca}
                    disabled={connectionDisabled}
                    onChange={this.handleSettingChanged}
                    setByEnv={this.isSetByEnv('ElasticsearchSettings.CA')}
                />
                <TextSetting
                    id='clientCert'
                    label={
                        <FormattedMessage
                            id='admin.elasticsearch.clientCertTitle'
                            defaultMessage='Client Certificate path:'
                        />
                    }
                    placeholder={defineMessage({id: 'admin.elasticsearch.clientCertExample', defaultMessage: 'E.g.: "./elasticsearch/client-cert.pem"'})}
                    helpText={
                        <FormattedMessage
                            id='admin.elasticsearch.clientCertDescription'
                            defaultMessage='(Optional) The client certificate for the connection to the search server in the PEM format.'
                        />
                    }
                    value={this.state.clientCert}
                    disabled={connectionDisabled}
                    onChange={this.handleSettingChanged}
                    setByEnv={this.isSetByEnv('ElasticsearchSettings.ClientCert')}
                />
                <TextSetting
                    id='clientKey'
                    label={
                        <FormattedMessage
                            id='admin.elasticsearch.clientKeyTitle'
                            defaultMessage='Client Certificate Key path:'
                        />
                    }
                    placeholder={defineMessage({id: 'admin.elasticsearch.clientKeyExample', defaultMessage: 'E.g.: "./elasticsearch/client-key.pem"'})}
                    helpText={
                        <FormattedMessage
                            id='admin.elasticsearch.clientKeyDescription'
                            defaultMessage='(Optional) The key for the client certificate in the PEM format.'
                        />
                    }
                    value={this.state.clientKey}
                    disabled={connectionDisabled}
                    onChange={this.handleSettingChanged}
                    setByEnv={this.isSetByEnv('ElasticsearchSettings.ClientKey')}
                />
                <BooleanSetting
                    id='skipTLSVerification'
                    label={<FormattedMessage {...messages.skipTLSVerificationTitle}/>}
                    helpText={<FormattedMessage {...messages.skipTLSVerificationDescription}/>}
                    value={this.state.skipTLSVerification}
                    disabled={connectionDisabled}
                    onChange={this.handleSettingChanged}
                    setByEnv={this.isSetByEnv('ElasticsearchSettings.SkipTLSVerification')}
                />
                <TextSetting
                    id='username'
                    label={<FormattedMessage {...messages.usernameTitle}/>}
                    placeholder={defineMessage({id: 'admin.elasticsearch.usernameExample', defaultMessage: 'E.g.: "elastic"'})}
                    helpText={<FormattedMessage {...messages.usernameDescription}/>}
                    value={this.state.username}
                    disabled={connectionDisabled}
                    onChange={this.handleSettingChanged}
                    setByEnv={this.isSetByEnv('ElasticsearchSettings.Username')}
                />
                <TextSetting
                    id='password'
                    label={<FormattedMessage {...messages.passwordTitle}/>}
                    placeholder={defineMessage({id: 'admin.elasticsearch.password', defaultMessage: 'E.g.: "yourpassword"'})}
                    helpText={<FormattedMessage {...messages.passwordDescription}/>}
                    value={this.state.password}
                    disabled={connectionDisabled}
                    onChange={this.handleSettingChanged}
                    setByEnv={this.isSetByEnv('ElasticsearchSettings.Password')}
                />
                <BooleanSetting
                    id='sniff'
                    label={<FormattedMessage {...messages.sniffTitle}/>}
                    helpText={
                        <>
                            <FormattedMessage {...messages.sniffDescription}/>
                            {this.state.sniff && (
                                <SectionNotice
                                    type='warning'
                                    title={<FormattedMessage {...messages.sniffWarning}/>}
                                />
                            )}
                        </>
                    }
                    value={this.state.sniff}
                    disabled={connectionDisabled}
                    onChange={this.handleSettingChanged}
                    setByEnv={this.isSetByEnv('ElasticsearchSettings.Sniff')}
                />
                <RequestButton
                    id='testConfig'
                    requestAction={this.doTestConfig}
                    includeDetailedError={true}
                    helpText={<FormattedMessage {...messages.testHelpText}/>}
                    buttonText={<FormattedMessage {...messages.elasticsearch_test_button}/>}
                    successMessage={defineMessage({
                        id: 'admin.elasticsearch.testConfigSuccess',
                        defaultMessage: 'Test successful. Configuration saved.',
                    })}
                    disabled={!this.state.enableIndexing}
                />
                <SettingSet
                    label={<FormattedMessage {...messages.bulkIndexingTitle}/>}
                >
                    <div className='job-table-setting'>
                        <JobsTable
                            jobType={JobTypes.ELASTICSEARCH_POST_INDEXING as JobType}
                            disabled={!this.state.canPurgeAndIndex || this.props.isDisabled!}
                            createJobButtonText={
                                <FormattedMessage
                                    id='admin.elasticsearch.createJob.title'
                                    defaultMessage='Index Now'
                                />
                            }
                            createJobHelpText={<FormattedMessage {...messages.help}/>}
                            getExtraInfoText={this.getExtraInfo}
                        />
                    </div>
                </SettingSet>
                <RequestButton
                    id='rebuildChannelsIndexButton'
                    requestAction={rebuildChannelsIndex}
                    helpText={
                        <FormattedMessage
                            {...messages.rebuildChannelIndexHelpText}
                            values={{
                                b: (chunks: React.ReactNode) => (<b>{chunks}</b>),
                            }}
                        />
                    }
                    buttonText={<FormattedMessage {...messages.rebuildChannelsIndexButtonText}/>}
                    successMessage={defineMessage({
                        id: 'admin.elasticsearch.rebuildIndexSuccessfully.success',
                        defaultMessage: 'Channels index rebuild job triggered successfully.',
                    })}
                    errorMessage={defineMessage({
                        id: 'admin.elasticsearch.rebuildIndexSuccessfully.error',
                        // eslint-disable-next-line formatjs/enforce-placeholders -- error provided by RequestButton
                        defaultMessage: 'Failed to trigger channels index rebuild job: {error}',
                    })}
                    disabled={!this.state.canPurgeAndIndex || this.props.isDisabled!}
                    label={<FormattedMessage {...messages.rebuildChannelsIndexButtonText}/>}
                />
                <RequestButton
                    id='purgeIndexesSection'
                    requestAction={elasticsearchPurgeIndexes}
                    helpText={<FormattedMessage {...messages.purgeIndexesHelpText}/>}
                    buttonText={<FormattedMessage {...messages.purgeIndexesButton}/>}
                    successMessage={defineMessage({
                        id: 'admin.elasticsearch.purgeIndexesButton.success',
                        defaultMessage: 'Indexes purged successfully.',
                    })}
                    errorMessage={defineMessage({
                        id: 'admin.elasticsearch.purgeIndexesButton.error',
                        // eslint-disable-next-line formatjs/enforce-placeholders -- error provided by RequestButton
                        defaultMessage: 'Failed to purge indexes: {error}',
                    })}
                    disabled={this.props.isDisabled || !this.state.canPurgeAndIndex}
                    label={<FormattedMessage {...messages.label}/>}
                />
                <TextSetting
                    id='ignoredPurgeIndexes'
                    label={
                        <FormattedMessage
                            id='admin.elasticsearch.ignoredPurgeIndexes'
                            defaultMessage='Indexes to skip while purging:'
                        />
                    }
                    placeholder={defineMessage({id: 'admin.elasticsearch.ignoredPurgeIndexesDescription.example', defaultMessage: 'E.g.: .opendistro*,.security*'})}
                    helpText={
                        <FormattedMessage
                            id='admin.elasticsearch.ignoredPurgeIndexesDescription'
                            defaultMessage='When filled in, these indexes will be ignored during the purge, separated by commas.'
                        />
                    }
                    value={this.state.ignoredPurgeIndexes}
                    disabled={this.props.isDisabled || !this.state.enableIndexing}
                    onChange={this.handleSettingChanged}
                    setByEnv={this.isSetByEnv('ElasticsearchSettings.IgnoredPurgeIndexes')}
                />
                <BooleanSetting
                    id='enableSearching'
                    label={<FormattedMessage {...messages.enableSearchingTitle}/>}
                    helpText={<FormattedMessage {...messages.enableSearchingDescription}/>}
                    value={this.state.enableSearching}
                    disabled={this.props.isDisabled || !this.state.enableIndexing || !this.state.configTested}
                    onChange={this.handleSettingChanged}
                    setByEnv={this.isSetByEnv('ElasticsearchSettings.EnableSearching')}
                />
                <BooleanSetting
                    id='enableAutocomplete'
                    label={
                        <FormattedMessage
                            id='admin.elasticsearch.enableAutocompleteTitle'
                            defaultMessage='Enable for autocomplete queries:'
                        />
                    }
                    helpText={
                        <FormattedMessage
                            id='admin.elasticsearch.enableAutocompleteDescription'
                            defaultMessage='Requires a successful connection to the search server. When true, the search server will be used for all autocompletion queries on users and channels using the latest index. Autocompletion results may be incomplete until a bulk index of the existing users and channels database is finished. When false, database autocomplete is used.'
                        />
                    }
                    value={this.state.enableAutocomplete}
                    disabled={this.props.isDisabled || !this.state.enableIndexing || !this.state.configTested}
                    onChange={this.handleSettingChanged}
                    setByEnv={this.isSetByEnv('ElasticsearchSettings.EnableAutocomplete')}
                />
                <BooleanSetting
                    id='enableSearchPublicChannelsWithoutMembership'
                    label={
                        <FormattedMessage
                            id='admin.elasticsearch.enableSearchPublicChannelsWithoutMembershipTitle'
                            defaultMessage='Allow searching public channels without membership:'
                        />
                    }
                    helpText={
                        <FormattedMessage
                            id='admin.elasticsearch.enableSearchPublicChannelsWithoutMembershipDescription'
                            defaultMessage='When enabled, users can find messages in public channels they have not joined. When enabled for the first time, existing posts will be updated in the background. This process is throttled to avoid impacting search performance. This setting has no effect when Compliance Mode is enabled.'
                        />
                    }
                    value={this.state.enableSearchPublicChannelsWithoutMembership}
                    disabled={this.props.isDisabled || !this.state.enableIndexing || !this.state.configTested}
                    onChange={this.handleSettingChanged}
                    setByEnv={this.isSetByEnv('ElasticsearchSettings.EnableSearchPublicChannelsWithoutMembership')}
                />
                <BooleanSetting
                    id='enableFileIndexing'
                    label={
                        <FormattedMessage
                            id='admin.elasticsearch.enableFileIndexingTitle'
                            defaultMessage='Enable file indexing:'
                        />
                    }
                    helpText={
                        <FormattedMessage
                            id='admin.elasticsearch.enableFileIndexingDescription'
                            defaultMessage='When false, new or updated file attachments are not indexed. File search continues to return previously indexed files, but files uploaded while this setting is false are not searchable until a bulk index is run after re-enabling it.'
                        />
                    }
                    value={this.state.enableFileIndexing}
                    disabled={this.props.isDisabled || !this.state.enableIndexing || !this.state.configTested}
                    onChange={this.handleSettingChanged}
                    setByEnv={this.isSetByEnv('ElasticsearchSettings.EnableFileIndexing')}
                />
            </>
        );
    };
}
