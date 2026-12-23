.. _mmctl_plugin_approvals_approve:

mmctl plugin approvals approve
------------------------------

Approve the permissions of a plugin

Synopsis
~~~~~~~~


Approve the permissions of a plugin. The hash, shown by "plugin approvals list", identifies exactly the permissions you reviewed.

::

  mmctl plugin approvals approve [plugin-id] [flags]

Examples
~~~~~~~~

::

    plugin approvals approve com.example.plugin --hash 188a81ba...
    plugin approvals approve com.example.plugin --hash 188a81ba... --acknowledge-privileged

Options
~~~~~~~

::

      --acknowledge-privileged[=true|false]   Confirm that a Privileged plugin may get full access to the server's data. A plugin with full_config=true also gets the whole configuration, including the database password, the S3 keys and all other secrets
      --hash string                           Hash of the permissions to approve
  -h, --help[=true|false]                     help for approve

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

