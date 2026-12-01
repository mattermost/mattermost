.. _mmctl_team_modify:

mmctl team modify
-----------------

Modify teams

Synopsis
~~~~~~~~


Modify teams' privacy setting to public or private

::

  mmctl team modify [teams] [flag] [flags]

Examples
~~~~~~~~

::

    team modify myteam --private

Options
~~~~~~~

::

  -h, --help[=true|false]      help for modify
      --private[=true|false]   Modify team to be private.
      --public[=true|false]    Modify team to be public.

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

