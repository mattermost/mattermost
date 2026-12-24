// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"archive/zip"
	"io"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/goccy/go-yaml"
	"github.com/hashicorp/go-multierror"
	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/public/utils/timeutils"
	"github.com/mattermost/mattermost/server/v8/channels/app/platform"
	"github.com/mattermost/mattermost/server/v8/config"
)

const (
	// supportPacketConfigHistoryMaxAge is how far back the Support Packet lists saved
	// configurations. The history is kept forever by default, and older changes are rarely
	// related to the problem the packet is for.
	supportPacketConfigHistoryMaxAge = 14 * 24 * time.Hour

	// supportPacketConfigHistoryLimit is the most saved configurations the Support Packet lists,
	// in case the configuration was saved many times in that time.
	supportPacketConfigHistoryLimit = 10
)

// GenerateSupportPacket collects the files of a Support Packet. Some files, such as logs, are
// streamed from disk or the file store when read rather than held in memory. Call cleanup once
// the files have been read, e.g. written with WriteZipFile; it removes what other cluster nodes
// uploaded for the packet. cleanup is never nil.
func (a *App) GenerateSupportPacket(rctx request.CTX, options *model.SupportPacketOptions) (fileDatas []model.FileData, cleanup func()) {
	functions := map[string]func(rctx request.CTX) (*model.FileData, error){
		"metadata": func(rctx request.CTX) (*model.FileData, error) {
			return supportPacketMetadataFile(a.getSupportPacketMetadata(rctx))
		},
		"stats": func(rctx request.CTX) (*model.FileData, error) {
			return supportPacketStatsFile(a.getSupportPacketStats(rctx))
		},
		"jobs": func(rctx request.CTX) (*model.FileData, error) {
			jobs, err := a.getSupportPacketJobList(rctx)
			var summaryErr error
			jobs.JobSummary, summaryErr = a.getSupportPacketJobSummary(rctx)
			return supportPacketJobsFile(jobs, multierror.Append(err, summaryErr).ErrorOrNil())
		},
		"permissions": func(rctx request.CTX) (*model.FileData, error) {
			return supportPacketPermissionsFile(a.getSupportPacketPermissionsInfo(rctx))
		},
		"plugins": func(rctx request.CTX) (*model.FileData, error) {
			return supportPacketPluginsFile(a.getPluginsList(rctx))
		},
		"schema": a.getSupportPacketDatabaseSchema,
		"config_history": func(rctx request.CTX) (*model.FileData, error) {
			return supportPacketConfigHistoryFile(a.getSupportPacketConfigHistory(rctx))
		},
	}
	if a.Config().FeatureFlags.PluginEventBus {
		functions["plugin_event_bus"] = a.getSupportPacketPluginEventBus
	}

	var (
		// If any errors we come across within this function, we will log it in a warning.txt file so that we know why certain files did not get produced if any
		warnings *multierror.Error
		wg       sync.WaitGroup
		mut      sync.Mutex // Protects warnings and fileDatas
	)
	cleanup = func() {}

	wg.Go(func() {
		for name, fn := range functions {
			fileData, err := fn(rctx)
			mut.Lock()
			if err != nil {
				rctx.Logger().Error("Failed to generate file for Support Packet",
					mlog.String("file", name),
					mlog.Err(err),
				)
				warnings = multierror.Append(warnings, err)
			}

			if fileData != nil {
				fileDatas = append(fileDatas, *fileData)
			}
			mut.Unlock()
		}

		// Generate platform support packet
		files, err := a.Srv().Platform().GenerateSupportPacket(rctx, options)
		mut.Lock()
		if err != nil {
			warnings = multierror.Append(warnings, err)
		}

		if fileDatas != nil {
			// GetMyClusterInfo returns nil when HA is enabled but not running, e.g. with an empty ClusterName or
			// a license without the Cluster feature. Treat that node as standalone.
			var clusterInfo *model.ClusterInfo
			if cluster := a.Cluster(); cluster != nil && *a.Config().ClusterSettings.Enable {
				clusterInfo = cluster.GetMyClusterInfo()
			}
			if clusterInfo != nil {
				hostname := clusterInfo.Hostname
				for _, file := range files {
					// When running in a cluster, the files are generated with the cluster node name as the directory, e.g. 7917b92f9e4c/mattermost.log
					file.Filename = filepath.Join(hostname, file.Filename)
					fileDatas = append(fileDatas, file)
				}
			} else {
				// When running in standalone mode, all files are generated with the same directory name, e.g. mattermost.log.
				fileDatas = append(fileDatas, files...)
			}
		}
		mut.Unlock()
	})

	// Run the cluster generation in a separate goroutine as CPU profile generation and file upload can take a long time
	if cluster := a.Cluster(); cluster != nil && *a.Config().ClusterSettings.Enable {
		wg.Go(func() {
			files, clusterCleanup, err := cluster.GenerateSupportPacket(rctx, options)
			mut.Lock()
			cleanup = clusterCleanup
			if err != nil {
				rctx.Logger().Error("Failed to generate Support Packet from cluster nodes", mlog.Err(err))
				warnings = multierror.Append(warnings, err)
			}

			for _, node := range files {
				fileDatas = append(fileDatas, node...)
			}
			mut.Unlock()
		})
	}

	wg.Wait()

	pluginContext := pluginContext(rctx)
	a.ch.RunMultiHook(func(hooks plugin.Hooks, manifest *model.Manifest) bool {
		// If the plugin defined the support_packet prop it means there is a UI element to include it in the support packet.
		// Check if the plugin is in the list of plugins to include in the Support Packet.
		if _, ok := manifest.Props["support_packet"]; ok {
			if !slices.Contains(options.PluginPackets, manifest.Id) {
				return true
			}
		}

		// Otherwise, just call the hook as the plugin decided to always include it in the Support Packet.
		pluginData, err := hooks.GenerateSupportData(pluginContext)
		if err != nil {
			rctx.Logger().Warn("Failed to generate plugin file for Support Packet", mlog.String("plugin_id", manifest.Id), mlog.Err(err))
			warnings = multierror.Append(warnings, err)
			return true
		}

		for _, data := range pluginData {
			fileDatas = append(fileDatas, *data)
		}

		return true
	}, plugin.GenerateSupportDataID)

	// Adding a warning.txt file to the fileDatas if any warning
	if warnings != nil {
		fileDatas = append(fileDatas, model.FileData{
			Filename: model.SupportPacketErrorFile,
			Body:     []byte(warnings.Error()),
		})
	}

	return fileDatas, cleanup
}

// WriteSupportPacketZip writes the files of a Support Packet as a zip to w, streaming each file. A
// file that cannot be read does not stop the packet: its error is added to the warning file, which
// is written last for that reason. The returned error is for failures writing the zip.
func (a *App) WriteSupportPacketZip(w io.Writer, fileDatas []model.FileData) error {
	var warnings []byte
	files := make([]model.FileData, 0, len(fileDatas))
	for _, fd := range fileDatas {
		if fd.Filename == model.SupportPacketErrorFile {
			warnings = append(warnings, fd.Body...)
			continue
		}
		files = append(files, fd)
	}

	zw := zip.NewWriter(w)
	readErr, err := writeZipEntries(zw, files)
	if err == nil && readErr != nil {
		if len(warnings) > 0 {
			warnings = append(warnings, '\n')
		}
		warnings = append(warnings, readErr.Error()...)
	}
	if err == nil && len(warnings) > 0 {
		var f io.Writer
		if f, err = createZipEntry(zw, model.SupportPacketErrorFile); err == nil {
			_, err = f.Write(warnings)
		}
	}
	return closeZip(zw, err)
}

// getSupportPacketPluginEventBus describes this node's plugin event bus.
func (a *App) getSupportPacketPluginEventBus(_ request.CTX) (*model.FileData, error) {
	return platform.YAMLFile("plugin_event_bus.yaml", a.ch.eventBus.Diagnostics(), nil)
}

func supportPacketMetadataFile(m *model.PacketMetadata, err error) (*model.FileData, error) {
	return platform.YAMLFile(model.PacketMetadataFileName, m, err)
}

// statsYAMLComments annotates non-obvious fields in stats.yaml.
var statsYAMLComments = yaml.CommentMap{
	"$.posts": {yaml.LineComment(" estimate from PostgreSQL table statistics, not necessarily an exact count")},
}

func supportPacketStatsFile(s *model.SupportPacketStats, err error) (*model.FileData, error) {
	return platform.YAMLFile(model.SupportPacketStatsFileName, s, err, yaml.WithComment(statsYAMLComments))
}

func supportPacketJobsFile(j *model.SupportPacketJobList, err error) (*model.FileData, error) {
	return platform.YAMLFile(model.SupportPacketJobsFileName, j, err)
}

func supportPacketPermissionsFile(p *model.SupportPacketPermissionInfo, err error) (*model.FileData, error) {
	return platform.YAMLFile("permissions.yaml", p, err)
}

func supportPacketPluginsFile(p *model.SupportPacketPluginList, err error) (*model.FileData, error) {
	return platform.JSONFile(model.SupportPacketPluginsFileName, p, err)
}

func supportPacketConfigHistoryFile(h *model.SupportPacketConfigHistory, err error) (*model.FileData, error) {
	return platform.JSONFile(model.SupportPacketConfigHistoryFileName, h, err)
}

// getSupportPacketConfigHistory returns the configurations saved in the last
// supportPacketConfigHistoryMaxAge, at most supportPacketConfigHistoryLimit of them, each with the
// settings that changed from the one saved before it, sanitized as sanitized_config.json is. A
// configuration stored in a file keeps no history, so it returns nil without an error.
func (a *App) getSupportPacketConfigHistory(rctx request.CTX) (*model.SupportPacketConfigHistory, error) {
	since := model.GetMillisForTime(time.Now().Add(-supportPacketConfigHistoryMaxAge))

	sanitize := a.ConfigSanitizer(&model.SanitizeOptions{PartiallyRedactDataSources: true})
	entries, err := a.GetConfigHistoryChanges(rctx, 0, supportPacketConfigHistoryLimit, nil, sanitize)
	if err != nil {
		if errors.Is(err, config.ErrHistoryNotSupported) {
			return nil, nil
		}
		return nil, errors.Wrap(err, "failed to get the configuration history")
	}

	// The entries are newest first, and the oldest one kept was compared with the one saved before
	// it, so its changes are complete.
	history := model.SupportPacketConfigHistory{}
	for _, entry := range entries {
		if entry.CreateAt < since {
			break
		}
		history = append(history, &model.SupportPacketConfigHistoryEntry{
			SavedAt:            timeutils.FormatMillis(entry.CreateAt),
			ConfigHistoryEntry: entry,
		})
	}

	return &history, nil
}

func (a *App) getSupportPacketStats(rctx request.CTX) (*model.SupportPacketStats, error) {
	var (
		rErr  *multierror.Error
		stats model.SupportPacketStats
	)

	collect := func(name string, get func() (int64, error)) *int64 {
		value, err := get()
		if err != nil {
			rErr = multierror.Append(rErr, errors.Wrapf(err, "failed to get %s", name))
			return nil
		}

		return &value
	}

	stats.RegisteredUsers = collect("registered user count", func() (int64, error) {
		return a.Srv().Store().User().Count(model.UserCountOptions{IncludeDeleted: true})
	})
	stats.ActiveUsers = collect("active user count", func() (int64, error) {
		return a.Srv().Store().User().Count(model.UserCountOptions{})
	})
	stats.DailyActiveUsers = collect("daily active user count", func() (int64, error) {
		return a.Srv().Store().User().AnalyticsActiveCount(DayMilliseconds, model.UserCountOptions{IncludeBotAccounts: false, IncludeDeleted: false})
	})
	stats.MonthlyActiveUsers = collect("monthly active user count", func() (int64, error) {
		return a.Srv().Store().User().AnalyticsActiveCount(MonthMilliseconds, model.UserCountOptions{IncludeBotAccounts: false, IncludeDeleted: false})
	})
	stats.DeactivatedUsers = collect("deactivated user count", func() (int64, error) {
		return a.Srv().Store().User().AnalyticsGetInactiveUsersCount()
	})
	stats.Guests = collect("guest count", func() (int64, error) {
		return a.Srv().Store().User().AnalyticsGetGuestCount()
	})
	stats.SingleChannelGuests = collect("single channel guest count", func() (int64, error) {
		return a.Srv().Store().User().AnalyticsGetSingleChannelGuestCount()
	})
	stats.BotAccounts = collect("bot account count", func() (int64, error) {
		return a.Srv().Store().User().Count(model.UserCountOptions{IncludeBotAccounts: true, ExcludeRegularUsers: true})
	})
	// Counting every row of Posts is too expensive for the hourly health check on large installs.
	if posts, known, err := a.Srv().Store().Post().AnalyticsPostCountEstimate(); err != nil {
		rErr = multierror.Append(rErr, errors.Wrap(err, "failed to get post count"))
	} else if known {
		stats.Posts = &posts
	}
	stats.Channels = collect("channel count", func() (int64, error) {
		openChannels, err := a.Srv().Store().Channel().AnalyticsTypeCount("", model.ChannelTypeOpen)
		if err != nil {
			return 0, err
		}

		privateChannels, err := a.Srv().Store().Channel().AnalyticsTypeCount("", model.ChannelTypePrivate)
		if err != nil {
			return 0, err
		}

		return openChannels + privateChannels, nil
	})
	stats.Teams = collect("team count", func() (int64, error) {
		return a.Srv().Store().Team().AnalyticsTeamCount(nil)
	})
	stats.SlashCommands = collect("command count", func() (int64, error) {
		return a.Srv().Store().Command().AnalyticsCommandCount("")
	})
	stats.IncomingWebhooks = collect("incoming webhook count", func() (int64, error) {
		return a.Srv().Store().Webhook().AnalyticsIncomingCount("", "")
	})
	stats.OutgoingWebhooks = collect("outgoing webhook count", func() (int64, error) {
		return a.Srv().Store().Webhook().AnalyticsOutgoingCount("")
	})

	return &stats, rErr.ErrorOrNil()
}

func (a *App) getSupportPacketJobList(rctx request.CTX) (*model.SupportPacketJobList, error) {
	const numberOfJobsRuns = 5

	var (
		rErr *multierror.Error
		err  error
		jobs model.SupportPacketJobList
	)

	jobs.LDAPSyncJobs, err = a.Srv().Store().Job().GetAllByTypePage(rctx, model.JobTypeLdapSync, 0, numberOfJobsRuns)
	if err != nil {
		rErr = multierror.Append(rErr, errors.Wrap(err, "error while getting LDAP sync jobs"))
	}
	jobs.DataRetentionJobs, err = a.Srv().Store().Job().GetAllByTypePage(rctx, model.JobTypeDataRetention, 0, numberOfJobsRuns)
	if err != nil {
		rErr = multierror.Append(rErr, errors.Wrap(err, "error while getting data retention jobs"))
	}
	jobs.MessageExportJobs, err = a.Srv().Store().Job().GetAllByTypePage(rctx, model.JobTypeMessageExport, 0, numberOfJobsRuns)
	if err != nil {
		rErr = multierror.Append(rErr, errors.Wrap(err, "error while getting message export jobs"))
	}
	jobs.ElasticPostIndexingJobs, err = a.Srv().Store().Job().GetAllByTypePage(rctx, model.JobTypeElasticsearchPostIndexing, 0, numberOfJobsRuns)
	if err != nil {
		rErr = multierror.Append(rErr, errors.Wrap(err, "error while getting ES post indexing jobs"))
	}
	jobs.ElasticPostAggregationJobs, err = a.Srv().Store().Job().GetAllByTypePage(rctx, model.JobTypeElasticsearchPostAggregation, 0, numberOfJobsRuns)
	if err != nil {
		rErr = multierror.Append(rErr, errors.Wrap(err, "error while getting ES post aggregation jobs"))
	}
	jobs.MigrationJobs, err = a.Srv().Store().Job().GetAllByTypePage(rctx, model.JobTypeMigrations, 0, numberOfJobsRuns)
	if err != nil {
		rErr = multierror.Append(rErr, errors.Wrap(err, "error while getting migration jobs"))
	}

	return &jobs, rErr.ErrorOrNil()
}

// maxJobErrorRunes bounds a job error in the Support Packet, so one runaway error doesn't bloat jobs.yaml.
// The full error may be in the server log under the job's id.
const maxJobErrorRunes = 2000

// truncateJobError cuts s to maxJobErrorRunes runes.
func truncateJobError(s string) string {
	runes := []rune(s)
	if len(runes) <= maxJobErrorRunes {
		return s
	}
	return string(runes[:maxJobErrorRunes]) + "…"
}

// jobSummaryWindow is the period SupportPacketJobTypeSummary.RunsCreated and RunsFailed count runs over.
const jobSummaryWindow = 30 * 24 * time.Hour

func (a *App) getSupportPacketJobSummary(rctx request.CTX) (model.SupportPacketJobSummary, error) {
	rows, err := a.Srv().Store().Job().GetTypeSummaries(rctx, time.Now().Add(-jobSummaryWindow).UnixMilli())
	if err != nil {
		return nil, errors.Wrap(err, "error while getting the job summary")
	}

	summary := make(model.SupportPacketJobSummary, len(rows))
	for _, row := range rows {
		s := row.SupportPacketJobTypeSummary
		s.LastRunError = truncateJobError(s.LastRunError)
		summary[row.Type] = &s
	}

	return summary, nil
}

func (a *App) getSupportPacketPermissionsInfo(_ request.CTX) (*model.SupportPacketPermissionInfo, error) {
	var (
		rErr        *multierror.Error
		permissions model.SupportPacketPermissionInfo
	)

	var allSchemes []*model.Scheme
	perPage := 100
	page := 0
	for {
		schemes, appErr := a.GetSchemesPage("", page, perPage)
		if appErr != nil {
			rErr = multierror.Append(rErr, errors.Wrap(appErr, "failed to get list of schemes"))
			break
		}

		allSchemes = append(allSchemes, schemes...)
		if len(schemes) < perPage {
			break
		}
		page++
	}

	for _, s := range allSchemes {
		s.Sanitize()
	}
	permissions.Schemes = allSchemes

	roles, appErr := a.GetAllRoles()
	if appErr != nil {
		rErr = multierror.Append(rErr, errors.Wrap(appErr, "failed to get list of roles"))
	}

	for _, r := range roles {
		r.Sanitize()
	}
	permissions.Roles = roles

	return &permissions, rErr.ErrorOrNil()
}

func (a *App) getPluginsList(_ request.CTX) (*model.SupportPacketPluginList, error) {
	// Getting the plugins installed on the server, prettify it, and then add them to the file data array
	plugins, appErr := a.GetPlugins()
	if appErr != nil {
		return nil, errors.Wrap(appErr, "failed to get plugin list for Support Packet")
	}

	var pluginList model.SupportPacketPluginList
	for _, p := range plugins.Active {
		pluginList.Enabled = append(pluginList.Enabled, p.Manifest)
	}
	for _, p := range plugins.Inactive {
		pluginList.Disabled = append(pluginList.Disabled, p.Manifest)
	}

	return &pluginList, nil
}

func (a *App) getSupportPacketMetadata(_ request.CTX) (*model.PacketMetadata, error) {
	metadata, err := model.GeneratePacketMetadata(model.SupportPacketType, a.ServerId(), a.License(), nil)
	if err != nil {
		return nil, errors.Wrap(err, "failed to generate Packet metadata")
	}

	return metadata, nil
}

func (a *App) getSupportPacketDatabaseSchema(rctx request.CTX) (*model.FileData, error) {
	if *a.Config().SqlSettings.DriverName != model.DatabaseDriverPostgres {
		return nil, nil
	}

	schemaInfo, err := a.Srv().Store().GetSchemaDefinition()
	if err != nil {
		return nil, errors.Wrap(err, "failed to get schema definition")
	}

	schemaDump, err := yaml.Marshal(schemaInfo)
	if err != nil {
		return nil, errors.Wrap(err, "failed to marshal schema into YAML")
	}

	return &model.FileData{
		Filename: "database_schema.yaml",
		Body:     schemaDump,
	}, nil
}
