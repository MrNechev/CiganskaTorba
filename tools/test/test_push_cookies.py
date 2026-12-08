"""Tests for contrib/push-cookies with synthetic Chromium and Firefox cookie
databases (encrypted with the openssl CLI, the same scheme Chromium uses on
Linux: AES-128-CBC, PBKDF2-SHA1 key, IV of 16 spaces, sha256(host) prefix
from database version 24)."""

import contextlib
import hashlib
import importlib.machinery
import importlib.util
import io
import os
import pathlib
import sqlite3
import subprocess
import tempfile
import sys
import unittest
from unittest import mock

ROOT = pathlib.Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "contrib" / "push-cookies" / "push-cookies"


def load_module():
    loader = importlib.machinery.SourceFileLoader("push_cookies", str(SCRIPT))
    spec = importlib.util.spec_from_loader("push_cookies", loader)
    mod = importlib.util.module_from_spec(spec)
    sys.modules["push_cookies"] = mod  # dataclasses look the module up while the class is created
    loader.exec_module(mod)
    return mod


pc = load_module()


def encrypt(password: bytes, host: str, value: str, meta_version: int, prefix=b"v11") -> bytes:
    key = hashlib.pbkdf2_hmac("sha1", password, b"saltysalt", 1, 16)
    pt = value.encode()
    if meta_version >= 24:
        pt = hashlib.sha256(host.encode()).digest() + pt
    r = subprocess.run(
        ["openssl", "enc", "-aes-128-cbc", "-K", key.hex(), "-iv", (b" " * 16).hex()],
        input=pt, capture_output=True, check=True,
    )
    return prefix + r.stdout


def chromium_db(path, meta_version, rows):
    con = sqlite3.connect(path)
    con.execute("CREATE TABLE meta (key TEXT, value TEXT)")
    con.execute("INSERT INTO meta VALUES ('version', ?)", (str(meta_version),))
    con.execute(
        "CREATE TABLE cookies (host_key TEXT, path TEXT, is_secure INT, expires_utc INT, "
        "name TEXT, value TEXT, encrypted_value BLOB)"
    )
    con.executemany("INSERT INTO cookies VALUES (?,?,?,?,?,?,?)", rows)
    con.commit()
    con.close()


# 2027-01-01T00:00:00Z in Chromium time (microseconds since 1601)
CHROME_2027 = (1798761600 + 11644473600) * 1_000_000


class Chromium(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = pathlib.Path(self.tmp.name) / "Cookies"
        self.orig = pc.keyring_passwords

    def tearDown(self):
        pc.keyring_passwords = self.orig
        self.tmp.cleanup()

    def test_v11_meta24_with_keyring(self):
        pw = b"keyring-password"
        chromium_db(self.db, 24, [
            (".instagram.com", "/", 1, CHROME_2027, "sessionid", "", encrypt(pw, ".instagram.com", "SESSION-VALUE", 24)),
            ("www.instagram.com", "/", 1, 0, "csrftoken", "", encrypt(pw, "www.instagram.com", "csrf", 24)),
            (".notinstagram.com", "/", 0, 0, "x", "plain", b""),
            (".example.org", "/", 0, 0, "other", "", encrypt(pw, ".example.org", "nope", 24)),
        ])
        # The wrong key is tried first and must be rejected by the host check.
        pc.keyring_passwords = lambda apps, wallet: [b"wrong", pw]
        cookies = pc.export_chromium(self.db, "vivaldi", ["instagram.com"], "kdewallet")
        got = {(c.host, c.name, c.value, c.expires) for c in cookies}
        self.assertEqual(got, {
            (".instagram.com", "sessionid", "SESSION-VALUE", 1798761600),
            ("www.instagram.com", "csrftoken", "csrf", 0),
        })

    def test_v10_old_db_without_keyring(self):
        chromium_db(self.db, 18, [
            (".reddit.com", "/", 1, CHROME_2027, "reddit_session", "", encrypt(b"peanuts", ".reddit.com", "abc", 18, b"v10")),
        ])
        pc.keyring_passwords = lambda apps, wallet: self.fail("keyring must not be needed for v10")
        cookies = pc.export_chromium(self.db, "chromium", ["reddit.com"], "kdewallet")
        self.assertEqual([(c.name, c.value) for c in cookies], [("reddit_session", "abc")])

    def test_locked_keyring_fails_cleanly(self):
        chromium_db(self.db, 24, [
            (".instagram.com", "/", 1, 0, "sessionid", "", encrypt(b"pw", ".instagram.com", "x", 24)),
        ])
        pc.keyring_passwords = lambda apps, wallet: []
        with self.assertRaises(SystemExit), contextlib.redirect_stderr(io.StringIO()) as err:
            pc.export_chromium(self.db, "chrome", ["instagram.com"], "kdewallet")
        self.assertIn("KWallet", err.getvalue())


class Firefox(unittest.TestCase):
    def test_export_and_millisecond_expiry(self):
        with tempfile.TemporaryDirectory() as td:
            db = pathlib.Path(td) / "cookies.sqlite"
            con = sqlite3.connect(db)
            con.execute(
                "CREATE TABLE moz_cookies (host TEXT, path TEXT, isSecure INT, expiry INT, name TEXT, value TEXT)"
            )
            con.executemany("INSERT INTO moz_cookies VALUES (?,?,?,?,?,?)", [
                (".youtube.com", "/", 1, 1798761600, "SAPISID", "s1"),
                (".youtube.com", "/", 1, 1798761600000, "__Secure-3PSID", "s2"),  # newer Firefox: ms
                ("accounts.google.com", "/", 1, 0, "SID", "s3"),
            ])
            con.commit()
            con.close()
            cookies = pc.export_firefox(db, ["youtube.com"])
            self.assertEqual({(c.name, c.expires) for c in cookies}, {("SAPISID", 1798761600), ("__Secure-3PSID", 1798761600)})


class Output(unittest.TestCase):
    def test_cookies_txt_and_summary_never_print_values(self):
        cookies = [pc.Cookie(".instagram.com", "/", True, 1798761600, "sessionid", "TOPSECRET")]
        txt = pc.build_cookies_txt(cookies)
        self.assertTrue(txt.startswith("# Netscape HTTP Cookie File\n"))
        self.assertIn(".instagram.com\tTRUE\t/\tTRUE\t1798761600\tsessionid\tTOPSECRET\n", txt)
        with contextlib.redirect_stderr(io.StringIO()) as err, contextlib.redirect_stdout(io.StringIO()) as out:
            pc.summarize(cookies, ["sessionid"])
        self.assertNotIn("TOPSECRET", err.getvalue() + out.getvalue())
        self.assertIn("sessionid: expires 2027-01-01", err.getvalue())

    def test_missing_login_cookie(self):
        with self.assertRaises(SystemExit), contextlib.redirect_stderr(io.StringIO()):
            pc.summarize([pc.Cookie(".instagram.com", "/", True, 0, "csrftoken", "x")], ["sessionid"])

    def test_main_writes_private_file(self):
        with tempfile.TemporaryDirectory() as td:
            db = pathlib.Path(td) / "cookies.sqlite"
            con = sqlite3.connect(db)
            con.execute(
                "CREATE TABLE moz_cookies (host TEXT, path TEXT, isSecure INT, expiry INT, name TEXT, value TEXT)"
            )
            con.execute("INSERT INTO moz_cookies VALUES ('.instagram.com', '/', 1, 4102444800, 'sessionid', 'TOPSECRET')")
            con.commit()
            con.close()
            out = pathlib.Path(td) / "c.txt"
            argv = ["push-cookies", "--profile", str(db), "--domain", "instagram.com", "--output", str(out)]
            with mock.patch.object(sys, "argv", argv), contextlib.redirect_stderr(io.StringIO()) as err:
                pc.main()
            self.assertEqual(out.stat().st_mode & 0o777, 0o600)
            self.assertIn("sessionid\tTOPSECRET", out.read_text())
            self.assertNotIn("TOPSECRET", err.getvalue())

    def test_refuses_plain_http_to_remote_host(self):
        with self.assertRaises(SystemExit), contextlib.redirect_stderr(io.StringIO()) as err:
            pc.push("http://torba.example.org", "ct_x", "s", "data", insecure_http=False)
        self.assertIn("plain http", err.getvalue())


if __name__ == "__main__":
    unittest.main()
