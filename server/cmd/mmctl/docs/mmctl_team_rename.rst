.. _mmctl_team_rename:

mmctl team rename
-----------------

Rename team

Synopsis
~~~~~~~~


Rename an existing team. The team's name (the URL slug) and/or its display name can be changed.

::

  mmctl team rename [team] [flags]

Examples
~~~~~~~~

::

    team rename old-team --name new-team --display-name 'New Display Name'

Options
~~~~~~~

::

      --display-name string   New team display name
  -h, --help[=true|false]     help for rename
      --name string           New team name (the URL slug)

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

* `mmctl team <mmctl_team.rst>`_ 	 - Management of teams

