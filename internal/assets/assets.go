package assets

import "embed"

//go:embed web
var Files embed.FS

//go:embed native/WebView2Loader.dll
var WebViewLoader []byte

//go:embed native/audio/incoming.wav
var IncomingAudio []byte

//go:embed native/audio/april.wav
var AprilAudio []byte
