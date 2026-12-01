package dev.mygo

import android.Manifest
import android.app.Activity
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.provider.DocumentsContract
import android.util.Base64
import org.json.JSONArray
import org.json.JSONObject
import java.io.File

/**
 * A folder of music the app reads where it is: the picker names a folder of
 * the phone's storage, and the app keeps the system's permission to that
 * document tree. Android 11 and later do not let an app list a shared folder
 * by path, so the Go side asks this plugin for the files with "list"; the
 * files themselves are opened by path, which the audio permission allows.
 *
 * The files beside a song — its .lrc, its folder's cover.jpg — are not songs,
 * so the audio permission does not reach them and a path read fails. They go
 * through the same tree instead, with "stat" to know which are there and
 * "read" to take one.
 */
class LocalFolderPlugin : MyGoPlugin {
    private var picking: PluginReply? = null
    private var opening: PluginReply? = null

    private val prefs get() = PluginHost.context.getSharedPreferences("localfolder", 0)

    /** The permission a folder of songs is read with: the audio files' on
     *  Android 13 and later, the whole of shared storage before that. */
    private fun mediaPermission(): String =
        if (Build.VERSION.SDK_INT >= 33) Manifest.permission.READ_MEDIA_AUDIO
        else Manifest.permission.READ_EXTERNAL_STORAGE

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        when (method) {
            "pick" -> PluginHost.requestPermissions(arrayOf(mediaPermission())) { granted ->
                if (!granted) {
                    reply.failure(PluginFailure("Denied", "the app may not read the songs on the phone"))
                    return@requestPermissions
                }
                picking = reply
                val intent = Intent(Intent.ACTION_OPEN_DOCUMENT_TREE).apply {
                    addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_PERSISTABLE_URI_PERMISSION)
                }
                PluginHost.startForResult(intent) { result, data ->
                    val r = picking
                    picking = null
                    if (r == null) return@startForResult
                    val uri = data?.data
                    if (result != Activity.RESULT_OK || uri == null) {
                        r.success(JSONObject().put("path", "").put("saved", false))
                        return@startForResult
                    }
                    try {
                        PluginHost.context.contentResolver
                            .takePersistableUriPermission(uri, Intent.FLAG_GRANT_READ_URI_PERMISSION)
                    } catch (_: Exception) {
                        // A provider may refuse to keep the grant; the folder
                        // still works for this run, and restore asks again.
                    }
                    val path = pathOf(uri)
                    if (path == null) {
                        // A folder of a cloud provider names no place on the
                        // phone, so its songs can be neither read nor played
                        // where they are. Say so rather than reading nothing.
                        r.failure(PluginFailure("NoPath", "the folder is not on the phone's own storage"))
                        return@startForResult
                    }
                    prefs.edit().putString("path", path).putString("uri", uri.toString()).apply()
                    r.success(JSONObject().put("path", path).put("saved", true))
                }
            }
            "restore" -> {
                val path = prefs.getString("path", "") ?: ""
                val tree = prefs.getString("uri", "") ?: ""
                if (path.isEmpty()) {
                    reply.success(JSONObject().put("path", "").put("saved", false))
                    return
                }
                // A folder picked by an earlier build has no tree saved: it
                // has to be picked again, since its path alone cannot be
                // listed. The app's own folder has no tree and is ours.
                val gone = if (tree.isEmpty()) !readable(path) else !granted(tree) && !readable(path)
                if (gone) {
                    prefs.edit().remove("path").remove("uri").apply()
                    reply.success(JSONObject().put("path", "").put("saved", true))
                } else {
                    reply.success(JSONObject().put("path", path).put("saved", true))
                }
            }
            "list" -> {
                val tree = prefs.getString("uri", "") ?: ""
                if (tree.isEmpty()) {
                    // Nothing picked, or a folder kept by a build that saved
                    // only its path: the app has no tree to list, and says so
                    // rather than reading an empty library it cannot explain.
                    reply.failure(PluginFailure("NoTree", "no folder was picked"))
                    return
                }
                val uri = Uri.parse(tree)
                val paths = JSONArray()
                var unread = 0
                var failed: Exception? = null
                try {
                    unread = walk(uri, DocumentsContract.getTreeDocumentId(uri), paths, 0)
                } catch (e: Exception) {
                    // A permission the system took back, or a provider that
                    // stopped answering: no files to read, and a reason to say.
                    failed = e
                }
                if (paths.length() == 0 && !granted(tree)) {
                    // The grant is gone, and nothing came of the tree: the
                    // page has to ask for the folder again, not show itself
                    // empty as if the folder had no songs.
                    reply.failure(PluginFailure("Denied", "the system no longer lets the app read the folder"))
                    return
                }
                if (paths.length() == 0 && failed != null) {
                    reply.failure(PluginFailure("Unreadable", failed.message ?: "the folder could not be read"))
                    return
                }
                reply.success(JSONObject().put("paths", paths).put("unread", unread))
            }
            "stat" -> {
                val want = args.optJSONArray("paths") ?: JSONArray()
                val have = JSONArray()
                for (i in 0 until want.length()) {
                    val path = want.optString(i, "")
                    if (path.isNotEmpty() && opens(path)) have.put(path)
                }
                reply.success(JSONObject().put("paths", have))
            }
            "read" -> {
                val want = args.optJSONArray("paths") ?: JSONArray()
                val files = JSONObject()
                for (i in 0 until want.length()) {
                    val path = want.optString(i, "")
                    if (path.isEmpty()) continue
                    val bytes = bytesAt(path) ?: continue
                    files.put(path, Base64.encodeToString(bytes, Base64.NO_WRAP))
                }
                reply.success(JSONObject().put("files", files))
            }
            "forget" -> {
                prefs.edit().remove("path").remove("uri").apply()
                reply.success(JSONObject().put("path", "").put("saved", false))
            }
            "open" -> PluginHost.requestPermissions(arrayOf(mediaPermission())) { granted ->
                if (!granted) {
                    reply.failure(PluginFailure("Denied", "the app may not read the songs on the phone"))
                    return@requestPermissions
                }
                opening = reply
                val intent = Intent(Intent.ACTION_OPEN_DOCUMENT).apply {
                    addCategory(Intent.CATEGORY_OPENABLE)
                    type = "audio/*"
                    putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true)
                }
                PluginHost.startForResult(intent) { result, data ->
                    val r = opening
                    opening = null
                    if (r == null) return@startForResult
                    val paths = JSONArray()
                    if (result == Activity.RESULT_OK && data != null) {
                        // Chosen from the same document providers the folder
                        // picker uses, so each names a path the app may read
                        // as a song: the audio permission reaches it.
                        val uris = ArrayList<Uri>()
                        data.clipData?.let { clip ->
                            for (i in 0 until clip.itemCount) clip.getItemAt(i)?.uri?.let { uris.add(it) }
                        }
                        data.data?.let { uris.add(it) }
                        for (uri in uris) {
                            pathOfDocument(uri)?.let { paths.put(it) }
                        }
                    }
                    r.success(JSONObject().put("paths", paths))
                }
            }
            "release" -> {
                // Android reads the files by path as songs; the system's
                // grant to the chosen documents is not kept, so there is
                // nothing to give back.
                reply.success(JSONObject().put("saved", false))
            }
            else -> reply.failure(PluginFailure("NoMethod", method))
        }
    }

    /** Whether the system's lasting permission to this tree is still held. */
    private fun granted(tree: String): Boolean = try {
        val uri = Uri.parse(tree)
        PluginHost.context.contentResolver.persistedUriPermissions.any {
            it.uri == uri && it.isReadPermission
        }
    } catch (_: Exception) {
        false
    }

    /** A directory that is ours to read without the document tree, as the
     *  app's own folder is. */
    private fun readable(path: String): Boolean = try {
        val dir = File(path)
        dir.isDirectory && dir.list() != null
    } catch (_: Exception) {
        false
    }

    /** The files under one folder of the tree, and under its folders too.
     *  Java's File cannot list shared storage on Android 11+, but the tree
     *  the user picked can be listed with DocumentsContract. It answers how
     *  many files it found in a place it cannot name, which the app shows
     *  rather than passing over in silence. */
    private fun walk(tree: Uri, id: String, out: JSONArray, depth: Int): Int {
        if (depth > 32) return 0
        val children = DocumentsContract.buildChildDocumentsUriUsingTree(tree, id)
        val columns = arrayOf(
            DocumentsContract.Document.COLUMN_DOCUMENT_ID,
            DocumentsContract.Document.COLUMN_DISPLAY_NAME,
            DocumentsContract.Document.COLUMN_MIME_TYPE,
        )
        val cursor = PluginHost.context.contentResolver.query(children, columns, null, null, null) ?: return 0
        var unread = 0
        cursor.use { c ->
            val idAt = c.getColumnIndex(columns[0])
            val nameAt = c.getColumnIndex(columns[1])
            val mimeAt = c.getColumnIndex(columns[2])
            while (c.moveToNext()) {
                val child = if (idAt >= 0) c.getString(idAt) ?: "" else ""
                if (child.isEmpty()) continue
                val mime = if (mimeAt >= 0) c.getString(mimeAt) ?: "" else ""
                val name = if (nameAt >= 0) c.getString(nameAt) ?: "" else ""
                if (mime == DocumentsContract.Document.MIME_TYPE_DIR) {
                    if (!name.startsWith(".")) unread += walk(tree, child, out, depth + 1)
                    continue
                }
                if (name.startsWith(".")) continue
                val path = pathOfDocumentId(child)
                if (path == null) unread++ else out.put(path)
            }
        }
        return unread
    }

    /** Whether a file beside a song can be opened, without reading it. */
    private fun opens(path: String): Boolean {
        try {
            val f = File(path)
            if (f.isFile && f.canRead()) return true
        } catch (_: Exception) {
            // Not ours to see by path: the tree answers, if it can.
        }
        val uri = inTree(path) ?: return false
        return try {
            PluginHost.context.contentResolver.openInputStream(uri)?.use { true } ?: false
        } catch (_: Exception) {
            false
        }
    }

    /** The bytes of a file beside a song: as a plain file where the app may
     *  open it, and through the picked tree where it may not. */
    private fun bytesAt(path: String): ByteArray? {
        try {
            val f = File(path)
            if (f.isFile && f.canRead()) return f.readBytes()
        } catch (_: Exception) {
            // As above: the tree is the way in.
        }
        val uri = inTree(path) ?: return null
        return try {
            PluginHost.context.contentResolver.openInputStream(uri)?.use { it.readBytes() }
        } catch (_: Exception) {
            null
        }
    }

    /** The document a path inside the picked tree names, or null when the
     *  path is outside it, or the tree's permission is gone. */
    private fun inTree(path: String): Uri? {
        val tree = prefs.getString("uri", "") ?: ""
        if (tree.isEmpty() || !granted(tree)) return null
        val uri = Uri.parse(tree)
        val rootId = try {
            DocumentsContract.getTreeDocumentId(uri)
        } catch (_: Exception) {
            return null
        }
        val root = pathOfDocumentId(rootId) ?: return null
        val here = File(path).absolutePath
        val prefix = if (root.endsWith("/")) root else "$root/"
        if (!here.startsWith(prefix)) return null
        val sub = here.substring(prefix.length)
        if (sub.isEmpty()) return null
        return try {
            DocumentsContract.buildDocumentUriUsingTree(uri, "$rootId/$sub")
        } catch (_: Exception) {
            null
        }
    }

    /** The path a picked tree or document id names. The system's ids start
     *  with the volume, as in "primary:Music", which is a folder of the
     *  storage the phone shows to its apps. */
    private fun pathOf(uri: Uri): String? = try {
        pathOfDocumentId(DocumentsContract.getTreeDocumentId(uri))
    } catch (_: Exception) {
        null
    }

    /** The path a document the file picker handed over names, or null when
     *  its provider names no place on the phone. */
    private fun pathOfDocument(uri: Uri): String? = try {
        pathOfDocumentId(DocumentsContract.getDocumentId(uri))
    } catch (_: Exception) {
        // Not a document provider's URI, as some file managers hand over:
        // a file:// names its path itself.
        if (uri.scheme == "file") uri.path else null
    }

    private fun pathOfDocumentId(id: String): String? {
        val colon = id.indexOf(':')
        val volume = if (colon < 0) id else id.substring(0, colon)
        val rel = if (colon < 0) "" else id.substring(colon + 1)
        val root = when {
            volume == "primary" -> Environment.getExternalStorageDirectory().absolutePath
            volume == "home" -> Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOCUMENTS).absolutePath
            // A card's volume id is what the system mints for it, as
            // "1A2B-3C4D"; anything else is a provider's package name, which
            // names no folder of the phone.
            volume.matches(Regex("[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}")) -> "/storage/$volume"
            else -> return null
        }
        return if (rel.isEmpty()) root else File(root, rel).absolutePath
    }
}
