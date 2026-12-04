.. _mmctl_channel_users_read-only:

mmctl channel users read-only
-----------------------------

Make channel members read-only

Synopsis
~~~~~~~~


Make some channel members read-only, so they can read the channel but not post, react or otherwise contribute.
Use the --remove flag to give them back their regular access. Channel admins must be demoted before they can be made read-only.

::

  mmctl channel users read-only [channel] [users] [flags]

Examples
~~~~~~~~

::

    channel users read-only myteam:mychannel user@example.com username
    channel users read-only myteam:mychannel user@example.com username --remove

Options
~~~~~~~

::

  -h, --help[=true|false]     help for read-only
      --remove[=true|false]   Remove the read-only restriction from the indicated users instead of adding it.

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

* `mmctl channel users <mmctl_channel_users.rst>`_ 	 - Management of channel users

