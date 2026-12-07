.. _mmctl_config_history:

mmctl config history
--------------------

List saved configurations

Synopsis
~~~~~~~~


Lists the configurations saved by the server, newest first, with the settings that changed in each one. The server keeps this history only when its configuration is stored in the database.

Only settings you have permission to read are listed, and sensitive values are always hidden.

::

  mmctl config history [flags]

Examples
~~~~~~~~

::

    config history
    config history --detailed
    config history --page 1 --per-page 20

Options
~~~~~~~

::

      --detailed[=true|false]   Show the old and new value of each changed setting
  -h, --help[=true|false]       help for history
      --page int                Page number to fetch for the list of saved configurations
      --per-page int            Number of saved configurations to be fetched (default 10)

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

