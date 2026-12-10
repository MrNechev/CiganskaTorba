# Secrets and cookies

Some tools need credentials: browser cookies for a site you are logged in to
(Instagram, private YouTube playlists, ...) or an API key. They are stored once
on the **Secrets** page and handed to every tool that asks for them.

## How secrets work

- A tool declares the secrets it needs in its manifest
  (see the [manifest reference](manifest-reference.md#secrets)):

  ```yaml
  secrets:
    - name: instagram_cookies
      type: file          # file | value
      required: true
  ```

- Secrets are shared by name. The three Instagram tools all use
  `instagram_cookies`, and the two Reddit tools use `reddit_cookies`, so you
  set each once.
- The Secrets page lists every secret a tool declares, even if it isn't set yet,
  plus any you created yourself.
- While a job runs:
  - a `file` secret becomes a 0600 file in the job's private temp dir, and the
    script gets its path in `CT_SECRET_<NAME>`. The file is deleted when the job
    ends.
  - a `value` secret is passed as the environment variable itself.
- Secret values are replaced with `****` in job logs. For cookie files, every
  cookie value of 8 or more characters is masked.
- A job whose tool **requires** a secret that isn't set is refused, and the
  error links to the Secrets page.

### Storage

Secrets are encrypted with AES-256-GCM before they are written to the database.
The secret's name is bound to the ciphertext, so an encrypted value can't be
swapped into another secret. The key comes from:

1. `CT_SECRET_KEY`, if set. Use 64 hex characters (`openssl rand -hex 32`) or
   base64 of 32 bytes; any other string is treated as a passphrase and
   stretched with argon2id.
2. Otherwise `/config/secret.key`, generated with mode 0600 on first start.

If the key changes, stored secrets can no longer be decrypted (jobs say "cannot
decrypt secret"). Set them again.

The API never returns a secret's value. You can only replace or delete it.

### Expiry warnings

When a cookie file is saved, CiganskaTorba looks for the site's login cookie and
records when it expires:

| Site | Login cookie |
|---|---|
| instagram.com | `sessionid` |
| youtube.com, google.com | `__Secure-3PSID`, `SAPISID` or `SID` |
| reddit.com | `reddit_session` or `token_v2` |
| tiktok.com | `sessionid` |
| x.com, twitter.com | `auth_token` |
| facebook.com | `xs` or `c_user` |
| deviantart.com | `auth` |
| pixiv.net | `PHPSESSID` |

The Secrets page shows the expiry date. The dashboard warns 7 days before it
expires and once it has expired. Saving a file without the login cookie
("you may not be logged in") or with an expired one shows a warning, but still
saves it.

Instagram can also end a session early: if you log out in the browser, change
your password, or it shows a login challenge. A job that stops for that reason
links to the secret, so you can re-export the cookies and click **Resume**.

## Getting cookies

The cookies must come from a browser where you are logged in to the site. Use
the **same account** you want to download with.

### Option 1: `push-cookies` (recommended)

[`contrib/push-cookies/push-cookies`](../contrib/push-cookies/push-cookies) is a
small Python 3 script with no dependencies. You run it on **your own computer**,
the one with the browser. It reads the browser's cookie database, decrypts it,
keeps only the cookies of the domain you name, and uploads them as a secret. Run
it again whenever the cookies change, for example from a weekly cron job.

1. In CiganskaTorba, open **Settings → API tokens** and create a token. Copy it:
   it is shown only once.
2. On your computer, save the token in a file only you can read:

   ```sh
   install -m 600 /dev/null ~/.config/ciganskatorba-token
   echo 'ct_…' > ~/.config/ciganskatorba-token
   ```

3. Push the cookies:

   ```sh
   ./push-cookies --browser firefox --domain instagram.com \
       --secret instagram_cookies \
       --url https://torba.example.org --token-file ~/.config/ciganskatorba-token
   ```

   ```
   exported 10 cookie(s) for instagram.com
     sessionid: expires 2027-06-30 (in 204 days)
   uploaded to secret 'instagram_cookies'
   ```

   For Reddit, use `--domain reddit.com --secret reddit_cookies`.

Options:

| Option | |
|---|---|
| `--browser` | `firefox` (default), `chrome`, `chromium`, `vivaldi`, `brave`, `edge` or `opera`. |
| `--profile` | Profile name (`Profile 1`), profile folder, or the cookie database file itself. Defaults to the default profile. Regular, flatpak and snap installs are found automatically. |
| `--domain` | Cookie domain; subdomains are included. Repeat it for several sites. |
| `--require` | A cookie that must be present. For the sites in the table above, the login cookie is required by default. |
| `--secret`, `--url` | Where to upload. `--url` can also come from `$CT_URL`. |
| `--token-file` | File with the API token. Otherwise `$CT_TOKEN` is used, or you are prompted. |
| `--output FILE` | Write a cookies.txt (mode 0600) instead of uploading. |
| `--wallet` | KWallet wallet name (default `kdewallet`). |
| `--insecure-http` | Allow uploading over plain `http://` to a host other than localhost. |

Cookie values are never printed.

**Browser notes**

- **Firefox** stores cookies unencrypted, so no keyring is involved.
- **Chromium-based browsers on Linux** encrypt cookies with a key from KWallet
  (KDE) or the Secret Service (GNOME keyring), read with `kwallet-query` or
  `secret-tool`. The wallet must be unlocked, which it is when you are logged in
  to your desktop. Vivaldi and Brave store their key under Chrome's name; the
  script tries the likely entries. Decryption uses the Python `cryptography`
  package if it is installed, and otherwise the `openssl` command.
- **macOS**: the key is read from the Keychain. macOS may ask you to allow it.
- **Windows** Chromium browsers use app-bound encryption, which can't be
  decrypted from outside the browser. Use Firefox, or option 2.

### Option 2: a browser extension

Any extension that exports cookies in the Netscape `cookies.txt` format works.
Open the site, export its cookies, then on the Secrets page click **Set** (or
**Replace**) and upload or paste the file.

### Option 3: by hand with curl

```sh
curl -X PUT https://torba.example.org/api/v1/secrets/instagram_cookies \
     -H "Authorization: Bearer $(cat ~/.config/ciganskatorba-token)" \
     -H 'Content-Type: application/json' \
     --data "$(jq -Rs '{type: "file", value: .}' cookies.txt)"
```

## Does a cookie from my laptop work on the server?

For Instagram, yes. Before building the Instagram tools we checked that a
session cookie exported from the desktop browser is accepted when it is used
from the server's IP. Downloads worked straight away. Instagram may still ask
for a login challenge after a large change, for example a server in another
country. If that happens, open Instagram in the browser, confirm the login, and
push the cookies again.

## API tokens

Tokens are created and revoked on the Settings page. They are stored as SHA-256
hashes and can **only** update secrets (`PUT` or `POST /api/v1/secrets/{name}`).
They cannot run tools, read anything, or create other tokens. A secret updated
with a token shows "with token <name>" on the Secrets page.
