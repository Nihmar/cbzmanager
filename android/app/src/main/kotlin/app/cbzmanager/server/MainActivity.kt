package app.cbzmanager.server

import android.annotation.SuppressLint
import android.app.Activity
import android.app.AlertDialog
import android.app.DownloadManager
import android.content.ActivityNotFoundException
import android.content.ContentValues
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.Color
import android.net.Uri
import android.net.http.SslError
import android.os.Build
import android.os.Bundle
import android.os.Environment
import android.os.Message
import android.provider.MediaStore
import android.view.View
import android.view.ViewGroup
import android.view.WindowInsets
import android.view.WindowInsetsController
import android.view.WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS
import android.view.WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS
import android.view.inputmethod.EditorInfo
import android.webkit.CookieManager
import android.webkit.JavascriptInterface
import android.webkit.RenderProcessGoneDetail
import android.webkit.SslErrorHandler
import android.webkit.URLUtil
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Button
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.TextView
import android.widget.Toast
import android.window.OnBackInvokedDispatcher
import org.json.JSONException
import java.io.IOException
import kotlin.concurrent.thread

private const val CHANGE = "app.cbzmanager.server.CHANGE"
private const val UPDATE = "app.cbzmanager.server.UPDATE"
private const val FILES = 1
private const val DAY = 24 * 60 * 60 * 1000L

/** The interface of the server on the whole screen, and the form for its address. */
class MainActivity : Activity() {
    private val saved by lazy { getSharedPreferences("app", MODE_PRIVATE) }
    private var server
        get() = saved.getString("server", null)
        set(v) = saved.edit().putString("server", v).apply()

    private lateinit var root: FrameLayout
    private var web: WebView? = null
    private var chosen: ValueCallback<Array<Uri>>? = null // waiting for the files to upload
    private var full: Pair<View, WebChromeClient.CustomViewCallback>? = null // the reader on the whole screen

    override fun onCreate(state: Bundle?) {
        super.onCreate(state)
        root = FrameLayout(this)
        setContentView(root)
        root.setOnApplyWindowInsetsListener { v, insets ->
            val i = insets.getInsets(WindowInsets.Type.systemBars() or WindowInsets.Type.displayCutout() or WindowInsets.Type.ime())
            v.setPadding(i.left, i.top, i.right, i.bottom)
            WindowInsets.CONSUMED
        }
        if (Build.VERSION.SDK_INT >= 33) {
            onBackInvokedDispatcher.registerOnBackInvokedCallback(OnBackInvokedDispatcher.PRIORITY_DEFAULT, ::back)
        }

        if (intent.action == UPDATE && state == null) checkUpdate(asked = true)
        val server = server
        if (server == null || intent.action == CHANGE) return setup()
        // Any app can start this one: only pages of the server are opened.
        open(intent.dataString?.takeIf { it.startsWith("$server/") } ?: server, state)
    }

    // ── The form ────────────────────────────────────────────────────────────

    private fun setup(problem: Int? = null) {
        close()
        layoutInflater.inflate(R.layout.setup, root)
        val night = resources.configuration.isNightModeActive
        paint(if (night) Color.BLACK else Color.WHITE)
        val field = root.findViewById<EditText>(R.id.address)
        val message = root.findViewById<TextView>(R.id.message)
        val button = root.findViewById<Button>(R.id.connect)
        field.setText(server?.removePrefix("http://"))
        problem?.let(message::setText)

        fun connect() {
            // What the form shows has no "http://", and with it no port means 80.
            val typed = field.text.toString()
            val address = server?.takeIf { it.removePrefix("http://") == typed.trim() } ?: address(typed)
            if (address == null) return message.setText(R.string.invalid)
            button.isEnabled = false
            message.setText(R.string.connecting)
            thread {
                val wrong = try {
                    if (isCbzmanager(address)) null else R.string.stranger
                } catch (_: IOException) {
                    R.string.unreachable
                }
                runOnUiThread {
                    if (isDestroyed) return@runOnUiThread
                    button.isEnabled = true
                    if (wrong != null) return@runOnUiThread message.setText(wrong)
                    server = address
                    open(address)
                }
            }
        }
        button.setOnClickListener { connect() }
        field.setOnEditorActionListener { _, action, _ -> (action == EditorInfo.IME_ACTION_GO).also { if (it) connect() } }
    }

    // ── The page ────────────────────────────────────────────────────────────

    @SuppressLint("SetJavaScriptEnabled")
    private fun open(url: String, state: Bundle? = null) {
        close()
        val web = WebView(this)
        this.web = web
        paint(saved.getInt("colour", 0xFF111316.toInt()))
        web.settings.apply {
            javaScriptEnabled = true
            domStorageEnabled = true
            useWideViewPort = true
            loadWithOverviewMode = true
            builtInZoomControls = true // the pinch, without its buttons
            displayZoomControls = false
            setSupportMultipleWindows(true)
        }
        web.webViewClient = Pages()
        web.webChromeClient = Chrome()
        web.addJavascriptInterface(Bridge(), "phoneApp")
        web.setDownloadListener { link, _, disposition, type, _ -> download(link, disposition, type) }
        root.addView(web)
        if (state == null || web.restoreState(state) == null) web.loadUrl(url)
    }

    private fun close() {
        leaveFull()
        root.removeAllViews()
        web?.destroy()
        web = null
    }

    private fun paint(colour: Int) {
        root.setBackgroundColor(colour)
        web?.setBackgroundColor(colour)
        val light = APPEARANCE_LIGHT_STATUS_BARS or APPEARANCE_LIGHT_NAVIGATION_BARS
        window.insetsController?.setSystemBarsAppearance(if (Color.luminance(colour) > 0.5) light else 0, light)
    }

    /** A page of the server goes in a window of its own, as in a new tab; the rest in the browser. */
    private fun openApart(url: Uri) {
        val intent = if (isOurs(url)) Intent(this, MainActivity::class.java).setData(url) else Intent(Intent.ACTION_VIEW, url)
        if (url.scheme != "http" && url.scheme != "https") return
        try {
            startActivity(intent)
        } catch (_: ActivityNotFoundException) {
            say(R.string.noapp)
        }
    }

    private fun isOurs(url: Uri) = "$url/".startsWith("$server/")

    private inner class Pages : WebViewClient() {
        override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
            if (isOurs(request.url)) return false
            openApart(request.url)
            return true
        }

        override fun onReceivedError(view: WebView, request: WebResourceRequest, error: WebResourceError) {
            if (request.isForMainFrame) failed(view)
        }

        override fun onReceivedSslError(view: WebView, handler: SslErrorHandler, error: SslError) {
            handler.cancel()
            failed(view)
        }

        // The view cannot be destroyed while it is calling.
        private fun failed(view: WebView) {
            root.post { if (view === web) setup(R.string.unreachable) }
        }

        // Large pictures can exhaust its memory: without this the app would go too.
        override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
            val url = view.url
            root.post { if (view === web) open(url ?: server!!) }
            return true
        }
    }

    private inner class Chrome : WebChromeClient() {
        override fun onShowFileChooser(view: WebView, callback: ValueCallback<Array<Uri>>, params: FileChooserParams): Boolean {
            chosen?.onReceiveValue(null)
            chosen = callback
            // Android has no type for .cbz and .cbr: the page checks the names.
            val type = params.acceptTypes.singleOrNull()?.takeIf { '/' in it } ?: "*/*"
            val pick = Intent(Intent.ACTION_GET_CONTENT).addCategory(Intent.CATEGORY_OPENABLE).setType(type)
                .putExtra(Intent.EXTRA_ALLOW_MULTIPLE, params.mode == FileChooserParams.MODE_OPEN_MULTIPLE)
            try {
                @Suppress("DEPRECATION")
                startActivityForResult(pick, FILES)
            } catch (_: ActivityNotFoundException) {
                chosen = null
                say(R.string.noapp)
                return false
            }
            return true
        }

        // The address of a link for a new tab is known only when something loads it.
        override fun onCreateWindow(view: WebView, dialog: Boolean, gesture: Boolean, result: Message): Boolean {
            if (!gesture) return false
            val probe = WebView(this@MainActivity)
            probe.webViewClient = object : WebViewClient() {
                private var done = false
                private fun take(url: Uri) {
                    if (done || url.toString() == "about:blank") return
                    done = true
                    probe.stopLoading()
                    openApart(url)
                    root.post { probe.destroy() }
                }

                override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
                    take(request.url)
                    return true
                }

                override fun onPageStarted(view: WebView, url: String, icon: Bitmap?) = take(Uri.parse(url))
            }
            (result.obj as WebView.WebViewTransport).webView = probe
            result.sendToTarget()
            return true
        }

        override fun onShowCustomView(view: View, callback: CustomViewCallback) {
            if (full != null) return callback.onCustomViewHidden()
            full = view to callback
            (window.decorView as ViewGroup).addView(view, ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT))
            window.insetsController?.run {
                systemBarsBehavior = WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
                hide(WindowInsets.Type.systemBars())
            }
        }

        override fun onHideCustomView() = leaveFull()
    }

    private fun leaveFull() {
        val (view, callback) = full ?: return
        full = null
        (window.decorView as ViewGroup).removeView(view)
        window.insetsController?.show(WindowInsets.Type.systemBars())
        callback.onCustomViewHidden()
    }

    // ── Files ───────────────────────────────────────────────────────────────

    @Deprecated("The replacement needs a library")
    override fun onActivityResult(request: Int, result: Int, data: Intent?) {
        if (request != FILES) return
        val many = data?.clipData?.let { c -> List(c.itemCount) { c.getItemAt(it).uri } }
        val files = if (result == RESULT_OK) many ?: listOfNotNull(data?.data) else emptyList()
        chosen?.onReceiveValue(files.toTypedArray().ifEmpty { null })
        chosen = null
    }

    private fun download(link: String, disposition: String?, type: String?) {
        val url = Uri.parse(link)
        if (!isOurs(url)) return
        // guessFileName would change .cbz into the ending Android knows for its type.
        val name = plain(url.getQueryParameter("path") ?: URLUtil.guessFileName(link, disposition, type))
        val request = DownloadManager.Request(url)
            .setTitle(name)
            .setMimeType(type)
            .addRequestHeader("Cookie", CookieManager.getInstance().getCookie(link).orEmpty())
            .setNotificationVisibility(DownloadManager.Request.VISIBILITY_VISIBLE_NOTIFY_COMPLETED)
            .setDestinationInExternalPublicDir(Environment.DIRECTORY_DOWNLOADS, name)
        getSystemService(DownloadManager::class.java).enqueue(request)
        say(R.string.downloading, name)
    }

    /** What the page can ask for. */
    private inner class Bridge {
        @JavascriptInterface
        fun save(name: String, text: String) {
            val file = plain(name)
            val values = ContentValues().apply {
                put(MediaStore.Downloads.DISPLAY_NAME, file)
                put(MediaStore.Downloads.MIME_TYPE, "text/csv")
            }
            val ok = try {
                val uri = contentResolver.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, values)
                uri != null && contentResolver.openOutputStream(uri)?.use { it.write(text.toByteArray()) } != null
            } catch (_: IOException) {
                false
            }
            runOnUiThread { say(if (ok) R.string.saved else R.string.failed, file) }
        }

        @JavascriptInterface
        fun colour(css: String) {
            val colour = try { Color.parseColor(css) } catch (_: IllegalArgumentException) { return }
            saved.edit().putInt("colour", colour).apply()
            runOnUiThread { if (web != null) paint(colour) }
        }

        @JavascriptInterface
        fun version() = version

        @JavascriptInterface
        fun update() = runOnUiThread { checkUpdate(asked = true) }
    }

    private fun say(text: Int, vararg with: Any) = Toast.makeText(this, getString(text, *with), Toast.LENGTH_LONG).show()

    // ── Updates of the app ──────────────────────────────────────────────────

    private val version by lazy { packageManager.getPackageInfo(packageName, 0).versionName!! }
    private var checking = false

    /** Once a day by itself, in silence unless there is one; or when asked, from the settings or from the icon. */
    private fun checkUpdate(asked: Boolean = false) {
        if (checking) return
        checking = true
        thread {
            val found = try {
                Result.success(findUpdate(version))
            } catch (e: IOException) {
                Result.failure(e)
            } catch (e: JSONException) {
                Result.failure(e)
            }
            if (found.isSuccess) saved.edit().putLong("checked", System.currentTimeMillis()).apply()
            runOnUiThread {
                checking = false
                if (isDestroyed) return@runOnUiThread
                val update = found.getOrNull()
                when {
                    update != null -> offer(update)
                    asked && found.isSuccess -> say(R.string.uptodate, version)
                    asked -> say(R.string.unchecked)
                }
            }
        }
    }

    private fun offer(update: Update) {
        AlertDialog.Builder(this)
            .setMessage(getString(R.string.available, update.version))
            .setNegativeButton(R.string.later, null)
            .setPositiveButton(R.string.update) { _, _ ->
                say(R.string.downloading, "cbzmanager ${update.version}")
                thread {
                    try {
                        install(applicationContext, update)
                    } catch (_: IOException) {
                        runOnUiThread { say(R.string.notupdated) }
                    }
                }
            }
            .show()
    }

    // ── The back gesture and the life of the app ────────────────────────────

    /** First what is open in the page (server/web/src/back.js), then the page before, then out. */
    private fun back() {
        if (full != null) return leaveFull()
        val web = web ?: return leave()
        web.evaluateJavascript("globalThis.goBack?.() ?? false") {
            if (it == "true" || web !== this.web) return@evaluateJavascript
            if (web.canGoBack()) web.goBack() else leave()
        }
    }

    private fun leave() {
        if (isTaskRoot) moveTaskToBack(true) else finish()
    }

    @Deprecated("Only before Android 13")
    @SuppressLint("GestureBackNavigation", "MissingSuperCall")
    override fun onBackPressed() = back()

    override fun onSaveInstanceState(state: Bundle) {
        super.onSaveInstanceState(state)
        web?.saveState(state)
    }

    override fun onResume() {
        super.onResume()
        web?.onResume()
        if (System.currentTimeMillis() - saved.getLong("checked", 0) > DAY) checkUpdate()
    }

    override fun onPause() {
        web?.onPause()
        CookieManager.getInstance().flush() // the session outlives the app
        super.onPause()
    }

    override fun onDestroy() {
        close()
        super.onDestroy()
    }
}
