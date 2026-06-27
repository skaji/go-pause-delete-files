# pause-delete-files

`pause-delete-files` lists and deletes files from your PAUSE account.

It talks to the PAUSE delete-files page, so it uses the same file names that
PAUSE exposes in that form. Files already scheduled for deletion are omitted
from the list.

## Installation

```console
go install github.com/skaji/go-pause-delete-files/cmd/pause-delete-files@latest
```

Or build from a local checkout:

```console
go build ./cmd/pause-delete-files
```

## Authentication

Set your PAUSE credentials in environment variables:

```console
export PAUSE_USERNAME=YOUR_PAUSE_ID
export PAUSE_PASSWORD=YOUR_PAUSE_PASSWORD
```

## List Files

Run the command without arguments:

```console
pause-delete-files > delete-files.tsv
```

The output is TSV without a header. The first column is always the file name:

```text
file	modified	indexed
```

`modified` is formatted as RFC3339 when PAUSE provides a parseable timestamp.
`indexed` is either `indexed` or `NA`.

## Delete Files

Edit the TSV file and keep only the rows you want to delete. Then pass it to
the command:

```console
pause-delete-files delete-files.tsv
```

Only the first tab-separated column is used as the file name. Empty lines and
lines whose first column starts with `#` are ignored.

Before submitting the deletion request, the command checks that every requested
file still appears in the current PAUSE delete form. It then asks for
confirmation:

```text
Are you sure to delete 25 files?
```

Answer `y` or `yes` to continue. Any other answer cancels the deletion.

## License

MIT
