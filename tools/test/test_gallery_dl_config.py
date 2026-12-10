"""Checks the gallery-dl.json shipped with the Instagram and Reddit tools against the
pinned gallery-dl (toolbox/requirements.txt), using gallery-dl's own
formatter and action parser.

Run: python3 -m unittest discover -s tools/test -p 'test_*.py'
"""

import json
import logging
import pathlib
import unittest

from gallery_dl import actions, formatter

ROOT = pathlib.Path(__file__).resolve().parents[2]
TOOLS = ["instagram-saved", "instagram-profile"]


def load(tool):
    return json.loads((ROOT / "tools" / "builtin" / tool / "gallery-dl.json").read_text())


BASE = {"video_url": None, "username": "natgeo", "post_shortcode": "DQx7abcDEF", "extension": "jpg"}


class FilenameAndArchive(unittest.TestCase):
    def setUp(self):
        ig = load("instagram-saved")["extractor"]["instagram"]
        self.filename = formatter.parse(ig["filename"])
        self.archive = formatter.parse(ig["archive-format"])

    def test_configs_identical(self):
        self.assertEqual(load("instagram-saved"), load("instagram-profile"))

    def test_single_photo_without_num(self):
        # GraphQL code path: single posts have no "num" field.
        self.assertEqual(self.filename.format_map(dict(BASE)), "Photo by natgeo [DQx7abcDEF].jpg")
        self.assertEqual("instagram" + self.archive.format_map(dict(BASE)), "instagramDQx7abcDEF_1")

    def test_first_carousel_item(self):
        kw = dict(BASE, num=1)
        self.assertEqual(self.filename.format_map(kw), "Photo by natgeo [DQx7abcDEF].jpg")
        self.assertEqual("instagram" + self.archive.format_map(kw), "instagramDQx7abcDEF_1")

    def test_later_carousel_video(self):
        kw = dict(BASE, num=3, video_url="https://example.invalid/v.mp4", extension="mp4")
        self.assertEqual(self.filename.format_map(kw), "Video by natgeo [DQx7abcDEF] (3).mp4")
        self.assertEqual("instagram" + self.archive.format_map(kw), "instagramDQx7abcDEF_3")

    def test_no_leading_space(self):
        # "\fF " - the space separates the formatter type from the format string.
        self.assertFalse(self.filename.format_map(dict(BASE)).startswith(" "))


class Actions(unittest.TestCase):
    """Rate limits and login challenges must exit 75 (stopped-resumable);
    other errors exit 1; a single failed file download is not fatal.

    Every exiting action must first set a non-zero job status: the error is
    logged from inside job.run's except clause, so without it the job status
    is still 0 when the extractor's finalize() runs, and gallery-dl doesn't
    print the "Use '-o cursor=...' to continue" hint needed to resume."""

    def setUp(self):
        spec = load("instagram-saved")["extractor"]["actions"]
        self.job = type("Job", (), {"status": 0})()
        job = type("Job", (), {"_logger_extra": {"job": self.job}, "_logger_actions": actions.parse_logging(spec)})()
        logger = logging.getLogger("ct-test")
        logger.disabled = True
        self.adapter = actions.LoggerAdapter(logger, job)

    def outcome(self, level, msg):
        self.job.status = 0
        try:
            self.adapter.log(level, msg)
        except SystemExit as e:
            self.assertNotEqual(self.job.status, 0, "status must be set before exiting")
            return e.code
        return None

    def test_rate_limit_and_challenge(self):
        for level, msg in [
            (logging.WARNING, "'429 Too Many Requests' for 'https://www.instagram.com/api/v1/feed/saved/posts/'"),
            (logging.ERROR, "HttpError: '429 Too Many Requests' for 'https://www.instagram.com/graphql/query/'"),
            (logging.ERROR, "AbortExtraction: HTTP redirect to login page (https://www.instagram.com/accounts/login/)"),
            (logging.ERROR, "AbortExtraction: HTTP redirect to challenge page (https://www.instagram.com/challenge/)"),
            (logging.ERROR, "HttpError: '401 Unauthorized' for 'https://www.instagram.com/api/v1/users/web_profile_info/'"),
            (logging.ERROR, "AuthRequired: Account credentials or 'cookies' required for 'saved posts'"),
            (logging.ERROR, "HttpError: '400 Bad Request' ... \"message\":\"checkpoint_required\""),
            (logging.ERROR, "Please wait a few minutes before you try again."),
        ]:
            with self.subTest(msg=msg):
                self.assertEqual(self.outcome(level, msg), 75)

    def test_other_errors_stop_with_1(self):
        self.assertEqual(self.outcome(logging.ERROR, "NotFoundError: Requested user could not be found"), 1)

    def test_failed_download_continues(self):
        self.assertIsNone(self.outcome(logging.ERROR, "Failed to download Photo by x [ABCDEFG].jpg"))
        self.assertIsNone(self.outcome(logging.WARNING, "'410 Gone' for 'https://scontent.cdninstagram.com/x.jpg'"))
        self.assertIsNone(self.outcome(logging.INFO, "Use '-o cursor=QVFE' to continue downloading from the current position"))


def reddit():
    return load("reddit-saved")["extractor"]


REDDIT = {"id": "1h2k3jx", "title": "Sunset over the lake ", "extension": "jpg"}


class RedditFilenameAndArchive(unittest.TestCase):
    """Reddit-hosted media is named from the submission; media from a linked
    site (imgur, redgifs, ...) is named from the parent submission, and both
    write the same archive keys as the library's 'reddit{id}_{part}'."""

    def fmt(self, key, kw, section="reddit"):
        return formatter.parse(reddit()[section][key]).format_map(kw)

    def test_configs_identical(self):
        self.assertEqual(load("reddit-saved"), load("reddit-post"))

    def test_single_image(self):
        # A single image or video keeps num = 0.
        kw = dict(REDDIT, num=0)
        self.assertEqual(self.fmt("filename", kw), "Sunset over the lake [1h2k3jx].jpg")
        self.assertEqual("reddit" + self.fmt("archive-format", kw), "reddit1h2k3jx_1")

    def test_gallery_items(self):
        self.assertEqual(self.fmt("filename", dict(REDDIT, num=1)), "Sunset over the lake [1h2k3jx].jpg")
        kw = dict(REDDIT, num=3, extension="png")
        self.assertEqual(self.fmt("filename", kw), "Sunset over the lake [1h2k3jx] (3).png")
        self.assertEqual("reddit" + self.fmt("archive-format", kw), "reddit1h2k3jx_3")

    def test_long_title_cut(self):
        name = self.fmt("filename", dict(REDDIT, title="x" * 400, num=0))
        self.assertEqual(name, "x" * 150 + " [1h2k3jx].jpg")

    def test_linked_media(self):
        child = reddit()["reddit>*"]
        self.assertEqual(child["archive-prefix"], "reddit")
        kw = {"_parent": dict(REDDIT), "filename": "AbCdEf1", "extension": "mp4"}
        self.assertEqual(self.fmt("filename", kw, "reddit>*"), "Sunset over the lake [1h2k3jx].mp4")
        self.assertEqual(self.fmt("archive-format", kw, "reddit>*"), "1h2k3jx_1")
        kw["num"] = 2
        self.assertEqual(self.fmt("filename", kw, "reddit>*"), "Sunset over the lake [1h2k3jx] (2).mp4")

    def test_direct_image_link(self):
        image = reddit()["reddit"]["image"]
        kw = {"filename": "abc123def456g", "extension": "jpeg"}
        self.assertEqual(formatter.parse(image["filename"]).format_map(kw), "abc123def456g.jpeg")
        self.assertEqual(formatter.parse(image["archive-format"]).format_map(kw), "abc123def456g")


class RedditActions(unittest.TestCase):
    """Being blocked or logged out stops the run (75); a broken link to
    another site is only logged."""

    def setUp(self):
        spec = reddit()["actions"]
        self.job = type("Job", (), {"status": 0})()
        job = type("Job", (), {"_logger_extra": {"job": self.job}, "_logger_actions": actions.parse_logging(spec)})()
        logger = logging.getLogger("ct-test-reddit")
        logger.disabled = True
        self.adapter = actions.LoggerAdapter(logger, job)

    def outcome(self, level, msg):
        self.job.status = 0
        try:
            self.adapter.log(level, msg)
        except SystemExit as e:
            self.assertNotEqual(self.job.status, 0, "status must be set before exiting")
            return e.code
        return None

    def test_blocked_or_logged_out(self):
        for msg in [
            "\"You've been blocked by network security.\"",
            "AuthenticationError: \"invalid_grant: None\"",
            "AuthRequired: 'cookies' needed for 'saved posts'",
            "HttpError: '401 Unauthorized' for 'https://www.reddit.com/user/x/saved/.json'",
            "HttpError: '429 Too Many Requests' for 'https://www.reddit.com/user/x/saved/.json'",
        ]:
            with self.subTest(msg=msg):
                self.assertEqual(self.outcome(logging.ERROR, msg), 75)

    def test_other_sites_continue(self):
        for msg in [
            "HttpError: '429 Too Many Requests' for 'https://api.imgur.com/post/v1/media/x'",
            "HttpError: '404 Not Found' for 'https://i.imgur.com/AbCdEf1.jpg'",
            "NotFoundError: Requested gif could not be found",
            "Failed to download Sunset [1h2k3jx].jpg",
        ]:
            with self.subTest(msg=msg):
                self.assertIsNone(self.outcome(logging.ERROR, msg))


if __name__ == "__main__":
    unittest.main()
