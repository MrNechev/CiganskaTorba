# Manifest reference

Every tool is a folder holding a `tool.yaml` manifest and an executable
entrypoint:

```
/config/tools/<slug>/
├── tool.yaml
└── run.sh        # any executable with a shebang: bash, python, ...
```

Built-in tools live in the image under `/app/tools`. User tools (imported,
forked or written by hand) live under `/config/tools`. Click **Reload** on the
Tools page after editing files on disk, or edit the manifest in the browser
with **Edit manifest** on the tool's page (see
[writing tools](writing-tools.md#editing-and-forking-tools)).

Manifests are validated when they are loaded. An invalid tool still shows up in
the UI with its error message so you can fix it, but it cannot run. Check a
folder from the command line with:

```sh
docker exec ciganskatorba ciganskatorba validate-tools /config/tools
```

## Full example

```yaml
schema: 1
slug: instagram-profile
title: Instagram profile
description: Download all posts and reels of a profile.
help: |
  Longer help text shown next to the run form.

  Blank lines separate paragraphs.
category: Instagram
icon: instagram
entrypoint: run.sh
lane: instagram
tty: false
timeout: 12h
secrets:
  - name: instagram_cookies
    type: file
    required: true
    help: Netscape cookies.txt for instagram.com
params:
  - { name: user, type: string, label: Username or profile URL, required: true }
  - name: include
    type: multiselect
    options: [posts, reels, stories, highlights]
    default: [posts, reels]
  - { name: dry_run, type: bool, label: Dry run (list only) }
  - { name: extra_args, type: args, label: Extra gallery-dl arguments, advanced: true }
output:
  required: true
  subdir: "{{ .user | safe }}"
library:
  platform: instagram
  filename_id: '\[(?P<id>[A-Za-z0-9_-]{5,})\](?: \((?P<part>\d+)\))?\.[A-Za-z0-9]+$'
  url_id: 'instagram\.com/(?:[^/]+/)?(?:p|reel|reels|tv)/(?P<id>[A-Za-z0-9_-]+)'
  part_default: 1
  archive:
    gallery-dl: 'instagram{id}_{part}'
dedup:
  default_scope: folder
  archives: [gallery-dl]
resume:
  pattern: "-o cursor=(?P<token>[^\\s']+)"
  param: resume_cursor
```

## Top-level fields

| Field | Required | Description |
|---|---|---|
| `schema` | yes | Always `1`. |
| `slug` | yes | Unique id: lowercase letters, digits and dashes (`^[a-z0-9][a-z0-9-]*$`). It should match the folder name. |
| `title` | yes | Shown in the UI. |
| `description` | | One line, shown on the tool card. |
| `help` | | Longer text, shown beside the run form. Blank lines separate paragraphs. |
| `category` | | Groups tools on the Tools page. Tools without one go under "Other". |
| `icon` | | Icon name (for example `youtube`, `instagram`, `download`, `terminal`). |
| `entrypoint` | yes | File name of the executable inside the tool folder. Paths and `..` are rejected. |
| `lane` | | Jobs in the same lane run **one at a time**. Defaults to a lane named after the slug. Built-ins use `youtube` and `instagram`, so two Instagram tools never hit the site at the same time. |
| `tty` | | `true` runs the script under a pseudo-terminal. Only use it if the program refuses to work without one; most downloaders print better logs without it. |
| `timeout` | | Hard limit, such as `90m`, `12h` or `2d`. When it is reached the job is cancelled and marked `failed`. |
| `secrets` | | See [Secrets](#secrets). |
| `params` | | See [Params](#params). |
| `output` | | See [Output](#output). Without it the tool gets no output folder. |
| `library` | | How files from this tool are recognised. See [Library and dedup](library-and-dedup.md). |
| `dedup` | | Requires `library`. |
| `resume` | | Enables the **Resume** button. See [Resume](#resume). |

Unknown fields are an error, so typos are caught.

## Params

Every param is shown as a form field and passed to the script as
`CT_PARAM_<NAME>` (the name in upper case).

| Field | Description |
|---|---|
| `name` | Lowercase letters, digits and `_`, starting with a letter. Must be unique. |
| `type` | One of the types below. Default `string`. |
| `label` | Field label. Defaults to the name. |
| `help` | Small text under the field. |
| `required` | Must be non-empty. |
| `default` | Initial value. Its type must fit the param: a list for `multiselect` and a number for `int`. |
| `placeholder` | Placeholder text. |
| `options` | Required for `select` and `multiselect`. Each option is either a plain string or `{value, label}`. |
| `pattern` | Regular expression (Go RE2 syntax). Each value must match it. For `urls` each line must match. |
| `min`, `max` | Bounds for `int`. |
| `advanced` | Hide the field under "Advanced" in the form. |

| Type | Form field | `CT_PARAM_<NAME>` |
|---|---|---|
| `string` | single line | the text |
| `text` | multi-line | the text |
| `url` | single line, must be `http(s)://` | the URL |
| `urls` | multi-line, one URL per line, blank lines dropped | URLs joined with newlines |
| `int` | number | decimal number |
| `bool` | checkbox | `1` or empty |
| `select` | dropdown | the chosen value |
| `multiselect` | checkboxes | values joined with commas |
| `folder` | folder picker | absolute path inside a root |
| `args` | single line | the raw text. It is also **shell-split and appended to argv** (quotes and backslashes are honoured, nothing is expanded or executed). |

Values are validated on the server before a job is created. The form shows
errors next to the fields.

A param named `dry_run` of type `bool` also sets `CT_DRY_RUN=1`.

## Secrets

```yaml
secrets:
  - name: instagram_cookies
    type: file          # file | value
    required: true
    help: Netscape cookies.txt for instagram.com
```

A secret is stored once (encrypted) on the **Secrets** page and shared by every
tool that declares the same `name`.

- `file`: `CT_SECRET_<NAME>` is the path of a 0600 temporary copy inside the
  job's work dir. It is deleted when the job ends.
- `value`: `CT_SECRET_<NAME>` is the value itself.

A job cannot start while a `required` secret is missing. Secret values are
replaced with `****` in the log.

See [Secrets and cookies](secrets-and-cookies.md).

## Output

```yaml
output:
  required: true
  subdir: "{{ .user | safe }}"
```

When `output` is present, the run form has an **Output folder** picker. The
chosen folder plus the rendered `subdir` becomes `CT_OUT_DIR`. It is created
before the script starts and is also the script's working directory.

`required: false` makes the folder optional. Without an output folder,
`CT_OUT_DIR` is empty and the script runs in its work dir.

`subdir` is a Go [text/template](https://pkg.go.dev/text/template). It sees the
param values (`{{ .user }}`) and these functions:

| Function | Example |
|---|---|
| `lower`, `upper`, `trim` | `{{ .user \| lower }}` |
| `trimPrefix`, `trimSuffix` | `{{ trimPrefix "@" .user }}` |
| `replace` | `{{ replace "/" "-" .name }}` |
| `regexReplaceAll` | `{{ regexReplaceAll "^.*instagram\\.com/([^/?]+).*$" "$1" .user }}` |
| `safe` | Makes the value usable as a single folder name: `/`, `\` and control characters become `_`, and `.` or `..` becomes `_`. |

The rendered subdir must stay inside the chosen folder. `..` is rejected.

## Resume

```yaml
resume:
  pattern: "-o cursor=(?P<token>[^\\s']+)"
  param: resume_cursor
```

While a job runs, every log line is matched against `pattern`, and the
**last** match is kept as the resume token. An explicit `::ct::resume <token>`
marker sets the token too. Once the job has finished (whatever its status), the
job page shows **Resume** if it has a token. A script that stops early because
of a rate limit should exit with `75`, so the job is marked
`stopped-resumable` rather than `failed`. Resume starts a new job with the same params, plus `param` set to
the token, so the script receives `CT_PARAM_RESUME_CURSOR`.

`param` does not have to be declared under `params`. If it is declared, use an
`advanced` `string` param so it can also be set by hand.

## Library and dedup

```yaml
library:
  platform: youtube
  filename_id: '\[(?P<id>[A-Za-z0-9_-]{11})\]\.[A-Za-z0-9]+$'
  url_id: '(?:youtube\.com/watch\?(?:[^#]*&)?v=|youtu\.be/)(?P<id>[A-Za-z0-9_-]{11})'
  archive:
    yt-dlp: 'youtube {id}'
dedup:
  default_scope: folder      # folder | tool | platform | off
  archives: [yt-dlp]         # gallery-dl and/or yt-dlp
```

| Field | Description |
|---|---|
| `library.platform` | Items with the same platform and id are the same item, whichever tool downloaded them. |
| `library.filename_id` | Regex on the **file name**. It needs a `(?P<id>…)` group and may have a `(?P<part>…)` group (the carousel index). |
| `library.url_id` | Regex that pulls the id out of an input URL. It is used by the pre-flight check. |
| `library.part_default` | Part number used when the file name has no part (usually `1`). |
| `library.archive.<kind>` | Format of one line in the downloader's archive file. It uses `{id}` and optionally `{part}`. `gallery-dl` and `yt-dlp` are supported. |
| `dedup.default_scope` | Preselected **Skip already downloaded** scope in the run form. |
| `dedup.archives` | Which archive files to generate before a run. Each one needs a matching `library.archive` entry. |

Patterns use Go RE2 syntax and are matched against the base file name only.
How scopes work, and how the archives are generated, is described in
[Library and dedup](library-and-dedup.md).
