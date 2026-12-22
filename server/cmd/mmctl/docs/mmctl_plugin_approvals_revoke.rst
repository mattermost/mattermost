.. _mmctl_plugin_approvals_revoke:

mmctl plugin approvals revoke
-----------------------------

Revoke the approvals of a plugin

Synopsis
~~~~~~~~


Revoke all approvals of a plugin, or only the one for the given hash. A running plugin that is no longer approved is stopped.

::

  mmctl plugin approvals revoke [plugin-id] [flags]

Examples
~~~~~~~~

::

    plugin approvals revoke com.example.plugin
    plugin approvals revoke com.example.plugin --hash 188a81ba...

Options
~~~~~~~

::

      --hash string         Revoke only the approval for this permissions hash
  -h, --help[=true|false]   help for revoke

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

* `mmctl plugin approvals <mmctl_plugin_approvals.rst>`_ 	 - Manage permission approvals of Plugin v2 plugins

