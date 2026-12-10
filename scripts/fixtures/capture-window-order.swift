import AppKit
import CoreGraphics
import Foundation

guard let info = CGWindowListCopyWindowInfo(
    [.optionOnScreenOnly, .excludeDesktopElements],
    kCGNullWindowID
) as? [[String: Any]] else {
    exit(1)
}
let windows: [[String: Any]] = info.compactMap { window in
    guard let id = window[kCGWindowNumber as String] as? NSNumber,
          let pid = window[kCGWindowOwnerPID as String] as? NSNumber,
          let bounds = window[kCGWindowBounds as String] as? [String: Any],
          let rect = CGRect(dictionaryRepresentation: bounds as CFDictionary),
          rect.width > 0, rect.height > 0,
          (window[kCGWindowAlpha as String] as? NSNumber)?.doubleValue ?? 1 > 0 else {
        return nil
    }
    return [
        "id": id, "pid": pid,
        "x": rect.minX, "y": rect.minY, "width": rect.width, "height": rect.height
    ]
}
let state: [String: Any] = [
    "frontmost": NSWorkspace.shared.frontmostApplication?.processIdentifier ?? -1,
    "windows": windows
]
FileHandle.standardOutput.write(try JSONSerialization.data(withJSONObject: state))
