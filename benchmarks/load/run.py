# /// script
# requires-python = ">=3.11"
# dependencies = ["psutil==7.2.2"]
# ///
"""Run inside the benchmark container with pnpm bench:load."""

import argparse
import json
import os
import platform
import random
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
def managed(command, cpus, **kwargs):
    mask = ",".join(map(str, cpus))
    proc = sp.Popen(["taskset", "-c", mask, *command], start_new_session=True, **kwargs)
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
def database(tmp, cpus):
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
            cpus=cpus,
            stdout=stream,
            stderr=sp.STDOUT,
        ) as proc,
    ):
        for _ in range(100):
            if proc.poll() is not None:
                raise RuntimeError(log.read_text()[-2000:])
            if (
                sp.run(
                    [
                        "pg_isready",
                        "-h",
                        HOST,
                        "-p",
                        str(address),
                        "-U",
                        "postgres",
                        "-t",
                        "1",
                    ],
                    check=False,
                    stdout=sp.DEVNULL,
                ).returncode
                == 0
            ):
                break
            time.sleep(0.1)
        else:
            raise TimeoutError("PostgreSQL did not become ready")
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
            input=(HERE / "seed.sql").read_text(),
        )
        yield f"postgres://postgres:{password}@{HOST}:{address}/postgres?sslmode=disable"


@contextmanager
def server(tmp, url, cpus):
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
            cpus=cpus,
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


def run(tmp, node, address, language, cpus):
    command = [
        str(tmp / "load"),
        "-port",
        str(address),
        "-lang",
        language,
        "-route",
        "mixed",
        "-seconds",
        "30",
        "-warmup",
        "5",
        "-clients",
        "100",
    ]
    with managed(
        command, cpus["client"], stdout=sp.PIPE, stdin=sp.PIPE, text=True
    ) as load:
        if load.stdout.readline().strip() != "ready":
            raise RuntimeError("Warm-up failed")
        processes = [node, *node.children(recursive=True)]
        if len(processes) != (1 if language == "typescript" else 2):
            raise RuntimeError("Unexpected Next process tree")
        for proc in processes:
            if proc.cpu_affinity() != cpus["app"]:
                raise RuntimeError("Wrong CPU set for application")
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
        sample = json.load(load.stdout)
        return {
            "language": language,
            "cpuSeconds": last - first,
            "cores": (last - first) / sample["Seconds"],
            "cpuMsPerRequest": 1000 * (last - first) / sample["Requests"],
            "medianRSSMiB": statistics.median(memory),
            "peakRSSMiB": max(memory),
            "processes": len(processes),
            **sample,
        }


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument(
        "--check", action="store_true", help="check database responses without load"
    )
    args = parser.parse_args()
    os.chdir(ROOT)
    available = sorted(os.sched_getaffinity(0))
    if len(available) < 6:
        raise RuntimeError("Assign at least six logical CPUs to Docker")
    cpus = {"app": available[:2], "client": available[2:4], "database": available[4:]}
    seed = 20261214
    rng = random.Random(seed)
    languages = ["golang", "plain", "typescript"]
    order = [rng.sample(languages, k=3) for _ in range(10)]
    report = {
        "date": datetime.now(UTC).isoformat(),
        "revision": os.environ["BENCH_REVISION"],
        "dirty": os.environ["BENCH_DIRTY"] == "true",
        "system": platform.system(),
        "kernel": platform.release(),
        "arch": platform.machine(),
        "cpu": os.environ["BENCH_CPU"],
        "cpus": cpus,
        "vmMemoryBytes": psutil.virtual_memory().total,
        "cpuMax": Path("/sys/fs/cgroup/cpu.max").read_text().strip(),
        "tcpReuse": Path("/proc/sys/net/ipv4/tcp_tw_reuse").read_text().strip(),
        "node": output("node", "-v"),
        "go": output("go", "version"),
        "next": output("node", "-p", "require('next/package.json').version"),
        "postgres": output("postgres", "--version"),
        "seed": seed,
        "order": order,
        "clients": 100,
        "warmupSeconds": 5,
        "seconds": 30,
        "runs": [],
    }
    target = HERE / "v2.json"
    sp.run(["pnpm", "--filter", "@morphtools/bench", "build"], check=True)
    with tempfile.TemporaryDirectory(prefix="morph-pg-", dir="/tmp") as work:
        tmp = Path(work)
        sp.run(["go", "-C", "benchmarks", "build", "-o", tmp / "load", "./load"], check=True)
        with database(tmp, cpus["database"]) as url:
            with server(tmp, url, cpus["app"]) as (_, address):
                sp.run([tmp / "load", "-port", str(address), "-check"], check=True)
            if args.check:
                return
            for round_id, variants in enumerate(order, 1):
                for lang in variants:
                    print("Round", round_id, lang, flush=True)
                    try:
                        with server(tmp, url, cpus["app"]) as (node, address):
                            result = run(tmp, node, address, lang, cpus)
                    except BaseException as exc:
                        report["failure"] = {
                            "round": round_id,
                            "language": lang,
                            "error": type(exc).__name__,
                        }
                        raise
                    else:
                        print(round(result["RPS"]), "req/s", flush=True)
                        report["runs"].append({"round": round_id, **result})
                    finally:
                        target.write_text(json.dumps(report, indent=2) + "\n")


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, lambda *_: sys.exit(1))
    main()
