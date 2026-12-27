.. _mmctl_user_preference:

mmctl user preference
---------------------

Manage user preferences

Synopsis
~~~~~~~~


Manage user preferences

Options
~~~~~~~

::

  -h, --help[=true|false]   help for preference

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

* `mmctl user <mmctl_user.rst>`_ 	 - Management of users
* `mmctl user preference delete <mmctl_user_preference_delete.rst>`_ 	 - Delete a specific user preference
* `mmctl user preference get <mmctl_user_preference_get.rst>`_ 	 - Get a specific user preference
* `mmctl user preference list <mmctl_user_preference_list.rst>`_ 	 - List user preferences
* `mmctl user preference set <mmctl_user_preference_set.rst>`_ 	 - Set a specific user preference

