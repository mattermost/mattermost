// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package trust

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestBuildGitHubActionsTemplate(t *testing.T) {
	built, err := Build(model.WorkloadIssuerTemplateGitHubActions, "iss1", map[string]string{
		"org": "mattermost", "repo": "deploy", "ref_kind": "environment", "ref_value": "production",
	}, "https://mm.example.com")
	require.NoError(t, err)
	assert.Equal(t, "repo:mattermost/deploy:environment:production", built.Config.SubjectValue)
	assert.Equal(t, []string{"repository_id", "repository_owner_id"}, built.Config.PinClaims)
	assert.Equal(t, "iss1", built.Config.IssuerID)
	assert.NotEmpty(t, built.Rules)
}

func TestBuildGitHubActionsRefKinds(t *testing.T) {
	branch, err := Build(model.WorkloadIssuerTemplateGitHubActions, "i", map[string]string{"org": "o", "repo": "r", "ref_kind": "branch", "ref_value": "main"}, "a")
	require.NoError(t, err)
	assert.Equal(t, "repo:o/r:ref:refs/heads/main", branch.Config.SubjectValue)

	tag, err := Build(model.WorkloadIssuerTemplateGitHubActions, "i", map[string]string{"org": "o", "repo": "r", "ref_kind": "tag", "ref_value": "v1"}, "a")
	require.NoError(t, err)
	assert.Equal(t, "repo:o/r:ref:refs/tags/v1", tag.Config.SubjectValue)

	_, err = Build(model.WorkloadIssuerTemplateGitHubActions, "i", map[string]string{"org": "o", "repo": "r", "ref_kind": "wildcard", "ref_value": "x"}, "a")
	assert.Error(t, err)
}

func TestBuildRejectsMissingRequiredFields(t *testing.T) {
	_, err := Build(model.WorkloadIssuerTemplateEntraID, "i", map[string]string{"tenant_id": "t"}, "a")
	assert.ErrorContains(t, err, "Application (client) ID is required")
}

func TestBuildEntraAddsTenantCondition(t *testing.T) {
	built, err := Build(model.WorkloadIssuerTemplateEntraID, "i", map[string]string{"tenant_id": "tenant-1", "app_id": "app-1"}, "a")
	require.NoError(t, err)
	require.Len(t, built.Config.ClaimConditions, 1)
	assert.Equal(t, "tid", built.Config.ClaimConditions[0].Claim)
	assert.Equal(t, []string{"tenant-1"}, built.Config.ClaimConditions[0].Values)
}

func TestBuildGitLabProtectedAddsCondition(t *testing.T) {
	built, err := Build(model.WorkloadIssuerTemplateGitLabCI, "i", map[string]string{"project_path": "g/p", "ref_kind": "branch", "ref_value": "main", "protected": "true"}, "a")
	require.NoError(t, err)
	assert.Equal(t, "project_path:g/p:ref_type:branch:ref:main", built.Config.SubjectValue)
	require.Len(t, built.Config.ClaimConditions, 1)
	assert.Equal(t, "ref_protected", built.Config.ClaimConditions[0].Claim)
}

func TestBuildKubernetesSubject(t *testing.T) {
	built, err := Build(model.WorkloadIssuerTemplateKubernetes, "i", map[string]string{"namespace": "ci", "service_account": "deployer"}, "a")
	require.NoError(t, err)
	assert.Equal(t, "system:serviceaccount:ci:deployer", built.Config.SubjectValue)
}

func TestBuildGenericPatternSubject(t *testing.T) {
	built, err := Build(model.WorkloadIssuerTemplateGenericOIDC, "i", map[string]string{"subject": "repo:*", "subject_match": "pattern"}, "a")
	require.NoError(t, err)
	assert.Equal(t, model.WorkloadSubjectMatchPattern, built.Config.SubjectMatch)
}

func TestCallerSnippetUsesCoreAPIRoute(t *testing.T) {
	s := CallerSnippet(model.WorkloadIssuerTemplateGitHubActions, "https://mm.example.com", "id123", "https://mm.example.com")
	assert.Contains(t, s, "ACTIONS_ID_TOKEN_REQUEST_URL")
	assert.Contains(t, s, "client_id=id123")
	assert.Contains(t, s, "https://mm.example.com/api/v4/workload_identities/token")
}
