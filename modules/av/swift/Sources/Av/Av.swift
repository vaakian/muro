import AVFoundation
import AppKit
import CoreImage
import Foundation
import ImageIO
import UniformTypeIdentifiers

// The implementation of package av on macOS.

// MARK: - Tools

func makeTools() throws -> any Tools { MediaTools() }

final class MediaTools: Tools {
    func videoIsHDR(path: String) async throws -> Bool {
        let asset = AVURLAsset(url: URL(fileURLWithPath: path))
        let tracks = try await asset.loadTracks(withMediaCharacteristic: .containsHDRVideo)
        return !tracks.isEmpty
    }

    func photoIsHDR(path: String) -> Bool {
        guard let src = CGImageSourceCreateWithURL(URL(fileURLWithPath: path) as CFURL, nil) else { return false }
        // A gain map: Apple's, or ISO 21496-1's.
        if CGImageSourceCopyAuxiliaryDataInfoAtIndex(src, 0, kCGImageAuxiliaryDataTypeHDRGainMap) != nil {
            return true
        }
        if #available(macOS 15, *) {
            if CGImageSourceCopyAuxiliaryDataInfoAtIndex(src, 0, kCGImageAuxiliaryDataTypeISOGainMap) != nil {
                return true
            }
        }
        // Colors with an HDR transfer, as PQ or HLG AVIF and HEIC.
        let opts = [kCGImageSourceShouldCache: false] as CFDictionary
        if let img = CGImageSourceCreateImageAtIndex(src, 0, opts), let space = img.colorSpace {
            return CGColorSpaceUsesITUR_2100TF(space)
        }
        return false
    }

    func poster(path: String, at: Duration, side: Int) async throws -> Data {
        let asset = AVURLAsset(url: URL(fileURLWithPath: path))
        let gen = AVAssetImageGenerator(asset: asset)
        gen.appliesPreferredTrackTransform = true
        gen.maximumSize = CGSize(width: side, height: side)
        let tolerance = CMTime(seconds: 1, preferredTimescale: 600)
        gen.requestedTimeToleranceBefore = tolerance
        gen.requestedTimeToleranceAfter = tolerance
        if #available(macOS 15, *) {
            gen.dynamicRangePolicy = .forceSDR
        }
        let seconds = Double(at.components.seconds) + Double(at.components.attoseconds) / 1e18
        let (image, _) = try await gen.image(at: CMTime(seconds: seconds, preferredTimescale: 600))
        return try jpeg(image)
    }

    func toneMap(path: String, out: String, side: Int) async throws {
        let asset = AVURLAsset(url: URL(fileURLWithPath: path))
        let preset = side <= 1280 ? AVAssetExportPreset1280x720 : AVAssetExportPreset1920x1080
        guard let session = AVAssetExportSession(asset: asset, presetName: preset) else {
            throw NativeError.unsupported
        }
        // Standard range colors in the composition: AVFoundation tone maps
        // the HDR frames into them.
        let comp = try await AVMutableVideoComposition.videoComposition(withPropertiesOf: asset)
        comp.colorPrimaries = AVVideoColorPrimaries_ITU_R_709_2
        comp.colorTransferFunction = AVVideoTransferFunction_ITU_R_709_2
        comp.colorYCbCrMatrix = AVVideoYCbCrMatrix_ITU_R_709_2
        session.videoComposition = comp
        session.outputURL = URL(fileURLWithPath: out)
        session.outputFileType = .mp4
        session.shouldOptimizeForNetworkUse = false
        try? FileManager.default.removeItem(atPath: out)
        let box = SessionBox(session)
        try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { (cont: CheckedContinuation<Void, Error>) in
                box.session.exportAsynchronously {
                    switch box.session.status {
                    case .completed:
                        cont.resume()
                    case .cancelled:
                        cont.resume(throwing: CancellationError())
                    default:
                        cont.resume(throwing: box.session.error ?? NativeError.unsupported)
                    }
                }
            }
        } onCancel: {
            box.session.cancelExport()
        }
    }
}

/// SessionBox carries an export session across the concurrency boundary;
/// the session is safe to use from any thread.
final class SessionBox: @unchecked Sendable {
    let session: AVAssetExportSession
    init(_ s: AVAssetExportSession) { session = s }
}

/// jpeg encodes an image as a JPEG.
func jpeg(_ image: CGImage) throws -> Data {
    let data = NSMutableData()
    guard let dst = CGImageDestinationCreateWithData(data as CFMutableData, UTType.jpeg.identifier as CFString, 1, nil) else {
        throw NativeError.unsupported
    }
    CGImageDestinationAddImage(dst, image, [kCGImageDestinationLossyCompressionQuality: 0.84] as CFDictionary)
    guard CGImageDestinationFinalize(dst) else { throw NativeError.unsupported }
    return data as Data
}

// MARK: - Player

@MainActor func makePlayer() throws -> any Player { PlayerView() }

/// PlayerView shows a video with an AVPlayerLayer, which plays HDR in
/// extended dynamic range on screens that have it.
final class PlayerView: NSView, Player {
    private let player = AVPlayer()
    private let playerLayer = AVPlayerLayer()
    private var loop = false
    private var ended = false
    // The turn SetTurn gives: degrees clockwise, mirrored, the aspect of
    // the turned box, 0 for none, and the radius of its corners, a
    // fraction of its width.
    private var degrees = 0.0
    private var flip = false
    private var aspect = 0.0
    private var radius = 0.0
    private var observers: [NSKeyValueObservation] = []
    private var itemStatus: NSKeyValueObservation?
    private var endToken: NSObjectProtocol?
    private var listeners: [UUID: @Sendable () -> Void] = [:]
    private var timeToken: Any?

    init() {
        super.init(frame: .zero)
        wantsLayer = true
        layer = CALayer()
        layer?.backgroundColor = NSColor.clear.cgColor
        playerLayer.player = player
        playerLayer.videoGravity = .resizeAspect
        playerLayer.backgroundColor = NSColor.clear.cgColor
        layer?.addSublayer(playerLayer)
        player.preventsDisplaySleepDuringVideoPlayback = true
        observers.append(player.observe(\.timeControlStatus) { [weak self] _, _ in
            Task { @MainActor in self?.changed() }
        })
        observers.append(playerLayer.observe(\.isReadyForDisplay) { [weak self] _, _ in
            Task { @MainActor in self?.changed() }
        })
        timeToken = player.addPeriodicTimeObserver(forInterval: CMTime(seconds: 0.25, preferredTimescale: 600), queue: .main) { [weak self] _ in
            MainActor.assumeIsolated { self?.changed() }
        }
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

    override func layout() {
        super.layout()
        place()
    }

    override func setFrameSize(_ newSize: NSSize) {
        super.setFrameSize(newSize)
        place()
    }

    // The window places the view in a pane of its own: the pane's frame is
    // the box the item covers on screen, its bounds the item's size before
    // it is zoomed and turned, so that the view is scaled, and unevenly
    // while the item turns. The video is placed again as they change.
    private var paneTokens: [NSObjectProtocol] = []

    override func viewDidMoveToSuperview() {
        super.viewDidMoveToSuperview()
        for t in paneTokens { NotificationCenter.default.removeObserver(t) }
        paneTokens.removeAll()
        guard let pane = superview else { return }
        pane.postsFrameChangedNotifications = true
        pane.postsBoundsChangedNotifications = true
        for name in [NSView.frameDidChangeNotification, NSView.boundsDidChangeNotification] {
            paneTokens.append(NotificationCenter.default.addObserver(forName: name, object: pane, queue: .main) { [weak self] _ in
                MainActor.assumeIsolated { self?.place() }
            })
        }
        place()
    }

    /// place lays the video out in the view: fit upright, or turned and
    /// covering the largest box of the aspect that turns within the box the
    /// view covers on screen.
    private func place() {
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        defer { CATransaction.commit() }
        guard aspect > 0, bounds.width > 0, bounds.height > 0 else {
            playerLayer.setAffineTransform(.identity)
            playerLayer.frame = bounds
            playerLayer.cornerRadius = 0
            playerLayer.masksToBounds = false
            return
        }
        // How much the panes above scale the view, across and down.
        let shown = convert(bounds, to: nil).size
        let sx = shown.width > 0 ? shown.width / bounds.width : 1
        let sy = shown.height > 0 ? shown.height / bounds.height : 1
        // A box w×h turned by θ has bounds w|cos θ|+h|sin θ| wide and
        // w|sin θ|+h|cos θ| high: with w = aspect·h, the largest h whose
        // bounds fit the box on screen.
        let t = degrees * .pi / 180
        let c = abs(cos(t)), s = abs(sin(t))
        let fw = bounds.width * sx, fh = bounds.height * sy
        let h = min(fw / (aspect * c + s), fh / (aspect * s + c))
        let w = aspect * h
        playerLayer.setAffineTransform(.identity)
        playerLayer.bounds = CGRect(x: 0, y: 0, width: w, height: h)
        playerLayer.position = CGPoint(x: bounds.midX, y: bounds.midY)
        // Cut to the item's frame: the view covers the item's bounds on
        // screen, and shows wherever the window cuts a hole for a view
        // of the platform, an HDR item's under this one too.
        playerLayer.cornerRadius = min(radius * w, w / 2, h / 2)
        playerLayer.masksToBounds = true
        // Mirrored, turned, then scaled back by what the panes scale, so
        // that on screen it turns undistorted. The view's layer is not
        // flipped: y goes up, so a clockwise turn on screen is a negative
        // angle here, unless the view is flipped.
        var m = CGAffineTransform(scaleX: flip ? -1 : 1, y: 1)
        m = m.concatenating(CGAffineTransform(rotationAngle: isFlipped ? t : -t))
        m = m.concatenating(CGAffineTransform(scaleX: 1 / sx, y: 1 / sy))
        playerLayer.setAffineTransform(m)
    }

    func setTurn(degrees: Double, flip: Bool, aspect: Double, radius: Double) {
        if degrees == self.degrees && flip == self.flip && aspect == self.aspect && radius == self.radius { return }
        self.degrees = degrees
        self.flip = flip
        self.aspect = aspect
        self.radius = radius
        playerLayer.videoGravity = aspect > 0 ? .resizeAspectFill : .resizeAspect
        place()
    }

    // Clicks go to native UI, which lays its controls over the video.
    override func hitTest(_ point: NSPoint) -> NSView? { nil }

    func load(path: String) {
        if path.isEmpty {
            player.pause()
            player.replaceCurrentItem(with: nil)
            changed()
            return
        }
        let item = AVPlayerItem(url: URL(fileURLWithPath: path))
        ended = false
        if let t = endToken { NotificationCenter.default.removeObserver(t) }
        endToken = NotificationCenter.default.addObserver(forName: .AVPlayerItemDidPlayToEndTime, object: item, queue: .main) { [weak self] _ in
            MainActor.assumeIsolated { self?.didEnd() }
        }
        itemStatus = item.observe(\.status) { [weak self] _, _ in
            Task { @MainActor in self?.changed() }
        }
        player.replaceCurrentItem(with: item)
        changed()
    }

    private func didEnd() {
        if loop {
            player.seek(to: .zero)
            player.play()
        } else {
            ended = true
        }
        changed()
    }

    func play() {
        if ended {
            ended = false
            player.seek(to: .zero)
        }
        player.play()
    }

    func pause() { player.pause() }

    func seek(to: Duration) {
        ended = false
        let s = Double(to.components.seconds) + Double(to.components.attoseconds) / 1e18
        player.seek(to: CMTime(seconds: s, preferredTimescale: 600), toleranceBefore: .zero, toleranceAfter: .zero)
        changed()
    }

    func setRate(rate: Double) {
        player.defaultRate = Float(rate)
        if player.timeControlStatus != .paused { player.rate = Float(rate) }
        changed()
    }

    func setVolume(volume: Double) { player.volume = Float(volume) }
    func setMuted(muted: Bool) { player.isMuted = muted }
    func setLoop(loop: Bool) { self.loop = loop }

    func state() -> PlayerState {
        let item = player.currentItem
        var dur = Duration.zero
        if let d = item?.duration, d.isNumeric { dur = .seconds(d.seconds) }
        let pos = player.currentTime()
        return PlayerState(
            ready: item?.status == .readyToPlay,
            shown: item != nil && playerLayer.isReadyForDisplay,
            playing: player.timeControlStatus != .paused,
            ended: ended,
            position: pos.isNumeric ? .seconds(max(0, pos.seconds)) : .zero,
            duration: dur,
            rate: Double(player.defaultRate),
            error: item?.error?.localizedDescription ?? ""
        )
    }

    func onChange(f: @escaping @Sendable () -> Void) -> any Closer {
        let id = UUID()
        listeners[id] = f
        return NativeCloser { [weak self] in
            Task { @MainActor in self?.listeners[id] = nil }
        }
    }

    private func changed() {
        for f in listeners.values { f() }
    }

    func close() throws {
        player.pause()
        player.replaceCurrentItem(with: nil)
        if let t = timeToken { player.removeTimeObserver(t) }
        timeToken = nil
        if let t = endToken { NotificationCenter.default.removeObserver(t) }
        observers.removeAll()
        itemStatus = nil
        listeners.removeAll()
        for t in paneTokens { NotificationCenter.default.removeObserver(t) }
        paneTokens.removeAll()
    }
}

// MARK: - Photo

@MainActor func makePhoto() throws -> any Photo { PhotoView() }

/// PhotoView shows a photo with an NSImageView that asks for high dynamic
/// range: a gain map or HDR colors show brighter than white where the
/// screen can.
final class PhotoView: NSImageView, Photo {
    private var path = ""

    init() {
        super.init(frame: .zero)
        imageScaling = .scaleProportionallyUpOrDown
        imageAlignment = .alignCenter
        imageFrameStyle = .none
        isEditable = false
        animates = false
        if #available(macOS 14, *) {
            preferredImageDynamicRange = .high
        }
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

    override func hitTest(_ point: NSPoint) -> NSView? { nil }

    func load(path: String) {
        if path == self.path { return }
        self.path = path
        image = path.isEmpty ? nil : NSImage(contentsOf: URL(fileURLWithPath: path))
    }
}
