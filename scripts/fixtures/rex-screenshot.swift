import AppKit

@MainActor
enum LauncherScreenshot {
    static func capture(project: String, branch: String?) {
        // Give SwiftUI time to apply the loaded branch and lay out the native toolbar.
        DispatchQueue.main.asyncAfter(deadline: .now() + .milliseconds(500)) {
            do {
                try writeScreenshot(project: project, branch: branch)
                NSApp.terminate(nil)
            } catch {
                FileHandle.standardError.write(Data("\(error.localizedDescription)\n".utf8))
                exit(EXIT_FAILURE)
            }
        }
    }

    private static func writeScreenshot(project: String, branch: String?) throws {
        let environment = ProcessInfo.processInfo.environment
        guard let output = environment["WORKTREE_LAUNCHER_SCREENSHOT_FILE"],
              let expected = environment["WORKTREE_LAUNCHER_SCREENSHOT_BRANCH"]
        else { throw BackendError(message: "Missing fixture screenshot output or branch.") }
        guard project == "sample-api", branch == expected else {
            throw BackendError(message: "The launcher did not select sample-api and \(expected).")
        }
        guard let window = NSApp.windows.first(where: { $0.title == "Worktree Launcher" }),
              let chrome = window.contentView?.superview,
              let bitmap = chrome.bitmapImageRepForCachingDisplay(in: chrome.bounds)
        else { throw BackendError(message: "The launcher window is unavailable for capture.") }

        // This build captures only its own window, including the toolbar.
        chrome.cacheDisplay(in: chrome.bounds, to: bitmap)
        guard let png = bitmap.representation(using: .png, properties: [:])
        else { throw BackendError(message: "Could not encode the launcher window.") }
        try png.write(to: URL(fileURLWithPath: output), options: .atomic)
    }
}
