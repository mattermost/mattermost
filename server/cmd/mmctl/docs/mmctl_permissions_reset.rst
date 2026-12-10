.. _mmctl_permissions_reset:

mmctl permissions reset
-----------------------

Reset default permissions for role (EE Only)

Synopsis
~~~~~~~~


Reset the given role's permissions to the set that was originally released with

::

  mmctl permissions reset <role_name> [flags]

Examples
~~~~~~~~

::

    # Reset the permissions of the 'system_read_only_admin' role.
    $ mmctl permissions reset system_read_only_admin

Options
~~~~~~~

::

  -h, --help[=true|false]   help for reset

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

