.. _mmctl_plugin_approvals_list:

mmctl plugin approvals list
---------------------------

List permission approvals

Synopsis
~~~~~~~~


List the permissions each plugin asks for, the plugin author's reasons, the risk tier and whether an admin approved them.

::

  mmctl plugin approvals list [flags]

Examples
~~~~~~~~

::

    plugin approvals list

Options
~~~~~~~

::

  -h, --help[=true|false]   help for list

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

