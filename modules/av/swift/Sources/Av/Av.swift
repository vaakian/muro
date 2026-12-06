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
        timeToken = player.addPeriodicTimeObserver(forInterval: CMTime(seconds: 0.25, preferredTimescale: 600), queue: .main) { [weak self] _ in
            MainActor.assumeIsolated { self?.changed() }
        }
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

    override func layout() {
        super.layout()
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        playerLayer.frame = bounds
        CATransaction.commit()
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
