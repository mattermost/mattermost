.. _mmctl_roles_member:

mmctl roles member
------------------

Remove system admin privileges

Synopsis
~~~~~~~~


Remove system admin privileges from some users.

::

  mmctl roles member [users] [flags]

Examples
~~~~~~~~

::

    # You can remove admin privileges from one user
    $ mmctl roles member john_doe

    # Or demote multiple users at the same time
    $ mmctl roles member john_doe jane_doe

Options
~~~~~~~

::

  -h, --help[=true|false]   help for member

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

* `mmctl roles <mmctl_roles.rst>`_ 	 - Manage user roles

