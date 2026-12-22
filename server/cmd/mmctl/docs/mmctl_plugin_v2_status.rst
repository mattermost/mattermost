.. _mmctl_plugin_v2_status:

mmctl plugin v2 status
----------------------

Show per-plugin v2 runtime diagnostics

Synopsis
~~~~~~~~


Display Plugin v2 runtime diagnostics including execution mode, runtime, database access, endpoints, filter counts, and live health check status.

::

  mmctl plugin v2 status [plugin-id] [flags]

Examples
~~~~~~~~

::

    plugin v2 status
    plugin v2 status com.mattermost.plugin-jira
    plugin v2 status --local --json

Options
~~~~~~~

::

  -h, --help[=true|false]   help for status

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

* `mmctl plugin v2 <mmctl_plugin_v2.rst>`_ 	 - Plugin v2 runtime diagnostics

