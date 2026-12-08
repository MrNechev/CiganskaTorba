# Writing tools

A tool is any executable script plus a small YAML manifest. CiganskaTorba
renders a form from the manifest, runs the script with the values in
environment variables, and streams the output to the browser.

## The fastest way: import a script

1. Go to **Tools → Import script**.
2. Paste or upload a script. It must start with a shebang (`#!/usr/bin/env bash`,
   `#!/usr/bin/env python3`, ...). Give it a name.
3. Click **Import**. The script is saved as `/config/tools/<slug>/run.sh`
   (executable), next to a generated `tool.yaml`.

The generated manifest has:

- one `args` param, **Arguments**. Whatever you type is shell-split and passed
  as argv, exactly as if you had typed it after the script name in a terminal.
  Nothing is expanded or executed.
- an optional **Output folder**. If you pick one, the script runs in that folder
  and gets it as `$CT_OUT_DIR`.
- a description and help text taken from the comment block at the top of the
  script:

  ```bash
  #!/usr/bin/env bash
  # Re-date photos from their EXIF data.        <- description
  #
  # Usage: redate [--dry-run] [files...]        <- help text
  ```

The tool can run straight away. You can add typed fields later by editing the
manifest (below). See the [manifest reference](manifest-reference.md).

Your script runs inside the container, so it can only use programs that are in
the image: bash, coreutils, Python 3, ffmpeg, yt-dlp, gallery-dl, deno,
exiftool, ImageMagick, `heif-convert`, jq and curl. Scripts must not read from stdin: it is `/dev/null`. Turn any
`read` prompt into a param.

## Editing and forking tools

**Edit manifest** on a tool's page opens the manifest editor. It has two tabs
over the same `tool.yaml`:

- **Form**: title, description, help, category, lane, timeout, output folder
  and the parameter list. You can add, reorder and remove params and set their
  type, label, help, default, options, pattern, required and advanced flags.
  Edits are written into the YAML in place, so comments and the layout of
  everything else stay as they were.
- **YAML**: the raw file, for everything the form doesn't cover (secrets,
  `library`, `dedup`, `resume`, options with labels). Ctrl+S saves.

The manifest is validated on the server as you type, with the same checks as
when tools are loaded. **Save** stays disabled while there are problems. The
slug can't be changed, because it must match the folder name.

Built-in tools are part of the image and are read-only. **Fork** copies any
tool (built-in or your own) into `/config/tools/<new-slug>/`: the manifest,
the script and helper files such as `gallery-dl.json`. The copy gets a new
title and slug and opens in the editor. It keeps the original's `lane` and
`library` sections, so a forked Instagram tool still waits for the other
Instagram jobs and shares their already-downloaded items. To change the script
itself, edit `/config/tools/<slug>/run.sh` on disk and click **Reload**.

## The script contract

Everything is passed through environment variables, so a tool can also be run
by hand from a shell for debugging.

| Variable | Content |
|---|---|
| `CT_JOB_ID`, `CT_TOOL` | Job number and tool slug. |
| `CT_OUT_DIR` | Absolute output folder, already created. It is also the **working directory**. Empty if the tool has no output folder (the script then runs in `CT_WORK_DIR`). |
| `CT_WORK_DIR` | Private temp dir for this job, deleted when the job ends. |
| `CT_PARAM_<NAME>` | One per param. `bool` → `1` or empty. `multiselect` → comma-joined. `urls` → one per line. `folder` → absolute path. |
| `CT_PARAMS_JSON` | Path of a JSON file with all params, typed. Easier than env vars from Python. |
| `CT_SECRET_<NAME>` | For `file` secrets, the path of a 0600 copy in `CT_WORK_DIR`. For `value` secrets, the value. |
| `CT_ARCHIVE_GDL`, `CT_ARCHIVE_YTDLP` | Generated downloader archive files, when dedup is on (see [Library and dedup](library-and-dedup.md)). |
| `CT_DEDUP_SCOPE` | `folder`, `tool`, `platform` or `off`. Informational. |
| `CT_DRY_RUN` | `1` when a `dry_run` bool param is checked. |
| `CT_TOOLBOX_OVERLAY` | Folder of the downloaders installed by **Update downloaders** (see [configuration](configuration.md#toolbox-overlay)). When it exists, it is already first on `PYTHONPATH` and `PATH`. |
| `HOME` | A persistent folder under `/config/home`, so tools can keep their own config and caches. |

Other rules:

- `args` params are also appended to **argv**.
- The script runs in **its own process group**. **Cancel** sends `SIGTERM` to
  the whole group, then `SIGKILL` 10 seconds later, so child processes such as
  ffmpeg are stopped as well.
- **Exit codes**:
  - `0`: `succeeded`.
  - `75` (`EX_TEMPFAIL`): `stopped-resumable`. Use it for rate limits, login
    challenges and similar "try again later" cases.
  - Anything else: `failed`.
- Each line of output is stored in the job log and streamed live. Colours and
  progress bars (`\r`) display correctly in the browser.
- Before a line is stored or streamed, any secret value in it is replaced with
  `****`.

### Markers

Print these lines to stdout to talk to the UI. They are shown dimmed in the log.

| Marker | Effect |
|---|---|
| `::ct::file <path>` | Records a produced file: absolute, or relative to `CT_OUT_DIR`. It is listed on the job page. |
| `::ct::progress <done>/<total> [label]` | Updates the progress bar on the job page and the dashboard. |
| `::ct::resume <token>` | Sets the resume token explicitly (see [Resume](manifest-reference.md#resume)). |
| `::ct::warn <message>` | Shown as a highlighted warning. |

Tips for downloaders:

- yt-dlp: `--print after_move:'::ct::file %(filepath)s'` reports each finished
  file. Add `--no-quiet`, because `--print` otherwise silences the normal output.
- gallery-dl: `--Print 'after:::ct::file {_path}'`.

## A complete example

`/config/tools/heic-to-jpg/tool.yaml`:

```yaml
schema: 1
slug: heic-to-jpg
title: HEIC → JPG
description: Convert every .heic file in a folder to .jpg.
category: Photos
icon: image
entrypoint: run.sh
params:
  - name: source
    type: folder
    label: Folder with HEIC files
    required: true
  - name: quality
    type: int
    label: JPEG quality
    default: 90
    min: 1
    max: 100
  - name: delete_originals
    type: bool
    label: Delete the .heic files afterwards
```

`/config/tools/heic-to-jpg/run.sh`:

```bash
#!/usr/bin/env bash
set -euo pipefail
shopt -s nullglob nocaseglob

files=("$CT_PARAM_SOURCE"/*.heic)
total=${#files[@]}
n=0
for f in "${files[@]}"; do
  out="${f%.*}.jpg"
  heif-convert -q "$CT_PARAM_QUALITY" "$f" "$out" >/dev/null
  echo "::ct::file $out"
  if [[ -n "${CT_PARAM_DELETE_ORIGINALS}" ]]; then rm -- "$f"; fi
  n=$((n + 1))
  echo "::ct::progress $n/$total $(basename "$f")"
done
echo "converted $n file(s)"
```

Make the script executable (`chmod +x run.sh`), then click **Reload** on the
Tools page.

## Running a tool by hand

Because everything is passed through the environment, you can debug a tool
from a shell inside the container:

```sh
docker exec -it ciganskatorba bash
cd /data/media/test
CT_OUT_DIR=$PWD CT_WORK_DIR=$(mktemp -d) CT_PARAM_URLS='https://example.com/x' \
  /app/tools/gallery-dl/run.sh --simulate
```

## Concurrency: lanes

At most `CT_MAX_CONCURRENT_JOBS` jobs run at the same time (default 3). On top
of that, jobs in the same **lane** run one after another. Every tool has its own
lane unless it sets `lane:`. The built-in YouTube tools share the `youtube` lane
and the Instagram tools share the `instagram` lane, so they never hit the same
site in parallel.

## Validating

```sh
docker exec ciganskatorba ciganskatorba validate-tools /config/tools
```

This prints `ok <slug>` or the list of problems for every tool folder. The same
check runs whenever the tools are reloaded.
