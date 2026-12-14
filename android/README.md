# Android development

Use the Android CLI plugin on the MacBook. Check `android --help`, `android build --help` and `android run --help`. Debug builds reach the Mac at `http://10.0.2.2:8080`. Release builds use the public store.

## Tests

From the repository root, run `python3 ops/mobile-slot --android-ui` outside a manual hold. It builds the Debug APKs, creates a temporary AVD, targets its verified serial, runs Compose and account tests and stops the emulator. Account tests create a synthetic account, restore the session, log out and exercise rejected and accepted logins. Leave port 8080 free.

The MacBook test SDK needs command-line tools, platform-tools, emulator, API 37 build support and the API 34 Google APIs arm64 image. Set `ANDROID_HOME` to that SDK if it differs from `/opt/homebrew/share/android-commandlinetools`. Java defaults to Android Studio’s bundled JBR.

Run Android JVM unit tests & performance benchmarks, build the R8 release APK, and build the `:benchmark` & instrumented test APKs from the repository root:

```sh
export JAVA_HOME="/Applications/Android Studio.app/Contents/jbr/Contents/Home"
export ANDROID_HOME="$HOME/Library/Android/sdk"
export PATH="$JAVA_HOME/bin:$ANDROID_HOME/platform-tools:$PATH"
cd android
./gradlew :app:testDebugUnitTest :app:assembleRelease :app:assembleDebugAndroidTest :benchmark:assembleBenchmark
```

## Interactive preview

Acquire the [shared slot](../CONTRIBUTING.md#mobile-test-slot) with `python3 ops/mobile-slot --hold` before booting an emulator. Start the [Go preview](../CONTRIBUTING.md#run-a-macbook-preview) on loopback port 8080 with disposable data. Start a disposable AVD using `android emulator start <name>`. Verify its serial with `adb devices` and `adb -s <serial> emu avd name`. From `android/` run `android build`, then `android run --device=<serial>`. Pass the same serial to `android layout --device=<serial>` and every device command. Stop your own emulator with `android emulator stop <serial>` before releasing the slot.
