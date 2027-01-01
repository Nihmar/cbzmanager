import java.util.Properties

plugins {
    id("com.android.application")
}

// The key stays out of the repository: an update installs over the app only
// when it is signed with the same one. Without it the debug key is used.
val signing = file(System.getenv("CBZMANAGER_SIGNING") ?: "${System.getProperty("user.home")}/.config/cbzmanager-android/signing.properties")

android {
    namespace = "app.cbzmanager.server"
    compileSdk = 36

    defaultConfig {
        applicationId = "app.cbzmanager.server"
        minSdk = 30
        targetSdk = 36 // from 37 on the local network takes a permission (ACCESS_LOCAL_NETWORK)
        versionCode = 3
        versionName = "0.3.0"
    }

    signingConfigs {
        if (signing.exists()) create("release") {
            val p = Properties().apply { signing.inputStream().use { load(it) } }
            storeFile = signing.resolveSibling(p.getProperty("store"))
            storePassword = p.getProperty("password")
            keyAlias = p.getProperty("alias")
            keyPassword = p.getProperty("password")
        }
    }
    buildTypes {
        release {
            signingConfig = signingConfigs.findByName("release") ?: signingConfigs.getByName("debug")
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

dependencies {
    testImplementation("junit:junit:4.13.2")
}
