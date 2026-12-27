.. _mmctl_group_team_status:

mmctl group team status
-----------------------

Show's the group constrain status for the specified team

Synopsis
~~~~~~~~


Show's the group constrain status for the specified team

::

  mmctl group team status [team] [flags]

Examples
~~~~~~~~

::

    group team status myteam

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

* `mmctl group team <mmctl_group_team.rst>`_ 	 - Management of team groups

