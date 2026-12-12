.. _mmctl_post_create:

mmctl post create
-----------------

Create a post

Synopsis
~~~~~~~~


Create a post in a channel or send a direct message to a user by prefixing the user with '@'.

::

  mmctl post create [flags]

Examples
~~~~~~~~

::

    post create myteam:mychannel --message "some text for the post"
    post create @target-user --message "some text for the direct message"
    post create myteam:mychannel --message "see attachment" --file ./report.pdf --file ./image.png

Options
~~~~~~~

::

  -b, --burn-on-read[=true|false]   Message will be deleted after a certain time after being read
  -f, --file stringArray            Path to a local file to attach to the post. Can be specified multiple times to attach multiple files
  -h, --help[=true|false]           help for create
  -m, --message string              Message for the post
  -r, --reply-to string             Post id to reply to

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

* `mmctl post <mmctl_post.rst>`_ 	 - Management of posts

