package transcoder

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Rendition describes one quality level of the output stream.
type Rendition struct {
	Name         string // e.g. "360p", "720p", "1080p"
	Width        int    // target width in pixels
	Height       int    // target height in pixels
	VideoBitrate string // e.g. "800k" — passed directly to ffmpeg -b:v
	AudioBitrate string // e.g. "96k"  — passed directly to ffmpeg -b:a
}

// DefaultRenditions is the bitrate ladder defined in the spec.
// Each worker processes all three sequentially per video.
var DefaultRenditions = []Rendition{
	{Name: "360p", Width: 640, Height: 360, VideoBitrate: "800k", AudioBitrate: "96k"},
	{Name: "720p", Width: 1280, Height: 720, VideoBitrate: "2800k", AudioBitrate: "128k"},
	{Name: "1080p", Width: 1920, Height: 1080, VideoBitrate: "5000k", AudioBitrate: "192k"},
}

// Transcode takes a raw video file and generates all HLS renditions plus a master playlist.
//
//   inputPath  — absolute path to the raw uploaded file (e.g. /storage/raw/xxx.mp4)
//   outputDir  — absolute path to the video output folder (e.g. /storage/xxx)
//
// It creates subdirectories inside outputDir:
//
//   {outputDir}/360p/   — index.m3u8 + seg000.ts, seg001.ts ...
//   {outputDir}/720p/   — same
//   {outputDir}/1080p/  — same
//   {outputDir}/master.m3u8
func Transcode(ctx context.Context, inputPath, outputDir string) error {
	// Step 1: Create subdirectories for each rendition.
	// FFmpeg won't create intermediate dirs for segment files, so we do it first.
	for _, r := range DefaultRenditions {
		dir := filepath.Join(outputDir, r.Name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create dir %s: %w", dir, err)
		}
	}

	// Step 2: Transcode each rendition one at a time.
	// We do this sequentially because FFmpeg is CPU-bound and running three
	// in parallel would exhaust the machine.
	for _, r := range DefaultRenditions {
		if err := transcodeRendition(ctx, inputPath, outputDir, r); err != nil {
			return fmt.Errorf("transcode %s: %w", r.Name, err)
		}
	}

	// Step 3: After all renditions exist, write the master playlist
	// that tells the player which quality levels are available.
	if err := writeMasterPlaylist(outputDir, DefaultRenditions); err != nil {
		return fmt.Errorf("write master playlist: %w", err)
	}

	return nil
}

// transcodeRendition runs FFmpeg for a single quality level.
func transcodeRendition(ctx context.Context, inputPath, outputDir string, r Rendition) error {
	outputPath := filepath.Join(outputDir, r.Name, "index.m3u8")
	segmentPattern := filepath.Join(outputDir, r.Name, "seg%03d.ts")

	// Build the FFmpeg command.
	// Flags explained:
	//   -y               Overwrite output files without asking
	//   -i <file>        Input file path
	//   -vf scale=...    Video filter: resize, maintaining aspect ratio
	//   -c:v libx264     Video codec: H.264
	//   -b:v 800k        Video bitrate
	//   -c:a aac         Audio codec: AAC
	//   -b:a 96k         Audio bitrate
	//   -f hls           Output format: HTTP Live Streaming
	//   -hls_time 6      Each segment is ~6 seconds
	//   -hls_playlist_type vod  Static playlist (not live/sliding window)
	//   -hls_segment_filename   Pattern for naming .ts files
	cmd := exec.CommandContext(ctx, "ffmpeg",
		"-y",
		"-i", inputPath,
		"-vf", fmt.Sprintf("scale=w=%d:h=%d:force_original_aspect_ratio=decrease", r.Width, r.Height),
		"-c:v", "libx264",
		"-b:v", r.VideoBitrate,
		"-c:a", "aac",
		"-b:a", r.AudioBitrate,
		"-f", "hls",
		"-hls_time", "6",
		"-hls_playlist_type", "vod",
		"-hls_segment_filename", segmentPattern,
		outputPath,
	)

	// FFmpeg writes progress / errors to stderr.
	// In production you'd want to capture this to logs; here we pipe to os.Stderr
	// so you can see it in the terminal.
	cmd.Stderr = os.Stderr
	cmd.Stdout = os.Stdout

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg failed: %w", err)
	}

	return nil
}

// writeMasterPlaylist creates the top-level master.m3u8 that references each rendition.
//
// Example output:
//
//   #EXTM3U
//   #EXT-X-VERSION:3
//   #EXT-X-STREAM-INF:BANDWIDTH=800000,RESOLUTION=640x360
//   360p/index.m3u8
//   ...
func writeMasterPlaylist(outputDir string, renditions []Rendition) error {
	path := filepath.Join(outputDir, "master.m3u8")
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	fmt.Fprintln(f, "#EXTM3U")
	fmt.Fprintln(f, "#EXT-X-VERSION:3")

	for _, r := range renditions {
		bandwidth := parseBitrate(r.VideoBitrate)
		fmt.Fprintf(f, "#EXT-X-STREAM-INF:BANDWIDTH=%d,RESOLUTION=%dx%d\n",
			bandwidth, r.Width, r.Height)
		fmt.Fprintf(f, "%s/index.m3u8\n", r.Name)
	}

	return nil
}

// parseBitrate converts "800k" → 800000.
// This is used to fill the BANDWIDTH= field in the master playlist.
func parseBitrate(s string) int {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimSuffix(s, "k")
	v, _ := strconv.Atoi(s)
	return v * 1000
}
