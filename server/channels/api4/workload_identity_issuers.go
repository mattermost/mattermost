// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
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

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func validateWorkloadIssuer(i *model.WorkloadIssuer) error {
	if strings.TrimSpace(i.Name) == "" {
		return fmt.Errorf("name is required")
	}
	u, err := url.Parse(i.IssuerURL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && !(u.Scheme == "http" && isLoopbackHost(u.Hostname()))) {
		return fmt.Errorf("issuer URL must use https (http is only allowed for localhost)")
	}
	switch i.KeySourceType {
	case model.WorkloadKeySourceJWKSURL:
		if strings.TrimSpace(i.JWKSURL) == "" {
			return fmt.Errorf("JWKS URL is required for this key source")
		}
		ju, jErr := url.Parse(i.JWKSURL)
		if jErr != nil || ju.Host == "" || (ju.Scheme != "https" && !(ju.Scheme == "http" && isLoopbackHost(ju.Hostname()))) {
			return fmt.Errorf("JWKS URL must use https (http is only allowed for localhost)")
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
	for _, alg := range i.AllowedAlgs {
		switch alg {
		case "RS256", "RS384", "RS512", "PS256", "PS384", "PS512", "ES256", "ES384", "ES512", "EdDSA":
		default:
			return fmt.Errorf("unsupported signing algorithm %q", alg)
		}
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
	c.App.WorkloadIdentity().Audit(c.AppContext, model.AuditEventWorkloadIssuerCreate, c.AppContext.Session().UserId, map[string]any{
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
	var in struct {
		Name            *string                         `json:"name"`
		IssuerURL       *string                         `json:"issuer_url"`
		KeySourceType   *model.WorkloadKeySourceType    `json:"key_source_type"`
		JWKSURL         *string                         `json:"jwks_url"`
		UploadedJWKS    *string                         `json:"uploaded_jwks"`
		AllowedAlgs     *[]string                       `json:"allowed_algs"`
		DefaultAudience *string                         `json:"default_audience"`
		Constraints     *[]model.WorkloadClaimCondition `json:"constraints"`
		Enabled         *bool                           `json:"enabled"`
	}
	if !decodeWIJSON(w, r, &in) {
		return
	}
	if in.Name != nil {
		existing.Name = *in.Name
	}
	if in.IssuerURL != nil {
		existing.IssuerURL = *in.IssuerURL
	}
	if in.KeySourceType != nil {
		existing.KeySourceType = *in.KeySourceType
	}
	if in.JWKSURL != nil {
		existing.JWKSURL = *in.JWKSURL
	}
	if in.UploadedJWKS != nil {
		existing.UploadedJWKS = *in.UploadedJWKS
	}
	if in.AllowedAlgs != nil {
		existing.AllowedAlgs = *in.AllowedAlgs
	}
	if in.DefaultAudience != nil {
		existing.DefaultAudience = *in.DefaultAudience
	}
	if in.Constraints != nil {
		existing.Constraints = *in.Constraints
	}
	if in.Enabled != nil {
		existing.Enabled = *in.Enabled
	}
	if err := validateWorkloadIssuer(existing); err != nil {
		writeWIErr(w, http.StatusBadRequest, err.Error())
		return
	}
	existing.UpdatedAt = model.GetMillis()
	if err := ws.UpdateIssuer(c.AppContext, existing); err != nil {
		writeWIStoreErr(w, err, "issuer not found")
		return
	}
	c.App.WorkloadIdentity().InvalidateIssuerKeys(existing.ID)
	c.App.WorkloadIdentity().Audit(c.AppContext, model.AuditEventWorkloadIssuerUpdate, c.AppContext.Session().UserId, map[string]any{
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
	// Never trust a caller-supplied ID on a draft test; prevents cache poisoning/growth.
	issuer.ID = ""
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
	keyCount, testErr := c.App.WorkloadIdentity().TestIssuerConnection(r.Context(), &issuer)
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
	keyCount, testErr := c.App.WorkloadIdentity().TestIssuerConnection(r.Context(), issuer)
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
	c.App.WorkloadIdentity().Audit(c.AppContext, model.AuditEventWorkloadIssuerDelete, c.AppContext.Session().UserId, map[string]any{
		"issuer_id": id,
	})
	w.WriteHeader(http.StatusNoContent)
}
