// Reading and writing audio files in many formats, using FFmpeg.
// Speakers and plain WAV output during playback use miniaudio instead.
#pragma once

#include <filesystem>
#include <map>
#include <string>
#include <vector>

namespace musica::media {

struct Audio {
    int rate = 48000; // samples per second
    int channels = 2;
    std::vector<float> samples;              // interleaved: left, right, left, right
    std::map<std::string, std::string> tags; // title, artist, copyright, ...

    size_t frames() const { return channels ? samples.size() / channels : 0; }
};

// Reads the first sound track of any audio or video file. Tag names are lower case.
// Throws std::runtime_error with a readable message, also if there is more than `longest`
// seconds of sound: a small file can hold more than the computer has room for.
Audio readAudio(const std::filesystem::path& file, int rate, double longest = 12.0 * 60 * 60);

// Writes a file. The name's ending chooses the format: .mp3 .m4a .opus .ogg .flac .wav
// bitrate is ignored by formats that keep every detail, such as .flac.
void writeAudio(const std::filesystem::path& file, const Audio& audio, int bitrate = 192000);

// Changes the sample rate.
Audio resample(const Audio& audio, int rate);

// The licence of the FFmpeg libraries in use. Must never start with "GPL".
std::string ffmpegLicense();

} // namespace musica::media
