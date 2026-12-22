// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package commands

import (
	"context"
	stdErrors "errors"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/pkg/errors"
	"github.com/spf13/cobra"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/channels/store/sqlstore"
	"github.com/mattermost/mattermost/server/v8/config"
)

const (
	jobserverMaxOpenConns = 20
	jobserverMaxIdleConns = 10
)

var JobserverCmd = &cobra.Command{
	Use:   "jobserver",
	Short: "Start the Mattermost job server",
	RunE:  jobserverCmdF,
}

func init() {
	JobserverCmd.Flags().Bool("nojobs", false, "Do not run jobs on this jobserver.")
	JobserverCmd.Flags().Bool("noschedule", false, "Do not schedule jobs from this jobserver.")
	JobserverCmd.Flags().String("health-address", "", "Address to listen on for health probe requests (e.g. :8068). Must differ from the metrics port. Disabled when empty.")

	RootCmd.AddCommand(JobserverCmd)
}

func jobserverCmdF(command *cobra.Command, args []string) error {
	// Options
	noJobs, _ := command.Flags().GetBool("nojobs")
	noSchedule, _ := command.Flags().GetBool("noschedule")
	healthAddress, _ := command.Flags().GetString("health-address")

	// Initialize
	env := config.GetEnvironment()
	options := append(jobserverPoolOptions(env), app.StartMetrics)
	a, err := initDBCommandContext(getConfigDSN(command, env), false, options...)
	if err != nil {
		return err
	}
	defer a.Srv().Shutdown()

	a.Srv().LoadLicense()

	rctx := request.EmptyContext(a.Log())

	if healthAddress != "" {
		healthSrv, _, healthErr := startJobserverHealthServer(healthAddress, rctx.Logger())
		if healthErr != nil {
			return healthErr
		}
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if shutdownErr := healthSrv.Shutdown(shutdownCtx); shutdownErr != nil {
				rctx.Logger().Warn("Failed to shut down job server health listener", mlog.Err(shutdownErr))
			}
		}()
	}

	// Run jobs
	rctx.Logger().Info("Starting Mattermost job server")
	defer rctx.Logger().Info("Stopped Mattermost job server")

	if !noJobs {
		a.Srv().Jobs.StartWorkers()
		defer a.Srv().Jobs.StopWorkers()
	}
	if !noSchedule {
		a.Srv().Jobs.StartSchedulers()
		defer a.Srv().Jobs.StopSchedulers()
	}

	if !noJobs || !noSchedule {
		auditRec := a.MakeAuditRecord(rctx, model.AuditEventJobServer, model.AuditStatusSuccess)
		a.LogAuditRec(rctx, auditRec, nil)
	}

	signalChan := make(chan os.Signal, 1)
	signal.Notify(signalChan, os.Interrupt, syscall.SIGINT, syscall.SIGTERM)
	<-signalChan

	// Cleanup anything that isn't handled by a defer statement
	rctx.Logger().Info("Stopping Mattermost job server")

	return nil
}

// jobserverPoolOptions lowers the default pool size, which is meant for application servers.
// A pool setting in the environment always wins, even when it equals the default.
func jobserverPoolOptions(env map[string]string) []app.Option {
	for _, key := range []string{"MM_SQLSETTINGS_MAXOPENCONNS", "MM_SQLSETTINGS_MAXIDLECONNS"} {
		if _, ok := env[key]; ok {
			return nil
		}
	}
	return []app.Option{app.StoreOption(sqlstore.WithDefaultPoolSize(jobserverMaxOpenConns, jobserverMaxIdleConns))}
}

func newJobserverHealthHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/livez", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"OK"}` + "\n"))
	})
	return mux
}

func startJobserverHealthServer(addr string, logger mlog.LoggerIFace) (*http.Server, net.Addr, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, nil, errors.Wrapf(err, "failed to listen on health address %q", addr)
	}

	srv := &http.Server{
		Handler:           newJobserverHealthHandler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	if logger != nil {
		logger.Info("Job server health listener started", mlog.String("address", ln.Addr().String()))
	}

	go func() {
		if serveErr := srv.Serve(ln); serveErr != nil && !stdErrors.Is(serveErr, http.ErrServerClosed) {
			if logger != nil {
				logger.Error("Job server health listener failed", mlog.Err(serveErr))
			}
		}
	}()

	return srv, ln.Addr(), nil
}
