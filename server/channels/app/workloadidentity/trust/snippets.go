// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package trust

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
)

// CallerSnippet returns a shell snippet that fetches the workload's own token and exchanges it at the server.
func CallerSnippet(tpl model.WorkloadIssuerTemplate, siteURL, identityID, audience string) string {
	base := strings.TrimRight(siteURL, "/")
	exchange := fmt.Sprintf(`curl -sS -X POST "%s/api/v4/workload_identities/token" \
  -d grant_type=urn:ietf:params:oauth:grant-type:token-exchange \
  -d subject_token="$SUBJECT_TOKEN" \
  -d subject_token_type=urn:ietf:params:oauth:token-type:jwt \
  -d client_id=%s`, base, identityID)

	var fetch string
	switch tpl {
	case model.WorkloadIssuerTemplateGitHubActions:
		fetch = fmt.Sprintf(`SUBJECT_TOKEN=$(curl -sSL -H "Authorization: bearer $ACTIONS_ID_TOKEN_REQUEST_TOKEN" "$ACTIONS_ID_TOKEN_REQUEST_URL&audience=%s" | jq -r .value)`, url.QueryEscape(audience))
	case model.WorkloadIssuerTemplateGitLabCI:
		fetch = `SUBJECT_TOKEN="$CI_JOB_JWT_V2"`
	case model.WorkloadIssuerTemplateEntraID:
		fetch = `SUBJECT_TOKEN=$(cat "$AZURE_FEDERATED_TOKEN_FILE")`
	case model.WorkloadIssuerTemplateKubernetes:
		fetch = `SUBJECT_TOKEN=$(cat /var/run/secrets/tokens/workload-token)`
	default:
		fetch = `SUBJECT_TOKEN="${SUBJECT_TOKEN:?set SUBJECT_TOKEN to the workload's OIDC token}"`
	}
	return fetch + "\n" + exchange + "\n"
}
