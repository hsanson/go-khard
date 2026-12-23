# go-khard

`go-khard` is a keyboard-driven terminal address book for vdirsyncer vCard
collections. It shares collection definitions with
[`go-khal`](https://github.com/hsanson/go-khal).

In Contacts or Details, press `o` to open the selected contact's email or web
page, or `y` to copy an email address, web page URL, or vCard file path. When
several values are available, use `j`/`k` to choose, Enter to act, and Esc/`q`
to cancel.

> [!WARNING]
> go-khard is beta software. Use it at your own risk: contact editing, moving,
> merging, and deletion modify vCard files directly and may cause data loss.
> Keep backups or use versioned/synchronized addressbooks before using it with
> important contacts.

## Installation

Requirements:

- Local vdir contact data, commonly synchronized by `vdirsyncer`
- A terminal with alternate-screen and color support

### Install From Release Binaries

Download the archive for your platform from the
[GitHub releases page](https://github.com/hsanson/go-khard/releases).

Release artifacts are named by version, operating system, and architecture. For
example: `go-khard_v0.5.0_linux_amd64.tar.gz`,
`go-khard_v0.5.0_darwin_arm64.tar.gz`, and
`go-khard_v0.5.0_windows_amd64.zip`.

Linux x86-64 example:

```sh
export VERSION=0.5.0
curl -LO https://github.com/hsanson/go-khard/releases/download/v${VERSION}/go-khard_v${VERSION}_linux_amd64.tar.gz
curl -LO https://github.com/hsanson/go-khard/releases/download/v${VERSION}/SHA256SUMS
sha256sum -c SHA256SUMS --ignore-missing
tar -xzf go-khard_v${VERSION}_linux_amd64.tar.gz
install -m 0755 go-khard ~/.local/bin/go-khard
```

Replace `VERSION` with the release you want to install.

### Install From Source

Source installs require Go 1.24.2 or newer:

```sh
go install github.com/hsanson/go-khard@latest
```

For a local checkout:

```sh
make install
```

Ensure the Go binary directory, usually `~/go/bin`, is in your `PATH`.

Print the application and build toolchain versions:

```sh
go-khard version
```

## Configuration

`go-khard` creates `${XDG_CONFIG_HOME:-$HOME/.config}/go-khard/config.toml`
when a command needs configuration. The app file controls editor choices:

```toml
[contact_types]
phone = ["satellite"]
email = ["school"]
address = ["vacation"]
```

These lists add to, rather than replace, the built-in vCard `TYPE` choices.
`phone`, `email`, and `address` show these extra types when adding or editing a
contact's phone numbers, email addresses, and postal addresses, respectively.

## Collections Configuration

go-khard reads addressbooks configuration from
`${XDG_CONFIG_HOME:-$HOME/.config}/go-khal/calendars.toml`. A missing file
means no addressbooks collections. Each path must be absolute and unique:

```toml
[[calendars]]
path = "/home/me/.local/share/vdirsyncer/contacts"
type = "contacts"
name = "Personal"
readonly = false

[[calendars]]
path = "/home/me/.local/share/vdirsyncer/mixed"
type = ["contacts", "events", "tasks"]
```

Only collections of type `contacts` are read by go-khard. Read-only collections can
be viewed and copied to writable collections, but not edited, moved, merged, or
deleted.

Copy, move, and merge destinations list only writable contact collections.
Duplicate names include a short path suffix; full paths are hidden.

### Vdirsyncer Import

The easiest way to create `calendars.toml` configuration is to import the
calendars from vdirsyncer configuration:

```sh
go-khard config from-vdirsyncer [path-to-vdirsyncer-config]
```

The command preserves existing collection settings for known paths.
Use `--config PATH` and `--calendars PATH` to set different configuration
destination paths. `go-khard config list-addressbooks` lists contact collections.

### Theme

The UI theme syncs with Omarchy currently selected theme. If you prefer to
create your own theme then copy the Omarchy generated theme and modify it to
your taste:

```sh
mkdir -p ~/.config/go-khard/theme.toml
cp ~/.local/state/omarchy/current/theme/go-khard.toml ~/.config/go-khard/theme.toml
```

The `~/.config/go-khard/theme.toml` takes precedence over the Omarchy generated
one. If Omarchy generated theme file does not exist refresh the theme so Omarchy
generates it:

```sh
omarchy theme refresh
```

## Contacts Management

### Copy

1. Select one or more contacts using "space" key.
1. Press `c` or click `Copy` button.
1. Choose a writable destination addressbook, select `Apply`, then `Confirm`.
1. Copies are created in the destination; the originals remain.

Addressbooks with `readonly` set won't appear as destination. Copying a contact to
the same addressbook it already belongs to creates a new contact with same
information but different UID. This is useful to create multiple contacts with
very similar data.

### Move

1. Select one or more contacts using "space" key.
1. Press `m` or click `Move` button.
1. Choose a writable destination addressbook, select `Apply`, then `Confirm`.
1. Contacts from other addressbooks move there; contacts already there remain unchanged.

If any of the selected contacts belongs to a read only addressbook, then the "move"
action is disabled. It is not possible to move a contact from a read only
addressbook.

### Merge

1. Select two or more contacts using "space" key.
1. Press `M` or click `Merge` button.
1. If the selected contacts come from more than one addressbook, choose a writable
   destination and select `Apply`. Otherwise, their shared addressbook is used.
1. Choose a value for each conflicting scalar field. Distinct list values,
   such as phone numbers, are combined.
1. Review the merged contact in the editor and select `Save`. This creates
   the new contact and removes the originals.

If any of the selected contacts belongs to a read only addressbook, then the "merge"
action is disabled. It is not possible to merge a contact from a read only
addressbook.

## Neomutt Integration

Either invocation can be used as a neomutt `query_command`:

```muttrc
set query_command = "go-khard query '%s'"
# The shorthand is also accepted:
# set query_command = "go-khard '%s'"
```

To add the sender of the current message, bind a key to pipe the full message to
`go-khard add-email`:

```muttrc
macro index,pager A "<pipe-message>go-khard add-email<enter>" "add sender to contacts"
```

go-khard searches for contacts with a similar name or email address. If it
finds any, choose one to merge with the sender or choose `Create new`. The
merge and contact forms close automatically after a successful save.
