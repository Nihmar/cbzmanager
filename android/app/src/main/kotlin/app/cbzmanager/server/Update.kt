package app.cbzmanager.server

import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import android.os.Build
import android.widget.Toast
import org.json.JSONObject
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import java.security.DigestInputStream
import java.security.MessageDigest

private const val LATEST = "https://api.github.com/repos/Nihmar/cbzmanager/releases/latest"
private const val FILES = "https://github.com/Nihmar/cbzmanager/releases/download/"

/** A newer app, with the checksum GitHub gives for it. */
class Update(val version: String, val url: String, val sha256: String)

/** The version in the name of an APK when it is newer than [current]. */
fun newer(file: String, current: String): String? {
    val version = Regex("""cbzmanager-android-(\d{1,4}\.\d{1,4}\.\d{1,4})\.apk""").matchEntire(file)?.groupValues?.get(1) ?: return null
    fun weigh(v: String) = v.split('.').fold(0L) { sum, n -> sum * 10_000 + n.toLong() }
    return version.takeIf { weigh(it) > weigh(current) }
}

/** What is newer than [current] in the latest release, or null. Every release of the server carries the app. */
fun findUpdate(current: String): Update? {
    val assets = JSONObject(get(LATEST).inputStream.use { it.reader().readText() }).getJSONArray("assets")
    for (i in 0 until assets.length()) {
        val a = assets.getJSONObject(i)
        val version = newer(a.getString("name"), current) ?: continue
        val url = a.getString("browser_download_url")
        val digest = a.optString("digest")
        if (url.startsWith(FILES) && digest.startsWith("sha256:")) return Update(version, url, digest.removePrefix("sha256:"))
    }
    return null
}

/** Downloads straight into the installer of Android, which asks before it installs. */
fun install(context: Context, update: Update) {
    val installer = context.packageManager.packageInstaller
    val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL)
    params.setAppPackageName(context.packageName)
    val id = installer.createSession(params)
    installer.openSession(id).use { session ->
        try {
            val sum = MessageDigest.getInstance("SHA-256")
            session.openWrite("app", 0, -1).use { out ->
                DigestInputStream(get(update.url).inputStream, sum).use { it.copyTo(out) }
                session.fsync(out)
            }
            if (sum.digest().joinToString("") { "%02x".format(it) } != update.sha256) throw IOException("checksum")
            val answer = PendingIntent.getBroadcast(
                context, id, Intent(context, InstallAnswer::class.java),
                PendingIntent.FLAG_UPDATE_CURRENT or if (Build.VERSION.SDK_INT >= 31) PendingIntent.FLAG_MUTABLE else 0,
            )
            session.commit(answer.intentSender)
        } catch (e: IOException) {
            session.abandon()
            throw e
        }
    }
}

private fun get(url: String): HttpURLConnection {
    val c = URL(url).openConnection() as HttpURLConnection
    c.connectTimeout = 20_000
    c.readTimeout = 30_000
    c.setRequestProperty("User-Agent", "cbzmanager-android") // the one of Android tells the model of the phone
    if (c.responseCode != 200) throw IOException("HTTP ${c.responseCode}")
    return c
}

/** What the installer says: first that it has a question for the user. */
class InstallAnswer : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        when (intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)) {
            PackageInstaller.STATUS_PENDING_USER_ACTION -> {
                @Suppress("DEPRECATION")
                val question = intent.getParcelableExtra<Intent>(Intent.EXTRA_INTENT) ?: return
                context.startActivity(question.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
            }
            PackageInstaller.STATUS_SUCCESS, PackageInstaller.STATUS_FAILURE_ABORTED -> {}
            else -> Toast.makeText(context, R.string.notupdated, Toast.LENGTH_LONG).show()
        }
    }
}
