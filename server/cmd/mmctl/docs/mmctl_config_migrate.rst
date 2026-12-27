.. _mmctl_config_migrate:

mmctl config migrate
--------------------

Migrate existing config between backends

Synopsis
~~~~~~~~


Migrate a file-based configuration to (or from) a database-based configuration. Point the Mattermost server at the target configuration to start using it. Note that this command is only available in `--local` mode.

::

  mmctl config migrate [from_config] [to_config] [flags]

Examples
~~~~~~~~

::

  config migrate path/to/config.json "postgres://mmuser:mostest_password@localhost:5432/mattermost_test?sslmode=disable&connect_timeout=10"

Options
~~~~~~~

::

  -h, --help[=true|false]   help for migrate

Options inherited from parent commands
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

::

      --config string                             path to the configuration file (default "$XDG_CONFIG_HOME/mmctl/config")
      --disable-pager[=true|false]                disables paged output
      --insecure-sha1-intermediate[=true|false]   allows to use insecure TLS protocols, such as SHA-1
      --insecure-tls-version[=true|false]         allows to use TLS versions 1.0 and 1.1
      --json[=true|false]                         the output format will be in json format
      --local[=true|false]                        allows communicating with the server through a unix socket
      --quiet[=true|false]                        prevent mmctl to generate output for the commands
      --strict[=true|false]                       will only run commands if the mmctl version matches the server one
      --suppress-warnings[=true|false]            disables printing warning messages

SEE ALSO
~~~~~~~~

* `mmctl config <mmctl_config.rst>`_ 	 - Configuration

