# push-cookies

Exports a site's cookies from your browser and uploads them to CiganskaTorba as
a secret, for example to keep `instagram_cookies` fresh. Run it on the computer
where you are logged in, not on the server.

```sh
./push-cookies --browser firefox --domain instagram.com \
    --secret instagram_cookies --url https://torba.example.org \
    --token-file ~/.config/ciganskatorba-token
```

Requires Python 3.9+. Chromium-based browsers also need the `cryptography`
Python package or the `openssl` command, plus `kwallet-query` or `secret-tool`
on Linux.

See [docs/secrets-and-cookies.md](../../docs/secrets-and-cookies.md) for all
options and per-browser notes.
