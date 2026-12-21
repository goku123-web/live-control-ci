package streaming

/*
#cgo LDFLAGS: -lavcodec -lswscale -lavutil

#include <stdio.h>  // EOF
#include <errno.h>  // EAGAIN

#include <libavcodec/avcodec.h>
#include <libswscale/swscale.h>

// AVERROR() is a function-like macro, which cgo cannot
// call. Expose the two error codes we compare against as
// plain helper functions.
static int ffmpeg_err_eagain() { return AVERROR(EAGAIN); }
static int ffmpeg_err_eof()    { return AVERROR(EOF); }
*/
import "C"

import (
	"fmt"
	"unsafe"
)

type h264Encoder struct {
	codecCtx *C.AVCodecContext
	swsCtx   *C.struct_SwsContext

	srcFrame *C.AVFrame // raw camera pixels
	dstFrame *C.AVFrame // YUV420P for x264

	packet *C.AVPacket

	width  int
	height int
	fps    int

	// Bytes per input row: width*4 for RGBA (color camera),
	// width for GRAY8 (Mono8).
	srcRowBytes int

	pts int

	// emit receives one encoded H.264 access unit.
	emit func([]byte) error
}

// newH264Encoder creates the in-process libx264 encoder. Input
// frames are GRAY8 when grayScale is true, RGBA otherwise.
func newH264Encoder(width, height, fps int, grayScale bool, emit func([]byte) error) (*h264Encoder, error) {

	// Find libx264 (same as "ffmpeg -c:v libx264").
	cName := C.CString("libx264")
	defer C.free(unsafe.Pointer(cName))

	codec := C.avcodec_find_encoder_by_name(cName)

	if codec == nil {
		return nil, fmt.Errorf("libx264 encoder not found in libavcodec")
	}

	codecCtx := C.avcodec_alloc_context3(codec)

	if codecCtx == nil {
		return nil, fmt.Errorf("avcodec_alloc_context3 failed")
	}

	srcPixFmt := C.AV_PIX_FMT_RGBA
	srcRowBytes := width * 4

	if grayScale {
		srcPixFmt = C.AV_PIX_FMT_GRAY8
		srcRowBytes = width
	}

	e := &h264Encoder{
		codecCtx:    codecCtx,
		width:       width,
		height:      height,
		fps:         fps,
		srcRowBytes: srcRowBytes,
		emit:        emit,
	}

	// Encoder parameters (equivalent to the old ffmpeg flags).
	codecCtx.width = C.int(width)
	codecCtx.height = C.int(height)

	codecCtx.pix_fmt = C.AV_PIX_FMT_YUV420P

	codecCtx.time_base = C.AVRational{1, C.int(fps)}
	codecCtx.framerate = C.AVRational{C.int(fps), 1}

	codecCtx.bit_rate = 2000000

	// Keyframe every second.
	codecCtx.gop_size = C.int(fps)

	var opts *C.AVDictionary

	setOpt := func(key, value string) {

		cKey := C.CString(key)
		cValue := C.CString(value)

		defer C.free(unsafe.Pointer(cKey))
		defer C.free(unsafe.Pointer(cValue))

		C.av_dict_set(&opts, cKey, cValue, 0)
	}

	setOpt("preset", "ultrafast")
	setOpt("tune", "zerolatency")

	if ret := C.avcodec_open2(codecCtx, codec, &opts); ret < 0 {

		C.av_dict_free(&opts)
		C.avcodec_free_context(&codecCtx)

		return nil, fmt.Errorf("avcodec_open2 failed: %d", int(ret))
	}

	// Leftover dictionary entries mean an option name was not
	// recognized — the encoder would silently run with defaults.
	if n := int(C.av_dict_count(opts)); n > 0 {

		C.av_dict_free(&opts)
		C.avcodec_free_context(&codecCtx)

		return nil, fmt.Errorf("%d encoder option(s) not recognized", n)
	}

	C.av_dict_free(&opts)

	// swscale: camera pixels → YUV420P.
	e.swsCtx = C.sws_getContext(
		C.int(width), C.int(height), int32(srcPixFmt),
		C.int(width), C.int(height), C.AV_PIX_FMT_YUV420P,
		C.SWS_BILINEAR, nil, nil, nil,
	)

	if e.swsCtx == nil {
		closeH264Encoder(e)
		return nil, fmt.Errorf("sws_getContext failed")
	}

	// Frames + packet.
	e.srcFrame = C.av_frame_alloc()

	if e.srcFrame == nil {
		closeH264Encoder(e)
		return nil, fmt.Errorf("src frame alloc failed")
	}

	e.srcFrame.format = C.int(srcPixFmt)
	e.srcFrame.width = C.int(width)
	e.srcFrame.height = C.int(height)

	e.dstFrame = C.av_frame_alloc()

	if e.dstFrame == nil {
		closeH264Encoder(e)
		return nil, fmt.Errorf("dst frame alloc failed")
	}

	e.dstFrame.format = C.AV_PIX_FMT_YUV420P
	e.dstFrame.width = C.int(width)
	e.dstFrame.height = C.int(height)

	if ret := C.av_frame_get_buffer(e.dstFrame, 0); ret < 0 {
		closeH264Encoder(e)
		return nil, fmt.Errorf("dst frame buffer failed: %d", int(ret))
	}

	e.packet = C.av_packet_alloc()

	if e.packet == nil {
		closeH264Encoder(e)
		return nil, fmt.Errorf("packet alloc failed")
	}

	return e, nil
}

// encodeH264Frame encodes one camera frame:
//
//	camera bytes → swscale → YUV420P → libx264 → emit
//
// frameBytes may contain row padding: stride can exceed the
// packed row size; swscale reads rows via linesize, so padded
// frames are consumed as-is, without copying.
//
// Called from the session grab loop (one goroutine).
func encodeH264Frame(e *h264Encoder, frameBytes []byte, stride int) error {

	if stride < e.srcRowBytes {
		return fmt.Errorf("stride %d smaller than row bytes %d", stride, e.srcRowBytes)
	}

	// The last row needs only rowBytes, not a full padded stride.
	expected := stride*(e.height-1) + e.srcRowBytes

	if len(frameBytes) < expected {
		return fmt.Errorf("short frame: %d bytes, need %d", len(frameBytes), expected)
	}

	// 1. Point FFmpeg's source frame at the camera bytes.
	src := unsafe.Pointer(&frameBytes[0])

	e.srcFrame.data[0] = (*C.uint8_t)(src)
	e.srcFrame.linesize[0] = C.int(stride)

	// 2. Camera pixels → YUV420P.
	C.sws_scale(
		e.swsCtx,
		&e.srcFrame.data[0],
		&e.srcFrame.linesize[0],
		0, C.int(e.height),
		&e.dstFrame.data[0],
		&e.dstFrame.linesize[0],
	)

	// 3. Encode one frame.
	e.dstFrame.pts = C.int64_t(e.pts)
	e.pts++

	if ret := C.avcodec_send_frame(e.codecCtx, e.dstFrame); ret < 0 {
		return fmt.Errorf("avcodec_send_frame: %d", int(ret))
	}

	// 4. Packets → emit.
	for {

		ret := C.avcodec_receive_packet(e.codecCtx, e.packet)

		// EAGAIN = encoder needs more input frames,
		// EOF    = encoder fully drained.
		if ret == C.ffmpeg_err_eagain() || ret == C.ffmpeg_err_eof() {
			return nil
		}

		if ret < 0 {
			return fmt.Errorf("avcodec_receive_packet: %d", int(ret))
		}

		sample := unsafe.Slice(
			(*byte)(unsafe.Pointer(e.packet.data)),
			int(e.packet.size),
		)

		err := e.emit(sample)

		C.av_packet_unref(e.packet)

		if err != nil {
			return fmt.Errorf("emit sample: %w", err)
		}
	}
}

// closeH264Encoder frees everything. No drain is needed before
// this — tune=zerolatency makes libx264 output every packet
// immediately (no buffered lookahead frames).
func closeH264Encoder(e *h264Encoder) {

	if e == nil {
		return
	}

	if e.srcFrame != nil {
		C.av_frame_free(&e.srcFrame)
	}

	if e.dstFrame != nil {
		C.av_frame_free(&e.dstFrame)
	}

	if e.packet != nil {
		C.av_packet_free(&e.packet)
	}

	if e.swsCtx != nil {
		C.sws_freeContext(e.swsCtx)
		e.swsCtx = nil
	}

	if e.codecCtx != nil {
		C.avcodec_free_context(&e.codecCtx)
	}
}
