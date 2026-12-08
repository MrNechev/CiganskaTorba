# Library and dedup

CiganskaTorba remembers what you have downloaded so a run never fetches the
same post or video twice. It works out "already downloaded" from **the files
on disk**: anything in a library folder counts, whether a job saved it or you
copied it there over SFTP, rsync or SMB. You never need an import step for
files in a tool's output folder.

## Items

Each tool with a `library` section in its manifest (all built-in Instagram and
YouTube tools have one) says how to read an **item id** from a file name:

| Platform | File name | Item |
|---|---|---|
| instagram | `Photo by someone [C-x_9AbcDe1] (2).jpg` | `C-x_9AbcDe1`, part 2 |
| instagram | `Video by someone [DQx7abcDEF].mp4` | `DQx7abcDEF`, part 1 |
| youtube | `Some title [jNQXAC9IVRw].mkv` | `jNQXAC9IVRw` |

An item is identified by **platform + id**, so it is the same item whichever
tool downloaded it. The patterns are in [the manifest reference](manifest-reference.md#library-and-dedup).

## Library folders

A **library folder** is a folder linked to a tool. Its files, including those
in sub-folders, belong to the library.

- **Output folders are linked automatically** the first time a tool runs into
  them. The link is on the folder you pick. The tool's own sub-folder (for
  example the profile name) sits inside it.
- **Adopt** any other folder, such as an old collection or a backup, on the
  Library page (below).
- Folders can be nested. A file belongs to the deepest library folder that
  contains it. A job never changes the tool of a folder you adopted.
- **Remove** a folder from the library and its files stop counting. Nothing
  on disk is touched.

### When folders are scanned

- at startup (in the background), and then every `CT_SCAN_INTERVAL` (default
  `6h`, `0` turns it off);
- right **before each job**, for that job's output folder, so files you just
  copied in are skipped;
- right **after each job**, so its files are indexed straight away;
- when you click **Rescan**.

Scans are incremental: only files whose size or modification time changed are
looked at again. 50,000 files take about 3 s to index the first time and well
under a second to rescan.

Hidden files and folders (names starting with `.`), downloader temporary files
(`.part`, `.ytdl`, `.tmp`) and archive files are ignored.

### File states

| State | Meaning | Counts as downloaded? |
|---|---|---|
| present | on disk | yes |
| missing | deleted or moved since the last scan | **yes**, unless the run has **Re-download files I deleted** ticked |
| forgotten | you clicked **Forget** for the item | no (until the file changes, for example because it was downloaded again) |
| unrecognised | no item id in the name | no; listed on the Library page |

Deleted files still count, so tidying up a folder doesn't bring the posts
back on the next run.

## Skipping already-downloaded items (dedup)

The run form's **Skip already downloaded** setting picks the scope:

| Scope | Skips items already… |
|---|---|
| in this folder tree (`folder`) | in the job's output folder or below it. This is the default, and how the old scripts behaved. |
| anywhere this tool downloaded to (`tool`) | in any library folder linked to the same tool. |
| anywhere in the library (`platform`) | anywhere in the library, whichever tool saved it. A reel already in `saved/` is not fetched again for a profile folder. |
| off | nowhere: everything is downloaded. |

Each tool sets its default scope with `dedup.default_scope`.

### How it works

Downloaders already know how to skip items listed in an archive file. Before a
job, CiganskaTorba **generates** that archive from the library index, in the
job's private work folder, and passes its path to the tool:

- `CT_ARCHIVE_GDL`: a gallery-dl archive, a SQLite file with
  `CREATE TABLE archive (entry TEXT PRIMARY KEY) WITHOUT ROWID`. Entries follow
  the tool's `library.archive.gallery-dl` format, for example
  `instagram<shortcode>_<part>`.
- `CT_ARCHIVE_YTDLP`: a yt-dlp `--download-archive` text file, one
  `youtube <id>` line per item.

The tool hands the file to its downloader with `--download-archive` (both
gallery-dl and yt-dlp take that option). After the job, new entries the downloader wrote are read back
and recorded against the output folder. An item saved under a name the
pattern doesn't recognise therefore still counts. The job log shows what
happened, for example:

```
dedup (folder): skipping 1240 known instagram item(s); 1243 file(s) in the output folder
…
library: indexed 6 new file(s)
```

The archive is a throw-away copy. The downloaders never own state, and
deleting or adding files on disk is all it takes to change what counts.

### Already downloaded? (pre-flight)

For tools whose inputs are URLs (single Instagram posts, YouTube videos), the
run form looks up each URL's item id as you type and shows **Already
downloaded: `<id>` `<date>` → `<path>`**. Tick **download anyway** to fetch an
item again in this run. With skipping turned off, the box is only a reminder.

### Downloading something again

- one item: tick **download anyway** in the run form, or search for it on the
  Library page and click **Forget**;
- everything you deleted from a folder: tick **Re-download files I deleted**;
- everything: set **Skip already downloaded** to off.

## Adopting a folder

**Library → Adopt a folder**, then pick the folder. The preview shows:

- which tool recognises the most files (the tools of one platform recognise
  the same names, so pick the one you will run into that folder; it matters
  for the `tool` scope);
- how many files are recognised, with examples of both kinds;
- any **downloader archives** found in the folder.

**Adopt** links the folder, imports the archives and indexes the files.
Nothing is moved, renamed or modified.

### Legacy archives

- **yt-dlp `archive.txt`** (any `*.archive.txt` too): lines such as
  `youtube jNQXAC9IVRw` or `instagram DQx7abcDEF` are imported as items in
  the archive's folder. Old playlists downloaded with a `%(title)s.%(ext)s`
  template have no id in their file names. Their `archive.txt` is the only way
  to recognise them, so adopt those folders.
- **gallery-dl archives** (`*.sqlite3`): entries in the format of an installed
  tool (`instagram<shortcode>_<part>`) are imported. Archives written by the
  old scripts are keyed by Instagram's numeric media id, which is not in any
  file name. Their entries are stored as "legacy entries" for the record, and
  those folders are recognised by their file names instead.

Files the tool can't read an id from are indexed as *unrecognised*. Click the
count on the folder to see them.

## API

See [API → Library](api.md#library).
