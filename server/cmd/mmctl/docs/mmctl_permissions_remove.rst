.. _mmctl_permissions_remove:

mmctl permissions remove
------------------------

Remove permissions from a role (EE Only)

Synopsis
~~~~~~~~


Remove one or more permissions from an existing role (Only works in Enterprise Edition).

::

  mmctl permissions remove <role> <permission...> [flags]

Examples
~~~~~~~~

::

    permissions remove system_user list_open_teams
    permissions remove system_manager sysconsole_read_user_management_channels

Options
~~~~~~~

::

  -h, --help[=true|false]   help for remove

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

* `mmctl permissions <mmctl_permissions.rst>`_ 	 - Management of permissions

