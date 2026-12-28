"""Offline tests for gather-evidence's kusto_query.py. They need no network, SDK or az login."""

import datetime
import importlib.util
import io
import json
import os
import subprocess
import sys
import tempfile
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

    def test_failed_install_leaves_no_venv(self):
        with tempfile.TemporaryDirectory() as d:
            venv = os.path.join(d, "kusto")

            def fake_run(cmd, **kw):
                if cmd[1:3] == ["-m", "venv"]:
                    os.makedirs(os.path.join(cmd[3], "bin"))
                    return
                raise subprocess.CalledProcessError(1, cmd)

            with mock.patch.object(kq.subprocess, "run", side_effect=fake_run), \
                    redirect_stderr(io.StringIO()), \
                    self.assertRaises(subprocess.CalledProcessError):
                kq.install_venv(venv)
            self.assertEqual(os.listdir(d), [])

    def test_az_checked_before_install(self):
        with mock.patch.dict(os.environ, {}, clear=False), \
                mock.patch.object(kq, "check_az_login", side_effect=SystemExit("not logged in")), \
                mock.patch.object(kq, "ensure_sdk") as sdk:
            os.environ.pop("KUSTO_QUERY_IN_VENV", None)
            with self.assertRaises(SystemExit):
                kq.main(["--cluster", "help", "--database", "S", "print 1"])
        sdk.assert_not_called()


STUB_SDK = """
class ClientRequestProperties:
    def set_option(self, name, value):
        pass


class KustoConnectionStringBuilder:
    @classmethod
    def with_az_cli_authentication(cls, cluster):
        return cls()


class _Col:
    column_name = "query"


class _Table:
    def __init__(self, query):
        self.columns = [_Col()]
        self.rows = [[query]]


class _Resp:
    def __init__(self, query):
        self.primary_results = [_Table(query)]


class KustoClient:
    def __init__(self, kcsb):
        pass

    def __enter__(self):
        return self

    def __exit__(self, *exc):
        return False

    def execute_query(self, database, query, props):
        return _Resp(query)
"""


class ReExec(unittest.TestCase):
    """Runs the script for real: the system python has no SDK, so it re-execs under a fake venv."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        root = self.tmp.name
        pkg = os.path.join(root, "stub", "azure", "kusto", "data")
        os.makedirs(pkg)
        for d in ("azure", "azure/kusto"):
            open(os.path.join(root, "stub", d, "__init__.py"), "w").close()
        with open(os.path.join(pkg, "__init__.py"), "w") as f:
            f.write(STUB_SDK)
        with open(os.path.join(pkg, "exceptions.py"), "w") as f:
            f.write("class KustoError(Exception):\n    pass\n")
        self.cache = os.path.join(root, "cache")
        venv_bin = os.path.join(self.cache, "factory-skills",
                                "kusto-data-" + kq.KUSTO_DATA_VERSION, "bin")
        os.makedirs(venv_bin)
        self.write_exe(os.path.join(venv_bin, "python"),
                       f'PYTHONPATH={os.path.join(root, "stub")} exec {sys.executable} -B "$@"')
        self.bin = os.path.join(root, "bin")
        os.makedirs(self.bin)
        self.write_exe(os.path.join(self.bin, "az"), "exit 0")

    def tearDown(self):
        self.tmp.cleanup()

    def write_exe(self, path, body):
        with open(path, "w") as f:
            f.write("#!/bin/sh\n" + body + "\n")
        os.chmod(path, 0o755)

    def run_script(self, query_arg, stdin):
        env = {"PATH": self.bin + os.pathsep + os.environ.get("PATH", ""),
               "XDG_CACHE_HOME": self.cache, "HOME": self.tmp.name}
        return subprocess.run([sys.executable, "-I", "-B", SCRIPT, "--cluster", "help",
                               "--database", "S", query_arg],
                              input=stdin, capture_output=True, text=True, env=env, timeout=60)

    def test_query_from_argv(self):
        r = self.run_script("print 1", "")
        self.assertEqual((r.returncode, r.stdout), (0, "query\nprint 1\n"), r.stderr)

    def test_query_from_stdin(self):
        r = self.run_script("-", "print 2")
        self.assertEqual((r.returncode, r.stdout), (0, "query\nprint 2\n"), r.stderr)


if __name__ == "__main__":
    unittest.main()
