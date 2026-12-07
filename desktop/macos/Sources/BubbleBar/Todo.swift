// TODO mode of the menu's list: the open `- [ ]` checkboxes of the threads
// "Currently doing" picks (`todo_list`), under their thread and heading. A
// circle ticks one (`checkbox_toggle`, which warms the thread: a ticked step
// is evidence); it stays in the list, crossed, at the bottom of its thread,
// and a click on it again unticks it. A lean token reads them only.

import Foundation

struct TodoItem {
    let index: Int
    let text: String
    var done: Bool
    let level: Int
    let heading: String

    init?(_ d: [String: Any]) {
        guard let index = d["index"] as? Int, let text = d["text"] as? String else { return nil }
        self.index = index
        self.text = text
        done = d["done"] as? Bool ?? false
        level = d["level"] as? Int ?? 0
        heading = d["heading"] as? String ?? ""
    }
}

struct TodoThread {
    let id: String
    let seq: Int
    let name: String
    let slug: String
    let workspaceName: String
    /// The document's hash: what a tick sends as `base`.
    var hash: String
    var items: [TodoItem]

    init?(_ d: [String: Any]) {
        guard let id = d["id"] as? String, let hash = d["hash"] as? String else { return nil }
        self.id = id
        self.hash = hash
        seq = d["seq"] as? Int ?? 0
        name = d["name"] as? String ?? ""
        slug = d["workspace_slug"] as? String ?? ""
        workspaceName = d["workspace_name"] as? String ?? ""
        items = (d["items"] as? [[String: Any]] ?? []).compactMap(TodoItem.init)
    }

    /// What remembers a tick made here: the thread and the item's text.
    func key(_ item: TodoItem) -> String { "\(id):\(item.text)" }
}

extension BubbleClient {
    /// The checkboxes of these threads, in their order; nil when the call
    /// fails, as on a server older than the tool.
    func todos(_ threads: [String], _ completion: @escaping ([TodoThread]?) -> Void) {
        guard !threads.isEmpty else { completion([]); return }
        call("todo_list", ["threads": Array(threads.prefix(100))]) { r in
            guard case .success(let any) = r, let d = any as? [String: Any], let list = d["threads"] as? [[String: Any]]
            else { completion(nil); return }
            let byID = Dictionary(list.compactMap(TodoThread.init).map { ($0.id, $0) }, uniquingKeysWith: { a, _ in a })
            completion(threads.compactMap { byID[$0] })
        }
    }

    /// Ticks or unticks one; the document's new hash.
    func tick(thread: String, base: String, index: Int, text: String, done: Bool,
              _ completion: @escaping (Result<String, Error>) -> Void) {
        callText("checkbox_toggle", ["thread": thread, "base": base, "index": index, "text": text, "done": done]) { r in
            completion(r.map { text in
                // "threads/8-v2-0-1.md · hash 19e86b…"
                guard let range = text.range(of: #"hash ([0-9a-f]+)"#, options: .regularExpression) else { return "" }
                return String(text[range].dropFirst("hash ".count))
            })
        }
    }

    /// Whether this token may tick: a lean one does not list the tool. Asked
    /// with no arguments, so nothing is written either way.
    func ticks(_ completion: @escaping (Bool) -> Void) {
        callText("checkbox_toggle", [:]) { r in
            if case .failure(let e) = r, e.localizedDescription.lowercased().contains("unknown tool") {
                completion(false)
            } else {
                completion(true)
            }
        }
    }
}

extension Instance {
    private var tickedKey: String { "ticked:\(config.endpoint.absoluteString)" }

    /// The ticks made here in the last 12 hours, by key: those stay in the
    /// list, crossed.
    var ticked: [String: Double] {
        let now = Date().timeIntervalSince1970
        return (UserDefaults.standard.dictionary(forKey: tickedKey) as? [String: Double] ?? [:])
            .filter { now - $0.value < 12 * 3600 }
    }

    func remember(tick key: String, _ on: Bool) {
        var t = ticked
        t[key] = on ? Date().timeIntervalSince1970 : nil
        UserDefaults.standard.set(t, forKey: tickedKey)
    }

    func forgetTicks() { UserDefaults.standard.removeObject(forKey: tickedKey) }

    /// The open checkboxes of the threads read.
    var openTodos: Int { todos.reduce(0) { $0 + $1.items.filter { !$0.done }.count } }
}
