#!/usr/bin/env python3
"""Run the Plan 9 AMD64 test binaries in a disposable 9front guest."""

import argparse
import gzip
import hashlib
import os
from pathlib import Path
import re
import selectors
import subprocess
import sys
import tarfile
import tempfile
import time


ISO_SHA256 = "ee90b5e8a8d6b4ee8ad950322f91e338f698dae18c7f5e5800a650bbfa173fd9"
CD_BOOT_CONFIG = b"mouseport=ask\nmonitor=ask\nvgasize=ask\nbootfile=/amd64/9pc64\n"
SERIAL_BOOT_CONFIG = b"console=0\nbootfile=/amd64/9pc64\n"
PROMPT = re.compile(rb"(?:^|\n)term% ")


def prepare_boot_iso(source, target):
    open_image = gzip.open if source.suffix == ".gz" else open
    digest = hashlib.sha256()
    with open_image(source, "rb") as original, target.open("w+b") as copy:
        for block in iter(lambda: original.read(1024 * 1024), b""):
            digest.update(block)
            copy.write(block)
        if digest.hexdigest() != ISO_SHA256:
            raise ValueError("expected the official 9front-11952.amd64.iso image")
        # This offset belongs to the checksum-verified release image above.
        offset = 158263339
        copy.seek(offset)
        if copy.read(len(CD_BOOT_CONFIG)) != CD_BOOT_CONFIG:
            raise ValueError("could not locate the expected CD boot configuration")
        copy.seek(offset)
        copy.write(SERIAL_BOOT_CONFIG.ljust(len(CD_BOOT_CONFIG), b"\n"))


def build_payload(work, suite):
    tests = work / "tests"
    tests.mkdir()
    env = dict(os.environ, GOOS="plan9", GOARCH="amd64", CGO_ENABLED="0")
    subprocess.run(["go", "test", "-c", "-o", f"{tests}/", "./..."], env=env, check=True)
    binaries = sorted(tests.glob("*.test"))
    if suite:
        binaries = [binary for binary in binaries if binary.stem == suite]
    if not binaries:
        raise ValueError(f"no Plan 9 test binaries found for {suite or './...'}")
    # The tar preserves case-sensitive golden filenames across ISO transfer.
    with tarfile.open(work / "tests.tar", "w", format=tarfile.USTAR_FORMAT) as archive:
        for binary in binaries:
            archive.add(binary, arcname=binary.name)
        archive.add("commander/view/testdata", arcname="testdata")
    subprocess.run(["bsdtar", "-cf", "tests.iso", "--format", "iso9660", "tests.tar"],
                   cwd=work, check=True)
    return binaries


def run_guest(work, log, binaries, test_filter):
    command = [
        "qemu-system-x86_64", "-accel", "tcg", "-m", "768", "-nic", "none",
        "-display", "none", "-monitor", "none", "-boot", "d",
        "-drive", "file=serial.iso,media=cdrom,if=ide,index=2,readonly=on",
        "-drive", "file=tests.iso,media=cdrom,if=ide,index=3,readonly=on",
        "-chardev", "stdio,id=term,signal=off", "-serial", "chardev:term",
    ]
    with log.open("wb", buffering=0) as transcript, selectors.DefaultSelector() as selector:
        with subprocess.Popen(command, cwd=work, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                              stderr=subprocess.STDOUT) as guest:
            selector.register(guest.stdout, selectors.EVENT_READ)
            pending = bytearray()

            def wait_for(pattern, description, timeout):
                deadline = time.monotonic() + timeout
                while not (match := pattern.search(pending)):
                    remaining = deadline - time.monotonic()
                    if remaining <= 0 or not selector.select(remaining):
                        raise RuntimeError(f"timed out waiting for {description}")
                    block = os.read(guest.stdout.fileno(), 65536)
                    if not block:
                        raise RuntimeError(f"QEMU exited while waiting for {description}")
                    pending.extend(block)
                    transcript.write(block)
                output = bytes(pending[:match.end()])
                del pending[:match.end()]
                return output

            def send(line):
                # Pace input so the guest's serial console receives every byte.
                data = (line + "\n").encode()
                for start in range(0, len(data), 12):
                    guest.stdin.write(data[start:start + 12])
                    guest.stdin.flush()
                    time.sleep(0.025)

            try:
                wait_for(re.compile(rb"bootargs is"), "boot arguments", 120)
                send("")
                wait_for(re.compile(rb"user\[glenda\]"), "user prompt", 60)
                send("")
                wait_for(PROMPT, "rc prompt", 120)
                setup = ["9660srv -f /dev/sdD1/data testiso", "mount /srv/testiso /n",
                         "mkdir /tmp/9ofm-tests", "ramfs -m /tmp/9ofm-tests",
                         "cd /tmp/9ofm-tests", "tar xf /n/tests.tar", "chmod +x *.test"]
                for step in setup:
                    send(f"{step} && echo SETUP")
                    if b"\nSETUP\r\n" not in wait_for(PROMPT, step, 30):
                        raise RuntimeError(f"guest setup failed at {step}")

                failures = []
                for binary in binaries:
                    name = binary.stem
                    print(f"BEGIN {name}", flush=True)
                    flags = "-test.timeout 90s"
                    if test_filter is not None:
                        quoted = test_filter.replace("'", "''")
                        flags += f" -test.v -test.run '{quoted}'"
                    send(f"./{binary.name} {flags} && echo RESULT")
                    output = wait_for(PROMPT, name, 110)
                    if b"\nRESULT\r\n" in output and (
                        test_filter is None or b"\n=== RUN " in output
                    ):
                        print(f"OK {name}", flush=True)
                    else:
                        print(f"FAILED {name}", flush=True)
                        failures.append(name)
                if failures:
                    raise RuntimeError("failed or matched no tests in " + ", ".join(failures))
            finally:
                if guest.poll() is None:
                    guest.terminate()
                    try:
                        guest.wait(timeout=5)
                    except subprocess.TimeoutExpired:
                        guest.kill()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("image", type=Path, help="official 9front-11952.amd64.iso[.gz]")
    parser.add_argument("--suite", help="test binary name without .test")
    parser.add_argument("--run", help="Go -test.run expression for the selected suite")
    parser.add_argument("--log", type=Path, help="serial log path (default: a new temporary file)")
    args = parser.parse_args()
    if args.run is not None and (not args.suite or "\n" in args.run or "\r" in args.run):
        parser.error("--run requires --suite and a single-line test expression")
    if args.log is None:
        with tempfile.NamedTemporaryFile(prefix="9ofm-9front-", suffix=".log", delete=False) as file:
            args.log = Path(file.name)
    log = args.log.resolve()
    if args.image.resolve() == log:
        parser.error("the serial log must differ from the boot image")

    print(f"9front serial log: {log}", flush=True)
    try:
        with tempfile.TemporaryDirectory(prefix="9ofm-9front-") as tmp:
            work = Path(tmp)
            prepare_boot_iso(args.image, work / "serial.iso")
            binaries = build_payload(work, args.suite)
            run_guest(work, log, binaries, args.run)
    except (OSError, EOFError, RuntimeError, ValueError, subprocess.SubprocessError) as error:
        sys.exit(f"9front test run failed: {error}")


if __name__ == "__main__":
    main()
