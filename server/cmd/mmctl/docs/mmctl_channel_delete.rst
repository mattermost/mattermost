.. _mmctl_channel_delete:

mmctl channel delete
--------------------

Delete channels

Synopsis
~~~~~~~~


Permanently delete some channels.
Permanently deletes one or multiple channels along with all related information including posts from the database.

Before deleting a large number of channels, turn off Elasticsearch indexing (ElasticsearchSettings.EnableIndexing) and leave the Elasticsearch or OpenSearch cluster running. After the deletes finish, turn indexing back on and run a bulk index. See https://docs.mattermost.com/administration-guide/configure/environment-configuration-settings#enable-elasticsearch-indexing

::

  mmctl channel delete [channels] [flags]

Examples
~~~~~~~~

::

    channel delete myteam:mychannel

Options
~~~~~~~

::

      --confirm[=true|false]   Confirm you really want to delete the channel and a DB backup has been performed.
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

* `mmctl channel <mmctl_channel.rst>`_ 	 - Management of channels

