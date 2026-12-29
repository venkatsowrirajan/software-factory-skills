#!/usr/bin/env python3
"""Run one read-only KQL query against a Kusto (Azure Data Explorer) cluster.

Usage:
  kusto_query.py --cluster <name or https URL> --database <db> [--format tsv|json]
                 [--max-rows N] '<KQL query>'
  kusto_query.py --cluster help --database Samples - < query.kql

It signs in through the existing `az login` and never stores a credential. On first use it creates
a venv under ${XDG_CACHE_HOME:-~/.cache}/factory-skills/ and installs azure-kusto-data there.

It refuses control commands (any line starting with "."), sends the query to the query endpoint
only, and sets request_readonly, so it can't change a cluster.
"""

import argparse
import datetime
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile

KUSTO_DATA_VERSION = "7.0.0"
DEFAULT_MAX_ROWS = 100
HARD_MAX_ROWS = 10000


class UsageError(Exception):
    """A bad argument or a refused query. main prints it and exits 2."""


def parse_args(argv):
    p = argparse.ArgumentParser(
        prog="kusto_query.py",
        description="Run one read-only KQL query and print the rows.",
    )
    p.add_argument("--cluster", required=True,
                   help="cluster URL (https://help.kusto.windows.net) or short name (help)")
    p.add_argument("--database", required=True, help="database to query, such as Samples")
    p.add_argument("--format", choices=("tsv", "json"), default="tsv")
    p.add_argument("--max-rows", type=int, default=DEFAULT_MAX_ROWS,
                   help=f"rows to print, 1 to {HARD_MAX_ROWS} (default {DEFAULT_MAX_ROWS})")
    p.add_argument("query", help="the KQL query, or - to read it from stdin")
    args = p.parse_args(argv)
    if not 1 <= args.max_rows <= HARD_MAX_ROWS:
        raise UsageError(f"--max-rows must be between 1 and {HARD_MAX_ROWS}")
    args.cluster = cluster_url(args.cluster)
    if not args.database.strip():
        raise UsageError("--database is empty")
    return args


def cluster_url(cluster):
    c = cluster.strip().rstrip("/")
    if re.fullmatch(r"[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)?", c):
        return f"https://{c}.kusto.windows.net"
    if re.fullmatch(r"https://[A-Za-z0-9.-]+(:[0-9]+)?", c):
        return c
    raise UsageError(f"--cluster must be a short name or an https URL with no path: {cluster!r}")


def check_read_only(query):
    """Refuse an empty query or one with a control command.

    A control command starts with ".", so this refuses any line that does, after leading space and
    // comments. A query that only looks like one (a line starting with ".5") is refused too. Read
    only matters more here than the odd false alarm.
    """
    lines = [ln.split("//", 1)[0].strip() for ln in query.splitlines()]
    if not any(lines):
        raise UsageError("the query is empty")
    for ln in lines:
        if ln.startswith("."):
            raise UsageError(
                f"refusing a control command ({ln.split()[0]}): this helper only reads. "
                "Ask the user to run it if it is really needed.")


def cell(value):
    if isinstance(value, (datetime.datetime, datetime.date, datetime.time)):
        return value.isoformat()
    if isinstance(value, datetime.timedelta):
        return str(value)
    return value


def tsv_field(value):
    value = cell(value)
    if value is None:
        return ""
    if not isinstance(value, str):
        value = json.dumps(value, default=str) if isinstance(value, (dict, list)) else str(value)
    return value.replace("\\", "\\\\").replace("\t", "\\t").replace("\n", "\\n").replace("\r", "\\r")


def render(columns, rows, fmt):
    if fmt == "json":
        return json.dumps([dict(zip(columns, (cell(v) for v in r))) for r in rows],
                          default=str, indent=2)
    lines = ["\t".join(tsv_field(c) for c in columns)]
    lines += ["\t".join(tsv_field(v) for v in r) for r in rows]
    return "\n".join(lines)


def venv_dir():
    cache = os.environ.get("XDG_CACHE_HOME") or os.path.join(os.path.expanduser("~"), ".cache")
    return os.path.join(cache, "factory-skills", f"kusto-data-{KUSTO_DATA_VERSION}")


def ensure_sdk(stdin_query=None):
    """Import azure-kusto-data, or re-exec this script under a venv that has it.

    stdin_query is the query this process already read from stdin. The re-exec'd process gets it
    back on its own stdin.
    """
    try:
        import azure.kusto.data  # noqa: F401
        return
    except ImportError:
        pass
    venv = venv_dir()
    if os.environ.get("KUSTO_QUERY_IN_VENV"):
        sys.exit(f"azure-kusto-data is missing from {venv}. Remove that dir and run again.")
    if not os.path.isdir(venv):
        install_venv(venv)
    if stdin_query is not None:
        refill_stdin(stdin_query)
    py = os.path.join(venv, "bin", "python")
    os.environ["KUSTO_QUERY_IN_VENV"] = "1"
    os.execv(py, [py, os.path.abspath(__file__)] + sys.argv[1:])


def install_venv(venv):
    """Build the venv in a temp dir and rename it into place only once pip succeeds.

    So a failed or interrupted install leaves no half-built venv, and two runs installing at once
    don't trip over each other: the second rename fails and that run uses the first one's venv.
    """
    print(f"creating {venv} and installing azure-kusto-data=={KUSTO_DATA_VERSION}",
          file=sys.stderr)
    tmp = f"{venv}.tmp-{os.getpid()}"
    try:
        subprocess.run([sys.executable, "-m", "venv", tmp], check=True)
        subprocess.run([os.path.join(tmp, "bin", "python"), "-m", "pip", "install", "--quiet",
                        "--disable-pip-version-check", f"azure-kusto-data=={KUSTO_DATA_VERSION}"],
                       check=True, stdout=sys.stderr)
        try:
            os.rename(tmp, venv)
        except OSError:
            if not os.path.isdir(venv):
                raise
    finally:
        shutil.rmtree(tmp, ignore_errors=True)


def refill_stdin(text):
    """Point fd 0 at an unlinked temp file holding text, so an exec'd process can read it."""
    with tempfile.TemporaryFile("w+") as f:
        f.write(text)
        f.flush()
        f.seek(0)
        os.dup2(f.fileno(), 0)


def check_az_login():
    if not shutil.which("az"):
        sys.exit("the az CLI isn't on PATH. Kusto queries sign in through it.")
    r = subprocess.run(["az", "account", "show", "--output", "none"],
                       stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    if r.returncode != 0:
        sys.exit("az isn't logged in. Ask the user to run `az login`, then try again.")


def run_query(args, query):
    from azure.kusto.data import ClientRequestProperties, KustoClient, KustoConnectionStringBuilder
    from azure.kusto.data.exceptions import KustoError

    kcsb = KustoConnectionStringBuilder.with_az_cli_authentication(args.cluster)
    props = ClientRequestProperties()
    props.set_option("request_readonly", True)
    try:
        with KustoClient(kcsb) as client:
            # execute_query uses the query endpoint, which rejects control commands.
            resp = client.execute_query(args.database, query, props)
    except KustoError as e:
        sys.exit(f"query failed on {args.cluster} / {args.database}: {e}")
    table = resp.primary_results[0]
    columns = [c.column_name for c in table.columns]
    rows = [list(r) for r in table.rows]
    return columns, rows


def main(argv=None):
    argv = sys.argv[1:] if argv is None else argv
    try:
        args = parse_args(argv)
        query = sys.stdin.read() if args.query == "-" else args.query
        check_read_only(query)
    except UsageError as e:
        print(f"kusto_query.py: {e}", file=sys.stderr)
        return 2
    if not os.environ.get("KUSTO_QUERY_IN_VENV"):
        check_az_login()  # before the install, so a host that isn't logged in fails fast
    ensure_sdk(query if args.query == "-" else None)
    columns, rows = run_query(args, query)
    print(render(columns, rows[:args.max_rows], args.format))
    if len(rows) > args.max_rows:
        print(f"showing {args.max_rows} of {len(rows)} rows. Narrow the query with where, "
              "summarize or take, or raise --max-rows.", file=sys.stderr)
    return 0


if __name__ == "__main__":
    sys.exit(main())
