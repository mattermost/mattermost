.. _mmctl_plugin_db_rotate:

mmctl plugin db rotate
----------------------

Verify and report database credential rotation readiness for a Plugin v2 plugin

Synopsis
~~~~~~~~


Inspect active database roles and rotation readiness for a Plugin v2 plugin and verify gatekeeper health.

::

  mmctl plugin db rotate [plugin-id] [flags]

Examples
~~~~~~~~

::

    plugin db rotate com.mattermost.plugin-boards
    plugin db rotate com.mattermost.plugin-boards --json

Options
~~~~~~~

::

  -h, --help[=true|false]   help for rotate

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

* `mmctl plugin db <mmctl_plugin_db.rst>`_ 	 - Inspect Plugin v2 database access and provisioning diagnostics

