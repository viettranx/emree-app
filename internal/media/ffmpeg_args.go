package media

import "strconv"

// ffmpegArgs asks for the first sound of a local file as samples on the output. Lists of addresses are not among the formats, and nothing but files may be opened.
func ffmpegArgs(from string) []string {
	return []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-protocol_whitelist", "file,pipe",
		"-format_whitelist", "mov,mp4,m4a,mp3,wav,flac,ogg,aac,aiff,matroska,webm", "-i", "file:" + from,
		"-map", "0:a:0", "-ac", "1", "-ar", strconv.Itoa(Rate), "-f", "s16le", "pipe:1"}
}
