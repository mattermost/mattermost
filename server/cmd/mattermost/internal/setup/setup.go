// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package setup

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/pkg/errors"
	"golang.org/x/term"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/config"
)

const setupBanner = "" +
	" __  __       _   _                                _\n" +
	"|  \\/  | __ _| |_| |_ ___ _ __ _ __ ___   ___  ___| |_\n" +
	"| |\\/| |/ _` | __| __/ _ \\ '__| '_ ` _ \\ / _ \\/ __| __|\n" +
	"| |  | | (_| | |_| ||  __/ |  | | | | | | (_) \\__ \\ |_\n" +
	"|_|  |_|\\__,_|\\__|\\__\\___|_|  |_| |_| |_|\\___/|___/\\__|\n"

// Options are the setup command's flags.
type Options struct {
	DatabaseURL     string
	DatabaseURLFile string
	ConfigStore     string
	ConfigStoreSet  bool
	SiteURL         string
	SiteURLSet      bool
	MigrateFrom     string
	EnvFile         string
	NonInteractive  bool
	NoCreateUser    bool
	UID             int
	UIDSet          bool
	Force           bool
	DryRun          bool
	Verbose         bool
}

type setupEnv struct {
	out              io.Writer
	errOut           io.Writer
	terminal         bool
	in               *bufio.Reader
	stdin            *os.File
	tty              bool
	geteuid          func() int
	binaryPath       string
	statOwnership    func(string) (pathOwnership, error)
	environ          []string
	installRoot      string
	paths            systemdPaths
	serviceActive    func() bool
	lookupUser       func(string) (int, int, error)
	createUser       func(string, int) error
	state            statePaths
	dial             func(string) error
	ping             func(string) error
	inspect          func(string, bool) (dbInspection, error)
	readActiveConfig func(string) (*model.Config, bool, error)
	listPeers        func(string, string, int64) ([]clusterPeer, error)
	seedDatabase     func(string, string, string, bool) error
	initSchema       func(string) error
	readFileConfig   func(string) (*model.Config, error)
	writeFileConfig  func(string, string, string, int, int, *model.Config) error
	daemonReload     func() error
	lockDatabase     func(string, func()) (func(), error)
	loadState        func() (string, error)
	binaryMigration  func() (int, error)
	hostname         func() (string, error)
	goos             string
	bind             func(string, string) error
	now              func() time.Time
}

func productionSetupEnv(verbose bool) setupEnv {
	paths := defaultStatePaths()
	return setupEnv{
		out:              os.Stdout,
		errOut:           os.Stderr,
		terminal:         term.IsTerminal(int(os.Stdout.Fd())),
		in:               bufio.NewReader(os.Stdin),
		stdin:            os.Stdin,
		tty:              term.IsTerminal(int(os.Stdin.Fd())),
		geteuid:          os.Geteuid,
		binaryPath:       executablePath(),
		statOwnership:    statOwnership,
		environ:          os.Environ(),
		installRoot:      detectInstallRoot(),
		paths:            defaultSystemdPaths(),
		serviceActive:    mattermostServiceActive,
		lookupUser:       lookupServiceUser,
		createUser:       createServiceUser,
		state:            paths,
		dial:             dialTCP,
		ping:             pingDatabase,
		inspect:          inspectDatabase,
		readActiveConfig: readActiveConfig,
		listPeers:        listClusterPeers,
		seedDatabase: func(dsn, migrateFrom, siteURL string, newInstallPaths bool) error {
			return seedDatabase(dsn, migrateFrom, siteURL, newInstallPaths, paths)
		},
		initSchema: func(dsn string) error {
			return initSchema(dsn, verbose)
		},
		readFileConfig: readConfigFile,
		writeFileConfig: func(path, dsn, siteURL string, uid, gid int, imported *model.Config) error {
			return writeFileConfig(path, dsn, siteURL, uid, gid, paths, imported)
		},
		daemonReload:    systemctlDaemonReload,
		lockDatabase:    lockSetupDatabase,
		loadState:       mattermostLoadState,
		binaryMigration: binaryLatestMigration,
		hostname:        os.Hostname,
		goos:            runtime.GOOS,
		bind:            bindAndClose,
		now:             time.Now,
	}
}

// Run bootstraps a systemd install on this host.
func Run(opts Options) error {
	env := productionSetupEnv(opts.Verbose)
	if !opts.Verbose {
		defer quietServerLogs()()
	}
	return runSetup(opts, env)
}

// quietServerLogs hides log output from server packages until the returned
// function runs. Config defaults log through the global mlog logger, and the
// configuration store's migrations log through morph's default logger, which
// writes to os.Stderr as read when the engine is built. Setup's own output
// keeps the stdout and stderr captured before this call.
func quietServerLogs() func() {
	logger, err := mlog.NewLogger()
	if err == nil {
		mlog.InitGlobalLogger(logger)
	}
	saved := os.Stderr
	devNull, nullErr := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if nullErr == nil {
		os.Stderr = devNull
	}
	return func() {
		os.Stderr = saved
		if nullErr == nil {
			_ = devNull.Close()
		}
		if err == nil {
			mlog.InitGlobalLogger(nil)
			_ = logger.Shutdown()
		}
	}
}

func runSetup(opts Options, env setupEnv) error {
	if err := env.preflight(&opts); err != nil {
		return err
	}
	env.printBanner()

	env.section("Database")
	plan, unlock, err := env.checkDatabase(opts)
	if err != nil {
		return err
	}
	defer unlock()

	env.section("Configuration")
	if err = env.chooseConfiguration(opts, plan); err != nil {
		return err
	}

	env.section("Network")
	if err = env.checkNetwork(plan); err != nil {
		return err
	}
	if err = env.checkServiceNotMasked(); err != nil {
		return err
	}

	if opts.DryRun {
		env.note("Dry run stopped before writing files. Mattermost was not started.")
		return nil
	}

	env.section("Install")
	if err = env.install(opts, plan); err != nil {
		return err
	}
	env.printNextSteps(plan.info.hasMigrations, plan.siteURL)
	return nil
}

// setupPlan carries what the checks found and decided to the install step.
type setupPlan struct {
	dsn       string
	info      dbInspection
	active    *model.Config
	hasActive bool
	imported  *model.Config

	useDatabase bool
	keepFile    string
	checkCfg    *model.Config
	mmConfig    string
	dataSource  string
	siteURL     string
}

// preflight refuses to start on a host or with flags setup cannot use safely.
// It runs before anything is printed.
func (e setupEnv) preflight(opts *Options) error {
	if e.goos != "linux" {
		return errors.New("mattermost setup is supported only on linux")
	}
	if e.geteuid() != 0 {
		return errors.New("mattermost setup must be run as root")
	}
	if e.statOwnership != nil {
		if e.binaryPath == "" {
			return errors.New("cannot find the path of the mattermost binary")
		}
		svc := e.serviceAccount()
		unsafe, err := untrustedWritablePaths(e.binaryPath, e.statOwnership, svc)
		if err != nil {
			return err
		}
		if len(unsafe) > 0 {
			return unsafeExecError(e.binaryPath, unsafe, svc)
		}
	}
	if keys := mmOverrides(e.environ); len(keys) > 0 {
		return errors.Errorf("unset %s and run setup again. Those values are applied on load and then stripped on save, so a Site URL or database URL written under them would not stick", strings.Join(keys, ", "))
	}
	if opts.EnvFile == "" {
		opts.EnvFile = DefaultEnvFile
	}
	if opts.UIDSet && opts.UID <= 0 {
		return errors.New("--uid must be a positive user id")
	}
	return mmConfigConflict(e.paths, opts.EnvFile)
}

// checkDatabase connects, takes the setup lock and inspects the database. The
// caller holds the lock until setup ends by calling the returned unlock.
func (e setupEnv) checkDatabase(opts Options) (*setupPlan, func(), error) {
	noop := func() {}
	if e.statOwnership != nil {
		// The URL file is written for setup alone, so only root may own it. The
		// imported configuration is often the service's own config.json.
		for _, input := range []struct {
			flag, path string
			svc        *serviceAccount
		}{
			{"--database-url-file", opts.DatabaseURLFile, nil},
			{"--migrate-from", opts.MigrateFrom, e.serviceAccount()},
		} {
			if input.path == "" {
				continue
			}
			warning, err := checkInputFile(input.flag, input.path, e.statOwnership, input.svc)
			if err != nil {
				return nil, noop, err
			}
			if warning != "" {
				e.warnf("%s", warning)
			}
		}
	}

	dsn, err := e.obtainValidDatabaseURL(opts)
	if err != nil {
		return nil, noop, err
	}
	if warning := unencryptedDatabaseWarning(dsn); warning != "" {
		e.warnf("%s", warning)
	}

	unlock := noop
	if e.lockDatabase != nil {
		unlock, err = e.lockDatabase(dsn, func() {
			e.progress("Another setup is using this database. Waiting for it to finish.")
		})
		if err != nil {
			return nil, noop, err
		}
	}
	plan, err := e.readDatabaseState(opts, dsn)
	if err != nil {
		unlock()
		return nil, noop, err
	}
	return plan, unlock, nil
}

func (e setupEnv) readDatabaseState(opts Options, dsn string) (*setupPlan, error) {
	info, err := e.inspect(dsn, !opts.DryRun)
	if err != nil {
		return nil, err
	}
	for _, warning := range postgresWarnings(info.version, info.encoding) {
		e.warnf("%s", warning)
	}
	if info.hasMigrations {
		e.note("%s", existingInstallLine)
	} else {
		e.note("%s", newInstallationLine)
	}
	e.note("Database connectivity succeeded.")
	e.printDatabaseInfo(info)
	if needsPrivilegeProbe(info.hasMigrations) {
		if opts.DryRun {
			e.note("Dry run skipped the table check.")
		} else {
			e.note("Can create a table in the current schema.")
			if info.probeWarning != "" {
				e.warnf("%s", info.probeWarning)
			}
		}
	}

	binaryVersion, err := e.binaryMigration()
	if err != nil {
		return nil, err
	}
	schemaWarning, err := compareSchema(info.schemaVersion, info.hasMigrations, binaryVersion)
	if err != nil {
		return nil, err
	}
	if schemaWarning != "" {
		e.warnf("%s", schemaWarning)
	} else if info.hasMigrations {
		e.note("Database schema is not newer than this binary.")
	}

	active, hasActive, err := e.readActiveConfig(dsn)
	if err != nil {
		return nil, err
	}
	if info.hasMigrations && hasActive && opts.MigrateFrom != "" {
		return nil, errors.New("an active configuration already exists; --migrate-from would overwrite it")
	}

	var imported *model.Config
	if opts.MigrateFrom != "" && !hasActive {
		imported, err = e.readFileConfig(opts.MigrateFrom)
		if err != nil {
			return nil, err
		}
	}
	return &setupPlan{dsn: dsn, info: info, active: active, hasActive: hasActive, imported: imported}, nil
}

// chooseConfiguration decides where the configuration lives, checks the env
// file and asks for the Site URL. It writes nothing.
func (e setupEnv) chooseConfiguration(opts Options, plan *setupPlan) error {
	info := plan.info
	useDatabase, keepFile, err := e.chooseConfigStore(opts, info, plan.hasActive, plan.dsn)
	if err != nil {
		return err
	}

	checkCfg := configForChecks(info, plan.hasActive, plan.active, plan.imported)
	if checkCfg == nil && keepFile != "" {
		checkCfg, err = e.readFileConfig(keepFile)
		if err != nil {
			return err
		}
	}

	mmConfig := plan.dsn
	dataSource := plan.dsn
	if !useDatabase {
		if !info.hasMigrations {
			mmConfig = defaultFileConfig
		} else {
			mmConfig = keepFile
		}
		dataSource = ""
	}
	previous, err := previousMMConfig(opts.EnvFile)
	if err != nil {
		return err
	}
	if err = rejectDifferentEnvURL(previous, mmConfig, opts.Force); err != nil {
		return err
	}
	if useDatabase && plan.hasActive && storedDataSource(plan.active) != "" && storedDataSource(plan.active) != plan.dsn {
		e.warnf("Stored DataSource was left unchanged. This host uses MM_SQLSETTINGS_DATASOURCE from %s.", opts.EnvFile)
	}

	shipped := filepath.Join(e.installRoot, "config", "config.json")
	if _, statErr := os.Stat(shipped); statErr == nil && filepath.Clean(shipped) != filepath.Clean(mmConfig) {
		e.warnf("%s is present and will not be read. The service uses MM_CONFIG from %s.", shipped, opts.EnvFile)
	}

	if info.hasMigrations && opts.SiteURLSet && strings.TrimSpace(opts.SiteURL) != "" {
		storedSite := ""
		if plan.active != nil && plan.active.ServiceSettings.SiteURL != nil {
			storedSite = strings.TrimSpace(*plan.active.ServiceSettings.SiteURL)
		}
		if storedSite != "" {
			e.note("This installation already has a Site URL. Ignoring --site-url.")
		} else {
			e.note("Ignoring --site-url on an existing installation. Setup does not change the Site URL.")
		}
	}

	siteURL := ""
	if !info.hasMigrations {
		if opts.DryRun {
			if opts.SiteURLSet {
				if err = validateSiteURL(strings.TrimSpace(opts.SiteURL)); err != nil {
					return err
				}
			}
		} else {
			siteURL, err = e.obtainSiteURL(opts)
			if err != nil {
				return err
			}
			for _, warning := range siteURLWarnings(siteURL) {
				e.warnf("%s", warning)
			}
			if warning := siteURLSubpathWarning(siteURL, e.installRoot); warning != "" {
				e.warnf("%s", warning)
			}
		}
	}

	plan.useDatabase = useDatabase
	plan.keepFile = keepFile
	plan.checkCfg = checkCfg
	plan.mmConfig = mmConfig
	plan.dataSource = dataSource
	plan.siteURL = siteURL
	return nil
}

func (e setupEnv) checkNetwork(plan *setupPlan) error {
	if err := e.checkCluster(plan.dsn, plan.info, plan.checkCfg); err != nil {
		return err
	}
	return e.checkListenPorts(plan.info, plan.checkCfg)
}

func (e setupEnv) checkServiceNotMasked() error {
	if e.loadState == nil {
		return nil
	}
	state, err := e.loadState()
	if err != nil {
		return err
	}
	if state == "masked" {
		return errors.New("mattermost.service is masked. Run systemctl unmask mattermost and run setup again")
	}
	return nil
}

// install applies the plan: the service user, runtime directories, the
// configuration and schema, the systemd unit and the env file.
func (e setupEnv) install(opts Options, plan *setupPlan) error {
	info := plan.info
	uid, gid, err := e.ensureServiceUser(opts)
	if err != nil {
		return err
	}
	dirSpec := dirsFromConfig(plan.checkCfg)
	if !info.hasMigrations {
		dirSpec = newInstallDirs(plan.checkCfg, e.state)
	}
	roots := []string{e.installRoot, e.state.data, e.state.logs, e.state.plugins, e.state.clientPlugins}
	if err = ensureRuntimeDirs(runtimeDirs(e.installRoot, dirSpec), roots, uid, gid); err != nil {
		return err
	}
	e.note("The mattermost user can write the runtime directories.")
	if !info.hasMigrations {
		e.printStatePaths(dirSpec)
	}

	if !info.hasMigrations {
		if plan.useDatabase {
			if err = e.seedDatabase(plan.dsn, opts.MigrateFrom, plan.siteURL, true); err != nil {
				return err
			}
			e.note("Configuration was stored in the database.")
		} else {
			if err = e.writeFileConfig(defaultFileConfig, plan.dsn, plan.siteURL, uid, gid, plan.imported); err != nil {
				return err
			}
			e.note("Configuration was written to %s.", defaultFileConfig)
		}
		e.progress("Initializing the database schema. This can take several minutes.")
		if err = e.initSchema(plan.dsn); err != nil {
			return err
		}
		e.note("Database schema was initialized.")
	} else if !plan.hasActive && opts.MigrateFrom != "" {
		if err = e.seedDatabase(plan.dsn, opts.MigrateFrom, "", false); err != nil {
			return err
		}
		e.note("Configuration was imported from %s. The stored DataSource is the setup URL.", opts.MigrateFrom)
	}

	if err = installSystemd(e.paths, opts.EnvFile, e.installRoot, e.daemonReload); err != nil {
		return err
	}
	e.warnUnitBinary()

	if err = writeEnvFile(opts.EnvFile, plan.mmConfig, plan.dataSource, logRootFor(e.installRoot, dirSpec), !plan.useDatabase); err != nil {
		return err
	}
	e.note("Wrote %s (mode 0600).", opts.EnvFile)
	if err = confirmSystemdEnv(e.paths, opts.EnvFile); err != nil {
		return err
	}
	e.note("systemd was reloaded. Mattermost was not started.")
	if plan.useDatabase {
		e.note("The service reads %s and does not use config.json.", opts.EnvFile)
		e.note("System Console shows DataSource as environment-controlled. To return to a file, migrate the database configuration back to a file and point MM_CONFIG at that file. Commenting MM_CONFIG out falls through to the shipped config.json.")
	} else {
		e.note("The service reads %s and uses %s.", opts.EnvFile, plan.mmConfig)
	}
	return nil
}

func (e setupEnv) printNextSteps(existing bool, siteURL string) {
	steps := []string{"Start Mattermost: sudo systemctl enable --now mattermost"}
	if !existing {
		open := siteURL
		if open == "" {
			open = "http://<this host>:8065"
		}
		steps = append(steps,
			"Open "+open+" and create the first system admin account.",
			"Put a reverse proxy with TLS in front of Mattermost: https://docs.mattermost.com/deployment-guide/server/setup-nginx-proxy",
			"Configure SMTP so email notifications and password resets work: https://docs.mattermost.com/administration-guide/configure/smtp-email",
		)
	}
	e.section("Next steps")
	for i, step := range steps {
		fmt.Fprintf(e.out, "  %d. %s\n", i+1, step)
	}
}

func (e setupEnv) warnUnitBinary() {
	main := e.paths.mainUnit()
	if main == "" {
		return
	}
	execStart, ok := unitValue(main, "ExecStart")
	if !ok || execStart == "" {
		return
	}
	expected := filepath.Join(e.installRoot, "bin", "mattermost")
	if filepath.Clean(execStart) != filepath.Clean(expected) {
		e.warnf("The systemd unit starts %s, but this install's binary is %s. Setup does not rewrite an existing unit.", execStart, expected)
	}
}

func (e setupEnv) printBanner() {
	if e.terminal {
		fmt.Fprint(e.out, setupBanner)
	} else {
		fmt.Fprintf(e.out, "Mattermost %s setup\n", model.CurrentVersion)
	}
	fmt.Fprintln(e.out)
	facts := collectSystemInfo()
	fmt.Fprint(e.out, formatInfoBox("System information", facts.rows))
	for _, warning := range facts.warnings {
		e.warnf("%s", warning)
	}
}

func (e setupEnv) printDatabaseInfo(info dbInspection) {
	if info.version == 0 && info.variant == "" {
		return
	}
	version := info.serverVersion
	if version == "" {
		version = formatPostgresVersion(info.version)
	}
	variant := info.variant
	if variant == "" {
		variant = "PostgreSQL"
	}
	rows := [][2]string{
		{"Version", version},
		{"Variant", variant},
	}
	if info.encoding != "" {
		rows = append(rows, [2]string{"Encoding", info.encoding})
	}
	fmt.Fprint(e.out, formatInfoBox("Database", rows))
}

func (e setupEnv) section(title string) {
	fmt.Fprintf(e.out, "\n== %s ==\n", title)
}

func (e setupEnv) note(format string, args ...any) {
	fmt.Fprintf(e.out, "[+] "+format+"\n", args...)
}

func (e setupEnv) progress(format string, args ...any) {
	fmt.Fprintf(e.out, "[*] "+format+"\n", args...)
}

func (e setupEnv) warnf(format string, args ...any) {
	fmt.Fprintf(e.errOut, "[!] "+format+"\n", args...)
}

func (e setupEnv) ask(prompt string) {
	fmt.Fprint(e.out, "[?] "+prompt)
}

// obtainValidDatabaseURL asks again when a URL typed at the prompt is invalid
// or the database does not answer, so a typo does not end the run. The typed
// URL is hidden, so it is echoed back with the password masked.
func (e setupEnv) obtainValidDatabaseURL(opts Options) (string, error) {
	prompted := opts.DatabaseURL == "" && opts.DatabaseURLFile == "" && e.tty && !opts.NonInteractive
	attempts := 1
	if prompted {
		attempts = 3
	}
	for attempt := 1; ; attempt++ {
		dsn, err := e.obtainDatabaseURL(opts)
		if err != nil {
			return "", err
		}
		err = validateDatabaseURL(dsn)
		if err == nil && prompted {
			if masked, ok := maskPassword(dsn); ok {
				e.note("Using %s", masked)
			}
			if e.ping != nil {
				err = e.ping(dsn)
			}
		}
		if err == nil {
			return dsn, nil
		}
		if attempt >= attempts {
			return "", err
		}
		e.warnf("%s. Enter the URL again, or press Ctrl-C to stop.", err)
	}
}

// maskPassword shows the URL with only the password hidden, so the user, host
// and database can be checked. It gives up on URLs SanitizeDataSource cannot
// redact safely.
func maskPassword(dsn string) (string, bool) {
	if _, err := model.SanitizeDataSource(model.DatabaseDriverPostgres, dsn); err != nil {
		return "", false
	}
	parsed, err := url.Parse(dsn)
	if err != nil {
		return "", false
	}
	if parsed.User != nil {
		if _, hasPassword := parsed.User.Password(); hasPassword {
			parsed.User = url.UserPassword(parsed.User.Username(), "****")
		}
	}
	if query := parsed.Query(); query.Has("password") {
		query.Set("password", "****")
		parsed.RawQuery = query.Encode()
	}
	return strings.NewReplacer(":%2A%2A%2A%2A@", ":****@", "password=%2A%2A%2A%2A", "password=****").Replace(parsed.String()), true
}

func (e setupEnv) obtainDatabaseURL(opts Options) (string, error) {
	if opts.DatabaseURL != "" && opts.DatabaseURLFile != "" {
		return "", errors.New("pass only one of --database-url and --database-url-file")
	}
	if opts.DatabaseURLFile != "" {
		data, err := os.ReadFile(opts.DatabaseURLFile)
		if err != nil {
			return "", err
		}
		urlText := strings.TrimSpace(string(data))
		if strings.ContainsAny(urlText, "\r\n") {
			return "", errors.New("database URL file must contain a single URL")
		}
		return urlText, nil
	}
	dsn := strings.TrimSpace(opts.DatabaseURL)
	if dsn == "-" {
		line, err := e.in.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		return strings.TrimSpace(line), nil
	}
	if dsn != "" {
		if parsed, parseErr := url.Parse(dsn); parseErr == nil {
			if _, hasPassword := parsed.User.Password(); hasPassword {
				e.warnf("--database-url puts the database password in the process list and shell history. Use --database-url-file or the prompt instead.")
			}
		}
		return dsn, nil
	}
	if !e.tty || opts.NonInteractive {
		return "", errors.New("database URL is required when stdin is not a terminal; pass --database-url or --database-url-file")
	}
	e.ask("PostgreSQL URL (for example postgres://mmuser@db.example.com:5432/mattermost?sslmode=require): ")
	if e.tty && e.stdin == os.Stdin {
		secret, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(e.out)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(secret)), nil
	}
	line, err := e.in.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func (e setupEnv) chooseConfigStore(opts Options, info dbInspection, hasActive bool, dsn string) (useDatabase bool, keepFile string, err error) {
	if !info.hasMigrations {
		store := opts.ConfigStore
		if !opts.ConfigStoreSet {
			store = ConfigStoreDatabase
			if e.tty && !opts.NonInteractive {
				e.ask("Store configuration in the database or in a file? [database/file] (database): ")
				line, readErr := e.in.ReadString('\n')
				if readErr != nil && !errors.Is(readErr, io.EOF) {
					return false, "", readErr
				}
				if strings.TrimSpace(line) != "" {
					store = strings.TrimSpace(line)
				}
			}
		}
		chosen, storeErr := validateConfigStore(store)
		if storeErr != nil {
			return false, "", storeErr
		}
		return chosen == ConfigStoreDatabase, "", nil
	}

	if hasActive {
		if opts.ConfigStoreSet && opts.ConfigStore == configStoreFile {
			e.note("This installation already stores configuration in the database. Ignoring --config-store file.")
		}
		return true, "", nil
	}
	if opts.MigrateFrom != "" {
		return true, "", nil
	}
	if opts.ConfigStoreSet && strings.EqualFold(opts.ConfigStore, ConfigStoreDatabase) {
		return false, "", errors.New("schema exists but there is no configuration in the database. Pass --migrate-from to import a file, or omit --config-store to keep the current file")
	}

	values, ok, err := readEnvValues(opts.EnvFile)
	if err != nil {
		return false, "", err
	}
	if ok {
		if previous := values["MM_CONFIG"]; previous != "" && !config.IsDatabaseDSN(previous) {
			if _, statErr := os.Stat(previous); statErr == nil {
				use, ferr := acceptableExistingFile(previous, dsn)
				if ferr != nil {
					return false, "", ferr
				}
				if !use {
					return false, "", errors.Errorf("%s has no database URL, or it is the sample default. Pass --migrate-from to import a configuration file", previous)
				}
				return false, previous, nil
			}
		}
	}
	var candidates []string
	if _, statErr := os.Stat(defaultFileConfig); statErr == nil {
		candidates = append(candidates, defaultFileConfig)
	}
	if path, found := existingConfigFile(e.installRoot); found {
		candidates = append(candidates, path)
	}
	for _, path := range candidates {
		use, ferr := acceptableExistingFile(path, dsn)
		if ferr != nil {
			return false, "", ferr
		}
		if use {
			return false, path, nil
		}
	}
	return false, "", errors.Errorf("this is an existing installation and configuration is still a file, but no config.json under %s or %s uses this database URL. The sample config.json shipped with the tarball is not used. Pass --migrate-from to import a file", e.installRoot, defaultFileConfig)
}

func acceptableExistingFile(path, dsn string) (bool, error) {
	stored, err := configFileDataSource(path)
	if err != nil {
		return false, err
	}
	if stored == "" || stored == model.SqlSettingsDefaultDataSource {
		return false, nil
	}
	if stored != dsn {
		return false, errors.Errorf("%s uses a different database URL. Pass --migrate-from to import it", path)
	}
	return true, nil
}

func configForChecks(info dbInspection, hasActive bool, active, imported *model.Config) *model.Config {
	if !info.hasMigrations {
		return imported
	}
	if hasActive {
		return active
	}
	return imported
}

func (e setupEnv) checkCluster(dsn string, info dbInspection, cfg *model.Config) error {
	if !info.hasMigrations {
		e.note("Skipping gossip port checks; there is no cluster yet.")
		return nil
	}
	if !clusterEnabled(cfg) {
		e.note("Clustering is disabled. Skipping gossip port checks.")
		return nil
	}
	e.note("This host will join the cluster.")
	port := gossipPort(cfg)
	since := e.now().UnixMilli() - model.CDSOfflineAfterMillis
	peers, err := e.listPeers(dsn, clusterName(cfg), since)
	if err != nil {
		return err
	}
	if len(peers) == 0 {
		e.note("Clustering is enabled on gossip port %d, but no peer is registered.", port)
		return nil
	}

	host, hostErr := e.hostname()
	if hostErr != nil {
		e.warnf("Cannot read this host's name (%s). Gossip checks include every registered peer.", hostErr.Error())
		host = ""
	}
	override := ""
	if cfg != nil && cfg.ClusterSettings.OverrideHostname != nil {
		override = *cfg.ClusterSettings.OverrideHostname
	}
	names := selfPeerNames(host, override)
	var others []clusterPeer
	var selfName string
	for _, peer := range peers {
		if peerIsSelf(peer, names) {
			if selfName == "" {
				selfName = peer.Hostname
			}
			continue
		}
		others = append(others, peer)
	}
	if selfName != "" {
		e.warnf("%s is already a live cluster peer. A replaced node can stay registered for 30 minutes. Skipping the dial to this host.", selfName)
	}
	if len(others) == 0 {
		e.note("No other registered peers to check.")
	} else if failed := dialPeers(others, port, e.dial); len(failed) > 0 {
		for _, msg := range failed {
			e.warnf("%s", msg)
		}
	} else {
		e.note("Every other registered peer accepted a TCP connection on its gossip port.")
	}
	e.warnf("Outbound checks do not prove peers can open this host. Allow inbound TCP and UDP on the gossip port from every peer.")
	return nil
}

func (e setupEnv) checkListenPorts(info dbInspection, cfg *model.Config) error {
	if e.serviceActive() {
		e.note("mattermost.service is active. Skipping local port checks.")
		return nil
	}
	listen := listenAddress(cfg)
	if err := e.bind("tcp", listen); err != nil {
		return errors.Errorf("cannot bind listen address %s: %s", listen, err.Error())
	}
	e.note("Listen address %s is free.", listen)
	if warning := privilegedListenWarning(listen); warning != "" {
		e.warnf("%s", warning)
	}
	if info.hasMigrations && clusterEnabled(cfg) {
		gossip := fmt.Sprintf(":%d", gossipPort(cfg))
		if err := e.bind("tcp", gossip); err != nil {
			return errors.Errorf("cannot bind gossip port %s/tcp: %s", gossip, err.Error())
		}
		if err := e.bind("udp", gossip); err != nil {
			return errors.Errorf("cannot bind gossip port %s/udp: %s", gossip, err.Error())
		}
		e.note("Gossip port %s is free on TCP and UDP.", gossip)
		if warning := privilegedListenWarning(gossip); warning != "" {
			e.warnf("%s", warning)
		}
	}
	return nil
}

func (e setupEnv) obtainSiteURL(opts Options) (string, error) {
	if opts.SiteURLSet || opts.NonInteractive || !e.tty {
		siteURL := strings.TrimSpace(opts.SiteURL)
		if err := validateSiteURL(siteURL); err != nil {
			return "", err
		}
		return siteURL, nil
	}
	for {
		e.ask("Site URL (for example https://mattermost.example.com), or leave empty to skip: ")
		line, err := e.in.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		siteURL := strings.TrimSpace(line)
		if err := validateSiteURL(siteURL); err != nil {
			e.warnf("%s", err.Error())
			continue
		}
		return siteURL, nil
	}
}

func previousMMConfig(path string) (string, error) {
	values, ok, err := readEnvValues(path)
	if err != nil || !ok {
		return "", err
	}
	return values["MM_CONFIG"], nil
}

func dirsFromConfig(cfg *model.Config) *modelConfigDirs {
	if cfg == nil {
		return nil
	}
	dirs := &modelConfigDirs{}
	if cfg.FileSettings.Directory != nil {
		dirs.data = *cfg.FileSettings.Directory
	}
	if cfg.LogSettings.FileLocation != nil {
		dirs.logs = *cfg.LogSettings.FileLocation
	}
	if cfg.PluginSettings.Directory != nil {
		dirs.plugins = *cfg.PluginSettings.Directory
	}
	if cfg.PluginSettings.ClientDirectory != nil {
		dirs.clientPlugins = *cfg.PluginSettings.ClientDirectory
	}
	if cfg.FileSettings.ExportDirectory != nil {
		dirs.export = *cfg.FileSettings.ExportDirectory
	}
	return dirs
}

func listenAddress(cfg *model.Config) string {
	if cfg != nil && cfg.ServiceSettings.ListenAddress != nil && *cfg.ServiceSettings.ListenAddress != "" {
		return *cfg.ServiceSettings.ListenAddress
	}
	return model.ServiceSettingsDefaultListenAndAddress
}

func gossipPort(cfg *model.Config) int {
	if cfg != nil && cfg.ClusterSettings.GossipPort != nil && *cfg.ClusterSettings.GossipPort != 0 {
		return *cfg.ClusterSettings.GossipPort
	}
	return defaultGossipPort
}

func clusterEnabled(cfg *model.Config) bool {
	return cfg != nil && cfg.ClusterSettings.Enable != nil && *cfg.ClusterSettings.Enable
}

func clusterName(cfg *model.Config) string {
	if cfg != nil && cfg.ClusterSettings.ClusterName != nil {
		return *cfg.ClusterSettings.ClusterName
	}
	return ""
}

func storedDataSource(cfg *model.Config) string {
	if cfg == nil || cfg.SqlSettings.DataSource == nil {
		return ""
	}
	return *cfg.SqlSettings.DataSource
}

func (e setupEnv) printStatePaths(spec *modelConfigDirs) {
	if spec == nil {
		return
	}
	e.note("File storage: %s", resolveUnderRoot(e.installRoot, spec.data))
	e.note("Logs: %s", resolveUnderRoot(e.installRoot, spec.logs))
	e.note("Plugins: %s", resolveUnderRoot(e.installRoot, spec.plugins))
	e.note("Client plugins: %s", resolveUnderRoot(e.installRoot, spec.clientPlugins))
}

func (e setupEnv) ensureServiceUser(opts Options) (int, int, error) {
	uid, gid, err := e.lookupUser(mattermostUser)
	if err == nil {
		if opts.UIDSet && uid != opts.UID {
			e.warnf("User %s already exists with uid %d. Leaving it unchanged.", mattermostUser, uid)
		}
		return uid, gid, nil
	}
	if _, missing := err.(user.UnknownUserError); !missing {
		return 0, 0, err
	}
	if opts.NoCreateUser {
		return 0, 0, errors.Errorf("user %s does not exist. Re-run without --no-create-user to create it", mattermostUser)
	}
	if e.tty && !opts.NonInteractive {
		e.ask("Create the system user and group 'mattermost'? [Y/n]: ")
		line, readErr := e.in.ReadString('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return 0, 0, readErr
		}
		if !affirmDefaultYes(line) {
			return 0, 0, errors.Errorf("user %s does not exist", mattermostUser)
		}
	}
	if e.createUser == nil {
		return 0, 0, errors.New("cannot create the mattermost user")
	}
	if err := e.createUser(mattermostUser, opts.UID); err != nil {
		return 0, 0, err
	}
	e.note("Created system user and group %s.", mattermostUser)
	return e.lookupUser(mattermostUser)
}

// serviceAccount returns the mattermost user and group, or nil when the user
// doesn't exist yet.
func (e setupEnv) serviceAccount() *serviceAccount {
	if e.lookupUser == nil {
		return nil
	}
	uid, gid, err := e.lookupUser(mattermostUser)
	if err != nil {
		return nil
	}
	return &serviceAccount{uid: uid, gid: gid}
}

func affirmDefaultYes(line string) bool {
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "", "y", "yes":
		return true
	default:
		return false
	}
}

func lookupServiceUser(name string) (int, int, error) {
	account, err := user.Lookup(name)
	if err != nil {
		return 0, 0, err
	}
	uid, err := strconv.Atoi(account.Uid)
	if err != nil {
		return 0, 0, err
	}
	gid, err := strconv.Atoi(account.Gid)
	if err != nil {
		return 0, 0, err
	}
	return uid, gid, nil
}

func createServiceUser(name string, uid int) error {
	args := []string{
		"--system",
		"--user-group",
		"--home-dir", mattermostHome,
		"--shell", nologinShell(),
	}
	if uid > 0 {
		args = append(args, "--uid", strconv.Itoa(uid))
	}
	args = append(args, name)
	out, err := exec.Command(useraddBinary(), args...).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return errors.Errorf("useradd %s: %s", name, msg)
	}
	return nil
}

func useraddBinary() string {
	for _, path := range []string{"/usr/sbin/useradd", "/sbin/useradd"} {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return "useradd"
}

func nologinShell() string {
	for _, path := range []string{"/usr/sbin/nologin", "/sbin/nologin"} {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return "/usr/sbin/nologin"
}

func mattermostServiceActive() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "systemctl", "is-active", "--quiet", "mattermost").Run() == nil
}

func mattermostLoadState() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "systemctl", "show", "-p", "LoadState", "--value", "mattermost.service").Output()
	if err != nil {
		return "", errors.Wrap(err, "cannot read the state of mattermost.service from systemctl")
	}
	return strings.TrimSpace(string(out)), nil
}

func systemctlDaemonReload() error {
	out, err := exec.Command("systemctl", "daemon-reload").CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return errors.Errorf("systemctl daemon-reload: %s", msg)
	}
	return nil
}

func dialTCP(addr string) error {
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return err
	}
	return conn.Close()
}
