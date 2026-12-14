# /// script
# requires-python = ">=3.11"
# dependencies = ["psutil==7.2.2"]
# ///
"""Run inside the benchmark container with pnpm bench:load."""

import argparse
import json
import os
import platform
import secrets
import signal
import socket
import statistics
import subprocess as sp
import sys
import tempfile
import time
from contextlib import contextmanager
from datetime import UTC, datetime
from pathlib import Path

import psutil

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
APP = ROOT / "apps/bench"
HOST = "127.0.0.1"


def port():
    with socket.socket() as sock:
        sock.bind((HOST, 0))
        return sock.getsockname()[1]


def output(*args):
    return sp.check_output(args, text=True, cwd=APP).strip()


@contextmanager
def managed(command, **kwargs):
    proc = sp.Popen(command, start_new_session=True, **kwargs)
    print(command[0], "PID", proc.pid, flush=True)
    try:
        yield proc
    finally:
        if proc.poll() is None:
            proc.terminate()
            try:
                proc.wait(timeout=5)
            except sp.TimeoutExpired:
                proc.kill()
                proc.wait()
        try:
            os.killpg(proc.pid, signal.SIGKILL)
        except ProcessLookupError:
            pass


def wait_ready(proc, address, log):
    for _ in range(200):
        if proc.poll() is not None:
            break
        try:
            with socket.create_connection((HOST, address), timeout=0.25):
                return
        except OSError:
            time.sleep(0.05)
    raise RuntimeError(log.read_text()[-2000:])


@contextmanager
def database(tmp):
    db = tmp / "db"
    password = secrets.token_hex(18)
    pw = tmp / "pw"
    pw.write_text(password)
    sp.run(
        [
            "initdb",
            "-D",
            db,
            "-U",
            "postgres",
            "--no-locale",
            "-E",
            "UTF8",
            "--pwfile",
            pw,
            "-A",
            "scram-sha-256",
        ],
        check=True,
        stdout=sp.DEVNULL,
    )
    address = port()
    log = tmp / "postgres.log"
    with (
        log.open("w") as stream,
        managed(
            ["postgres", "-D", db, "-p", str(address), "-h", HOST, "-k", str(tmp)],
            stdout=stream,
            stderr=sp.STDOUT,
        ) as proc,
    ):
        wait_ready(proc, address, log)
        sp.run(
            [
                "psql",
                "-X",
                "-v",
                "ON_ERROR_STOP=1",
                "-h",
                HOST,
                "-p",
                str(address),
                "-U",
                "postgres",
                "-d",
                "postgres",
            ],
            env={**os.environ, "PGPASSWORD": password},
            text=True,
            check=True,
            input="""
CREATE TABLE bench_products(id integer PRIMARY KEY, price integer NOT NULL, name text NOT NULL);
INSERT INTO bench_products SELECT id, id % 1000, 'item-' || id FROM generate_series(1,100000) AS id;
VACUUM ANALYZE bench_products;
""",
        )
        yield f"postgres://postgres:{password}@{HOST}:{address}/postgres?sslmode=disable"


@contextmanager
def server(tmp, url):
    address = port()
    log = tmp / "next.log"
    with (
        log.open("w") as stream,
        managed(
            [
                "node",
                "node_modules/next/dist/bin/next",
                "start",
                "--hostname",
                HOST,
                "--port",
                str(address),
            ],
            cwd=APP,
            env={**os.environ, "MORPH_BENCH_DATABASE_URL": url},
            stdout=stream,
            stderr=sp.STDOUT,
        ) as proc,
    ):
        wait_ready(proc, address, log)
        try:
            yield psutil.Process(proc.pid), address
        except Exception:
            print(log.read_text()[-1500:].replace(url, "[database]"))
            raise


def snapshot(processes):
    cpu = rss = 0
    for process in processes:
        times = process.cpu_times()
        cpu += times.user + times.system
        rss += process.memory_info().rss
    return cpu, rss / 2**20


def run(tmp, node, address, route, language, clients, windows=1):
    seconds = 5 if windows > 1 or not clients else 2
    mode = ["-clients", str(clients)] if clients else ["-rate", "1000"]
    command = [
        str(tmp / "load"),
        "-port",
        str(address),
        "-lang",
        language,
        "-route",
        route,
        "-seconds",
        str(seconds),
        "-windows",
        str(windows),
        *mode,
    ]
    with managed(command, stdout=sp.PIPE, stdin=sp.PIPE, text=True) as load:
        if load.stdout.readline().strip() != "ready":
            raise RuntimeError("Warm-up failed")
        processes = [node, *node.children(recursive=True)]
        print(
            "Measuring",
            route,
            language,
            clients or "1000/s",
            [(p.pid, p.name()) for p in processes],
            flush=True,
        )
        if language == "golang" and len(processes) < 2:
            raise RuntimeError("Go worker missing from Next process tree")
        first, idle = snapshot(processes)
        memory = [idle]
        load.stdin.write("1")
        load.stdin.flush()
        while load.poll() is None:
            try:
                load.wait(timeout=0.1)
            except sp.TimeoutExpired:
                memory.append(snapshot(processes)[1])
        last, end = snapshot(processes)
        memory.append(end)
        if load.returncode:
            raise RuntimeError("Load failed")
        if set(node.children(recursive=True)) != set(processes[1:]):
            raise RuntimeError("Next worker set changed during measurement")
        samples = [json.loads(line) for line in load.stdout]
        assert len(samples) == windows
        requests = sum(s["Requests"] for s in samples)
        result = {
            "route": route,
            "language": language,
            "clients": clients,
            "rate": 0 if clients else 1000,
            "cpuSeconds": last - first,
            "cpuMsPerRequest": 1000 * (last - first) / requests,
            "medianRSSMiB": statistics.median(memory),
            "peakRSSMiB": max(memory),
            "processes": len(processes),
            "samples": samples,
        }
        print(
            round(samples[0]["RPS"]),
            "req/s",
            round(result["medianRSSMiB"]),
            "MiB",
            flush=True,
        )
        return result


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument(
        "--check", action="store_true", help="run a short production smoke test only"
    )
    args = parser.parse_args()
    os.chdir(ROOT)
    target = HERE / "results.json"
    sp.run(["pnpm", "--filter", "@morphtools/bench", "build"], check=True)
    report = {
        "date": datetime.now(UTC).isoformat(),
        "system": platform.system(),
        "arch": platform.machine(),
        "cpu": os.environ.get("BENCH_CPU") or platform.processor() or platform.machine(),
        "cores": os.cpu_count(),
        "node": output("node", "-v"),
        "go": output("go", "version"),
        "next": output("node", "-p", "require('next/package.json').version"),
        "postgres": output("postgres", "--version"),
        "runs": [],
    }
    with tempfile.TemporaryDirectory(prefix="morph-pg-", dir="/tmp") as work:
        tmp = Path(work)
        sp.run(["go", "build", "-o", tmp / "load", "./benchmarks/load"], check=True)
        with database(tmp) as url:
            languages = ["golang", "typescript"]
            for round_id in range(1, 2 if args.check else 4):
                for route in ["lookup", "mixed", "primes"]:
                    for lang in languages:
                        with server(tmp, url) as (node, address):
                            for clients in (
                                [1000] if args.check else [0, 100, 500, 1000]
                            ):
                                result = run(tmp, node, address, route, lang, clients)
                                report["runs"].append(dict(round=round_id, **result))
                    languages.reverse()
            if args.check:
                return
            for lang in languages:
                with server(tmp, url) as (node, address):
                    result = run(tmp, node, address, "mixed", lang, 1000, windows=6)
                    report["runs"].append(dict(round=0, **result))
    target.write_text(json.dumps(report, indent=2) + "\n")
    sp.run(["pnpm", "exec", "oxfmt", str(HERE / "results.json")], check=True)


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, lambda *_: sys.exit(1))
    main()
