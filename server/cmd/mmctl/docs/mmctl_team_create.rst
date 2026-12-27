.. _mmctl_team_create:

mmctl team create
-----------------

Create a team

Synopsis
~~~~~~~~


Create a team.

::

  mmctl team create [flags]

Examples
~~~~~~~~

::

    team create --name mynewteam --display-name "My New Team"
    team create --name private --display-name "My New Private Team" --private

Options
~~~~~~~

::

      --display-name string    Team Display Name
      --email string           Administrator Email (anyone with this email is automatically a team admin)
  -h, --help[=true|false]      help for create
      --name string            Team Name
      --private[=true|false]   Create a private team.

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

