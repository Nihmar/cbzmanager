# cbzmanager for Android

The interface of the [server](../server/) as an app, for Android 11 and later.
It holds no interface of its own: it opens the one of your server on the whole
screen, so it changes only when Android asks for it.

On the first start write the address of the computer, such as `192.168.1.10` or
its name in Tailscale. To change it, keep the icon pressed and choose *Change
server*.

Once a day it asks GitHub whether a newer app is out, and offers to install it:
the download is checked against the checksum of the release, and Android asks
before installing. To check at once, use *Check for updates* in the settings or
keep the icon pressed.

## Build

```bash
cd android
./gradlew :app:testDebugUnitTest :app:lintDebug :app:assembleRelease
```

Raise `versionCode` and `versionName` when the app changes, and attach the APK to
every release of the server as `cbzmanager-android-X.Y.Z.apk`: the app looks for
it in the latest one.

The APK is `app/build/outputs/apk/release/app-release.apk`. Gradle needs a JDK
from 17 to 25 and the Android SDK (`ANDROID_HOME`).

An update installs over the app only when it is signed with the same key. It is
read from `~/.config/cbzmanager-android/signing.properties` (or from the file in
`CBZMANAGER_SIGNING`), never from the repository:

```properties
store=release.jks
alias=cbzmanager
password=...
```

Without it the debug key of the computer is used.
