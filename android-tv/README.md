# TV Azteca En Vivo — Native Android TV App

Native 10-foot **Android TV / Google TV** application (`com.azteca.envivotv`) built with **Kotlin + Jetpack Compose + `androidx.tv:tv-material` + Media3 ExoPlayer (HLS)**, split cleanly from the Go + Datastar web app.

## Features

- **10-Foot Leanback D-Pad UI:** Left navigation rail (`Inicio`, `Guía En Vivo`, `Catálogo`, `Ajustes`), 5% TV overscan safe-area, golden `#FCD806` 3dp focus rings, and smooth focus scaling.
- **Hardware-Accelerated Adaptive HLS (Media3 ExoPlayer):** Plays 360p/480p/720p live channels and VOD episodes natively with zero WebView overhead.
- **Instant Live Channel Zapping:** Press `↑` / `↓` or `CH+` / `CH-` during live playback to switch channels immediately with fresh per-session signed `access_token`s.
- **Dual Data Source Engine (switchable inside `Ajustes`):**
  1. **Directo TV Azteca (Default):** Uses your television's own residential IP (in Mexico, unlocks all **17 channels** including Azteca UNO, Azteca 7, and ADN 40 with zero EU VPS geo-blocking).
  2. **Go BFF (`https://azteca.alacranium.com` or local LAN URL):** Connects to the shared Go Backend-for-Frontend (`/api/v1/tv/*`) for stakeholder architecture demos.

---

## Build the APK Locally

```bash
cd android-tv
export JAVA_HOME="/Library/Java/JavaVirtualMachines/zulu-17.jdk/Contents/Home"
./gradlew assembleDebug
# Output: app/build/outputs/apk/debug/app-debug.apk
```

---

## Install & Test on an Actual Android TV / Google TV

### 1. Enable Developer Options on the Television
1. Open **Settings → System → About** (or **Device Preferences → About**).
2. Click **Android TV OS build** 7 times until *"You are now a developer!"* appears.
3. Go back to **Settings → System → Developer options** and enable **USB debugging** (and **Network debugging** / **Wireless debugging** if shown).
4. Note your TV's IP address under **Settings → Network & Internet → Wi-Fi** (e.g. `192.168.1.50`).

### 2. Sideload Over Wi-Fi with ADB (from this Mac)
```bash
adb connect <TV_IP>:5555
# Accept the "Allow USB debugging?" prompt on your TV screen

adb install -r android-tv/app/build/outputs/apk/debug/app-debug.apk
```

### 3. Launch Directly on the TV
Either open **TV Azteca En Vivo** from the Android TV Apps row, or launch straight from your Mac:

```bash
adb shell monkey -p com.azteca.envivotv -c android.intent.category.LEANBACK_LAUNCHER 1
```

### Remote Control Shortcuts
| TV Remote Button | Action |
| :--- | :--- |
| **D-Pad (`↑ ↓ ← →`)** | Navigate rails, EPG, and sidebar |
| **OK / Center** | Play live channel / episode · In player: toggle Play/Pause & OSD |
| **CH+ / CH-** (or **↑ / ↓** in live player) | Instant live channel zapping |
| **← / →** (in VOD player) | Seek `-15s` / `+15s` |
| **Back** | Exit player → Back to Home |
