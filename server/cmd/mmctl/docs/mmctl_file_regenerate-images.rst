.. _mmctl_file_regenerate-images:

mmctl file regenerate-images
----------------------------

Regenerate missing previews and thumbnails of image files

Synopsis
~~~~~~~~


Regenerate the preview and thumbnail of each listed file from its original, if they are missing from the file store.

Each file is processed once, however often its ID is given. IDs are sent to the server in batches, and the server only works on a few files at a time.

The result for each file is one of:
  ok         the preview and thumbnail exist now
  disabled   the original is missing too, so the preview and thumbnail were turned off and clients show a generic icon
  failed     regeneration failed and the file was left unchanged; run the command again to retry it
  skipped    the file has no preview or thumbnail, for example because it is not an image
  not_found  no file has this ID

The command exits with an error if any file failed or was not found.

::

  mmctl file regenerate-images [fileIDs] [flags]

Examples
~~~~~~~~

::

    # Regenerate the images of two files
    $ mmctl file regenerate-images 8e2qyc3o4ifhxkctpmu1hng6qh tfx1aswrw7fq3dskpz6grd9b9y

    # Regenerate the images of the files listed in ids.txt, one ID per line
    $ mmctl file regenerate-images --file ids.txt

Options
~~~~~~~

::

      --batch-size int   Number of file IDs to send to the server per request, from 1 to 200 (default 50)
      --file string      Path to a file listing one file ID per line. Empty lines and lines starting with # are ignored.
  -h, --help             help for regenerate-images

Options inherited from parent commands
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

::

      --config string                path to the configuration file (default "$XDG_CONFIG_HOME/mmctl/config")
      --disable-pager                disables paged output
      --insecure-sha1-intermediate   allows to use insecure TLS protocols, such as SHA-1
      --insecure-tls-version         allows to use TLS versions 1.0 and 1.1
      --json                         the output format will be in json format
      --local                        allows communicating with the server through a unix socket
      --quiet                        prevent mmctl to generate output for the commands
      --strict                       will only run commands if the mmctl version matches the server one
      --suppress-warnings            disables printing warning messages

SEE ALSO
~~~~~~~~

* `mmctl file <mmctl_file.rst>`_ 	 - Management of uploaded files

