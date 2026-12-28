"""Offline tests for gather-evidence's kusto_query.py. They need no network, SDK or az login."""

import datetime
import importlib.util
import io
import json
import os
import unittest
from contextlib import redirect_stderr
from unittest import mock

HERE = os.path.dirname(os.path.abspath(__file__))
SCRIPT = os.path.join(HERE, "..", "..", "plugins", "factory-worker", "skills", "gather-evidence",
                      "scripts", "kusto_query.py")
spec = importlib.util.spec_from_file_location("kusto_query", SCRIPT)
kq = importlib.util.module_from_spec(spec)
spec.loader.exec_module(kq)


class ParseArgs(unittest.TestCase):
    def test_defaults(self):
        a = kq.parse_args(["--cluster", "help", "--database", "Samples", "StormEvents | take 1"])
        self.assertEqual(a.cluster, "https://help.kusto.windows.net")
        self.assertEqual(a.database, "Samples")
        self.assertEqual(a.format, "tsv")
        self.assertEqual(a.max_rows, kq.DEFAULT_MAX_ROWS)
        self.assertEqual(a.query, "StormEvents | take 1")

    def test_cluster_forms(self):
        for given, want in [
            ("help", "https://help.kusto.windows.net"),
            ("mycluster.westus", "https://mycluster.westus.kusto.windows.net"),
            ("https://help.kusto.windows.net/", "https://help.kusto.windows.net"),
            ("https://x.kusto.fabric.microsoft.com:443", "https://x.kusto.fabric.microsoft.com:443"),
        ]:
            self.assertEqual(kq.cluster_url(given), want, given)

    def test_bad_cluster(self):
        for bad in ["http://help.kusto.windows.net", "https://help.kusto.windows.net/Samples",
                    "a b", "", "https://h?x=1"]:
            with self.assertRaises(kq.UsageError, msg=bad):
                kq.cluster_url(bad)

    def test_format_and_rows(self):
        a = kq.parse_args(["--cluster", "help", "--database", "S", "--format", "json",
                           "--max-rows", "5", "T"])
        self.assertEqual((a.format, a.max_rows), ("json", 5))

    def test_row_cap_bounds(self):
        for n in ["0", "-1", str(kq.HARD_MAX_ROWS + 1)]:
            with self.assertRaises(kq.UsageError, msg=n):
                kq.parse_args(["--cluster", "help", "--database", "S", "--max-rows", n, "T"])

    def test_missing_required(self):
        for argv in [["--database", "S", "T"], ["--cluster", "help", "T"],
                     ["--cluster", "help", "--database", "S"],
                     ["--cluster", "help", "--database", "S", "--format", "csv", "T"]]:
            with redirect_stderr(io.StringIO()), self.assertRaises(SystemExit, msg=argv):
                kq.parse_args(argv)

    def test_blank_database(self):
        with self.assertRaises(kq.UsageError):
            kq.parse_args(["--cluster", "help", "--database", " ", "T"])


class ReadOnly(unittest.TestCase):
    def test_allows_queries(self):
        for q in ["StormEvents | take 10",
                  "// a comment\nStormEvents\n| where State == 'TEXAS'\n| count",
                  "let x = 1;\nprint x",
                  'print url = "https://a.b/.c"']:
            kq.check_read_only(q)

    def test_refuses_control_commands(self):
        for q in [".show tables", "  .drop table T", "\n\n.set-or-append T <| print 1",
                  "// harmless\n.alter table T policy retention ''",
                  "print 1;\n.drop table T", "\t.create table T (a:int)"]:
            with self.assertRaises(kq.UsageError, msg=q) as cm:
                kq.check_read_only(q)
            self.assertIn("control command", str(cm.exception))

    def test_refuses_empty(self):
        for q in ["", "   \n", "// only a comment"]:
            with self.assertRaises(kq.UsageError, msg=q):
                kq.check_read_only(q)

    def test_main_refuses_before_any_network_or_install(self):
        with mock.patch.object(kq, "ensure_sdk") as sdk, \
                mock.patch.object(kq, "check_az_login") as az, \
                mock.patch.object(kq, "run_query") as run, \
                redirect_stderr(io.StringIO()) as err:
            code = kq.main(["--cluster", "help", "--database", "S", ".drop table T"])
        self.assertEqual(code, 2)
        self.assertIn("refusing a control command (.drop)", err.getvalue())
        sdk.assert_not_called()
        az.assert_not_called()
        run.assert_not_called()


class Render(unittest.TestCase):
    cols = ["Name", "When", "Count", "Bag"]
    rows = [["a\tb", datetime.datetime(2026, 1, 2, 3, 4, 5, tzinfo=datetime.timezone.utc), 3,
             {"k": 1}], [None, None, None, None]]

    def test_tsv(self):
        out = kq.render(self.cols, self.rows, "tsv").split("\n")
        self.assertEqual(out[0], "Name\tWhen\tCount\tBag")
        self.assertEqual(out[1], 'a\\tb\t2026-01-02T03:04:05+00:00\t3\t{"k": 1}')
        self.assertEqual(out[2], "\t\t\t")

    def test_json(self):
        got = json.loads(kq.render(self.cols, self.rows, "json"))
        self.assertEqual(got[0], {"Name": "a\tb", "When": "2026-01-02T03:04:05+00:00",
                                  "Count": 3, "Bag": {"k": 1}})

    def test_main_caps_rows(self):
        rows = [[i] for i in range(5)]
        with mock.patch.object(kq, "ensure_sdk"), mock.patch.object(kq, "check_az_login"), \
                mock.patch.object(kq, "run_query", return_value=(["n"], rows)), \
                redirect_stderr(io.StringIO()) as err, \
                mock.patch("sys.stdout", new_callable=io.StringIO) as out:
            code = kq.main(["--cluster", "help", "--database", "S", "--max-rows", "2", "T"])
        self.assertEqual(code, 0)
        self.assertEqual(out.getvalue(), "n\n0\n1\n")
        self.assertIn("showing 2 of 5 rows", err.getvalue())


class Venv(unittest.TestCase):
    def test_venv_under_cache_not_repo(self):
        with mock.patch.dict(os.environ, {"XDG_CACHE_HOME": "/c"}):
            self.assertEqual(kq.venv_dir(), "/c/factory-skills/kusto-data-" + kq.KUSTO_DATA_VERSION)


if __name__ == "__main__":
    unittest.main()
