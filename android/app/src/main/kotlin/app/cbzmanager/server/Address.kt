package app.cbzmanager.server

import java.net.HttpURLConnection
import java.net.MalformedURLException
import java.net.URL

/** What was typed, written as the browser writes it ("http://nas:7777"), or null. */
fun address(typed: String): String? {
    val text = typed.trim()
    val complete = text.contains("://")
    val url = try {
        URL(if (complete) text else "http://$text")
    } catch (_: MalformedURLException) {
        return null
    }
    if (url.protocol !in listOf("http", "https") || url.host.isEmpty() || url.host.any { it.isWhitespace() }) return null
    val port = if (url.port < 0 && !complete) 7777 else url.port
    return "${url.protocol}://${url.host.lowercase()}" + if (port < 0 || port == url.defaultPort) "" else ":$port"
}

/** Whether cbzmanager answers there; throws when nobody does. */
fun isCbzmanager(server: String): Boolean {
    val c = URL("$server/api/status").openConnection() as HttpURLConnection
    c.connectTimeout = 5000
    c.readTimeout = 5000
    try {
        val start = ByteArray(200)
        return c.responseCode == 401 && c.errorStream?.use { it.read(start) } != null && String(start).contains("\"login\"")
    } finally {
        c.disconnect()
    }
}

/** The last part of a path of any system, with nothing a file name cannot hold. */
fun plain(path: String): String =
    path.split('/', '\\').lastOrNull { it.isNotEmpty() }.orEmpty().ifEmpty { "file" }.replace(Regex("[:*?\"<>|\\p{Cntrl}]"), "_")
