"""Run through ops/mobile-slot so device creation and cleanup share one lock."""
import json
import os
from pathlib import Path
import re
import signal
import sqlite3
import subprocess as sp
import sys
import tempfile
import time
from contextlib import contextmanager, suppress


@contextmanager
def backend(port, folder):
    # Never inherit production credentials or reuse an existing preview database.
    binary = folder / "server"
    db = folder / "test.db"
    address = f"127.0.0.1:{port}"
    sp.check_call(["go", "build", "-o", binary, "./cmd/server"])
    env = dict(NARITA_DOKU_MODE="sandbox", DOKU_SANDBOX_CLIENT_ID="fixture",
               DOKU_SANDBOX_SECRET_KEY="dummy", DOKU_SANDBOX_RETURN_ORIGIN=f"http://{address}")
    log = folder / "server.log"
    with log.open("w") as stderr, sp.Popen([binary, "-addr", address, "-db", db], env=env, stderr=stderr) as server:
        try:
            deadline = time.monotonic() + 30
            while f"Listening on http://{address}" not in log.read_text():
                if server.poll() is not None or time.monotonic() >= deadline:
                    sys.exit(f"Disposable backend failed to start: {log.read_text()}")
                time.sleep(0.1)
            with sqlite3.connect(db) as conn:
                if not conn.execute("UPDATE online_stock SET kg=25").rowcount:
                    sys.exit("No stock to seed")
            conn.close()
            yield
            if server.poll() is not None:
                sys.exit("Disposable backend stopped during tests")
        finally:
            server.terminate()


def android(folder):
    sdk = Path(os.getenv("ANDROID_HOME") or os.getenv("ANDROID_SDK_ROOT") or "/opt/homebrew/share/android-commandlinetools")
    os.environ["ANDROID_HOME"] = str(sdk)
    os.environ.setdefault("JAVA_HOME", "/Applications/Android Studio.app/Contents/jbr/Contents/Home")
    image = "system-images;android-34;google_apis;arm64-v8a"
    name = "Narita" + folder.name
    adb = str(sdk / "platform-tools/adb")
    sp.check_call(["./gradlew", ":app:assembleDebug", ":app:assembleDebugAndroidTest"], cwd="android")
    # The Android CLI discovers AVDs under ANDROID_USER_HOME even when ANDROID_AVD_HOME is set.
    home = Path(os.getenv("ANDROID_USER_HOME") or Path.home() / ".android")
    for cache in ("cli", "bin"):
        if (home / cache).is_dir():
            (folder / cache).symlink_to(home / cache, target_is_directory=True)
    avd = folder / "avd"
    avd.mkdir()
    os.environ.update(ANDROID_USER_HOME=str(folder), ANDROID_AVD_HOME=str(avd))
    sp.run([sdk / "cmdline-tools/latest/bin/avdmanager", "create", "avd", "-n", name, "-k", image],
           input="no\n", text=True, check=True)
    cli = ["android", "emulator"]
    try:
        sp.check_call(cli + ["start", "--headless", name], timeout=240)
        devices = sp.check_output([adb, "devices"], text=True)
        serials = [s for s in re.findall(r"^(emulator-\d+)\s+device$", devices, re.M)
                   if sp.check_output([adb, "-s", s, "emu", "avd", "name"], text=True).splitlines()[0] == name]
        if len(serials) != 1:
            sys.exit("Cannot identify the disposable emulator")
        serial = serials[0]
        print("Testing on", serial, flush=True)
        device = [adb, "-s", serial]
        apks = Path("android/app/build/outputs/apk")
        for apk in ("debug/app-debug.apk", "androidTest/debug/app-debug-androidTest.apk"):
            sp.check_call(device + ["install", apks / apk])
        result = sp.check_output(device + ["shell", "am", "instrument", "-w", "-e", "disposable", "yes",
                                           "com.narita.kerupukatom.test/androidx.test.runner.AndroidJUnitRunner"],
                                 text=True, timeout=600)
        print(result)
        if not re.search(r"^OK \([1-9]\d* tests?\)", result, re.M):
            sys.exit("Android instrumentation failed")
    finally:
        sp.check_call(cli + ["stop", name], timeout=90)


def ios(ui):
    if not os.getenv("DEVELOPER_DIR"):
        os.environ["DEVELOPER_DIR"] = "/Applications/Xcode.app/Contents/Developer"
    # The CLI has no simulator create or delete command.
    sim = ["xcrun", "simctl"]
    udid = sp.check_output(sim + ["create", "NaritaTests", "iPhone Air"], text=True).strip()
    try:
        args = ["-parallel-testing-enabled", "NO"]
        options = {"extraArgs": args}
        if ui:
            args.extend(["-only-testing:NaritaUITests", "-skip-testing:NaritaUITests/AppleMockTests"])
            options["testRunnerEnv"] = {"NARITA_TEST_POSTAL_CHECKOUT": "1"}
        else:
            args.append("-only-testing:NaritaTests")
        cmd = ["mobilebuildmcp", "simulator", "test", "--project-path",
               str(Path("ios/NaritaApp/Narita.xcodeproj").resolve()), "--scheme", "Narita",
               "--configuration", "Debug", "--simulator-id", udid, "--json", json.dumps(options)]
        # A fast child may signal readiness before Popen returns its process ID.
        # Defer termination until the process-group cleanup handler is active.
        pending = []
        previous = signal.signal(signal.SIGTERM, lambda sig, frame: pending.append(sig))
        try:
            runner = sp.Popen(cmd, start_new_session=True)
        except BaseException:
            signal.signal(signal.SIGTERM, previous)
            raise
        with runner:
            try:
                signal.signal(signal.SIGTERM, previous)
                if pending:
                    sys.exit(128 + signal.SIGTERM)
                if runner.wait(timeout=1800):
                    raise sp.CalledProcessError(runner.returncode, cmd)
            except BaseException:
                # Include xcodebuild descendants when a run is cancelled.
                with suppress(ProcessLookupError):
                    os.killpg(runner.pid, signal.SIGKILL)
                raise
    finally:
        sp.check_call(sim + ["delete", udid])


def run(mode):
    # Unwind device and backend cleanup before the caller releases the lock.
    signal.signal(signal.SIGTERM, lambda sig, frame: sys.exit(128 + sig))
    if mode == "--ios-unit":
        ios(False)
        return
    root = Path(".preview/mobile")
    root.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=root) as tmp:
        folder = Path(tmp).resolve()
        if mode == "--ios-ui":
            with backend(28638, folder):
                ios(True)
        elif mode == "--android-ui":
            with backend(8080, folder):
                android(folder)
        else:
            sys.exit("Unknown mobile test")
