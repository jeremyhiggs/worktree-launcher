import AppKit
import SwiftUI

@main
enum WorktreeLauncherApp {
    @MainActor
    static func main() {
        if CommandLine.arguments.dropFirst().elementsEqual(["--check"]) { return }
        do {
            let context = try RexContext.read(arguments: CommandLine.arguments)
            let directory = URL(fileURLWithPath: CommandLine.arguments[0]).deletingLastPathComponent()
            let helper = context.helper.map { URL(fileURLWithPath: $0) } ?? directory.appendingPathComponent("worktree-launcher")
            guard FileManager.default.isExecutableFile(atPath: helper.path) else {
                throw BackendError(message: "The Worktree Launcher helper is missing. Reinstall the Rex launcher.")
            }
            let application = NSApplication.shared
            let delegate = LauncherDelegate(backend: RexBackend(context: context, helper: helper))
            application.setActivationPolicy(.regular)
            application.delegate = delegate
            withExtendedLifetime(delegate) { application.run() }
        } catch {
            FileHandle.standardError.write(Data((error.localizedDescription + "\n").utf8))
            exit(EXIT_FAILURE)
        }
    }
}

@MainActor
private final class LauncherDelegate: NSObject, NSApplicationDelegate, NSWindowDelegate {
    private let backend: RexBackend
    private var window: NSWindow?
    private var opening = false

    init(backend: RexBackend) {
        self.backend = backend
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        installMenu()
        // A Rex action always starts a new panel for its own terminal context.
        let appearance = RexAppearance(palette: backend.context.palette)
        let content = LauncherPanel(
            backend: backend,
            close: { [weak self] in self?.window?.close() },
            openingChanged: { [weak self] in self?.opening = $0 }
        )
        .modifier(LauncherAppearance(appearance: appearance))
        let hosting = NSHostingController(rootView: content)
        hosting.sceneBridgingOptions = [.toolbars]
        let window = NSWindow(contentViewController: hosting)
        window.title = "Worktree Launcher"
        window.styleMask = [.titled, .closable, .miniaturizable, .fullSizeContentView]
        window.toolbarStyle = .unified
        window.titlebarAppearsTransparent = true
        window.titlebarSeparatorStyle = .none
        window.backgroundColor = .clear
        window.isOpaque = false
        window.isRestorable = false
        window.isReleasedWhenClosed = false
        window.delegate = self
        if let scheme = appearance.scheme {
            window.appearance = NSAppearance(named: scheme == .dark ? .darkAqua : .aqua)
        }
        window.setContentSize(hosting.view.fittingSize)
        window.center()
        self.window = window
        window.makeKeyAndOrderFront(nil)
    }

    func windowShouldClose(_ sender: NSWindow) -> Bool {
        !opening
    }

    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        opening ? .terminateCancel : .terminateNow
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
        true
    }

    private func installMenu() {
        let main = NSMenu()
        let application = NSMenu(title: "Worktree Launcher")
        application.addItem(
            withTitle: "Quit Worktree Launcher", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q"
        )
        let edit = NSMenu(title: "Edit")
        edit.addItem(withTitle: "Undo", action: Selector("undo:"), keyEquivalent: "z")
        let redo = edit.addItem(withTitle: "Redo", action: Selector("redo:"), keyEquivalent: "Z")
        redo.keyEquivalentModifierMask = [.command, .shift]
        edit.addItem(.separator())
        edit.addItem(withTitle: "Cut", action: #selector(NSText.cut(_:)), keyEquivalent: "x")
        edit.addItem(withTitle: "Copy", action: #selector(NSText.copy(_:)), keyEquivalent: "c")
        edit.addItem(withTitle: "Paste", action: #selector(NSText.paste(_:)), keyEquivalent: "v")
        edit.addItem(withTitle: "Select All", action: #selector(NSResponder.selectAll(_:)), keyEquivalent: "a")
        let window = NSMenu(title: "Window")
        window.addItem(withTitle: "Close", action: #selector(NSWindow.performClose(_:)), keyEquivalent: "w")
        window.addItem(withTitle: "Minimize", action: #selector(NSWindow.performMiniaturize(_:)), keyEquivalent: "m")
        for menu in [application, edit, window] {
            main.addItem(withTitle: menu.title, action: nil, keyEquivalent: "").submenu = menu
        }
        NSApp.mainMenu = main
        NSApp.windowsMenu = window
    }
}

private struct LauncherAppearance: ViewModifier {
    @Environment(\.colorScheme) private var scheme
    @Environment(\.accessibilityReduceTransparency) private var reduceTransparency
    let appearance: RexAppearance

    func body(content: Content) -> some View {
        let colors = scheme == .dark ? appearance.dark : appearance.light
        let tintOpacity = scheme == .dark ? 0.60 : 0.34
        content
            .environment(\.launcherAccent, colors?.accent ?? appearance.fallbackAccent)
            .background {
                ZStack {
                    if !reduceTransparency {
                        LauncherBackdrop()
                    }
                    if let background = colors?.background {
                        background.opacity(reduceTransparency ? 1 : tintOpacity)
                    } else if reduceTransparency {
                        Color(nsColor: .windowBackgroundColor)
                    }
                }
                .ignoresSafeArea()
            }
    }
}

private struct LauncherBackdrop: NSViewRepresentable {
    func makeNSView(context: Context) -> NSVisualEffectView {
        let backdrop = NSVisualEffectView()
        backdrop.material = .hudWindow
        backdrop.blendingMode = .behindWindow
        backdrop.state = .followsWindowActiveState
        return backdrop
    }

    func updateNSView(_ backdrop: NSVisualEffectView, context: Context) {}
}

extension EnvironmentValues {
    @Entry var launcherAccent: Color? = nil
}

private struct RexAppearance {
    struct Colors {
        let background: Color?
        let accent: Color?
    }

    private struct Theme: Decodable {
        struct Source: Decodable {
            let background: String
            let cursor: String
        }
        let id: String
        let source: Source
    }

    let scheme: ColorScheme?
    let dark: Colors?
    let light: Colors?
    let fallbackAccent: Color?

    init(palette: [String: String]?) {
        let identifier = "com.superlogical.rex"
        let preferences = UserDefaults.standard.persistentDomain(forName: identifier)
        switch preferences?["Workspace.appearance"] as? String {
        case "dark": scheme = .dark
        case "light": scheme = .light
        default: scheme = nil
        }
        let bundle = NSRunningApplication.runningApplications(withBundleIdentifier: identifier).first?.bundleURL
            ?? NSWorkspace.shared.urlForApplication(withBundleIdentifier: identifier)
        let resource = bundle?.appendingPathComponent(
            "Contents/Resources/SuperUI_SuperDesignTokens.bundle/Contents/Resources/themes.json"
        )
        let themes = resource.flatMap { try? Data(contentsOf: $0) }
            .flatMap { try? JSONDecoder().decode([Theme].self, from: $0) } ?? []
        func colors(for key: String) -> Colors? {
            guard let id = preferences?[key] as? String, let source = themes.first(where: { $0.id == id })?.source
            else { return nil }
            return Colors(background: Self.color(source.background), accent: Self.color(source.cursor))
        }
        dark = colors(for: "Workspace.darkThemeID")
        light = colors(for: "Workspace.lightThemeID")
        fallbackAccent = Self.color(palette?["accent"])
    }

    private static func color(_ hex: String?) -> Color? {
        guard let hex else { return nil }
        let digits = hex.hasPrefix("#") ? String(hex.dropFirst()) : hex
        guard digits.count == 6, let value = UInt32(digits, radix: 16) else { return nil }
        return Color(
            red: Double((value >> 16) & 255) / 255,
            green: Double((value >> 8) & 255) / 255,
            blue: Double(value & 255) / 255
        )
    }
}
