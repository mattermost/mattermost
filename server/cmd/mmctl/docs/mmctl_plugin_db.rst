.. _mmctl_plugin_db:

mmctl plugin db
---------------

Inspect Plugin v2 database access and provisioning diagnostics

Synopsis
~~~~~~~~


Inspect Plugin v2 database access and provisioning diagnostics

Options
~~~~~~~

::

  -h, --help[=true|false]   help for db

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

* `mmctl plugin <mmctl_plugin.rst>`_ 	 - Management of plugins
* `mmctl plugin db doctor <mmctl_plugin_db_doctor.rst>`_ 	 - Verify Plugin v2 database provisioning and Core-table privilege isolation
* `mmctl plugin db grants <mmctl_plugin_db_grants.rst>`_ 	 - Inspect Plugin v2 database schema and role grants
* `mmctl plugin db revoke <mmctl_plugin_db_revoke.rst>`_ 	 - Revoke Plugin v2 database access by suspending filters and disabling the plugin
* `mmctl plugin db rotate <mmctl_plugin_db_rotate.rst>`_ 	 - Verify and report database credential rotation readiness for a Plugin v2 plugin
* `mmctl plugin db status <mmctl_plugin_db_status.rst>`_ 	 - Show Plugin v2 database access and provisioning status

