import AVFoundation
import CoreGraphics
import CoreVideo
import Foundation

// 用确定的两段色彩检验视频纹理是否真正刷新。
let output = URL(fileURLWithPath: CommandLine.arguments[1])
let width = 640
let height = 480
let fps: Int32 = 12
let frameCount = 96
let switchFrame = 48
let writer = try AVAssetWriter(outputURL: output, fileType: .mp4)
let settings: [String: Any] = [
    AVVideoCodecKey: AVVideoCodecType.h264,
    AVVideoWidthKey: width,
    AVVideoHeightKey: height
]
let input = AVAssetWriterInput(mediaType: .video, outputSettings: settings)
let attributes: [String: Any] = [
    kCVPixelBufferPixelFormatTypeKey as String: kCVPixelFormatType_32ARGB,
    kCVPixelBufferWidthKey as String: width,
    kCVPixelBufferHeightKey as String: height
]
let adaptor = AVAssetWriterInputPixelBufferAdaptor(
    assetWriterInput: input, sourcePixelBufferAttributes: attributes)
writer.add(input)
writer.startWriting()
writer.startSession(atSourceTime: .zero)

func makeFrame(_ index: Int) -> CVPixelBuffer {
    var buffer: CVPixelBuffer?
    CVPixelBufferCreate(nil, width, height, kCVPixelFormatType_32ARGB, nil, &buffer)
    let pixel = buffer!
    CVPixelBufferLockBaseAddress(pixel, [])
    let context = CGContext(
        data: CVPixelBufferGetBaseAddress(pixel), width: width, height: height,
        bitsPerComponent: 8, bytesPerRow: CVPixelBufferGetBytesPerRow(pixel),
        space: CGColorSpaceCreateDeviceRGB(),
        bitmapInfo: CGImageAlphaInfo.noneSkipFirst.rawValue)!
    let magenta = CGColor(red: 0.9, green: 0.08, blue: 0.9, alpha: 1)
    let cyan = CGColor(red: 0.08, green: 0.85, blue: 0.85, alpha: 1)
    context.setFillColor(index < switchFrame ? magenta : cyan)
    context.fill(CGRect(x: 0, y: 0, width: width, height: height))
    CVPixelBufferUnlockBaseAddress(pixel, [])
    return pixel
}

for index in 0..<frameCount {
    while !input.isReadyForMoreMediaData { Thread.sleep(forTimeInterval: 0.01) }
    let time = CMTime(value: Int64(index), timescale: fps)
    guard adaptor.append(makeFrame(index), withPresentationTime: time) else {
        fatalError(writer.error?.localizedDescription ?? "编码失败")
    }
}
input.markAsFinished()
let finished = DispatchSemaphore(value: 0)
writer.finishWriting { finished.signal() }
finished.wait()
guard writer.status == .completed else {
    fatalError(writer.error?.localizedDescription ?? "写入失败")
}
print(output.path)
