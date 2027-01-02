// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/getsentry/sentry-go"
	sentryhttp "github.com/getsentry/sentry-go/http"
	"github.com/gorilla/mux"
	"github.com/pkg/errors"
	"github.com/rs/cors"
	"golang.org/x/crypto/acme/autocert"
	"golang.org/x/net/idna"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/pluginapi/cluster"
	"github.com/mattermost/mattermost/server/public/shared/httpservice"
	"github.com/mattermost/mattermost/server/public/shared/i18n"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/public/shared/timezones"
	"github.com/mattermost/mattermost/server/v8/channels/app/email"
	"github.com/mattermost/mattermost/server/v8/channels/app/platform"
	"github.com/mattermost/mattermost/server/v8/channels/app/properties"
	"github.com/mattermost/mattermost/server/v8/channels/app/teams"
	"github.com/mattermost/mattermost/server/v8/channels/app/users"
	"github.com/mattermost/mattermost/server/v8/channels/audit"
	"github.com/mattermost/mattermost/server/v8/channels/jobs"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/active_users"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/cleanup_desktop_tokens"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/cleanup_expired_access_tokens"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/delete_dms_preferences_migration"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/delete_empty_drafts_migration"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/delete_expired_posts"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/delete_orphan_drafts_migration"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/expirynotify"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/export_delete"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/export_passkey_coverage"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/export_process"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/export_users_to_csv"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/extract_content"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/health_check"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/import_delete"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/import_process"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/last_accessible_post"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/migrations"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/mobile_session_metadata"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/notify_admin"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/notify_expiring_access_tokens"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/plugins"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/post_persistent_notifications"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/product_notices"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/recap"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/refresh_materialized_views"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/resend_invitation_email"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/s3_path_migration"
	"github.com/mattermost/mattermost/server/v8/channels/jobs/scheduled_recap"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/utils"
	"github.com/mattermost/mattermost/server/v8/config"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
	"github.com/mattermost/mattermost/server/v8/platform/services/awsmeter"
	"github.com/mattermost/mattermost/server/v8/platform/services/cache"
	"github.com/mattermost/mattermost/server/v8/platform/services/remotecluster"
	"github.com/mattermost/mattermost/server/v8/platform/services/sharedchannel"
	"github.com/mattermost/mattermost/server/v8/platform/services/telemetry"
	"github.com/mattermost/mattermost/server/v8/platform/shared/filestore"
	"github.com/mattermost/mattermost/server/v8/platform/shared/mail"
	"github.com/mattermost/mattermost/server/v8/platform/shared/releases"
	"github.com/mattermost/mattermost/server/v8/platform/shared/templates"
)

const (
	scheduledPostJobInterval      = 5 * time.Minute
	debugScheduledPostJobInterval = 2 * time.Second
)

var SentryDSN = "https://eaf281226106b5bba68694d1316da21c@o94110.ingest.us.sentry.io/5212327"

type Server struct {
	// RootRouter is the starting point for all HTTP requests to the server.
	RootRouter *mux.Router

	// LocalRouter is the starting point for all the local UNIX socket
	// requests to the server
	LocalRouter *mux.Router

	// Router is the starting point for all web, api4 and ws requests to the server. It differs
	// from RootRouter only if the SiteURL contains a /subpath.
	Router *mux.Router

	Server          *http.Server
	ListenAddr      *net.TCPAddr
	ProbeListenAddr *net.TCPAddr
	RateLimiter     *RateLimiter

	localModeServer      *http.Server
	probeListenAddr      string
	probeServer          *http.Server
	probeDidFinishListen chan struct{}

	didFinishListen chan struct{}

	EmailService email.ServiceInterface

	httpService            httpservice.HTTPService
	PushNotificationsHub   PushNotificationsHub
	pushNotificationClient *http.Client // TODO: move this to it's own package
	outgoingWebhookClient  *http.Client

	runEssentialJobs bool
	Jobs             *jobs.JobServer

	timezones *timezones.Timezones

	htmlTemplates           *templates.Container
	seenPendingPostIdsCache cache.Cache
	openGraphDataCache      cache.Cache
	entityCardCache         cache.Cache
	entityPatternCache      cache.Cache
	clusterLeaderListenerId string
	loggerLicenseListenerId string

	pushNotificationServerLicenseListenerId       string
	pushNotificationServerClusterLeaderListenerId string

	platform         *platform.PlatformService
	platformOptions  []platform.Option
	telemetryService *telemetry.TelemetryService
	userService      *users.UserService
	teamService      *teams.TeamService
	propertyService  *properties.PropertyService
	// propertyAccessControlHook is kept so tests can observe it.
	propertyAccessControlHook *properties.AccessControlHook

	sessionAttributeSchema atomic.Pointer[sessionAttributeSchema]

	serviceMux           sync.RWMutex
	remoteClusterService remotecluster.RemoteClusterServiceIFace
	sharedChannelService SharedChannelServiceIFace // TODO: platform: move to platform package

	phase2PermissionsMigrationComplete bool

	Audit *audit.Audit

	joinCluster  bool
	skipPostInit bool

	Cloud                   einterfaces.CloudInterface
	IPFiltering             einterfaces.IPFilteringInterface
	OutgoingOAuthConnection einterfaces.OutgoingOAuthConnectionInterface
	PushProxy               einterfaces.PushProxyInterface
	AutoTranslation         einterfaces.AutoTranslationInterface

	agentsBridgeOverride AgentsBridge

	ch *Channels

	// cwsTokenOverride overrides CWS_CLOUD_TOKEN for CWS login authentication.
	cwsTokenOverride string

	// cwsLoginIDOverride overrides CWS_CLOUD_LOGIN_ID for CWS login authentication.
	cwsLoginIDOverride string

	// notifyAdminCoolOffDaysOverride overrides MM_NOTIFY_ADMIN_COOL_OFF_DAYS.
	notifyAdminCoolOffDaysOverride string

	// latestVersionURLOverride overrides releases.LatestURL.
	latestVersionURLOverride string

	started     atomic.Bool
	draining    atomic.Bool
	dbReadiness *dbReadinessChecker

	shutdownDrainMu             sync.Mutex
	shutdownDrainCancel         context.CancelFunc
	shutdownDrainCanceled       bool
	wsPostDrainHandoffWindow    time.Duration // zero value uses defaultWebSocketPostDrainHandoffWindow; override in tests
	clusterStopReconcileTimeout time.Duration // zero value uses defaultClusterStopReconcileTimeout; override in tests
}

// LatestVersionURL is where the server looks up the latest release.
func (s *Server) LatestVersionURL() string {
	return cmp.Or(s.latestVersionURLOverride, releases.LatestURL)
}

// SetCWSTokenOverride sets the CWS token override for CWS login authentication.
func (s *Server) SetCWSTokenOverride(v string) {
	s.cwsTokenOverride = v
}

// SetCWSLoginIDOverride sets the CWS login ID override for CWS login authentication.
func (s *Server) SetCWSLoginIDOverride(v string) {
	s.cwsLoginIDOverride = v
}

// SetNotifyAdminCoolOffDaysOverride sets the cool-off period override for admin notifications.
func (s *Server) SetNotifyAdminCoolOffDaysOverride(v string) {
	s.notifyAdminCoolOffDaysOverride = v
}

func (s *Server) Store() store.Store {
	if s.platform != nil {
		return s.platform.Store
	}

	return nil
}

func (s *Server) PropertyService() *properties.PropertyService {
	return s.propertyService
}

// SetPropertyNoCallerObserverForTests installs observer on the property
// access control hook, so a test can check that the calls it makes reach the
// hook with a caller ID. See AccessControlHook.SetNoCallerObserverForTests.
func (s *Server) SetPropertyNoCallerObserverForTests(observer properties.NoCallerObserver) {
	s.propertyAccessControlHook.SetNoCallerObserverForTests(observer)
}

func (s *Server) SetStore(st store.Store) {
	if s.platform != nil {
		s.platform.Store = st
	}
}

func NewServer(options ...Option) (*Server, error) {
	rootRouter := mux.NewRouter()
	localRouter := mux.NewRouter()

	s := &Server{
		RootRouter:  rootRouter,
		LocalRouter: localRouter,
		timezones:   timezones.New(),
	}

	for _, option := range options {
		if err := option(s); err != nil {
			return nil, errors.Wrap(err, "failed to apply option")
		}
	}

	// Following outlines the specific set of steps
	// performed during server bootup. They are sensitive to order
	// and has dependency requirements with the previous step.
	//
	// Step 1: Platform.
	if s.platform == nil {
		ps, sErr := platform.New(platform.ServiceConfig{}, s.platformOptions...)
		if sErr != nil {
			return nil, errors.Wrap(sErr, "failed to initialize platform")
		}
		s.platform = ps
	}

	subpath, err := utils.GetSubpathFromConfig(s.platform.Config())
	if err != nil {
		return nil, errors.Wrap(err, "failed to parse SiteURL subpath")
	}
	s.dbReadiness = newDBReadinessChecker(
		s.pingMasterDB,
		dbReadinessCheckInterval,
		dbReadinessCheckTimeout,
		dbReadinessFailureThreshold,
		s.Log(),
	)
	// Capture ProbeListenAddress once at startup so ReloadConfig cannot
	// desync main-listener route registration from the dedicated probe server.
	s.probeListenAddr = s.probeListenAddress()
	if s.probeListenAddr == "" {
		s.registerProbeRoutes()
	} else {
		s.registerDisabledProbeRoutes()
	}
	s.Router = s.RootRouter.PathPrefix(subpath).Subrouter()

	s.httpService = s.platform.HTTPService()

	// Step 2: Init Enterprise
	// Depends on step 1 (s.Platform must be non-nil)
	s.initEnterprise()

	// Needed to run before loading license.
	s.userService, err = users.New(users.ServiceConfig{
		UserStore:    s.Store().User(),
		SessionStore: s.Store().Session(),
		OAuthStore:   s.Store().OAuth(),
		ConfigFn:     s.platform.Config,
		Metrics:      s.GetMetrics(),
		Cluster:      s.platform.Cluster(),
		LicenseFn:    s.License,
	})
	if err != nil {
		return nil, errors.Wrapf(err, "unable to create users service")
	}

	s.teamService, err = teams.New(teams.ServiceConfig{
		TeamStore:    s.Store().Team(),
		ChannelStore: s.Store().Channel(),
		GroupStore:   s.Store().Group(),
		Users:        s.userService,
		WebHub:       s.platform,
		ConfigFn:     s.platform.Config,
		LicenseFn:    s.License,
	})
	if err != nil {
		return nil, errors.Wrapf(err, "unable to create teams service")
	}

	s.propertyService, err = properties.New(properties.ServiceConfig{
		PropertyGroupStore: s.Store().PropertyGroup(),
		PropertyFieldStore: s.Store().PropertyField(),
		PropertyValueStore: s.Store().PropertyValue(),
		CallerIDExtractor: func(rctx request.CTX) string {
			callerID, _ := CallerIDFromRequestContext(rctx)
			return callerID
		},
		RequestOptionsExtractor: func(rctx request.CTX) model.PropertyRequestOptions {
			return model.PropertyRequestOptionsFromContext(rctx.Context())
		},
		License: func() *model.License { return s.License() },
	})
	if err != nil {
		return nil, errors.Wrapf(err, "unable to create properties service")
	}

	// Register builtin property groups before creating hooks that reference them
	if err = s.propertyService.RegisterBuiltinGroups([]*model.PropertyGroup{
		{Name: model.AccessControlPropertyGroupName, Version: model.PropertyGroupVersionV3, SchemaVersion: model.AccessControlPropertyGroupSchemaVersion},
		{Name: model.SessionAttributesPropertyGroupName, Version: model.PropertyGroupVersionV2},
		{Name: model.ContentFlaggingGroupName, Version: model.PropertyGroupVersionV1},
		{Name: model.BulkImportPropertyGroupName, Version: model.PropertyGroupVersionV2},
		{Name: model.PostAttributesPropertyGroupName, Version: model.PropertyGroupVersionV2, SchemaVersion: model.PostAttributesPropertyGroupSchemaVersion},
	}); err != nil {
		return nil, errors.Wrap(err, "failed to register builtin property groups")
	}

	// It is important to initialize the hub only after the global logger is set
	// to avoid race conditions while logging from inside the hub.
	// Step 4: Start platform
	if err = s.platform.Start(s.makeBroadcastHooks()); err != nil {
		return nil, errors.Wrap(err, "failed to start platform")
	}

	// NOTE: There should be no call to App.Srv().Channels() before step 5 is done
	// otherwise it will throw a panic.

	// Step 5: Initialize channels.
	// Depends on s.httpService, and depends on the hub to be initialized.
	// Otherwise we run into race conditions.
	channels, err := NewChannels(s)
	if err != nil {
		return nil, errors.Wrap(err, "failed to initialize channels")
	}
	s.ch = channels

	// After channel is initialized set it to the App object
	app := New(ServerConnector(channels))

	s.platform.SetPostDeliveryRecorder(app.RecordBroadcastDelivery)
	s.platform.SetPrePublishHook(app.attachChannelReadAccessHook)

	// Register property-service hooks AFTER s.ch is populated. The
	// access-control and attribute-validation hooks capture s and use
	// s.ch for plugin-status and permission lookups; registering them
	// earlier leaves a window where hook invocations race against a
	// nil s.ch.
	cpaGroup, err := s.propertyService.Group(model.AccessControlPropertyGroupName)
	if err != nil {
		return nil, errors.Wrap(err, "failed to look up CPA property group")
	}

	// License check hook — must run before other hooks so unlicensed
	// operations are rejected early.
	licenseCheckHook := properties.NewLicenseCheckHook(s.propertyService, func() *model.License {
		return s.License()
	}, cpaGroup.ID)
	s.propertyService.AddHook(licenseCheckHook)

	pluginChecker := func(pluginID string) bool {
		_, err := s.ch.GetPluginStatus(pluginID)
		return err == nil
	}

	accessControlHook := properties.NewAccessControlHook(s.propertyService, pluginChecker, func(rctx request.CTX, userID string, field *model.PropertyField, action, valueTargetID string) bool {
		// Local-mode (unrestricted) sessions are tagged with
		// CallerIDLocalAdmin by the HTTP layer; grant them without a
		// user lookup, as permChecker below does for its own case. A value
		// write to a field that is itself synced, owner-managed or
		// protected is the exception: local mode was never let write those
		// values, so there it is judged like any other caller. The field's
		// own attrs decide, as they did before conversion, so a late-linked
		// field carrying no copy of its template's sync link stays open.
		if userID == model.CallerIDLocalAdmin {
			if action != model.PropertyActionValueWrite ||
				(!model.IsPropertyFieldSynced(field) && !model.HasPropertyFieldOwners(field) && !model.IsPropertyFieldProtected(field)) {
				return true
			}
		}
		return app.decidePropertyFieldPermission(rctx, userID, field, action, valueTargetID).Allowed
	}, app.propertyCallerRoles)
	s.propertyService.AddHook(accessControlHook)
	s.propertyAccessControlHook = accessControlHook

	// Attribute validation hook — validates visibility, sort_order on fields,
	// field-type constraints on values (options, user IDs, value_type), and
	// managed-flag authorization + permission level enforcement.
	permChecker := func(rctx request.CTX, userID string, perm *model.Permission) bool {
		// Local-mode (unrestricted) sessions are tagged with
		// CallerIDLocalAdmin by the HTTP layer; grant them admin
		// permissions without a user lookup.
		if userID == model.CallerIDLocalAdmin {
			return true
		}
		return app.HasPermissionTo(rctx, userID, perm)
	}

	directChannelChecker := func(rctx request.CTX, channelID string) (bool, error) {
		if store.HasMaster(rctx.Context()) {
			return app.isDirectChannelOnMaster(rctx, channelID)
		}
		channel, appErr := app.GetChannel(rctx, channelID)
		if appErr != nil {
			return false, appErr
		}
		return channel.IsGroupOrDirect(), nil
	}

	postChannelResolver := func(rctx request.CTX, postID string) (string, error) {
		// Read the row directly: GetSinglePost answers for the writer's session
		// (burn-on-read, cloud limits), and bounds compare against the real data.
		post, postErr := s.Store().Post().GetSingle(rctx, postID, false)
		if postErr != nil {
			return "", postErr
		}
		return post.ChannelId, nil
	}

	// Generic property value audit hook — groups opt in with RegisterGroup.
	// The CPA group registers a content-level audit sink here. Built ahead of
	// the bounds hook, which audits the bounds breaks it finds through it;
	// it is added after, so its write records follow the validation.
	valueAuditHook := properties.NewPropertyValueAuditHook()
	valueAuditHook.RegisterGroup(cpaGroup.ID, app.auditCPAValueChange)

	attrValidationHook := properties.NewAccessControlAttributeValidationHook(s.propertyService,
		properties.AccessControlAttributeValidationHookConfig{
			PermissionChecker:    permChecker,
			PluginChecker:        pluginChecker,
			DirectChannelChecker: directChannelChecker,
			RequiredAttributeEnforcement: func() bool {
				return s.Config().FeatureFlags.IsChannelAttributesRequiredEnabled()
			},
			OpenIDAttributeSync: func() bool {
				return s.Config().FeatureFlags.OpenIdAttributeSync
			},
		}, cpaGroup.ID)
	s.propertyService.AddHook(attrValidationHook)
	s.propertyService.SetRequiredFillableEnforcement(func() bool {
		return s.Config().FeatureFlags.IsChannelAttributesRequiredEnabled() && model.MinimumEnterpriseAdvancedLicense(s.License())
	})

	// Registered for every group, acting on v3 groups only, as the access control
	// hook does. After the CPA hook, so it judges the field as that hook leaves it.
	s.propertyService.AddHook(properties.NewBoundsHook(s.propertyService, func() bool {
		ff := s.Config().FeatureFlags
		return ff.PropertyFieldBounds && ff.PropertyFieldPermissionsV3
	}, postChannelResolver, valueAuditHook, app.requiredChannelAttributesEnabled))
	s.propertyService.AddHook(valueAuditHook)

	// Field limit hook — enforces per-object-type and global field limits.
	// "user" fields are capped at 20 and "post" fields at
	// PostAttributesMaxFields, each counted across the whole group.
	// Post fields still count toward AccessControlGroupFieldLimit, which is the
	// only ceiling for the other object types within this group.
	fieldLimitHook := properties.NewFieldLimitHook(s.propertyService)
	fieldLimitHook.AddGroupLimit(cpaGroup.ID, &properties.FieldLimitConfig{
		PerObjectType: map[string]int64{
			model.PropertyFieldObjectTypeUser: 20,
			model.PropertyFieldObjectTypePost: model.PostAttributesMaxFields,
		},
		GlobalLimit: model.AccessControlGroupFieldLimit,
	})

	// post_attributes fields are capped per target (the system, one team, or one channel) rather
	// than group-wide, so one busy channel cannot exhaust every other channel's allowance.
	postAttrGroup, err := s.propertyService.Group(model.PostAttributesPropertyGroupName)
	if err != nil {
		return nil, errors.Wrap(err, "failed to look up post attributes property group")
	}
	fieldLimitHook.AddGroupLimit(postAttrGroup.ID, &properties.FieldLimitConfig{
		PerTarget: model.PostAttributesMaxFieldsPerTarget,
	})

	s.propertyService.AddHook(fieldLimitHook)

	// Session attributes schema guard — blocks deletion and restricts edits to the tunable Attrs.
	saGroup, err := s.propertyService.Group(model.SessionAttributesPropertyGroupName)
	if err != nil {
		return nil, errors.Wrap(err, "failed to look up session attributes property group")
	}
	s.propertyService.AddHook(properties.NewSessionAttributesHook(s.propertyService, saGroup.ID))

	// Value shape validation for the field types core checks in every group
	// (number, checkbox). A pre-hook, so its place in the chain does not matter
	// beyond running before the store write.
	s.propertyService.AddHook(properties.NewValueTypeValidationHook(s.propertyService))

	// Type-change value cleanup — registered last so the field write has
	// passed every other gate (license, access control, validation, limit)
	// before we cascade-delete dependent values. PostUpdate hooks run after
	// the store write succeeds.
	s.propertyService.AddHook(properties.NewTypeChangeValueCleanupHook(s.propertyService))

	// -------------------------------------------------------------------------
	// Everything below this is not order sensitive and safe to be moved around.
	// If you are adding a new field that is non-channels specific, please add
	// below this. Otherwise, please add it to Channels struct in app/channels.go.
	// -------------------------------------------------------------------------

	if *s.platform.Config().LogSettings.EnableDiagnostics && *s.platform.Config().LogSettings.EnableSentry {
		switch model.GetServiceEnvironment() {
		case model.ServiceEnvironmentDev:
			mlog.Warn("Sentry reporting is enabled, but service environment is dev. Disabling reporting.")
		case model.ServiceEnvironmentProduction, model.ServiceEnvironmentTest:
			if err2 := sentry.Init(sentry.ClientOptions{
				Dsn:              SentryDSN,
				Release:          model.BuildHash,
				AttachStacktrace: true,
				BeforeSend: func(event *sentry.Event, hint *sentry.EventHint) *sentry.Event {
					// sanitize data sent to sentry to reduce exposure of PII
					if event.Request != nil {
						event.Request.Cookies = ""
						event.Request.QueryString = ""
						event.Request.Headers = nil
						event.Request.Data = ""
					}
					return event
				},
				EnableTracing: false,
				TracesSampler: sentry.TracesSampler(func(ctx sentry.SamplingContext) float64 {
					return 0.0
				}),
			}); err2 != nil {
				mlog.Warn("Sentry could not be initiated, probably bad DSN?", mlog.Err(err2))
			}
		}
	}

	s.pushNotificationClient = s.platform.PushNotificationClient()
	// Slash commands and outgoing webhooks give each request a deadline derived from
	// ServiceSettings.OutgoingIntegrationRequestsTimeout, so this client must not impose a
	// timeout of its own that would cap a configured value above httpservice.RequestTimeout.
	s.outgoingWebhookClient = s.httpService.MakeClient(false)
	s.outgoingWebhookClient.Timeout = 0

	if err2 := utils.TranslationsPreInit(); err2 != nil {
		return nil, errors.Wrapf(err2, "unable to load Mattermost translation files")
	}
	model.AppErrorInit(i18n.T)

	if s.seenPendingPostIdsCache, err = s.platform.CacheProvider().NewCache(&cache.CacheOptions{
		Name: "seen_pending_post_ids",
		Size: PendingPostIDsCacheSize,
	}); err != nil {
		return nil, errors.Wrap(err, "Unable to create pending post ids cache")
	}
	if s.openGraphDataCache, err = s.platform.CacheProvider().NewCache(&cache.CacheOptions{
		Name: "opengraph_data",
		Size: openGraphMetadataCacheSize,
	}); err != nil {
		return nil, errors.Wrap(err, "Unable to create opengraphdata cache")
	}
	if s.entityCardCache, err = s.platform.CacheProvider().NewCache(&cache.CacheOptions{
		Name:          "entity_card",
		Size:          openGraphMetadataCacheSize,
		DefaultExpiry: 30 * time.Minute,
	}); err != nil {
		return nil, errors.Wrap(err, "Unable to create entity card cache")
	}
	if s.entityPatternCache, err = s.platform.CacheProvider().NewCache(&cache.CacheOptions{
		Name:          "entity_pattern",
		Size:          entityPatternCacheSize,
		DefaultExpiry: entityPatternTTL,
	}); err != nil {
		return nil, errors.Wrap(err, "Unable to create entity pattern cache")
	}

	s.createPushNotificationsHub(request.EmptyContext(s.Log()))

	if err = i18n.InitTranslations(*s.platform.Config().LocalizationSettings.DefaultServerLocale, *s.platform.Config().LocalizationSettings.DefaultClientLocale); err != nil {
		return nil, errors.Wrapf(err, "unable to load Mattermost translation files")
	}

	templatesDir, ok := templates.GetTemplateDirectory()
	if !ok {
		return nil, errors.New("Failed find server templates in \"templates\" directory")
	}
	htmlTemplates, err := templates.New(templatesDir)
	if err != nil {
		return nil, errors.Wrap(err, "cannot initialize server templates")
	}
	s.htmlTemplates = htmlTemplates

	s.telemetryService, err = telemetry.New(New(ServerConnector(s.Channels())), s.Store(), s.Log())
	if err != nil {
		return nil, errors.Wrapf(err, "unable to initialize telemetry service")
	}

	s.platform.SetTelemetryId(s.ServerId()) // TODO: move this into platform once telemetry service moved to platform.

	emailService, err := email.NewService(email.ServiceConfig{
		ConfigFn:           s.platform.Config,
		LicenseFn:          s.License,
		TemplatesContainer: s.TemplatesContainer(),
		UserService:        s.userService,
		Store:              s.GetStore(),
		Logger:             s.Log(),
		PostDeliveryRecorderFn: func(userID string, post *model.Post) {
			app.RecordPostDelivery(request.EmptyContext(s.Log()), userID, post, model.DeliveryMechanismEmail)
		},
	})
	if err != nil {
		return nil, errors.Wrapf(err, "unable to initialize email service")
	}
	s.EmailService = emailService

	s.platform.SetupFeatureFlags()

	s.initJobs()

	if ipFilteringInterface != nil {
		s.IPFiltering = ipFilteringInterface(app)
	}

	if outgoingOauthConnectionInterface != nil {
		s.OutgoingOAuthConnection = outgoingOauthConnectionInterface(app)
	}

	s.clusterLeaderListenerId = s.AddClusterLeaderChangedListener(func() {
		mlog.Info("Cluster leader changed. Determining if job schedulers should be running:", mlog.Bool("is_leader", s.IsLeader()))
		if s.Jobs != nil {
			s.Jobs.HandleClusterLeaderChange(s.IsLeader())
		}
		s.platform.SetupFeatureFlags()
	})

	// If configured with a subpath, redirect 404s at the root back into the subpath.
	if subpath != "/" {
		s.RootRouter.NotFoundHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.URL.Path = path.Join(subpath, r.URL.Path)
			http.Redirect(w, r, r.URL.String(), http.StatusFound)
		})
	}

	if _, err = url.ParseRequestURI(*s.platform.Config().ServiceSettings.SiteURL); err != nil {
		// Don't spam the logs when in CI or local testing mode
		if !(os.Getenv("IS_CI") == "true" || os.Getenv("IS_LOCAL_TESTING") == "true") {
			mlog.Warn("SiteURL must be set. Some features will operate incorrectly if the SiteURL is not set. See documentation for details: https://mattermost.com/pl/configure-site-url")
		}
	}

	// Re-init email batching only when its enable flag or interval changes.
	s.platform.AddConfigListener(func(oldCfg, newCfg *model.Config) {
		if emailBatchingSettingChanged(oldCfg, newCfg) {
			s.EmailService.InitEmailBatching()
		}
	})

	s.platform.AddConfigListener(func(oldCfg, newCfg *model.Config) {
		if model.SafeDereference(oldCfg.ServiceSettings.MaxEmailInvitationsPerUserPerHour) == model.SafeDereference(newCfg.ServiceSettings.MaxEmailInvitationsPerUserPerHour) {
			return
		}
		if limitErr := s.EmailService.UpdateInviteRateLimit(); limitErr != nil {
			mlog.Error("Failed to update the invitation email rate limit", mlog.Err(limitErr))
		}
	})

	pwd, _ := os.Getwd()
	mlog.Info("Printing current working", mlog.String("directory", pwd))
	mlog.Info("Loaded config", mlog.String("source", s.platform.DescribeConfig()))

	license := s.License()
	allowAdvancedLogging := license.HasAdvancedLogging()

	if s.Audit == nil {
		s.Audit = &audit.Audit{}
		s.Audit.Init(audit.DefMaxQueueSize)
		if collector := s.platform.LoggerMetricsCollector(); collector != nil {
			s.Audit.SetMetricsCollector(collector, mlog.DefaultMetricsUpdateFreqMillis)
		}
		if err = s.configureAudit(s.Audit, allowAdvancedLogging); err != nil {
			mlog.Error("Error configuring audit", mlog.Err(err))
		}
	}
	s.platform.SetAuditLoggingActiveFunc(s.Audit.IsActive)

	if cfg := s.platform.Config(); cfg.AccessControlSettings.EnableAccessControlAuditLogging != nil &&
		*cfg.AccessControlSettings.EnableAccessControlAuditLogging &&
		!s.Audit.IsActive() {
		s.Log().Warn(accessControlAuditTargetMissingWarning)
	}

	s.warnIfDeliveryAuditTargetMissing(s.platform.Config())
	s.platform.AddConfigListener(func(oldCfg, newCfg *model.Config) {
		if !deliveryAuditWarnInputsChanged(oldCfg, newCfg) {
			return
		}
		s.warnIfDeliveryAuditTargetMissing(newCfg)
	})

	s.platform.RemoveUnlicensedLogTargets(license)
	s.platform.EnableLoggingMetrics()

	s.loggerLicenseListenerId = s.AddLicenseListener(func(oldLicense, newLicense *model.License) {
		s.platform.RemoveUnlicensedLogTargets(newLicense)
		s.platform.EnableLoggingMetrics()
	})

	// Keep the push notification server in sync with the license's HPNS entitlement, and let a
	// newly-elected cluster leader repair any transition missed while another node was leader.
	s.pushNotificationServerLicenseListenerId = s.AddLicenseListener(func(oldLicense, newLicense *model.License) {
		s.syncPushNotificationServerWithLicense()
	})
	s.pushNotificationServerClusterLeaderListenerId = s.AddClusterLeaderChangedListener(func() {
		s.syncPushNotificationServerWithLicense()
	})

	// if enabled - perform initial product notices fetch
	if *s.platform.Config().AnnouncementSettings.AdminNoticesEnabled || *s.platform.Config().AnnouncementSettings.UserNoticesEnabled {
		s.platform.Go(func() {
			appInstance := New(ServerConnector(s.Channels()))
			if err := appInstance.UpdateProductNotices(); err != nil {
				mlog.Warn("Failed to perform initial product notices fetch", mlog.Err(err))
			}
		})
	}

	if s.skipPostInit {
		return s, nil
	}

	s.platform.AddConfigListener(func(oldCfg, newCfg *model.Config) {
		appInstance := New(ServerConnector(s.Channels()))
		if *oldCfg.GuestAccountsSettings.Enable && !*newCfg.GuestAccountsSettings.Enable {
			c := request.EmptyContext(s.Log())
			if appErr := appInstance.DeactivateGuests(c); appErr != nil {
				mlog.Error("Unable to deactivate guest accounts", mlog.Err(appErr))
			}
		} else if *oldCfg.GuestAccountsSettings.EnableGuestMagicLink && !*newCfg.GuestAccountsSettings.EnableGuestMagicLink {
			// Only run this if guest magic link accounts are still enabled
			c := request.EmptyContext(s.Log())
			if appErr := appInstance.DeactivateMagicLinkGuests(c); appErr != nil {
				mlog.Error("Unable to deactivate guest magic link accounts", mlog.Err(appErr))
			}
		}
	})

	// Disable active guest accounts on first run if guest accounts are disabled
	if !*s.platform.Config().GuestAccountsSettings.Enable {
		appInstance := New(ServerConnector(s.Channels()))
		c := request.EmptyContext(s.Log())
		if appErr := appInstance.DeactivateGuests(c); appErr != nil {
			mlog.Error("Unable to deactivate guest accounts", mlog.Err(appErr))
		}
	} else if !*s.platform.Config().GuestAccountsSettings.EnableGuestMagicLink {
		// Disable guest magic link accounts on first run if guest magic link accounts are disabled
		// and only if guest accounts are still enabled
		appInstance := New(ServerConnector(s.Channels()))
		c := request.EmptyContext(s.Log())
		if appErr := appInstance.DeactivateMagicLinkGuests(c); appErr != nil {
			mlog.Error("Unable to deactivate guest magic link accounts", mlog.Err(appErr))
		}
	}

	// Import workers mark the accounts they create, so the marker field must be
	// known before any worker can claim a job.
	if err = s.doSetupImportMarkerProperties(); err != nil {
		return nil, err
	}

	if s.runEssentialJobs {
		s.runJobs()
	}

	s.doAppMigrations()

	s.initPostMetadata()

	// Dump the image cache if the proxy settings have changed. (need switch URLs to the correct proxy)
	s.platform.AddConfigListener(func(oldCfg, newCfg *model.Config) {
		if (oldCfg.ImageProxySettings.Enable != newCfg.ImageProxySettings.Enable) ||
			(oldCfg.ImageProxySettings.ImageProxyType != newCfg.ImageProxySettings.ImageProxyType) {
			if err = s.openGraphDataCache.Purge(); err != nil {
				mlog.Error("Failed to purge Open Graph data cache after config change", mlog.Err(err))
			}
		}
	})

	return s, nil
}

func (s *Server) runJobs() {
	s.runLicenseExpirationCheckJob()

	s.Go(func() {
		appInstance := New(ServerConnector(s.Channels()))
		runClusterTasks(appInstance)
	})
	s.Go(func() {
		runSecurityJob(s)
	})
	s.Go(func() {
		runSessionCleanupJob(s)
	})
	s.Go(func() {
		runJobsCleanupJob(s)
	})
	s.Go(func() {
		runTokenCleanupJob(s)
	})
	s.Go(func() {
		runCommandWebhookCleanupJob(s)
	})
	s.Go(func() {
		runConfigCleanupJob(s)
	})
	s.Go(func() {
		runCloudUserCountReportJob(s)
	})

	if complianceI := s.Channels().Compliance; complianceI != nil {
		go complianceI.StartComplianceDailyJob()
	}

	if *s.platform.Config().JobSettings.RunJobs && s.Jobs != nil {
		if err := s.Jobs.StartWorkers(); err != nil {
			mlog.Error("Failed to start job server workers", mlog.Err(err))
		}
	}
	if *s.platform.Config().JobSettings.RunScheduler && s.Jobs != nil {
		if err := s.Jobs.StartSchedulers(); err != nil {
			mlog.Error("Failed to start job server schedulers", mlog.Err(err))
		}
	}

	if *s.platform.Config().ServiceSettings.EnableAWSMetering {
		runReportToAWSMeterJob(s)
	}
}

// Global app options that should be applied to apps created by this server
func (s *Server) AppOptions() []AppOption {
	return []AppOption{
		ServerConnector(s.Channels()),
	}
}

func (s *Server) Channels() *Channels {
	return s.ch
}

func (s *Server) startInterClusterServices(license *model.License) error {
	if license == nil {
		mlog.Debug("No license provided; Remote Cluster services disabled")
		return nil
	}

	// Remote Cluster service

	// License check (assume enabled if shared channels enabled)
	if !license.HasRemoteClusterService() && !license.HasSharedChannels() {
		mlog.Debug("License does not have Remote Cluster services enabled")
		return nil
	}

	// Config check
	if !*s.platform.Config().ConnectedWorkspacesSettings.EnableRemoteClusterService && !*s.platform.Config().ConnectedWorkspacesSettings.EnableSharedChannels {
		mlog.Debug("Remote Cluster Service disabled via config")
		return nil
	}

	var err error
	appInstance := New(ServerConnector(s.Channels()))
	rcs, err := remotecluster.NewRemoteClusterService(s, appInstance)
	if err != nil {
		return err
	}

	if err = rcs.Start(); err != nil {
		return err
	}

	s.serviceMux.Lock()
	s.remoteClusterService = rcs
	s.serviceMux.Unlock()

	// Shared Channels service (depends on remote cluster service)

	// License check
	if !license.HasSharedChannels() {
		mlog.Debug("License does not have shared channels enabled")
		return nil
	}

	// Config check
	if !*s.platform.Config().ConnectedWorkspacesSettings.EnableSharedChannels {
		mlog.Debug("Shared Channels Service disabled via config")
		return nil
	}

	scs, err := sharedchannel.NewSharedChannelService(s, s.Platform(), appInstance)
	if err != nil {
		return err
	}
	s.platform.SetSharedChannelService(scs)

	if err = scs.Start(); err != nil {
		return err
	}

	s.serviceMux.Lock()
	s.sharedChannelService = scs
	s.serviceMux.Unlock()

	return nil
}

const (
	TimeToWaitForConnectionsToCloseOnServerShutdown = time.Second

	// defaultWebSocketPostDrainHandoffWindow keeps inter-node communication and
	// websocket hubs alive after HubDrain finishes so clients closed in the last
	// drain batches (which sleep 3-5s before reconnecting) can resume their dead
	// queues from surviving peers.
	defaultWebSocketPostDrainHandoffWindow = 7 * time.Second

	// defaultClusterStopReconcileTimeout caps the cluster-wide WebConnCountForUser
	// reconciliation pass for residual users after hubs stop during multi-node shutdown.
	defaultClusterStopReconcileTimeout = 2 * time.Second
)

func (s *Server) postDrainHandoffWindow() time.Duration {
	if s.wsPostDrainHandoffWindow > 0 {
		return s.wsPostDrainHandoffWindow
	}
	return defaultWebSocketPostDrainHandoffWindow
}

func (s *Server) clusterStopReconcileTimeoutOrDefault() time.Duration {
	if s.clusterStopReconcileTimeout > 0 {
		return s.clusterStopReconcileTimeout
	}
	return defaultClusterStopReconcileTimeout
}

// CancelShutdownDrain cancels any in-progress shutdown delay, WebSocket drain,
// post-drain handoff wait, or residual status reconciliation, allowing
// Shutdown() to proceed immediately.
func (s *Server) CancelShutdownDrain() {
	s.shutdownDrainMu.Lock()
	s.shutdownDrainCanceled = true
	cancel := s.shutdownDrainCancel
	s.shutdownDrainMu.Unlock()

	if cancel != nil {
		cancel()
	}
}

func (s *Server) getShutdownDrainContext() (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())

	s.shutdownDrainMu.Lock()
	alreadyCanceled := s.shutdownDrainCanceled
	s.shutdownDrainCancel = cancel
	s.shutdownDrainMu.Unlock()

	if alreadyCanceled {
		cancel()
	}
	return ctx, cancel
}

func (s *Server) shutdownTimeout() time.Duration {
	if s.platform != nil && s.platform.Config() != nil {
		if secs := model.SafeDereference(s.platform.Config().ServiceSettings.ShutdownTimeoutSeconds); secs > 0 {
			return time.Duration(secs) * time.Second
		}
	}
	return TimeToWaitForConnectionsToCloseOnServerShutdown
}

func (s *Server) StopHTTPServer() {
	if s.Server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), s.shutdownTimeout())
		defer cancel()
		didShutdown := false
		for s.didFinishListen != nil && !didShutdown {
			if err := s.Server.Shutdown(ctx); err != nil {
				mlog.Warn("Unable to shutdown server", mlog.Err(err))
			}
			timer := time.NewTimer(time.Millisecond * 50)
			select {
			case <-s.didFinishListen:
				didShutdown = true
			case <-timer.C:
			}
			timer.Stop()
		}
		s.Server.Close()
		s.Server = nil
	}
}

func (s *Server) Shutdown() {
	s.Log().Info("Stopping Server...")
	s.SetDraining(true)

	if s.Server != nil {
		s.Server.SetKeepAlivesEnabled(false)
	}

	drainCtx, drainCancel := s.getShutdownDrainContext()
	defer drainCancel()

	var drained int
	if s.platform != nil && s.platform.Config() != nil {
		shutdownDelay := time.Duration(model.SafeDereference(s.platform.Config().ServiceSettings.ShutdownDelaySeconds)) * time.Second
		if shutdownDelay > 0 {
			s.Log().Info("Waiting for shutdown delay before draining connections", mlog.Duration("delay", shutdownDelay))
			timer := time.NewTimer(shutdownDelay)
			select {
			case <-drainCtx.Done():
			case <-timer.C:
			}
			timer.Stop()
		}

		wsDrain := time.Duration(model.SafeDereference(s.platform.Config().ServiceSettings.WebSocketDrainSeconds)) * time.Second
		if wsDrain > 0 && drainCtx.Err() == nil {
			drained = s.platform.HubDrain(drainCtx, wsDrain)
		}
	}

	var otherNodesLive bool
	var postDrainDeadline time.Time
	if s.platform != nil {
		otherNodesLive = s.platform.HasOtherLiveClusterNodes()
		if otherNodesLive && drained > 0 && drainCtx.Err() == nil {
			postDrainDeadline = time.Now().Add(s.postDrainHandoffWindow())
		}
	}

	defer sentry.Flush(2 * time.Second)

	s.RemoveLicenseListener(s.loggerLicenseListenerId)
	s.RemoveClusterLeaderChangedListener(s.clusterLeaderListenerId)
	s.RemoveLicenseListener(s.pushNotificationServerLicenseListenerId)
	s.RemoveClusterLeaderChangedListener(s.pushNotificationServerClusterLeaderListenerId)

	var err error
	s.serviceMux.RLock()
	if s.sharedChannelService != nil {
		if err = s.sharedChannelService.Shutdown(); err != nil {
			s.Log().Error("Error shutting down shared channel services", mlog.Err(err))
		}
	}
	if s.remoteClusterService != nil {
		if err = s.remoteClusterService.Shutdown(); err != nil {
			s.Log().Error("Error shutting down intercluster services", mlog.Err(err))
		}
	}
	if s.AutoTranslation != nil {
		if err = s.AutoTranslation.Shutdown(); err != nil {
			s.Log().Error("Error shutting down auto-translation service", mlog.Err(err))
		}
	}
	s.serviceMux.RUnlock()

	s.StopHTTPServer()
	s.stopProbeServer()
	s.stopLocalModeServer()
	if s.dbReadiness != nil {
		s.dbReadiness.Stop()
	}
	// Push notification hub needs to be shutdown after HTTP server
	// to prevent stray requests from generating a push notification after it's shut down.
	s.StopPushNotificationsHubWorkers()

	s.platform.StopSearchEngine()

	if err = s.Audit.Shutdown(); err != nil {
		s.Log().Warn("Failed to shut down audit", mlog.Err(err))
	}

	s.platform.StopFeatureFlagUpdateJob()

	if err = s.platform.ShutdownConfig(); err != nil {
		s.Log().Warn("Failed to shut down config store", mlog.Err(err))
	}

	// Before the cluster stops, so a run never collects without the other nodes.
	s.Channels().stopHealthCheckWorkers()

	if !postDrainDeadline.IsZero() && drainCtx.Err() == nil {
		if remaining := time.Until(postDrainDeadline); remaining > 0 {
			s.Log().Info("Waiting for post-drain WebSocket handoff window before stopping cluster communication", mlog.Duration("remaining", remaining))
			timer := time.NewTimer(remaining)
			select {
			case <-drainCtx.Done():
			case <-timer.C:
			}
			timer.Stop()
		}
	}

	if s.platform != nil {
		s.platform.HubStopWithDeferOffline(otherNodesLive)
		if otherNodesLive && drainCtx.Err() == nil {
			reconcileCtx, reconcileCancel := context.WithTimeout(drainCtx, s.clusterStopReconcileTimeoutOrDefault())
			s.platform.ReconcileStoppedUserStatuses(reconcileCtx, time.Time{}, 0)
			reconcileCancel()
		}
	}

	if s.platform.Cluster() != nil {
		s.platform.Cluster().StopInterNodeCommunication()
	}

	if err = s.platform.ShutdownMetrics(); err != nil {
		s.Log().Warn("Failed to stop metrics server", mlog.Err(err))
	}

	// Stopping email service after HTTP server has stopped to prevent
	// any stray notifications from being queued.
	s.EmailService.Stop()

	// This must be done after the cluster is stopped.
	if s.Jobs != nil {
		// For simplicity we don't check if workers and schedulers are active
		// before stopping them as both calls essentially become no-ops
		// if nothing is running.
		if err = s.Jobs.StopWorkers(); err != nil && !errors.Is(err, jobs.ErrWorkersNotRunning) {
			s.Log().Warn("Failed to stop job server workers", mlog.Err(err))
		}
		if err = s.Jobs.StopSchedulers(); err != nil && !errors.Is(err, jobs.ErrSchedulersNotRunning) {
			s.Log().Warn("Failed to stop job server schedulers", mlog.Err(err))
		}
	}

	// Stop channels.
	// This needs to happen last because channels are dependent
	// on parent services.
	if err = s.Channels().Stop(); err != nil {
		s.Log().Warn("Unable to cleanly stop channels", mlog.Err(err))
	}

	if err = s.platform.Shutdown(); err != nil {
		s.Log().Warn("Failed to stop platform", mlog.Err(err))
	}

	s.Log().Info("Server stopped")

	// shutdown main and notification loggers which will flush any remaining log records.
	timeoutCtx, timeoutCancel := context.WithTimeout(context.Background(), time.Second*15)
	defer timeoutCancel()
	if err = s.Log().ShutdownWithTimeout(timeoutCtx); err != nil {
		fmt.Fprintf(os.Stderr, "Error shutting down main logger (this can happen if a log target, e.g. a remote TCP endpoint, is unreachable; check preceding connection error logs for the affected target): %v\n", err)
	}
}

// Go creates a goroutine, but maintains a record of it to ensure that execution completes before
// the server is shutdown.
func (s *Server) Go(f func()) {
	s.platform.Go(f)
}

// GoBuffered acts like a semaphore which creates a goroutine, but maintains a record of it
// to ensure that execution completes before the server is shutdown.
func (s *Server) GoBuffered(f func()) {
	s.platform.GoBuffered(f)
}

// GoExtraction submits f to the bounded document extraction worker pool without
// blocking the caller. It returns false if the pool is saturated and f was not
// run; skipped files stay unextracted until the scheduled ExtractContent catch-up
// job or an admin runs a content extraction job (e.g. mmctl extract).
func (s *Server) GoExtraction(f func()) bool {
	return s.platform.GoExtraction(f)
}

var corsAllowedMethods = []string{
	"POST",
	"GET",
	"OPTIONS",
	"PUT",
	"PATCH",
	"DELETE",
}

func (s *Server) maximumURLLength() int {
	return *s.platform.Config().ServiceSettings.MaximumURLLength
}

func (s *Server) contentTypeHeaderLimitEnabled() bool {
	return s.platform.Config().FeatureFlags.ContentTypeHeaderLimit
}

func (s *Server) renderURLTooLong(w http.ResponseWriter, r *http.Request) {
	if metrics := s.platform.Metrics(); metrics != nil {
		metrics.IncrementHTTPRequest()
		metrics.IncrementHTTPError()
	}

	cfg := s.platform.Config()
	appErr := model.NewAppError("ServeHTTP", "basic_security_check.url.too_long_error", nil, "", http.StatusRequestURITooLong)
	t, _ := i18n.GetTranslationsAndLocaleFromRequest(r)
	appErr.Translate(t)

	subpath, _ := utils.GetSubpathFromConfig(cfg)
	if strings.HasPrefix(r.URL.Path, path.Join(subpath, "api")+"/") {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(appErr.StatusCode)
		if _, err := w.Write([]byte(appErr.ToJSON())); err != nil {
			mlog.Warn("Error writing URL too long response", mlog.Err(err))
		}
		return
	}

	utils.RenderWebAppError(cfg, w, r, appErr, s.platform.AsymmetricSigningKey())
}

func renderURLTooLongText(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, http.StatusText(http.StatusRequestURITooLong), http.StatusRequestURITooLong)
}

// limitURLLength rejects an over-length request URI or Host header, both of which can be
// echoed into redirects, before next runs. It must wrap the router itself, since mux
// redirects unclean paths before any route handler is reached.
func limitURLLength(maxURLLength func() int, tooLong http.HandlerFunc, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if maxLength := maxURLLength(); len(r.RequestURI) > maxLength || len(r.Host) > maxLength {
			tooLong(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// maxContentTypeHeaderBytes caps the Content-Type header well above any legitimate value
// (a multipart boundary is at most a few hundred bytes) while staying far below the size an
// attacker needs to amplify memory in mime.ParseMediaType, which allocates a nested map for
// every distinct RFC 2231 starred parameter.
const maxContentTypeHeaderBytes = 8 * 1024

// limitContentTypeLength rejects an over-length Content-Type header before next runs. Form
// parsing (r.ParseForm/r.FormValue) feeds this header to mime.ParseMediaType, so an
// unauthenticated request to a sessionless endpoint that parses a form (such as the OAuth
// token and SAML login endpoints) can otherwise exhaust server memory.
func limitContentTypeLength(enabled func() bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.Header.Get("Content-Type")) > maxContentTypeHeaderBytes && enabled() {
			http.Error(w, http.StatusText(http.StatusRequestHeaderFieldsTooLarge), http.StatusRequestHeaderFieldsTooLarge)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// golang.org/x/crypto/acme/autocert/autocert.go
func handleHTTPRedirect(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "Use HTTPS", http.StatusBadRequest)
		return
	}
	target := "https://" + stripPort(r.Host) + r.URL.RequestURI()
	http.Redirect(w, r, target, http.StatusFound)
}

// golang.org/x/crypto/acme/autocert/autocert.go
func stripPort(hostport string) string {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		return hostport
	}
	return net.JoinHostPort(host, "443")
}

func (s *Server) newLetsEncryptManager() *autocert.Manager {
	return &autocert.Manager{
		Cache:      autocert.DirCache(*s.platform.Config().ServiceSettings.LetsEncryptCertificateCacheFile),
		Prompt:     autocert.AcceptTOS,
		HostPolicy: s.letsEncryptHostPolicy,
	}
}

// letsEncryptHostPolicy only allows certificates for the Site URL hostname, so clients
// presenting arbitrary hostnames (e.g. internet scanners) cannot trigger issuance.
func (s *Server) letsEncryptHostPolicy(ctx context.Context, host string) error {
	siteURL, err := url.Parse(*s.platform.Config().ServiceSettings.SiteURL)
	if err != nil {
		return errors.Wrap(err, "failed to parse Site URL")
	}
	if siteURL.Hostname() == "" {
		return errors.New("the Site URL must include a hostname to obtain a Let's Encrypt certificate")
	}
	// HostWhitelist normalizes its entries but not the requested host, which the
	// HTTP-01 handler passes through exactly as the client sent it.
	normalizedHost, err := idna.Lookup.ToASCII(host)
	if err != nil {
		return errors.Wrapf(err, "invalid hostname %q", host)
	}
	return autocert.HostWhitelist(siteURL.Hostname())(ctx, normalizedHost)
}

func (s *Server) Start() error {
	// Bind the dedicated probe listener before slow startup steps (plugins,
	// cluster join, file storage checks) so /startupz serves 503 "starting"
	// while the server initializes.
	if s.probeListenAddr != "" {
		if err := s.startProbeServer(s.probeListenAddr); err != nil {
			return errors.Wrap(err, "failed to start probe server")
		}
	}

	// Start inter-cluster services first so shared channels APIs are
	// available when plugins activate during channels startup.
	if err := s.startInterClusterServices(s.License()); err != nil {
		mlog.Error("Error starting inter-cluster services", mlog.Err(err))
	}

	// Start channels.
	// This needs to happen before because channels is dependent on the HTTP server.
	if err := s.Channels().Start(); err != nil {
		return errors.Wrap(err, "Unable to start channels")
	}

	if s.joinCluster && s.platform.Cluster() != nil {
		s.registerClusterHandlers()
		s.platform.Cluster().StartInterNodeCommunication()
	}

	// After the cluster join, so a run can always reach the other nodes.
	if s.runEssentialJobs {
		s.Channels().startHealthCheckWorkers()
	}

	if err := s.ensureInstallationDate(); err != nil {
		return errors.Wrapf(err, "unable to ensure installation date")
	}

	if err := s.ensureFirstServerRunTimestamp(); err != nil {
		return errors.Wrapf(err, "unable to ensure first run timestamp")
	}

	if !s.platform.ShouldSkipStatusResetOnStart(context.Background()) {
		if err := s.Store().Status().ResetAll(); err != nil {
			mlog.Error("Error to reset the server status.", mlog.Err(err))
		}
	}

	if s.MailServiceConfig().SendEmailNotifications {
		if err := mail.TestConnection(context.Background(), s.MailServiceConfig()); err != nil {
			mlog.Error("Mail server connection test failed", mlog.Err(err))
		}
	}

	if s.AutoTranslation != nil {
		if err := s.AutoTranslation.Start(); err != nil {
			return errors.Wrap(err, "Unable to start auto-translation service")
		}
	}

	err := s.FileBackend().TestConnection()
	if err != nil {
		var noBucket *filestore.FileBackendNoBucketError
		if errors.As(err, &noBucket) {
			// Each backend exposes its own provisioning entry point, so
			// dispatch by capability rather than concrete type. New
			// backends opt in by implementing this interface; backends
			// that do not are reported with the original error so the
			// missing-bucket condition surfaces in logs instead of being
			// silently swallowed.
			type bucketMaker interface {
				MakeBucket() error
			}
			type containerMaker interface {
				MakeContainer() error
			}
			switch b := s.FileBackend().(type) {
			case bucketMaker:
				err = b.MakeBucket()
			case containerMaker:
				err = b.MakeContainer()
			}
		}
		if err != nil {
			mlog.Error("Problem with file storage settings", mlog.Err(err))
		}
	}

	s.syncPushNotificationServerWithLicense()

	s.checkPushNotificationServerURL()

	if err = s.platform.ReloadConfig(); err != nil {
		mlog.Error("Failed to reload config on server start", mlog.Err(err))
	}

	mlog.Info("Starting Server...")

	var handler http.Handler = s.RootRouter

	switch model.GetServiceEnvironment() {
	case model.ServiceEnvironmentProduction, model.ServiceEnvironmentTest:
		if *s.platform.Config().LogSettings.EnableDiagnostics && *s.platform.Config().LogSettings.EnableSentry {
			sentryHandler := sentryhttp.New(sentryhttp.Options{
				Repanic: true,
			})
			handler = sentryHandler.Handle(handler)
		}
	case model.ServiceEnvironmentDev:
	}

	handler = limitContentTypeLength(s.contentTypeHeaderLimitEnabled, handler)
	handler = limitURLLength(s.maximumURLLength, s.renderURLTooLong, handler)

	if allowedOrigins := *s.platform.Config().ServiceSettings.AllowCorsFrom; allowedOrigins != "" {
		exposedCorsHeaders := *s.platform.Config().ServiceSettings.CorsExposedHeaders
		allowCredentials := *s.platform.Config().ServiceSettings.CorsAllowCredentials
		debug := *s.platform.Config().ServiceSettings.CorsDebug
		corsWrapper := cors.New(cors.Options{
			AllowedOrigins:   strings.Fields(allowedOrigins),
			AllowedMethods:   corsAllowedMethods,
			AllowedHeaders:   []string{"*"},
			ExposedHeaders:   strings.Fields(exposedCorsHeaders),
			MaxAge:           86400,
			AllowCredentials: allowCredentials,
			Debug:            debug,
		})

		// If we have debugging of CORS turned on then forward messages to logs
		if debug {
			corsWrapper.Log = s.Log().With(mlog.String("source", "cors")).StdLogger(mlog.LvlDebug)
		}

		handler = corsWrapper.Handler(handler)
	}

	if *s.platform.Config().RateLimitSettings.Enable {
		mlog.Info("RateLimiter is enabled")

		rateLimiter, err2 := NewRateLimiter(&s.platform.Config().RateLimitSettings, s.platform.Config().ServiceSettings.TrustedProxyIPHeader)
		if err2 != nil {
			return err2
		}

		s.RateLimiter = rateLimiter
		if s.probeListenAddr == "" {
			handler = bypassRateLimitForProbes(rateLimiter.RateLimitHandler(handler), handler)
		} else {
			handler = rateLimiter.RateLimitHandler(handler)
		}
	}

	// Creating a logger for logging errors from http.Server at error level
	errStdLog := s.Log().With(mlog.String("source", "httpserver")).StdLogger(mlog.LvlError)

	readTimeout := time.Duration(*s.platform.Config().ServiceSettings.ReadTimeout) * time.Second
	writeTimeout := time.Duration(*s.platform.Config().ServiceSettings.WriteTimeout) * time.Second
	idleTimeout := time.Duration(*s.platform.Config().ServiceSettings.IdleTimeout) * time.Second

	s.Server = &http.Server{
		Handler:      handler,
		ReadTimeout:  readTimeout,
		WriteTimeout: writeTimeout,
		IdleTimeout:  idleTimeout,
		ErrorLog:     errStdLog,
	}

	addr := *s.platform.Config().ServiceSettings.ListenAddress
	if addr == "" {
		if *s.platform.Config().ServiceSettings.ConnectionSecurity == model.ConnSecurityTLS {
			addr = ":https"
		} else {
			addr = ":http"
		}
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return errors.Wrapf(err, i18n.T("api.server.start_server.starting.critical"), err)
	}
	s.ListenAddr = listener.Addr().(*net.TCPAddr)

	logListeningPort := fmt.Sprintf("Server is listening on %v", listener.Addr().String())
	mlog.Info(logListeningPort, mlog.String("address", listener.Addr().String()))

	m := s.newLetsEncryptManager()

	if *s.platform.Config().ServiceSettings.Forward80To443 {
		if host, port, err := net.SplitHostPort(addr); err != nil {
			mlog.Error("Unable to setup forwarding", mlog.Err(err))
		} else if port != "443" {
			return fmt.Errorf(i18n.T("api.server.start_server.forward80to443.enabled_but_listening_on_wrong_port"), port)
		} else {
			httpListenAddress := net.JoinHostPort(host, "http")

			if *s.platform.Config().ServiceSettings.UseLetsEncrypt {
				server := &http.Server{
					Addr:         httpListenAddress,
					Handler:      limitURLLength(s.maximumURLLength, renderURLTooLongText, m.HTTPHandler(nil)),
					ReadTimeout:  readTimeout,
					WriteTimeout: writeTimeout,
					IdleTimeout:  idleTimeout,
					ErrorLog:     s.Log().With(mlog.String("source", "le_forwarder_server")).StdLogger(mlog.LvlError),
				}
				go func() {
					if err := server.ListenAndServe(); err != nil {
						mlog.Error("Failed to serve redirect from port 80 to 443 with autocert ", mlog.Err(err))
					}
				}()
			} else {
				go func() {
					redirectListener, err := net.Listen("tcp", httpListenAddress)
					if err != nil {
						mlog.Error("Unable to setup forwarding", mlog.Err(err))
						return
					}
					defer redirectListener.Close()

					server := &http.Server{
						Handler:      limitURLLength(s.maximumURLLength, renderURLTooLongText, http.HandlerFunc(handleHTTPRedirect)),
						ReadTimeout:  readTimeout,
						WriteTimeout: writeTimeout,
						IdleTimeout:  idleTimeout,
						ErrorLog:     s.Log().With(mlog.String("source", "forwarder_server")).StdLogger(mlog.LvlError),
					}
					if err := server.Serve(redirectListener); err != nil {
						mlog.Error("Failed to serve redirect from port 80 to 443", mlog.Err(err))
					}
				}()
			}
		}
	} else if *s.platform.Config().ServiceSettings.UseLetsEncrypt {
		return errors.New(i18n.T("api.server.start_server.forward80to443.disabled_while_using_lets_encrypt"))
	}

	s.didFinishListen = make(chan struct{})
	go func() {
		var err error
		if *s.platform.Config().ServiceSettings.ConnectionSecurity == model.ConnSecurityTLS {
			tlsConfig := &tls.Config{}

			switch *s.platform.Config().ServiceSettings.TLSMinVer {
			case "1.0":
				tlsConfig.MinVersion = tls.VersionTLS10
			case "1.1":
				tlsConfig.MinVersion = tls.VersionTLS11
			case "1.3":
				tlsConfig.MinVersion = tls.VersionTLS13
			default:
				tlsConfig.MinVersion = tls.VersionTLS12
			}

			defaultCiphers := []uint16{
				tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
				tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
				tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
				tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
				tls.TLS_RSA_WITH_AES_128_GCM_SHA256,
				tls.TLS_RSA_WITH_AES_256_GCM_SHA384,
			}

			if len(s.platform.Config().ServiceSettings.TLSOverwriteCiphers) == 0 {
				tlsConfig.CipherSuites = defaultCiphers
			} else {
				var cipherSuites []uint16
				for _, cipher := range s.platform.Config().ServiceSettings.TLSOverwriteCiphers {
					value, ok := model.ServerTLSSupportedCiphers[cipher]

					if !ok {
						mlog.Warn("Unsupported cipher passed", mlog.String("cipher", cipher))
						continue
					}

					cipherSuites = append(cipherSuites, value)
				}

				if len(cipherSuites) == 0 {
					mlog.Warn("No supported ciphers passed, fallback to default cipher suite")
					cipherSuites = defaultCiphers
				}

				tlsConfig.CipherSuites = cipherSuites
			}

			if *s.platform.Config().ServiceSettings.UseLetsEncrypt {
				tlsConfig.GetCertificate = m.GetCertificate
				tlsConfig.NextProtos = append(tlsConfig.NextProtos, "h2")
			} else {
				// Loaded here rather than by ServeTLS so that the Support Packet can report the certificate being served.
				var cert tls.Certificate
				cert, err = tls.LoadX509KeyPair(*s.platform.Config().ServiceSettings.TLSCertFile, *s.platform.Config().ServiceSettings.TLSKeyFile)
				tlsConfig.Certificates = []tls.Certificate{cert}
				s.platform.SetTLSCertificate(cert.Leaf)
			}

			if err == nil {
				s.Server.TLSConfig = tlsConfig
				err = s.Server.ServeTLS(listener, "", "")
			}
		} else {
			err = s.Server.Serve(listener)
		}

		if err != nil && err != http.ErrServerClosed {
			mlog.Fatal("Error starting server", mlog.Err(err))
			time.Sleep(time.Second)
		}

		close(s.didFinishListen)
	}()

	if *s.platform.Config().ServiceSettings.EnableLocalMode {
		if err := s.startLocalModeServer(); err != nil {
			mlog.Fatal(err.Error())
		}
	}

	if s.dbReadiness != nil {
		s.dbReadiness.Start()
	}
	s.started.Store(true)

	return nil
}

func (s *Server) startLocalModeServer() error {
	// The URL length limit is deliberately not applied here: the socket is only reachable
	// by an administrator with host access, and no browser consumes these responses.
	s.localModeServer = &http.Server{
		Handler: s.LocalRouter,
	}

	socket := *s.platform.Config().ServiceSettings.LocalModeSocketLocation
	if err := os.RemoveAll(socket); err != nil {
		return errors.Wrapf(err, i18n.T("api.server.start_server.starting.critical"), err)
	}

	unixListener, err := net.Listen("unix", socket)
	if err != nil {
		return errors.Wrapf(err, i18n.T("api.server.start_server.starting.critical"), err)
	}
	if err = os.Chmod(socket, 0600); err != nil {
		return errors.Wrapf(err, i18n.T("api.server.start_server.starting.critical"), err)
	}

	go func() {
		err = s.localModeServer.Serve(unixListener)
		if err != nil && err != http.ErrServerClosed {
			mlog.Fatal("Error starting unix socket server", mlog.Err(err))
		}
	}()
	return nil
}

func (s *Server) stopLocalModeServer() {
	if s.localModeServer != nil {
		s.localModeServer.Close()
	}
}

func (a *App) OriginChecker() func(*http.Request) bool {
	if allowed := *a.Config().ServiceSettings.AllowCorsFrom; allowed != "" {
		if allowed != "*" {
			siteURL, err := url.Parse(*a.Config().ServiceSettings.SiteURL)
			if err == nil {
				siteURL.Path = ""
				allowed += " " + siteURL.String()
			}
		}

		return utils.OriginChecker(allowed)
	}

	// Overriding the default origin checker
	return func(r *http.Request) bool {
		origin := r.Header["Origin"]
		if len(origin) == 0 {
			return true
		}
		if origin[0] == "null" {
			return false
		}
		u, err := url.Parse(origin[0])
		if err != nil {
			return false
		}

		// To maintain the case where siteURL is not set.
		if *a.Config().ServiceSettings.SiteURL == "" {
			return strings.EqualFold(u.Host, r.Host)
		}
		siteURL, err := url.Parse(*a.Config().ServiceSettings.SiteURL)
		if err != nil {
			return false
		}
		return strings.EqualFold(u.Host, siteURL.Host) && strings.EqualFold(u.Scheme, siteURL.Scheme)
	}
}

func (s *Server) checkPushNotificationServerURL() {
	notificationServer := *s.platform.Config().EmailSettings.PushNotificationServer
	if strings.HasPrefix(notificationServer, "http://") {
		mlog.Warn("Your push notification server is configured with HTTP. For improved security, update to HTTPS in your configuration.")
	}
}

func runSecurityJob(s *Server) {
	doSecurity(s)
	model.CreateRecurringTask("Security", func() {
		doSecurity(s)
	}, time.Hour*4)
}

func runTokenCleanupJob(s *Server) {
	doTokenCleanup(s)
	model.CreateRecurringTask("Token Cleanup", func() {
		doTokenCleanup(s)
	}, time.Hour*1)
}

func runCommandWebhookCleanupJob(s *Server) {
	doCommandWebhookCleanup(s)
	model.CreateRecurringTask("Command Hook Cleanup", func() {
		doCommandWebhookCleanup(s)
	}, time.Hour*1)
}

func runSessionCleanupJob(s *Server) {
	doSessionCleanup(s)
	model.CreateRecurringTask("Session Cleanup", func() {
		doSessionCleanup(s)
	}, time.Hour*24)
}

func runJobsCleanupJob(s *Server) {
	doJobsCleanup(s)
	model.CreateRecurringTask("Job Cleanup", func() {
		doJobsCleanup(s)
	}, time.Hour*24)
}

func runConfigCleanupJob(s *Server) {
	doConfigCleanup(s)
	model.CreateRecurringTask("Configuration Cleanup", func() {
		doConfigCleanup(s)
	}, time.Hour*24)
}

func (s *Server) runLicenseExpirationCheckJob() {
	s.doLicenseExpirationCheck()
	model.CreateRecurringTask("License Expiration Check", func() {
		s.doLicenseExpirationCheck()
	}, time.Hour*24)
}

func runReportToAWSMeterJob(s *Server) {
	model.CreateRecurringTask("Collect and send usage report to AWS Metering Service", func() {
		doReportUsageToAWSMeteringService(s)
	}, time.Hour*model.AwsMeteringReportInterval)
}

func doReportUsageToAWSMeteringService(s *Server) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*s.platform.Config().ServiceSettings.AWSMeteringTimeoutSeconds)*time.Second)
	defer cancel()

	awsMeter := awsmeter.New(ctx, s.Store(), s.platform.Config())
	if awsMeter == nil {
		mlog.Error("Cannot obtain instance of AWS Metering Service.")
		return
	}

	dimensions := []string{model.AwsMeteringDimensionUsageHrs}
	reports := awsMeter.GetUserCategoryUsage(dimensions, time.Now().UTC(), time.Now().Add(-model.AwsMeteringReportInterval*time.Hour).UTC())

	if err := awsMeter.ReportUserCategoryUsage(ctx, reports); err != nil {
		mlog.Error("Failed to report usage to AWS Metering Service", mlog.Err(err))
	}
}

func doSecurity(s *Server) {
	s.DoSecurityUpdateCheck()
}

// Reports activated user count to the CWS every 24 hours
func runCloudUserCountReportJob(s *Server) {
	model.CreateRecurringTask("Report user count for cloud subscription", func() {
		s.doReportUserCountForCloudSubscriptionJob()
	}, time.Hour*24)
}

func doTokenCleanup(s *Server) {
	expiry := model.GetMillis() - model.MaxTokenExipryTime

	mlog.Debug("Cleaning up token store.")

	s.Store().Token().Cleanup(expiry)
}

func doCommandWebhookCleanup(s *Server) {
	s.Store().CommandWebhook().Cleanup()
}

const (
	sessionsCleanupBatchSize = 1000
	jobsCleanupBatchSize     = 1000
)

func doSessionCleanup(s *Server) {
	mlog.Debug("Cleaning up session store.")
	err := s.Store().Session().Cleanup(model.GetMillis(), sessionsCleanupBatchSize)
	if err != nil {
		mlog.Warn("Error while cleaning up sessions", mlog.Err(err))
	}
}

func doJobsCleanup(s *Server) {
	if *s.platform.Config().JobSettings.CleanupJobsThresholdDays < 0 {
		return
	}
	mlog.Debug("Cleaning up jobs store.")

	dur := time.Duration(*s.platform.Config().JobSettings.CleanupJobsThresholdDays) * time.Hour * 24
	expiry := model.GetMillisForTime(time.Now().Add(-dur))
	err := s.Store().Job().Cleanup(expiry, jobsCleanupBatchSize)
	if err != nil {
		mlog.Warn("Error while cleaning up jobs", mlog.Err(err))
	}
}

func doConfigCleanup(s *Server) {
	if *s.platform.Config().JobSettings.CleanupConfigThresholdDays < 0 || !config.IsDatabaseDSN(s.platform.DescribeConfig()) {
		return
	}
	mlog.Info("Cleaning up configuration store.")

	if err := s.platform.CleanUpConfig(); err != nil {
		mlog.Warn("Error while cleaning up configurations", mlog.Err(err))
	}
}

func (s *Server) HandleMetrics(route string, h http.Handler) {
	s.platform.HandleMetrics(route, h)
}

func (s *Server) sendLicenseUpForRenewalEmail(users map[string]*model.User, license *model.License) error {
	key := model.LicenseUpForRenewalEmailSent + license.Id
	if _, err := s.Store().System().GetByName(key); err == nil {
		// return early because the key already exists and that means we already executed the code below to send email successfully
		return nil
	}

	daysToExpiration := license.DaysToExpiration()

	// we want to at least have one email sent out to an admin
	countNotOks := 0

	for _, user := range users {
		if err := s.EmailService.SendLicenseUpForRenewalEmail(user.Email, user.Locale, daysToExpiration); err != nil {
			mlog.Error("Error sending license up for renewal email to", mlog.String("user_email", user.Email), mlog.Err(err))
			countNotOks++
		}
	}

	// if not even one admin got an email, we consider that this operation errored
	if countNotOks == len(users) {
		return model.NewAppError("s.sendLicenseUpForRenewalEmail", "api.server.license_up_for_renewal.error_sending_email", nil, "", http.StatusInternalServerError)
	}

	system := model.System{
		Name:  key,
		Value: "true",
	}

	if err := s.Store().System().Save(&system); err != nil {
		mlog.Debug("Failed to mark license up for renewal email sending as completed.", mlog.Err(err))
	}

	return nil
}

func (s *Server) doReportUserCountForCloudSubscriptionJob() {
	s.LoadLicense()

	if !s.License().IsCloud() {
		return
	}

	mlog.Debug("Reporting daily user count for cloud subscription.")

	appInstance := New(ServerConnector(s.Channels()))

	_, err := appInstance.SendSubscriptionHistoryEvent("")
	if err != nil {
		mlog.Error("an error occurred during daily user count reporting", mlog.Err(err))
	}

	mlog.Debug("Daily user count reported for cloud subscription.")
}

func (s *Server) doLicenseExpirationCheck() {
	s.LoadLicense()

	// This takes care of a rare edge case reported here https://mattermost.atlassian.net/browse/MM-40962
	// To reproduce that case locally, attach a license to a server that was started with enterprise enabled
	// Then restart using BUILD_ENTERPRISE=false make restart-server to enter Team Edition
	if model.BuildEnterpriseReady != "true" {
		mlog.Debug("Skipping license expiration check because no license is expected on Team Edition")
		return
	}

	license := s.License()

	if license == nil {
		mlog.Debug("License cannot be found.")
		return
	}

	if license.IsCloud() || license.IsMattermostEntry() {
		return
	}

	users, err := s.Store().User().GetSystemAdminProfiles()
	if err != nil {
		mlog.Error("Failed to get system admins for license expired message from Mattermost.")
		return
	}

	if license.IsWithinExpirationPeriod() {
		err = s.sendLicenseUpForRenewalEmail(users, license)
		if err != nil {
			mlog.Debug(err.Error())
		}
		return
	}

	if !license.IsPastGracePeriod() {
		mlog.Debug("License is not past the grace period.")
		return
	}

	// send email to admin(s)
	for _, user := range users {
		if user.Email == "" {
			mlog.Error("Invalid system admin email.", mlog.String("user_email", user.Email))
			continue
		}

		mlog.Debug("Sending license expired email.", mlog.String("user_email", user.Email))
		if err := s.SendRemoveExpiredLicenseEmail(user.Email, user.Locale); err != nil {
			mlog.Error("Error while sending the license expired email.", mlog.String("user_email", user.Email), mlog.Err(err))
		}
	}

	// remove the license
	if appErr := s.RemoveLicense(); appErr != nil {
		mlog.Error("Error while removing the license.", mlog.Err(appErr))
	}
}

func (s *Server) SendRemoveExpiredLicenseEmail(email, locale string) error {
	if err := s.EmailService.SendRemoveExpiredLicenseEmail(email, locale); err != nil {
		return model.NewAppError("SendRemoveExpiredLicenseEmail", "api.license.remove_expired_license.failed.error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	return nil
}

func (s *Server) FileBackend() filestore.FileBackend {
	return s.platform.FileBackend()
}

func (s *Server) ExportFileBackend() filestore.FileBackend {
	return s.platform.ExportFileBackend()
}

func (s *Server) TotalWebsocketConnections() int {
	return s.Platform().TotalWebsocketConnections()
}

func (ch *Channels) ClientConfigHash() string {
	return ch.srv.Platform().ClientConfigHash()
}

func (s *Server) initJobs() {
	s.Jobs = jobs.NewJobServer(s.platform, s.Store(), s.GetMetrics(), s.Log(), s.platform.Publish, jobReadPermission)

	if jobsDataRetentionJobInterface != nil {
		builder := jobsDataRetentionJobInterface(s)
		s.Jobs.RegisterJobType(model.JobTypeDataRetention, builder.MakeWorker(), builder.MakeScheduler())
	}

	if jobsMessageExportJobInterface != nil {
		builder := jobsMessageExportJobInterface(s)
		s.Jobs.RegisterJobType(model.JobTypeMessageExport, builder.MakeWorker(), builder.MakeScheduler())
	}

	if jobsElasticsearchAggregatorInterface != nil {
		builder := jobsElasticsearchAggregatorInterface(s)
		s.Jobs.RegisterJobType(model.JobTypeElasticsearchPostAggregation, builder.MakeWorker(), builder.MakeScheduler())
	}

	if jobsElasticsearchIndexerInterface != nil {
		builder := jobsElasticsearchIndexerInterface(s)
		s.Jobs.RegisterJobType(model.JobTypeElasticsearchPostIndexing, builder.MakeWorker(), nil)
	}

	if jobsLdapSyncInterface != nil {
		builder := jobsLdapSyncInterface(New(ServerConnector(s.Channels())))
		s.Jobs.RegisterJobType(model.JobTypeLdapSync, builder.MakeWorker(), builder.MakeScheduler())
	}

	if jobsAccessControlSyncJobInterface != nil {
		builder := jobsAccessControlSyncJobInterface(s)
		s.Jobs.RegisterJobType(model.JobTypeAccessControlSync, builder.MakeWorker(), builder.MakeScheduler())
	}

	if jobsAccessControlTeamSyncJobInterface != nil {
		builder := jobsAccessControlTeamSyncJobInterface(s)
		s.Jobs.RegisterJobType(model.JobTypeAccessControlTeamSync, builder.MakeWorker(), builder.MakeScheduler())
	}

	if pushProxyInterface != nil {
		builder := pushProxyInterface(New(ServerConnector(s.Channels())))
		s.Jobs.RegisterJobType(model.JobTypePushProxyAuth, builder.MakeWorker(), builder.MakeScheduler())
	}

	if s.AutoTranslation != nil {
		s.Jobs.RegisterJobType(model.JobTypeAutoTranslationRecovery,
			s.AutoTranslation.MakeWorker(),
			s.AutoTranslation.MakeScheduler())
	}

	s.Jobs.RegisterJobType(
		model.JobTypeMigrations,
		migrations.MakeWorker(s.Jobs, s.Store()),
		migrations.MakeScheduler(s.Jobs, s.Store()),
	)

	s.Jobs.RegisterJobType(
		model.JobTypePlugins,
		plugins.MakeWorker(s.Jobs, New(ServerConnector(s.Channels()))),
		plugins.MakeScheduler(s.Jobs),
	)

	s.Jobs.RegisterJobType(
		model.JobTypeExpiryNotify,
		expirynotify.MakeWorker(s.Jobs, New(ServerConnector(s.Channels())).NotifySessionsExpired),
		expirynotify.MakeScheduler(s.Jobs),
	)

	s.Jobs.RegisterJobType(
		model.JobTypeProductNotices,
		product_notices.MakeWorker(s.Jobs, New(ServerConnector(s.Channels()))),
		product_notices.MakeScheduler(s.Jobs),
	)

	s.Jobs.RegisterJobType(
		model.JobTypeImportProcess,
		import_process.MakeWorker(s.Jobs, New(ServerConnector(s.Channels()))),
		nil,
	)

	s.Jobs.RegisterJobType(
		model.JobTypeImportDelete,
		import_delete.MakeWorker(s.Jobs, New(ServerConnector(s.Channels())), s.Store()),
		import_delete.MakeScheduler(s.Jobs),
	)

	s.Jobs.RegisterJobType(
		model.JobTypeS3PathMigration,
		s3_path_migration.MakeWorker(s.Jobs, s.Store(), s.FileBackend()),
		nil)

	s.Jobs.RegisterJobType(
		model.JobTypeDeleteEmptyDraftsMigration,
		delete_empty_drafts_migration.MakeWorker(s.Jobs, s.Store(), New(ServerConnector(s.Channels()))),
		nil)

	s.Jobs.RegisterJobType(
		model.JobTypeDeleteOrphanDraftsMigration,
		delete_orphan_drafts_migration.MakeWorker(s.Jobs, s.Store(), New(ServerConnector(s.Channels()))),
		nil)

	s.Jobs.RegisterJobType(
		model.JobTypeExportDelete,
		export_delete.MakeWorker(s.Jobs, New(ServerConnector(s.Channels()))),
		export_delete.MakeScheduler(s.Jobs),
	)

	s.Jobs.RegisterJobType(
		model.JobTypeExportProcess,
		export_process.MakeWorker(s.Jobs, New(ServerConnector(s.Channels()))),
		nil,
	)

	s.Jobs.RegisterJobType(
		model.JobTypeActiveUsers,
		active_users.MakeWorker(s.Jobs, s.Store(), func() einterfaces.MetricsInterface { return s.GetMetrics() }),
		active_users.MakeScheduler(s.Jobs),
	)

	s.Jobs.RegisterJobType(
		model.JobTypeMobileSessionMetadata,
		mobile_session_metadata.MakeWorker(s.Jobs, s.Store(), func() einterfaces.MetricsInterface { return s.GetMetrics() }),
		mobile_session_metadata.MakeScheduler(s.Jobs),
	)

	s.Jobs.RegisterJobType(
		model.JobTypeResendInvitationEmail,
		resend_invitation_email.MakeWorker(s.Jobs, New(ServerConnector(s.Channels())), s.Store()),
		nil,
	)

	s.Jobs.RegisterJobType(
		model.JobTypeExtractContent,
		extract_content.MakeWorker(s.Jobs, New(ServerConnector(s.Channels())), s.Store()),
		extract_content.MakeScheduler(s.Jobs),
	)

	s.Jobs.RegisterJobType(
		model.JobTypeLastAccessiblePost,
		last_accessible_post.MakeWorker(s.Jobs, s.License(), New(ServerConnector(s.Channels()))),
		last_accessible_post.MakeScheduler(s.Jobs, s.License()),
	)

	s.Jobs.RegisterJobType(
		model.JobTypeUpgradeNotifyAdmin,
		notify_admin.MakeUpgradeNotifyWorker(s.Jobs, s.License(), New(ServerConnector(s.Channels()))),
		notify_admin.MakeScheduler(s.Jobs, s.License(), model.JobTypeUpgradeNotifyAdmin),
	)

	s.Jobs.RegisterJobType(
		model.JobTypeTrialNotifyAdmin,
		notify_admin.MakeTrialNotifyWorker(s.Jobs, s.License(), New(ServerConnector(s.Channels()))),
		notify_admin.MakeScheduler(s.Jobs, s.License(), model.JobTypeTrialNotifyAdmin),
	)

	s.Jobs.RegisterJobType(
		model.JobTypePostPersistentNotifications,
		post_persistent_notifications.MakeWorker(s.Jobs, New(ServerConnector(s.Channels()))),
		post_persistent_notifications.MakeScheduler(s.Jobs, func() *model.License { return s.License() }),
	)

	s.Jobs.RegisterJobType(
		model.JobTypeInstallPluginNotifyAdmin,
		notify_admin.MakeInstallPluginNotifyWorker(s.Jobs, New(ServerConnector(s.Channels()))),
		notify_admin.MakeInstallPluginScheduler(s.Jobs, s.License(), model.JobTypeInstallPluginNotifyAdmin),
	)

	// No framework worker: app servers run health_check in their own worker set because
	// job servers don't join the cluster, see Channels.startHealthCheckWorkers.
	s.Jobs.RegisterJobType(model.JobTypeHealthCheck, nil, health_check.MakeScheduler(s.Jobs, s.License))

	s.Jobs.RegisterJobType(
		model.JobTypeCleanupDesktopTokens,
		cleanup_desktop_tokens.MakeWorker(s.Jobs),
		cleanup_desktop_tokens.MakeScheduler(s.Jobs),
	)

	s.Jobs.RegisterJobType(
		model.JobTypeCleanupExpiredAccessTokens,
		cleanup_expired_access_tokens.MakeWorker(s.Jobs, s.platform.ClearUserSessionCache, New(ServerConnector(s.Channels())).NotifyExpiredAccessTokensDeleted),
		cleanup_expired_access_tokens.MakeScheduler(s.Jobs),
	)

	s.Jobs.RegisterJobType(
		model.JobTypeNotifyExpiringAccessTokens,
		notify_expiring_access_tokens.MakeWorker(s.Jobs, New(ServerConnector(s.Channels())).NotifyExpiringAccessTokens),
		notify_expiring_access_tokens.MakeScheduler(s.Jobs),
	)

	s.Jobs.RegisterJobType(
		model.JobTypeRefreshMaterializedViews,
		refresh_materialized_views.MakeWorker(s.Jobs, *s.platform.Config().SqlSettings.DriverName),
		refresh_materialized_views.MakeScheduler(s.Jobs, *s.platform.Config().SqlSettings.DriverName),
	)

	s.Jobs.RegisterJobType(
		model.JobTypeExportUsersToCSV,
		export_users_to_csv.MakeWorker(s.Jobs, s.Store(), New(ServerConnector(s.Channels()))),
		nil,
	)

	s.Jobs.RegisterJobType(
		model.JobTypeExportPasskeyCoverage,
		export_passkey_coverage.MakeWorker(s.Jobs, s.Store(), New(ServerConnector(s.Channels()))),
		nil,
	)

	s.Jobs.RegisterJobType(
		model.JobTypeDeleteDmsPreferencesMigration,
		delete_dms_preferences_migration.MakeWorker(s.Jobs, s.Store(), New(ServerConnector(s.Channels()))),
		nil)

	s.Jobs.RegisterJobType(
		model.JobTypeRecap,
		recap.MakeWorker(s.Jobs, s.Store(), New(ServerConnector(s.Channels()))),
		nil,
	)

	s.Jobs.RegisterJobType(
		model.JobTypeScheduledRecap,
		scheduled_recap.MakeWorker(s.Jobs, s.Store(), New(ServerConnector(s.Channels()))),
		scheduled_recap.MakeScheduler(s.Jobs, s.Store()),
	)

	s.Jobs.RegisterJobType(
		model.JobTypeDeleteExpiredPosts,
		delete_expired_posts.MakeWorker(s.Jobs, s.Store(), New(ServerConnector(s.Channels()))),
		delete_expired_posts.MakeScheduler(s.Jobs),
	)

	s.platform.Jobs = s.Jobs
}

// ServerId returns the unique identifier for an installation of Mattermost servers.
//
// It is also known as the "telemetry id" or the "diagnostic id". Once generated
// on first start, the value is persisted to the database and should remain static
// for the lifetime of the installation.
//
// Only one server in a cluster will succeed in writing to the database on first
// start, after which the other servers will converge on the same value.
func (s *Server) ServerId() string {
	if s.telemetryService != nil && s.telemetryService.ServerID != "" {
		return s.telemetryService.ServerID
	}

	prop, err := s.Store().System().GetByNameWithContext(
		store.RequestContextWithMaster(request.EmptyContext(s.Log())),
		model.SystemServerId,
	)
	if err != nil {
		return ""
	}
	return prop.Value
}

func (s *Server) HTTPService() httpservice.HTTPService {
	return s.httpService
}

// GetStore returns the server's Store. Exposing via a method
// allows interfaces to be created with subsets of server APIs.
func (s *Server) GetStore() store.Store {
	return s.Store()
}

// GetRemoteClusterService returns the `RemoteClusterService` instantiated by the server.
// May be nil if the service is not enabled via license.
func (s *Server) GetRemoteClusterService() remotecluster.RemoteClusterServiceIFace {
	s.serviceMux.RLock()
	defer s.serviceMux.RUnlock()
	return s.remoteClusterService
}

// GetSharedChannelSyncService returns the `SharedChannelSyncService` instantiated by the server.
// May be nil if the service is not enabled via license.
func (s *Server) GetSharedChannelSyncService() SharedChannelServiceIFace {
	s.serviceMux.RLock()
	defer s.serviceMux.RUnlock()
	return s.sharedChannelService
}

// GetMetrics returns the server's Metrics interface. Exposing via a method
// allows interfaces to be created with subsets of server APIs.
func (s *Server) GetMetrics() einterfaces.MetricsInterface {
	if s.platform == nil {
		return nil
	}
	return s.platform.Metrics()
}

func (s *Server) GetCluster() einterfaces.ClusterInterface {
	return s.platform.Cluster()
}

// setSharedChannelSyncService sets the `SharedChannelSyncService` to be used by the server.
// For testing only.
func (s *Server) SetSharedChannelSyncService(sharedChannelService SharedChannelServiceIFace) {
	s.serviceMux.Lock()
	defer s.serviceMux.Unlock()
	s.sharedChannelService = sharedChannelService
	s.platform.SetSharedChannelService(sharedChannelService)
}

func (s *Server) GetProfileImage(user *model.User) ([]byte, bool, *model.AppError) {
	if *s.platform.Config().FileSettings.DriverName == "" {
		img, appErr := s.GetDefaultProfileImage(user)
		if appErr != nil {
			return nil, false, appErr
		}
		return img, false, nil
	}

	path := getProfileImagePath(user.Id)

	data, err := s.ReadFile(path)
	if err != nil {
		img, appErr := s.GetDefaultProfileImage(user)
		if appErr != nil {
			return nil, false, appErr
		}

		if user.LastPictureUpdate == 0 {
			if _, err := s.writeFile(bytes.NewReader(img), path); err != nil {
				return nil, false, err
			}
		}
		return img, true, nil
	}

	return data, false, nil
}

func (s *Server) GetDefaultProfileImage(user *model.User) ([]byte, *model.AppError) {
	img, err := s.userService.GetDefaultProfileImage(user)
	if err != nil {
		switch {
		case errors.Is(err, users.DefaultFontError):
			return nil, model.NewAppError("GetDefaultProfileImage", "api.user.create_profile_image.default_font.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		case errors.Is(err, users.UserInitialsError):
			return nil, model.NewAppError("GetDefaultProfileImage", "api.user.create_profile_image.initial.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		default:
			return nil, model.NewAppError("GetDefaultProfileImage", "api.user.create_profile_image.encode.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
	}

	return img, nil
}

func (s *Server) ReadFile(path string) ([]byte, *model.AppError) {
	result, nErr := s.FileBackend().ReadFile(path)
	if nErr != nil {
		return nil, model.NewAppError("ReadFile", "api.file.read_file.app_error", nil, "", http.StatusInternalServerError).Wrap(nErr)
	}
	return result, nil
}

// clusterTask is a recurring task scheduled on every node, where each run takes a cluster-wide
// mutex so that no two nodes run it at the same time.
//
// Nodes running a release from before the mutex run these tasks on the leader without taking it,
// so each run also requires leadership while a rolling upgrade or rollback can mix them with this
// release. Remove the leader check in v13 or later.
type clusterTask struct {
	mut     sync.Mutex
	task    *model.ScheduledTask
	cancel  context.CancelFunc
	stopped bool
}

// start schedules fn, guarded by isLeader and the mutex named key, unless the task has been
// stopped or started. fn's context is canceled when the task stops.
func (t *clusterTask) start(api cluster.MutexPluginAPI, isLeader func() bool, key string, fn func(ctx context.Context), schedule func(run func()) *model.ScheduledTask) error {
	mutex, err := cluster.NewMutex(api, key)
	if err != nil {
		return err
	}

	t.mut.Lock()
	defer t.mut.Unlock()
	if t.stopped || t.task != nil {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.cancel = cancel
	t.task = schedule(func() {
		if isLeader() {
			runLocked(api, key, mutex, func() { fn(ctx) })
		}
	})
	return nil
}

// stop cancels the task for good, canceling the context of a run in progress and waiting for it
// to return.
func (t *clusterTask) stop() {
	t.mut.Lock()
	defer t.mut.Unlock()
	t.stopped = true
	if t.cancel != nil {
		t.cancel()
	}
	if t.task != nil {
		t.task.Cancel()
		t.task = nil
	}
}

// runLocked runs fn if it can take mutex, named key, reporting whether it did.
func runLocked(api cluster.MutexPluginAPI, key string, mutex *cluster.Mutex, fn func()) bool {
	locked, err := mutex.TryLock()
	if err != nil {
		api.LogError("Failed to lock cluster task mutex", "key", key, "err", err)
		return false
	} else if !locked {
		return false
	}
	defer mutex.Unlock()

	fn()
	return true
}

func runClusterTasks(a *App) {
	rctx := request.EmptyContext(a.Log())
	api := serverMutexAPI{a: a}

	startTask := func(t *clusterTask, key string, fn func(ctx context.Context), schedule func(run func()) *model.ScheduledTask) {
		if err := t.start(api, a.IsLeader, key, fn, schedule); err != nil {
			a.Log().Error("Failed to start cluster task", mlog.String("key", key), mlog.Err(err))
		}
	}

	startTask(&a.ch.dndTask, "cluster_task_unset_dnd_statuses", func(context.Context) { a.UpdateDNDStatusOfUsers() }, func(run func()) *model.ScheduledTask {
		return model.CreateRecurringTaskFromNextIntervalTime("Unset DND Statuses", run, model.DNDExpiryInterval)
	})

	startTask(&a.ch.postReminderTask, "cluster_task_post_reminders", func(context.Context) { a.CheckPostReminders(rctx) }, func(run func()) *model.ScheduledTask {
		return model.CreateRecurringTaskFromNextIntervalTime("Check Post reminders", run, 5*time.Minute)
	})

	startTask(&a.ch.scheduledPostTask, "cluster_task_scheduled_posts", func(context.Context) { a.ProcessScheduledPosts(rctx) }, func(run func()) *model.ScheduledTask {
		jobInterval := scheduledPostJobInterval
		if *a.Config().ServiceSettings.EnableTesting {
			jobInterval = debugScheduledPostJobInterval
		}
		return model.CreateRecurringTaskFromNextIntervalTime("Process Scheduled Posts", run, jobInterval)
	})

	startTask(&a.ch.inviteReminderTask, "cluster_task_invite_reminders", func(ctx context.Context) { a.SendDueInviteReminders(rctx.WithContext(ctx)) }, func(run func()) *model.ScheduledTask {
		return model.CreateRecurringTaskFromNextIntervalTime("Send Invite Reminders", run, inviteReminderCheckInterval)
	})
}

func (a *App) GetAppliedSchemaMigrations() ([]model.AppliedMigration, *model.AppError) {
	table, err := a.Srv().Store().GetAppliedMigrations()
	if err != nil {
		return nil, model.NewAppError("GetDBSchemaTable", "api.file.read_file.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return table, nil
}

// Expose platform service from server, this should be replaced with server itself in time.
func (s *Server) Platform() *platform.PlatformService {
	return s.platform
}

func (s *Server) Log() *mlog.Logger {
	return s.platform.Logger()
}

func emailBatchingSettingChanged(oldCfg, newCfg *model.Config) bool {
	if oldCfg == nil || newCfg == nil {
		return true
	}
	return model.SafeDereference(oldCfg.EmailSettings.EnableEmailBatching) !=
		model.SafeDereference(newCfg.EmailSettings.EnableEmailBatching) ||
		model.SafeDereference(oldCfg.EmailSettings.EmailBatchingInterval) !=
			model.SafeDereference(newCfg.EmailSettings.EmailBatchingInterval)
}
