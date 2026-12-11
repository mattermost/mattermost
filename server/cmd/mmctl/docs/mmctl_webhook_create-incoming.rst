.. _mmctl_webhook_create-incoming:

mmctl webhook create-incoming
-----------------------------

Create incoming webhook

Synopsis
~~~~~~~~


create incoming webhook which allows external posting of messages to specific channel

::

  mmctl webhook create-incoming [flags]

Examples
~~~~~~~~

::

    webhook create-incoming --channel [channelID] --user [userID] --display-name [displayName] --description [webhookDescription] --lock-to-channel --icon [iconURL]

Options
~~~~~~~

::

      --channel string                 Channel ID (required)
      --description string             Incoming webhook description
      --display-name string            Incoming webhook display name
  -h, --help[=true|false]              help for create-incoming
      --icon string                    Icon URL
      --lock-to-channel[=true|false]   Lock to channel
      --user string                    User ID (required)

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

* `mmctl webhook <mmctl_webhook.rst>`_ 	 - Management of webhooks

