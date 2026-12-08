import SwiftUI

private enum BranchAction: String {
    case existing
    case new
}

private struct PlanChoice: Hashable {
    let project: RexProject
    let ref: String
    let action: BranchAction
    let name: String
    let revision: Int

    var request: RexRequest {
        RexRequest(operation: "plan", project: project, action: action.rawValue, ref: ref, name: name)
    }
}

struct LauncherPanel: View {
    let backend: RexBackend
    let close: () -> Void
    let openingChanged: (Bool) -> Void

    @Environment(\.launcherAccent) private var accent
    @State private var projects: [RexProject] = []
    @State private var discovering = false
    @State private var discoveryRevision = 0
    @State private var discoveryError: String?
    @State private var selection: RexSelection?
    @State private var touchedProject = false
    @State private var checkoutPath: String?
    @State private var branches: [RexBranch] = []
    @State private var loadingBranches = false
    @State private var ref: String?
    @State private var action: BranchAction?
    @State private var name = ""
    @State private var remotes: [RexRemote] = []
    @State private var fetchRemote: String?
    @State private var programs = [RexProgram(key: "shell", name: "Shell", installed: true)]
    @State private var program = "shell"
    @State private var prompt = ""
    @State private var revision = 0
    @State private var preview: (choice: PlanChoice, destination: RexDestination)?
    @State private var planningError: String?
    @State private var operationError: String?
    @State private var submitting = false
    @State private var opened: RexOpened?

    private var planChoice: PlanChoice? {
        guard let selection, let ref, let action, action == .existing || !name.isEmpty,
              fetchRemote == nil, !loadingBranches, checkoutPath == nil
        else { return nil }
        return PlanChoice(
            project: selection.project, ref: ref, action: action, name: action == .new ? name : "", revision: revision
        )
    }

    private var destination: RexDestination? {
        guard let preview, preview.choice == planChoice else { return nil }
        return preview.destination
    }

    private var busy: Bool {
        submitting || checkoutPath != nil || fetchRemote != nil
    }

    var body: some View {
        VStack(spacing: 16) {
            form
                .disabled(busy || opened != nil)
            footer
        }
        .padding(.horizontal, 24)
        .padding(.top, 18)
        .padding(.bottom, 20)
        .frame(width: 560)
        .controlSize(.large)
        .fixedSize(horizontal: false, vertical: true)
        .toolbar { windowToolbar }
        .toolbarBackgroundVisibility(.hidden, for: .windowToolbar)
        .onExitCommand {
            if !submitting { close() }
        }
        .task(id: discoveryRevision) { await discoverProjects(refresh: discoveryRevision > 0) }
        .task { await loadCurrentCheckout() }
        .task { await loadPrograms() }
        .task(id: checkoutPath) { await readCheckout(checkoutPath) }
        .task(id: selection) { await loadBranches(selection) }
        .task(id: fetchRemote) { await fetch(fetchRemote) }
        .task(id: planChoice) { await plan(planChoice) }
    }

    private var form: some View {
        Grid(alignment: .leading, horizontalSpacing: 16, verticalSpacing: 12) {
            GridRow {
                fieldLabel("Project")
                projectPicker
            }
            GridRow {
                fieldLabel(action == .new ? "Starting point" : "Branch")
                branchPicker
            }
            GridRow {
                fieldLabel("Action")
                Picker("Action", selection: $action) {
                    Text("Open Existing").tag(BranchAction.existing as BranchAction?)
                    Text("Create Branch").tag(BranchAction.new as BranchAction?)
                }
                .labelsHidden()
                .pickerStyle(.segmented)
                .tint(accent)
                .disabled(ref == nil)
                .onChange(of: action) {
                    operationError = nil
                    planningError = nil
                }
            }
            if action == .new {
                GridRow {
                    fieldLabel("New branch")
                    TextField("New branch", text: $name, prompt: Text("feature/my-change"))
                        .labelsHidden()
                        .textFieldStyle(.roundedBorder)
                        .accessibilityLabel("New branch")
                        .onChange(of: name) {
                            operationError = nil
                            planningError = nil
                        }
                }
            }
            GridRow {
                fieldLabel("Open with")
                Picker("Open with", selection: $program) {
                    ForEach(programs, id: \.key) { item in Text(item.name).tag(item.key) }
                }
                .labelsHidden()
                .pickerStyle(.menu)
                .onChange(of: program) { operationError = nil }
            }
            if program != "shell" {
                GridRow(alignment: .top) {
                    fieldLabel("Prompt")
                    TextField("Prompt", text: $prompt, prompt: Text("Optional instructions"), axis: .vertical)
                        .labelsHidden()
                        .textFieldStyle(.roundedBorder)
                        .lineLimit(2...4)
                        .accessibilityLabel("Prompt")
                        .onChange(of: prompt) { operationError = nil }
                }
            }
        }
    }

    private func fieldLabel(_ text: String) -> some View {
        Text(text)
            .font(.subheadline.weight(.medium))
            .foregroundStyle(.secondary)
            .accessibilityHidden(true)
            .gridColumnAlignment(.trailing)
    }

    private var projectPicker: some View {
        let current = selection?.project
        let choices = projects.contains { $0.id == current?.id } ? projects : [current].compactMap { $0 } + projects
        return HStack(spacing: 8) {
            SearchPicker(
                title: "Project", value: current?.label, placeholder: "Choose a project",
                filterPrompt: "Filter projects or enter a checkout path",
                items: choices.map { SearchItem(id: $0.id, title: $0.label, detail: $0.path) },
                loading: discovering, emptyMessage: discoveryError ?? "Enter an absolute checkout path.",
                usePath: { path in
                    touchedProject = true
                    operationError = nil
                    checkoutPath = path
                },
                select: { id in
                    if let project = choices.first(where: { $0.id == id }) {
                        touchedProject = true
                        use(RexSelection(project: project, ref: ""))
                    }
                }
            )
            if backend.context.projectRoot != nil {
                Button("Refresh projects", systemImage: "arrow.clockwise") { discoveryRevision += 1 }
                    .labelStyle(.iconOnly)
                    .help("Refresh project list")
                    .disabled(discovering)
            }
        }
    }

    private var branchPicker: some View {
        let selected = branches.first(where: { $0.ref == ref })
        let title = action == .new ? "Starting point" : "Branch"
        return SearchPicker(
            title: title, value: selected?.label,
            placeholder: loadingBranches ? "Loading branches…" : "Choose a branch",
            filterPrompt: "Filter branches",
            items: branches.map { SearchItem(id: $0.ref, title: $0.label, detail: $0.checkout) },
            loading: loadingBranches, emptyMessage: "No branches match.", usePath: nil,
            select: { next in
                if next != ref {
                    ref = next
                    action = nil
                    operationError = nil
                    planningError = nil
                }
            }
        )
        .disabled(branches.isEmpty)
    }

    private var fetchMenu: some View {
        Menu {
            ForEach(remotes, id: \.name) { remote in
                Button("Fetch from \(remote.name)") { fetchRemote = remote.name }
            }
        } label: {
            Label("Fetch", systemImage: "arrow.clockwise")
        }
        .help("Fetch branches from a Git remote")
        .disabled(busy || opened != nil)
    }

    @ToolbarContentBuilder
    private var windowToolbar: some ToolbarContent {
        if !remotes.isEmpty {
            ToolbarItem(placement: .automatic) { fetchMenu }
        }
        if #available(macOS 26, *) {
            ToolbarItem(placement: .primaryAction) { toolbarAction }
                .sharedBackgroundVisibility(.hidden)
        } else {
            ToolbarItem(placement: .primaryAction) { toolbarAction }
        }
    }

    @ViewBuilder
    private var toolbarAction: some View {
        if opened == nil {
            submitButton
        } else {
            Button("Close", action: close)
        }
    }

    private var footer: some View {
        VStack(alignment: .leading, spacing: 8) {
            Divider()
            HStack(alignment: .firstTextBaseline, spacing: 10) {
                VStack(alignment: .leading, spacing: 5) {
                    if let destination {
                        HStack(alignment: .firstTextBaseline, spacing: 7) {
                            Image(systemName: "folder")
                                .accessibilityHidden(true)
                            Text(destination.path)
                                .monospaced()
                                .textSelection(.enabled)
                                .fixedSize(horizontal: false, vertical: true)
                                .accessibilityLabel("Worktree location")
                                .accessibilityValue(destination.path)
                        }
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    }
                    footerStatus
                }
                Spacer(minLength: 0)
                if opened == nil {
                    Button("Cancel", action: close)
                        .controlSize(.regular)
                        .buttonStyle(.borderless)
                        .keyboardShortcut(.cancelAction)
                        .disabled(submitting)
                }
            }
        }
    }

    @ViewBuilder
    private var footerStatus: some View {
        if submitting {
            progress("Opening worktree…")
        } else if let opened {
            Text("Opened \(opened.name). Select its tab or session in Rex.")
                .font(.callout)
        } else if let fetchRemote {
            progress("Fetching \(fetchRemote)…")
        } else if checkoutPath != nil || loadingBranches {
            progress(checkoutPath != nil ? "Reading checkout…" : "Loading branches…")
        } else if let message = operationError ?? planningError ?? discoveryError {
            Label(message, systemImage: "exclamationmark.circle")
                .font(.callout)
                .foregroundStyle(.primary)
        } else if destination == nil, planChoice != nil {
            progress("Checking destination…")
        } else if destination == nil {
            Text(hint)
                .font(.callout)
                .foregroundStyle(.secondary)
        }
    }

    private var hint: String {
        if selection == nil { return discovering ? "Discovering projects…" : "Choose a project to get started." }
        if ref == nil { return "Choose a branch." }
        if action == nil { return "Choose a branch action." }
        return "Enter a new branch name."
    }

    private func progress(_ label: String) -> some View {
        HStack(spacing: 8) {
            ProgressView().controlSize(.small)
            Text(label).font(.callout).foregroundStyle(.secondary)
        }
    }

    private var submitButton: some View {
        let button = Button(action == .new ? "Create and Open" : "Open Worktree", action: submit)
            .keyboardShortcut(.defaultAction)
            .tint(accent)
            .disabled(destination == nil || busy)
        return Group {
            if #available(macOS 26, *) {
                button.buttonStyle(.glassProminent)
            } else {
                button.buttonStyle(.borderedProminent)
            }
        }
    }

    private func use(_ next: RexSelection) {
        guard selection != next else { return }
        operationError = nil
        planningError = nil
        ref = nil
        action = nil
        branches = []
        remotes = []
        loadingBranches = true
        selection = next
    }

    private func discoverProjects(refresh: Bool) async {
        guard backend.context.projectRoot != nil else { return }
        discovering = true
        discoveryError = nil
        defer { discovering = false }
        do {
            projects = try await backend.call(.init(operation: "discover", refresh: refresh), as: [RexProject].self)
        } catch is CancellationError {
        } catch {
            discoveryError = error.localizedDescription
        }
    }

    private func loadCurrentCheckout() async {
        guard let current = backend.context.current,
              let suggested = try? await backend.selection(path: current),
              !Task.isCancelled, !touchedProject, selection == nil
        else { return }
        use(suggested)
    }

    private func readCheckout(_ path: String?) async {
        guard let path else { return }
        do {
            let chosen = try await backend.selection(path: path, explicit: true)
            try Task.checkCancellation()
            use(chosen)
        } catch is CancellationError {
            return
        } catch {
            operationError = error.localizedDescription
        }
        checkoutPath = nil
    }

    private func loadPrograms() async {
        if let available = try? await backend.call(.init(operation: "programs"), as: [RexProgram].self),
           !Task.isCancelled {
            programs = available.filter(\.installed)
        }
    }

    private func loadBranches(_ source: RexSelection?) async {
        guard let source else { return }
        async let choices = backend.call(.init(operation: "choices", project: source.project), as: [RexBranch].self)
        async let available = backend.call(.init(operation: "remotes", project: source.project), as: [RexRemote].self)
        do {
            let (loaded, remotes) = try await (choices, available)
            try Task.checkCancellation()
            branches = loaded
            self.remotes = remotes
            ref = loaded.contains { $0.ref == source.ref } ? source.ref : nil
        } catch is CancellationError {
            return
        } catch {
            operationError = error.localizedDescription
        }
        loadingBranches = false
        #if WORKTREE_LAUNCHER_SCREENSHOTS
        LauncherScreenshot.capture(project: source.project.label, branch: ref)
        #endif
    }

    private func fetch(_ remote: String?) async {
        guard let remote, let selection else { return }
        operationError = nil
        do {
            let updated = try await backend.call(
                .init(operation: "fetch", project: selection.project, remote: remote), as: [RexBranch].self
            )
            try Task.checkCancellation()
            branches = updated
            if !updated.contains(where: { $0.ref == ref }) {
                ref = nil
                action = nil
            }
        } catch is CancellationError {
            return
        } catch {
            operationError = error.localizedDescription
        }
        revision += 1
        fetchRemote = nil
    }

    private func plan(_ choice: PlanChoice?) async {
        preview = nil
        planningError = nil
        guard let choice else { return }
        do {
            if choice.action == .new { try await Task.sleep(for: .milliseconds(200)) }
            let destination = try await backend.call(choice.request, as: RexDestination.self)
            try Task.checkCancellation()
            preview = (choice, destination)
        } catch is CancellationError {
        } catch {
            if !Task.isCancelled { planningError = error.localizedDescription }
        }
    }

    private func submit() {
        guard let choice = planChoice, let destination, !busy, opened == nil else { return }
        submitting = true
        openingChanged(true)
        operationError = nil
        let request = RexRequest(
            operation: "panel-open", project: choice.project, action: choice.action.rawValue, ref: choice.ref,
            name: choice.name, request: destination,
            launch: .init(key: program, prompt: program == "shell" ? nil : prompt), panel: backend.context
        )
        Task {
            defer {
                submitting = false
                openingChanged(false)
            }
            do {
                let result = try await backend.call(request, as: RexOpened.self)
                opened = result
                if result.focused {
                    openingChanged(false)
                    close()
                }
            } catch {
                operationError = error.localizedDescription
                revision += 1
            }
        }
    }
}

private struct SearchItem: Identifiable {
    let id: String
    let title: String
    let detail: String?
}

private struct SearchPicker: View {
    let title: String
    let value: String?
    let placeholder: String
    let filterPrompt: String
    let items: [SearchItem]
    let loading: Bool
    let emptyMessage: String
    let usePath: ((String) -> Void)?
    let select: (String) -> Void

    @State private var presented = false
    @State private var query = ""
    @State private var highlighted: String?
    @FocusState private var searchFocused: Bool

    private var filtered: [SearchItem] {
        guard !query.isEmpty else { return items }
        return items.filter {
            $0.title.localizedStandardContains(query) || ($0.detail?.localizedStandardContains(query) ?? false)
        }
    }

    var body: some View {
        Button {
            query = ""
            highlighted = nil
            presented = true
        } label: {
            HStack {
                Text(value ?? placeholder).lineLimit(1).truncationMode(.middle)
                Spacer(minLength: 12)
                Image(systemName: "chevron.up.chevron.down").font(.caption.weight(.semibold))
            }
            .frame(maxWidth: .infinity)
        }
        .buttonStyle(.bordered)
        .accessibilityLabel(title)
        .accessibilityValue(value ?? placeholder)
        .popover(isPresented: $presented, arrowEdge: .bottom) { results }
    }

    private var results: some View {
        let matches = filtered
        return VStack(alignment: .leading, spacing: 8) {
            TextField(filterPrompt, text: $query)
                .textFieldStyle(.roundedBorder)
                .focused($searchFocused)
                .onChange(of: query) { highlighted = nil }
                .onKeyPress(keys: [.upArrow, .downArrow]) { key in
                    move(by: key.key == .downArrow ? 1 : -1, through: matches)
                }
                .onSubmit {
                    if let highlighted {
                        choose(highlighted)
                    } else if query.hasPrefix("/"), let usePath {
                        presented = false
                        usePath(query)
                    } else if let first = matches.first {
                        choose(first.id)
                    }
                }
            if matches.isEmpty {
                if loading {
                    ProgressView("Discovering…").controlSize(.small)
                } else if !query.hasPrefix("/") || usePath == nil {
                    Text(emptyMessage).font(.callout).foregroundStyle(.secondary)
                }
            } else {
                ScrollViewReader { scroll in
                    ScrollView {
                        LazyVStack(alignment: .leading, spacing: 2) {
                            ForEach(matches) { item in
                                Button { choose(item.id) } label: {
                                    VStack(alignment: .leading, spacing: 2) {
                                        Text(item.title).lineLimit(1).truncationMode(.middle)
                                        if let detail = item.detail {
                                            Text(detail).font(.caption).foregroundStyle(.secondary)
                                                .lineLimit(1).truncationMode(.middle)
                                        }
                                    }
                                    .padding(6)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                                    .background {
                                        if highlighted == item.id {
                                            RoundedRectangle(cornerRadius: 6).fill(.tint.opacity(0.18))
                                        }
                                    }
                                    .contentShape(Rectangle())
                                }
                                .buttonStyle(.plain)
                                .id(item.id)
                            }
                        }
                    }
                    .frame(height: min(270, CGFloat(matches.count) * 44))
                    .onChange(of: highlighted) { _, id in
                        if let id { scroll.scrollTo(id) }
                    }
                }
            }
            if query.hasPrefix("/"), let usePath {
                Button("Use Checkout Path") {
                    presented = false
                    usePath(query)
                }
            }
        }
        .padding(12)
        .frame(width: 380)
        .defaultFocus($searchFocused, true)
    }

    private func choose(_ id: String) {
        presented = false
        select(id)
    }

    private func move(by step: Int, through matches: [SearchItem]) -> KeyPress.Result {
        guard !matches.isEmpty else { return .ignored }
        let index = matches.firstIndex { $0.id == highlighted } ?? (step > 0 ? -1 : matches.count)
        highlighted = matches[min(max(index + step, 0), matches.count - 1)].id
        return .handled
    }
}
