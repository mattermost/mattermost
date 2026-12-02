.. _mmctl_user_delete:

mmctl user delete
-----------------

Delete users

Synopsis
~~~~~~~~


Permanently delete some users.
Permanently deletes one or multiple users along with all related information including posts from the database.

::

  mmctl user delete [users] [flags]

Examples
~~~~~~~~

::

    user delete user@example.com

Options
~~~~~~~

::

      --confirm[=true|false]   Confirm you really want to delete the user and a DB backup has been performed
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

* `mmctl user <mmctl_user.rst>`_ 	 - Management of users

