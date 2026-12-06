import Foundation
import UIKit
import UniformTypeIdentifiers

/// A folder of music the app reads where it is: the picker hands over the
/// folder itself, and its permission is kept in a bookmark the next run
/// resolves, so the songs are played from the folder instead of being copied.
final class LocalFolderPlugin: NSObject, MyGoPlugin, UIDocumentPickerDelegate {
    /// The answer waiting for the picker to close.
    private var picking: PluginReply?
    /// The answer waiting for the files picker to close.
    private var opening: PluginReply?
    /// The files whose permission this run holds, until they are read.
    private var opened: [URL] = []
    /// The folder whose permission this run holds.
    private var open: URL?
    /// The navigation bars taken out of sight for the player, and whether
    /// each had been hidden before, so only those are put back.
    private var hiddenBars: [(UINavigationController, Bool)] = []
    /// Whether a tab's own page has taken the system title bar away.
    private var navHidden = false
    /// The navigation bars hidden for a tab's own page, and how each showed.
    private var hiddenNavBars: [(UINavigationController, Bool)] = []

    private static let bookmarkKey = "localfolder.bookmark"
    private static let pathKey = "localfolder.path"

    func call(_ method: String, _ args: [String: Any], _ reply: @escaping PluginReply) {
        switch method {
        case "pick":
            picking = reply
            let p = UIDocumentPickerViewController(forOpeningContentTypes: [.folder], asCopy: false)
            p.allowsMultipleSelection = false
            p.delegate = self
            PluginHost.present(p)
        case "restore":
            let saved = restore()
            reply(.success(["path": saved.path, "saved": saved.picked]))
        case "forget":
            forget()
            reply(.success(["path": "", "saved": false]))
        case "write":
            guard let src = args["src"] as? String, let name = args["name"] as? String,
                  !src.isEmpty, !name.isEmpty
            else {
                reply(.failure(PluginFailure("NoFile", "the song was not named")))
                return
            }
            do {
                let path = try write(src: src, name: name)
                reply(.success(["path": path]))
            } catch {
                reply(.failure(PluginFailure("Unwritable", "the song could not be written")))
            }
        case "open":
            opening = reply
            let p = UIDocumentPickerViewController(forOpeningContentTypes: [.audio], asCopy: false)
            p.allowsMultipleSelection = true
            p.delegate = self
            PluginHost.present(p)
        case "release":
            for u in opened {
                u.stopAccessingSecurityScopedResource()
            }
            opened = []
            reply(.success(["saved": false]))
        case "immersive":
            let on = args["on"] as? Bool ?? false
            DispatchQueue.main.async {
                self.immersive(on: on)
                reply(.success([:]))
            }
        case "navbar":
            let on = args["on"] as? Bool ?? false
            DispatchQueue.main.async {
                self.navbar(on: on)
                reply(.success([:]))
            }
        default:
            reply(.failure(PluginFailure("NoMethod", method)))
        }
    }

    func documentPicker(_ p: UIDocumentPickerViewController, didPickDocumentsAt urls: [URL]) {
        // Two pickers share this delegate: the folder's, and the files' of
        // what goes to the cloud.
        if let reply = opening {
            opening = nil
            for u in urls {
                _ = u.startAccessingSecurityScopedResource()
            }
            opened.append(contentsOf: urls)
            reply(.success(["paths": urls.map { $0.path }]))
            return
        }
        let reply = picking
        picking = nil
        guard let url = urls.first else {
            reply?(.success(["path": "", "saved": false]))
            return
        }
        keep(url)
        // A folder of a provider that keeps its files in the cloud hands over
        // a place the app cannot list: saying so is better than a library
        // that stays empty without a word.
        guard (try? FileManager.default.contentsOfDirectory(atPath: url.path)) != nil else {
            reply?(.failure(PluginFailure("Unreadable", "the folder cannot be read")))
            return
        }
        reply?(.success(["path": url.path, "saved": true]))
    }

    func documentPickerWasCancelled(_ p: UIDocumentPickerViewController) {
        if let reply = opening {
            opening = nil
            reply(.success(["paths": []]))
            return
        }
        let reply = picking
        picking = nil
        reply?(.success(["path": "", "saved": false]))
    }

    /// Keeps the permission to a folder the picker handed over: this run holds
    /// it, and a bookmark hands it to the next.
    private func keep(_ url: URL) {
        open?.stopAccessingSecurityScopedResource()
        _ = url.startAccessingSecurityScopedResource()
        open = url
        let d = UserDefaults.standard
        if let data = try? url.bookmarkData(options: [], includingResourceValuesForKeys: nil, relativeTo: nil) {
            d.set(data, forKey: Self.bookmarkKey)
        }
        d.set(url.path, forKey: Self.pathKey)
    }

    private func forget() {
        open?.stopAccessingSecurityScopedResource()
        open = nil
        let d = UserDefaults.standard
        d.removeObject(forKey: Self.bookmarkKey)
        d.removeObject(forKey: Self.pathKey)
    }

    /// Takes the permission back, and says whether the folder is still there
    /// to read.
    private func restore() -> (path: String, picked: Bool) {
        let d = UserDefaults.standard
        let picked = d.data(forKey: Self.bookmarkKey) != nil || d.string(forKey: Self.pathKey) != nil
        var url: URL?
        if let data = d.data(forKey: Self.bookmarkKey) {
            var stale = false
            url = try? URL(resolvingBookmarkData: data, options: [], relativeTo: nil, bookmarkDataIsStale: &stale)
        }
        if url == nil, let p = d.string(forKey: Self.pathKey) {
            url = URL(fileURLWithPath: p)
        }
        guard let u = url else { return ("", picked) }
        _ = u.startAccessingSecurityScopedResource()
        open = u
        // A folder that is gone, or that the system no longer lets the app
        // read, is no folder to go back to: the user picks it again.
        guard (try? FileManager.default.contentsOfDirectory(atPath: u.path)) != nil else {
            forget()
            return ("", picked)
        }
        return (u.path, true)
    }

    /// Copies the song at src into the folder the app holds under name, and
    /// answers the path it landed at. A name that holds folders makes them; a
    /// song of that name is replaced, as a download asked for twice is the
    /// same song.
    private func write(src: String, name: String) throws -> String {
        guard let dir = open ?? reopen() else {
            throw CocoaError(.fileNoSuchFile)
        }
        let scoped = dir.startAccessingSecurityScopedResource()
        defer { if scoped { dir.stopAccessingSecurityScopedResource() } }
        let dest = dir.appendingPathComponent(name)
        try FileManager.default.createDirectory(
            at: dest.deletingLastPathComponent(),
            withIntermediateDirectories: true
        )
        if FileManager.default.fileExists(atPath: dest.path) {
            try FileManager.default.removeItem(at: dest)
        }
        try FileManager.default.copyItem(at: URL(fileURLWithPath: src), to: dest)
        return dest.path
    }

    /// The folder the app holds, taken back from its bookmark for a write that
    /// comes before a restore: a download may land before the library's page
    /// was opened.
    private func reopen() -> URL? {
        let saved = restore()
        guard !saved.path.isEmpty else { return nil }
        return open
    }

    /// Gives the screen over to a view such as the player. The system stack's
    /// navigation bar is a native view above the app's surface, which nothing
    /// the app draws can cover: hiding the status bar alone leaves a strip of
    /// the page's colour — here a white one — above the player. Take those
    /// bars away, and put back only the ones that were showing before.
    private func immersive(on: Bool) {
        if on {
            hiddenBars.removeAll()
            eachNavigationController(in: PluginHost.window?.rootViewController) { nav in
                hiddenBars.append((nav, nav.isNavigationBarHidden))
                nav.setNavigationBarHidden(true, animated: false)
            }
        } else {
            for (nav, wasHidden) in hiddenBars {
                nav.setNavigationBarHidden(wasHidden, animated: false)
            }
            hiddenBars.removeAll()
        }
    }

    /// Hides only the system stack's navigation bar, over a tab's own page,
    /// leaving the status bar and its clock. Nothing the page draws can take
    /// the native bar away, so the native side does; a page opened from a
    /// tab shows it again, for its back arrow.
    private func navbar(on: Bool) {
        if on == navHidden { return }
        if on {
            hiddenNavBars.removeAll()
            eachNavigationController(in: PluginHost.window?.rootViewController) { nav in
                hiddenNavBars.append((nav, nav.isNavigationBarHidden))
                nav.setNavigationBarHidden(true, animated: false)
            }
            navHidden = !hiddenNavBars.isEmpty
        } else {
            for (nav, was) in hiddenNavBars { nav.setNavigationBarHidden(was, animated: false) }
            hiddenNavBars.removeAll()
            navHidden = false
        }
    }

    private func eachNavigationController(in vc: UIViewController?, _ visit: (UINavigationController) -> Void) {
        guard let vc else { return }
        if let nav = vc as? UINavigationController { visit(nav) }
        for child in vc.children { eachNavigationController(in: child, visit) }
        if let presented = vc.presentedViewController { eachNavigationController(in: presented, visit) }
    }
}
