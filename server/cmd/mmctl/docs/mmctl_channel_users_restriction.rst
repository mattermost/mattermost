.. _mmctl_channel_users_restriction:

mmctl channel users restriction
-------------------------------

Set the restriction of channel members

Synopsis
~~~~~~~~


Set the restriction of some channel members. Read-only members can read the channel but not post, react or otherwise contribute. Commenters can also reply in threads, react and upload files, but cannot start new threads.
Use "none" to give them back their regular access. Channel admins must be demoted before they can be restricted. Team and system role permissions still apply in addition to the restriction.

::

  mmctl channel users restriction [channel] [none|read-only|commenter] [users] [flags]

Examples
~~~~~~~~

::

    channel users restriction myteam:mychannel read-only user@example.com username
    channel users restriction myteam:mychannel commenter user@example.com username
    channel users restriction myteam:mychannel none user@example.com username

Options
~~~~~~~

::

  -h, --help[=true|false]   help for restriction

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

