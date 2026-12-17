.. _mmctl_team_delete:

mmctl team delete
-----------------

Delete teams

Synopsis
~~~~~~~~


Permanently delete some teams.
Permanently deletes a team along with all related information including posts from the database.

::

  mmctl team delete [teams] [flags]

Examples
~~~~~~~~

::

    team delete myteam

Options
~~~~~~~

::

      --confirm[=true|false]   Confirm you really want to delete the team and a DB backup has been performed.
  -h, --help[=true|false]      help for delete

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

