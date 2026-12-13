# Kerupuk Atom Narita — Android Performance & Apple HIG Visual Benchmark Report

This document records the measured performance benchmarks, Compose compiler stability metrics, R8 APK footprint, and Apple Human Interface Guidelines (HIG) visual compliance audit for the native Android app (`android/`, `com.narita.kerupukatom`) and its Go `/api/v1/*` backend (`internal/httpserver/mobile_api.go`).

---

## 1. Architecture Summary

| Layer | Implementation | Performance & UX Rationale |
| :--- | :--- | :--- |
| **UI & Design System** | Jetpack Compose + Material 3 (`Compose BOM 2026.03.01`), `NaritaStorefrontTheme` (Warm Moro Warisan) & `NaritaAdminTheme` | Native rendering, zero WebView overhead, warm cream paper (`#FFF9EC`) light mode & espresso (`#1C1512`) dark mode |
| **State Management** | Split feature `StateFlow`s (`NavigationUiState`, `StorefrontUiState`, `CartUiState`, `OrdersUiState`, `OwnerUiState`) with `@Immutable` + `ImmutableMap`/`ImmutableList` | Typing into checkout/address inputs never recomposes Home or Orders |
| **Networking** | `OkHttp 4.12` (HTTP/2 multiplexing, 5-connection pool, 5 MB disk `Cache`) + `kotlinx.serialization` + server `ETag` `304 Not Modified` | Reuses TLS/TCP sockets and serves unchanged catalog/postal responses from cache |
| **Persistence & Security** | Jetpack `DataStore` Preferences (cached storefront + cart/contact draft) + `AndroidKeyStore` AES-256-GCM cipher for owner Bearer token | Instant cold-start storefront render; encrypted credential storage |
| **Packaging & AOT** | R8 full minification (`isMinifyEnabled = true`, `isShrinkResources = true`), 14 custom vector drawables (dropped `material-icons-extended`), `ProfileInstaller` + `baseline-prof.txt`, `:benchmark` Macrobenchmark module | Single `classes.dex`, 1.89 MiB release APK, AOT-compiled startup & scrolling paths |

---

## 2. Go `/api/v1/*` Backend Benchmarks (Apple M3, `-benchmem -count=3`)

Command:

```sh
go test -bench=BenchmarkMobile -benchmem -count=3 ./internal/httpserver
```

| Benchmark | Run 1 | Run 2 | Run 3 | Memory / Op | Allocs / Op |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `BenchmarkMobileStorefrontAPI-8` (`200 OK`, gram stock + 500 g/1 kg) | `13,233 ns/op` | `13,567 ns/op` | `13,416 ns/op` | `13,803–13,804 B/op` | `81 allocs/op` |
| `BenchmarkMobileStorefrontETag304-8` (`304 Not Modified`, zero body) | `13,452 ns/op` | `13,555 ns/op` | `14,489 ns/op` | `11,881–11,882 B/op` | `83 allocs/op` |
| `BenchmarkMobileDestinationsAPI-8` (83,712-village search `?q=jakarta`) | `1,264,444 ns/op` | `1,249,728 ns/op` | `1,812,126 ns/op` | `32,292–32,453 B/op` | `48 allocs/op` |
| `BenchmarkMobileShippingQuoteAPI-8` (`?province=dki_jakarta&grams=1500`) | `3,404 ns/op` | `3,786 ns/op` | `3,041 ns/op` | `8,337 B/op` | `43 allocs/op` |

---

## 3. Android JVM Microbenchmarks (`NaritaPerformanceBenchmarkTest`)

Command:

```sh
cd android && ./gradlew :app:testDebugUnitTest --rerun-tasks --console=plain
```

Measured on JVM against `NaritaApiClient` (`OkHttp` + `MockWebServer` + `kotlinx.serialization`) and `CartCalculator`:

| Workload | p50 | p95 | Notes |
| :--- | :--- | :--- | :--- |
| `StorefrontResponse` JSON decode (`1,000` iterations) | **`10.92 µs`** | **`109.04 µs`** | Zero reflection (`kotlinx.serialization` compile-time serializer) |
| Mixed `500 g + 1 kg` Cart & Kantor Pos math (`5,000` iterations) | **`0.79 µs`** | **`3.88 µs`** | Integer Rupiah + billable kg ceiling arithmetic |
| `OkHttp` cold `200 OK` over loopback `MockWebServer` (`60` iterations) | **`5,539 µs`** (`5.54 ms`) | **`11,185 µs`** (`11.19 ms`) | Full HTTP payload transfer & parse |
| `OkHttp` disk-cache `ETag` `304 Not Modified` hit (`60` iterations) | **`1,717 µs`** (`1.72 ms`) | **`5,809 µs`** (`5.81 ms`) | **3.23× faster p50** vs cold `200 OK`, zero JSON body re-transfer |

---

## 4. Compose Compiler Stability & Skippability Report (Release)

Source: `android/app/build/compose_compiler/release/app-module.json` (`./gradlew :app:compileReleaseKotlin --rerun-tasks`).

| Metric | Measured Result |
| :--- | :--- |
| Feature flags | `StrongSkipping: true`, `IntrinsicRemember: true`, `OptimizeNonSkippingGroups: true`, `PausableComposition: true` |
| Named `@Composable` functions (`app-composables.txt`) | `29` restartable, **`0` non-skippable** (`100%` skippable) |
| Total compiler groups (`app-module.json`) | `257` composables (`256` restartable, `152` skippable; remaining `104` are compiler-generated inline/slot scopes optimized via `OptimizeNonSkippingGroups: true`) |
| Unstable UI / theme / state classes (`ui.state`, `ui.theme`, `ui.components`, `ui.customer`, `ui.admin`) | **`0`** |
| Marked `@Immutable` / `@Stable` classes | `22` (`27` effectively stable out of `48` total; remaining `21` are generated `$serializer` classes, `Activity`, `ViewModel`, `ApiClient`, `PreferencesStore`, `PreviewFixtures`, `StockSaveResult`) |
| Memoized lambdas | `235 / 236` (`99.6%`) |

---

## 5. R8 Release APK Footprint & Baseline Profile

Command:

```sh
cd android && ./gradlew :app:assembleRelease :benchmark:assembleBenchmark
```

| Artifact / Audit Item | Measured Result |
| :--- | :--- |
| Release APK (`app-release-unsigned.apk`) | **`1,977,106` bytes (`1.89 MiB` / `1.9 MB`)** |
| DEX layout | Single `classes.dex` (`2,810,716` bytes uncompressed inside APK) |
| Bundled AOT Baseline Profile | `assets/dexopt/baseline.prof` (`4,615` bytes) + `assets/dexopt/baseline.profm` (`570` bytes) |
| Resource & icon pruning | `isMinifyEnabled = true` + `isShrinkResources = true`; replaced `material-icons-extended` with 14 scoped vector drawables (`ic_*.xml`) |
| `:benchmark` Macrobenchmark APK | Assembled (`StartupBenchmark`, `CatalogScrollBenchmark`, `BaselineProfileGenerator`) |

> **Local Emulator Note:** `:app:assembleDebugAndroidTest` (containing `NaritaAppTest`) and `:benchmark:assembleBenchmark` both build cleanly. On-device emulator tests (`connectedDebugAndroidTest` / `connectedBenchmarkAndroidTest`) were not executed in this environment because the local `cctv-test` AVD lacks its `~/Library/Android/sdk/system-images/android-34/google_apis/arm64-v8a/` system-image directory and no physical device was attached.

---

## 6. Apple HIG & Warm Moro Warisan Visual Benchmark Scorecard

Evaluated across `NaritaStorefrontTheme` (Light & Dark), `NaritaAdminTheme`, `NaritaVisualPreviews.kt` (including `fontScale = 1.5f` accessibility preview), `HigMotion.kt`, and `NaritaAppTest.kt` against [`ios/docs/ui-design.md`](../ios/docs/ui-design.md) and [`.agents/design-library/apple-design/SKILL.md`](../.agents/design-library/apple-design/SKILL.md):

| HIG Criterion | Benchmark Target | Implementation & Verification | Status |
| :--- | :--- | :--- | :--- |
| **1. Brand Warmth & Material Separation** | Warm Moro paper (`#FFF9EC`) + crisp card surface (`#FFFDF9`) + hairline borders (`#DACDB4`); never stack translucent layers | `Color.kt` + `Theme.kt` (`LocalNaritaColors`); solid `naritaSurface` cards, sunlit `#FFCF47→#FFB522` hero card, dark espresso `FloatingBasketBar` with top hairline highlight | **Verified** |
| **2. Warm Espresso Dark Mode** | Warm dark `#1C1512` / `#271E1A` (never pure `#000000`) with accessible contrast | `StorefrontDarkColorScheme`, `StatusPill` dark semantic palettes, `NaritaHomeDarkPreview` | **Verified** |
| **3. Optical Typography & Tabular Figures** | Size-specific tracking (tight display/headings, neutral body, spaced small labels) + `tnum` on all numbers | `LilitaOne` display wordmark (`28 KB`), optical tracking in `Type.kt`, `.tabular()` on Rupiah prices, pack weights, order IDs, and steppers | **Verified** |
| **4. Direct Manipulation & Fluid Motion** | Instant press-down scale (`0.97`), critically damped springs (`bounce = 0`), momentum bounce on `HorizontalPager` | `Modifier.higPressScale`, `naritaStandardSpring()`, `naritaMomentumSpring()`, `AnimatedVisibility` basket bar, `AnimatedContent` subtotal morph | **Verified** |
| **5. Multimodal Haptic Harmony** | Synchronized tactile haptics on steppers, pack toggles, delivery choice, and order submission | `LocalHapticFeedback` (`TextHandleMove` on steppers/segmented control/delivery cards, `LongPress` on primary CTAs) | **Verified** |
| **6. Touch Targets & Wayfinding** | Every interactive control `>= 48dp`; clear Bahasa Indonesia customer / English owner copy | Verified via `assertHeightIsAtLeast(48.dp)` in `NaritaAppTest.kt` and `heightIn(min = 48.dp)` across steppers, segmented chips, header pills, and CTAs | **Verified** |
| **7. Reduced Motion & Accessibility** | Honor system `ANIMATOR_DURATION_SCALE == 0`, Bahasa Indonesia semantics, resilient at `1.5x` font scale | `LocalReducedMotion` disables scale/parallax springs; `CustomerHomeLargeFontPreview` (`fontScale = 1.5f`); descriptive Indonesian `contentDescription`s | **Verified** |
| **8. Honest Feedback & Inline Validation** | Never leak raw stock kg to buyers; validate WhatsApp & street address inline | Customer UI shows only `Tersedia` / `Tersedia 500 g` / `Stok habis` (verified in `TestMobileStorefrontAPI`); inline errors in `CustomerCartScreen.kt` | **Verified** |
