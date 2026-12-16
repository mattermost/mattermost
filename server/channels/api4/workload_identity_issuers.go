// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/gorilla/mux"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/trust"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

type workloadIssuerView struct {
	*model.WorkloadIssuer
	UsedBy int `json:"used_by"`
}

func workloadIssuerViews(c *Context, issuers []*model.WorkloadIssuer) ([]workloadIssuerView, error) {
	ws := c.App.Srv().Store().WorkloadIdentity()
	out := make([]workloadIssuerView, 0, len(issuers))
	for _, iss := range issuers {
		methods, err := ws.ListMethodsByIssuer(c.AppContext, iss.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, workloadIssuerView{WorkloadIssuer: iss, UsedBy: len(methods)})
	}
	return out, nil
}

func validateWorkloadIssuer(i *model.WorkloadIssuer) error {
	if strings.TrimSpace(i.Name) == "" {
		return fmt.Errorf("name is required")
	}
	u, err := url.Parse(i.IssuerURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return fmt.Errorf("issuer URL must be an http or https URL")
	}
	switch i.KeySourceType {
	case model.WorkloadKeySourceJWKSURL:
		if strings.TrimSpace(i.JWKSURL) == "" {
			return fmt.Errorf("JWKS URL is required for this key source")
		}
	case model.WorkloadKeySourceUploaded:
		if strings.TrimSpace(i.UploadedJWKS) == "" || !json.Valid([]byte(i.UploadedJWKS)) {
			return fmt.Errorf("uploaded JWKS must be valid JSON")
		}
	case model.WorkloadKeySourceDiscovery:
	default:
		return fmt.Errorf("unsupported key source type")
	}
	if len(i.AllowedAlgs) == 0 {
		return fmt.Errorf("at least one signing algorithm is required")
	}
	if err := trust.ValidateClaimConditions(i.Constraints); err != nil {
		return err
	}
	return nil
}

func listWorkloadIssuers(c *Context, w http.ResponseWriter, _ *http.Request) {
	if !wiHasAnyIntegrationsPerm(c) {
		c.SetPermissionError(model.PermissionManageWorkloadIdentities)
		return
	}
	issuers, err := c.App.Srv().Store().WorkloadIdentity().ListIssuers(c.AppContext)
	if err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	views, err := workloadIssuerViews(c, issuers)
	if err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeWIJSON(w, http.StatusOK, views)
}

func createWorkloadIssuer(c *Context, w http.ResponseWriter, r *http.Request) {
	if !wiRequireAdmin(c) {
		return
	}
	var issuer model.WorkloadIssuer
	if !decodeWIJSON(w, r, &issuer) {
		return
	}
	if issuer.Template == "" {
		issuer.Template = model.WorkloadIssuerTemplateGenericOIDC
	}
	if issuer.KeySourceType == "" {
		issuer.KeySourceType = model.WorkloadKeySourceDiscovery
	}
	if len(issuer.AllowedAlgs) == 0 {
		issuer.AllowedAlgs = []string{"RS256", "ES256", "PS256"}
	}
	issuer.Enabled = true
	if err := validateWorkloadIssuer(&issuer); err != nil {
		writeWIErr(w, http.StatusBadRequest, err.Error())
		return
	}
	now := model.GetMillis()
	issuer.ID = model.NewId()
	issuer.CreatedBy = c.AppContext.Session().UserId
	issuer.CreatedAt = now
	issuer.UpdatedAt = now
	if err := c.App.Srv().Store().WorkloadIdentity().CreateIssuer(c.AppContext, &issuer); err != nil {
		var conflict *store.ErrConflict
		if errors.As(err, &conflict) {
			writeWIErr(w, http.StatusConflict, "A trusted issuer with this URL already exists.")
			return
		}
		writeWIErr(w, http.StatusInternalServerError, "Failed to save trusted issuer.")
		return
	}
	c.App.WorkloadIdentityAudit(c.AppContext, model.AuditEventWorkloadIssuerCreate, c.AppContext.Session().UserId, map[string]any{
		"issuer_id": issuer.ID,
	})
	writeWIJSON(w, http.StatusCreated, &issuer)
}

func getWorkloadIssuer(c *Context, w http.ResponseWriter, r *http.Request) {
	if !wiHasAnyIntegrationsPerm(c) {
		c.SetPermissionError(model.PermissionManageWorkloadIdentities)
		return
	}
	issuer, err := c.App.Srv().Store().WorkloadIdentity().GetIssuer(c.AppContext, mux.Vars(r)["issuer_id"])
	if err != nil {
		writeWIStoreErr(w, err, "issuer not found")
		return
	}
	views, err := workloadIssuerViews(c, []*model.WorkloadIssuer{issuer})
	if err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeWIJSON(w, http.StatusOK, views[0])
}

func updateWorkloadIssuer(c *Context, w http.ResponseWriter, r *http.Request) {
	if !wiRequireAdmin(c) {
		return
	}
	ws := c.App.Srv().Store().WorkloadIdentity()
	existing, err := ws.GetIssuer(c.AppContext, mux.Vars(r)["issuer_id"])
	if err != nil {
		writeWIStoreErr(w, err, "issuer not found")
		return
	}
	var in model.WorkloadIssuer
	if !decodeWIJSON(w, r, &in) {
		return
	}
	existing.Name = in.Name
	existing.IssuerURL = in.IssuerURL
	existing.KeySourceType = in.KeySourceType
	existing.JWKSURL = in.JWKSURL
	existing.UploadedJWKS = in.UploadedJWKS
	existing.AllowedAlgs = in.AllowedAlgs
	existing.DefaultAudience = in.DefaultAudience
	existing.Constraints = in.Constraints
	existing.Enabled = in.Enabled
	if err := validateWorkloadIssuer(existing); err != nil {
		writeWIErr(w, http.StatusBadRequest, err.Error())
		return
	}
	existing.UpdatedAt = model.GetMillis()
	if err := ws.UpdateIssuer(c.AppContext, existing); err != nil {
		writeWIStoreErr(w, err, "issuer not found")
		return
	}
	c.App.WorkloadIdentityAudit(c.AppContext, model.AuditEventWorkloadIssuerUpdate, c.AppContext.Session().UserId, map[string]any{
		"issuer_id": existing.ID,
	})
	writeWIJSON(w, http.StatusOK, existing)
}

func testWorkloadIssuerConfig(c *Context, w http.ResponseWriter, r *http.Request) {
	if !wiRequireAdmin(c) {
		return
	}
	var issuer model.WorkloadIssuer
	if !decodeWIJSON(w, r, &issuer) {
		return
	}
	if issuer.KeySourceType == "" {
		issuer.KeySourceType = model.WorkloadKeySourceDiscovery
	}
	if len(issuer.AllowedAlgs) == 0 {
		issuer.AllowedAlgs = []string{"RS256", "ES256", "PS256"}
	}
	if strings.TrimSpace(issuer.Name) == "" {
		issuer.Name = "Draft issuer"
	}
	if err := validateWorkloadIssuer(&issuer); err != nil {
		writeWIJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	keyCount, testErr := c.App.WorkloadIdentityKeySource().TestConnection(r.Context(), &issuer)
	if testErr != nil {
		writeWIJSON(w, http.StatusOK, map[string]any{"ok": false, "error": testErr.Error()})
		return
	}
	writeWIJSON(w, http.StatusOK, map[string]any{"ok": true, "key_count": keyCount})
}

func testWorkloadIssuer(c *Context, w http.ResponseWriter, r *http.Request) {
	if !wiRequireAdmin(c) {
		return
	}
	ws := c.App.Srv().Store().WorkloadIdentity()
	issuer, err := ws.GetIssuer(c.AppContext, mux.Vars(r)["issuer_id"])
	if err != nil {
		writeWIStoreErr(w, err, "issuer not found")
		return
	}
	keyCount, testErr := c.App.WorkloadIdentityKeySource().TestConnection(r.Context(), issuer)
	issuer.LastTestedAt = model.GetMillis()
	if testErr != nil {
		issuer.LastTestError = testErr.Error()
		_ = ws.UpdateIssuer(c.AppContext, issuer)
		writeWIJSON(w, http.StatusOK, map[string]any{"ok": false, "error": testErr.Error()})
		return
	}
	issuer.LastTestError = ""
	_ = ws.UpdateIssuer(c.AppContext, issuer)
	writeWIJSON(w, http.StatusOK, map[string]any{"ok": true, "key_count": keyCount})
}

func deleteWorkloadIssuer(c *Context, w http.ResponseWriter, r *http.Request) {
	if !wiRequireAdmin(c) {
		return
	}
	id := mux.Vars(r)["issuer_id"]
	ws := c.App.Srv().Store().WorkloadIdentity()
	methods, err := ws.ListMethodsByIssuer(c.AppContext, id)
	if err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if len(methods) > 0 {
		writeWIErr(w, http.StatusConflict, fmt.Sprintf("issuer is used by %d methods; remove them first", len(methods)))
		return
	}
	if err := ws.DeleteIssuer(c.AppContext, id); err != nil {
		writeWIStoreErr(w, err, "issuer not found")
		return
	}
	c.App.WorkloadIdentityAudit(c.AppContext, model.AuditEventWorkloadIssuerDelete, c.AppContext.Session().UserId, map[string]any{
		"issuer_id": id,
	})
	w.WriteHeader(http.StatusNoContent)
}
