#include "media/audio_file.h"

extern "C" {
#include <libavcodec/avcodec.h>
#include <libavformat/avformat.h>
#include <libavutil/channel_layout.h>
#include <libavutil/opt.h>
#include <libswresample/swresample.h>
}

#include <algorithm>
#include <cctype>
#include <cstdlib>
#include <memory>
#include <stdexcept>

namespace musica::media {
namespace {

[[noreturn]] void fail(const std::string& what, int code = 0) {
    std::string message = what;
    if (code < 0) {
        char text[AV_ERROR_MAX_STRING_SIZE] = {};
        av_strerror(code, text, sizeof text);
        message += std::string(": ") + text;
    }
    throw std::runtime_error(message);
}

int check(int code, const std::string& what) {
    if (code < 0) fail(what, code);
    return code;
}

// FFmpeg prints its own technical messages. Musica reports errors itself.
[[maybe_unused]] const bool quiet = (av_log_set_level(AV_LOG_QUIET), true);

// Frees FFmpeg objects automatically.
template <auto Free> struct FreeByAddress {
    template <class T> void operator()(T* p) const { Free(&p); }
};
using Packet = std::unique_ptr<AVPacket, FreeByAddress<av_packet_free>>;
using Frame = std::unique_ptr<AVFrame, FreeByAddress<av_frame_free>>;
using Codec = std::unique_ptr<AVCodecContext, FreeByAddress<avcodec_free_context>>;
using Input = std::unique_ptr<AVFormatContext, FreeByAddress<avformat_close_input>>;
using Resampler = std::unique_ptr<SwrContext, FreeByAddress<swr_free>>;

struct CloseOutput {
    void operator()(AVFormatContext* p) const {
        if (p->pb) avio_closep(&p->pb);
        avformat_free_context(p);
    }
};
using Output = std::unique_ptr<AVFormatContext, CloseOutput>;

struct Layout : AVChannelLayout {
    explicit Layout(int channels) : AVChannelLayout{} { av_channel_layout_default(this, channels); }
    ~Layout() { av_channel_layout_uninit(this); }
    Layout(const Layout&) = delete;
    Layout& operator=(const Layout&) = delete;
    void copy(const AVChannelLayout& from) { check(av_channel_layout_copy(this, &from), "out of memory"); }
};

// "file:" keeps names with a colon from being read as an internet address.
std::string url(const std::filesystem::path& file) {
    const auto name = file.u8string();
    return "file:" + std::string(name.begin(), name.end());
}

std::string shown(const std::filesystem::path& file) {
    const auto name = file.u8string();
    return std::string(name.begin(), name.end());
}

Resampler makeResampler(const AVChannelLayout& outLayout, AVSampleFormat outFormat, int outRate,
                        const AVChannelLayout& inLayout, AVSampleFormat inFormat, int inRate) {
    SwrContext* raw = nullptr;
    check(swr_alloc_set_opts2(&raw, &outLayout, outFormat, outRate, &inLayout, inFormat, inRate, 0, nullptr),
          "cannot prepare sound conversion");
    Resampler swr(raw);
    check(swr_init(swr.get()), "cannot prepare sound conversion");
    return swr;
}

// Converts one block to float and appends it. Pass nullptr to collect the last samples.
void append(SwrContext* swr, Audio& out, const uint8_t* const* data, int frames) {
    const int room = check(swr_get_out_samples(swr, frames), "cannot convert sound");
    const size_t old = out.samples.size();
    out.samples.resize(old + size_t(room) * out.channels);
    auto* to = reinterpret_cast<uint8_t*>(out.samples.data() + old);
    const int got = check(swr_convert(swr, &to, room, data, frames), "cannot convert sound");
    out.samples.resize(old + size_t(got) * out.channels);
}

std::string lower(std::string s) {
    std::transform(s.begin(), s.end(), s.begin(), [](unsigned char c) { return char(std::tolower(c)); });
    return s;
}

void readTags(const AVDictionary* from, Audio& to) {
    const AVDictionaryEntry* tag = nullptr;
    while ((tag = av_dict_iterate(from, tag))) to.tags[lower(tag->key)] = tag->value;
}

// The encoder's supported rate that is closest to the wanted one, preferring higher.
int chooseRate(const AVCodec* codec, int wanted) {
    const void* list = nullptr;
    int count = 0;
    check(avcodec_get_supported_config(nullptr, codec, AV_CODEC_CONFIG_SAMPLE_RATE, 0, &list, &count),
          "cannot read encoder settings");
    if (!list) return wanted;
    const int* rates = static_cast<const int*>(list);
    int best = 0;
    for (int i = 0; i < count; ++i) {
        if (rates[i] == wanted) return wanted;
        const bool higher = rates[i] > wanted, bestHigher = best > wanted;
        if (!best || (higher && (!bestHigher || rates[i] < best)) || (!higher && !bestHigher && rates[i] > best))
            best = rates[i];
    }
    return best;
}

AVSampleFormat chooseFormat(const AVCodec* codec) {
    const void* list = nullptr;
    int count = 0;
    check(avcodec_get_supported_config(nullptr, codec, AV_CODEC_CONFIG_SAMPLE_FORMAT, 0, &list, &count),
          "cannot read encoder settings");
    if (!list || !count) return AV_SAMPLE_FMT_FLT;
    const auto* formats = static_cast<const AVSampleFormat*>(list);
    // Prefer the most precise: float, then 32-bit (24 used by FLAC), then the first offered.
    for (auto wanted : {AV_SAMPLE_FMT_FLTP, AV_SAMPLE_FMT_FLT, AV_SAMPLE_FMT_S32, AV_SAMPLE_FMT_S32P})
        if (std::find(formats, formats + count, wanted) != formats + count) return wanted;
    return formats[0];
}

} // namespace

Audio readAudio(const std::filesystem::path& file, int rate, double longest) {
    if (rate <= 0) fail("the sample rate must be above zero");
    const std::string name = shown(file);

    // Only plain sound files. Playlists are left out, because they can open other files or addresses.
    AVDictionary* options = nullptr;
    av_dict_set(&options, "format_whitelist", "wav,w64,aiff,caf,au,mp3,flac,ogg,aac,mov,matroska,wv,ape,asf", 0);
    av_dict_set(&options, "protocol_whitelist", "file", 0);
    AVFormatContext* rawInput = nullptr;
    const int opened = avformat_open_input(&rawInput, url(file).c_str(), nullptr, &options);
    av_dict_free(&options);
    check(opened, "cannot open " + name);
    Input input(rawInput);
    check(avformat_find_stream_info(input.get(), nullptr), "cannot read " + name);

    const AVCodec* decoder = nullptr;
    const int index = av_find_best_stream(input.get(), AVMEDIA_TYPE_AUDIO, -1, -1, &decoder, 0);
    if (index < 0 || !decoder) fail("no sound that Musica can read in " + name);
    AVStream* stream = input->streams[index];

    Codec codec(avcodec_alloc_context3(decoder));
    if (!codec) fail("out of memory");
    check(avcodec_parameters_to_context(codec.get(), stream->codecpar), "cannot read " + name);
    codec->pkt_timebase = stream->time_base;
    check(avcodec_open2(codec.get(), decoder, nullptr), "cannot read " + name);

    Audio out;
    out.rate = rate;
    out.channels = std::clamp(codec->ch_layout.nb_channels, 1, 2);
    readTags(input->metadata, out);
    readTags(stream->metadata, out);

    const Layout layout(out.channels);
    // The format of the sound in a file can change halfway, so remember what swr was made for.
    Resampler swr;
    Layout from(out.channels);
    int fromFormat = AV_SAMPLE_FMT_NONE, fromRate = 0;
    Packet packet(av_packet_alloc());
    Frame frame(av_frame_alloc());
    if (!packet || !frame) fail("out of memory");

    auto drain = [&] {
        for (;;) {
            const int code = avcodec_receive_frame(codec.get(), frame.get());
            if (code == AVERROR(EAGAIN) || code == AVERROR_EOF) return;
            check(code, "damaged sound in " + name);
            if (!swr || frame->format != fromFormat || frame->sample_rate != fromRate ||
                av_channel_layout_compare(&frame->ch_layout, &from) != 0) {
                if (swr) append(swr.get(), out, nullptr, 0);
                swr = makeResampler(layout, AV_SAMPLE_FMT_FLT, rate, frame->ch_layout, AVSampleFormat(frame->format),
                                    frame->sample_rate);
                from.copy(frame->ch_layout);
                fromFormat = frame->format;
                fromRate = frame->sample_rate;
            }
            append(swr.get(), out, frame->extended_data, frame->nb_samples);
            if (double(out.frames()) > longest * rate) fail("there is too much sound in " + name);
            av_frame_unref(frame.get());
        }
    };
    int code = 0;
    while ((code = av_read_frame(input.get(), packet.get())) >= 0) {
        if (packet->stream_index == index) {
            check(avcodec_send_packet(codec.get(), packet.get()), "damaged sound in " + name);
            drain();
        }
        av_packet_unref(packet.get());
    }
    if (code != AVERROR_EOF) fail("cannot read " + name, code);
    check(avcodec_send_packet(codec.get(), nullptr), "damaged sound in " + name);
    drain();
    if (swr) append(swr.get(), out, nullptr, 0);
    return out;
}

Audio resample(const Audio& audio, int rate) {
    if (rate <= 0 || audio.rate <= 0 || audio.channels <= 0) fail("the sound settings are not valid");
    if (rate == audio.rate) return audio;
    Audio out;
    out.rate = rate;
    out.channels = audio.channels;
    out.tags = audio.tags;
    const Layout layout(audio.channels);
    auto swr = makeResampler(layout, AV_SAMPLE_FMT_FLT, rate, layout, AV_SAMPLE_FMT_FLT, audio.rate);
    constexpr size_t kBlock = 1 << 16;
    for (size_t at = 0; at < audio.frames(); at += kBlock) {
        const auto* from = reinterpret_cast<const uint8_t*>(audio.samples.data() + at * audio.channels);
        append(swr.get(), out, &from, int(std::min(kBlock, audio.frames() - at)));
    }
    append(swr.get(), out, nullptr, 0);
    return out;
}

void writeAudio(const std::filesystem::path& file, const Audio& given, int bitrate) {
    if (given.channels < 1 || given.channels > 2) fail("only mono and stereo sound can be written");
    const std::string name = shown(file);

    AVFormatContext* rawOutput = nullptr;
    avformat_alloc_output_context2(&rawOutput, nullptr, nullptr, url(file).c_str());
    if (!rawOutput) fail("unknown sound format: " + name);
    Output output(rawOutput);
    const AVCodec* encoder = avcodec_find_encoder(output->oformat->audio_codec);
    if (!encoder) fail("cannot write sound as " + name);

    const Audio audio = resample(given, chooseRate(encoder, given.rate));

    Codec codec(avcodec_alloc_context3(encoder));
    if (!codec) fail("out of memory");
    codec->sample_rate = audio.rate;
    codec->sample_fmt = chooseFormat(encoder);
    if (codec->sample_fmt == AV_SAMPLE_FMT_S32) codec->bits_per_raw_sample = 24;
    codec->bit_rate = bitrate;
    codec->time_base = {1, audio.rate};
    av_channel_layout_default(&codec->ch_layout, audio.channels);
    if (output->oformat->flags & AVFMT_GLOBALHEADER) codec->flags |= AV_CODEC_FLAG_GLOBAL_HEADER;
    check(avcodec_open2(codec.get(), encoder, nullptr), "cannot write " + name);

    AVStream* stream = avformat_new_stream(output.get(), nullptr);
    if (!stream) fail("out of memory");
    stream->time_base = codec->time_base;
    check(avcodec_parameters_from_context(stream->codecpar, codec.get()), "cannot write " + name);
    // Ogg files keep tags on the track; the others keep them on the file.
    for (const auto& [key, value] : audio.tags) {
        av_dict_set(&output->metadata, key.c_str(), value.c_str(), 0);
        if (std::string(output->oformat->name) == "ogg" || std::string(output->oformat->name) == "opus")
            av_dict_set(&stream->metadata, key.c_str(), value.c_str(), 0);
    }
    check(avio_open(&output->pb, url(file).c_str(), AVIO_FLAG_WRITE), "cannot write " + name);
    check(avformat_write_header(output.get(), nullptr), "cannot write " + name);

    const Layout layout(audio.channels);
    auto swr = makeResampler(codec->ch_layout, codec->sample_fmt, audio.rate, layout, AV_SAMPLE_FMT_FLT, audio.rate);
    Packet packet(av_packet_alloc());
    if (!packet) fail("out of memory");
    auto drain = [&] {
        for (;;) {
            const int code = avcodec_receive_packet(codec.get(), packet.get());
            if (code == AVERROR(EAGAIN) || code == AVERROR_EOF) return;
            check(code, "cannot write " + name);
            av_packet_rescale_ts(packet.get(), codec->time_base, stream->time_base);
            packet->stream_index = stream->index;
            check(av_interleaved_write_frame(output.get(), packet.get()), "cannot write " + name);
        }
    };
    const size_t block = codec->frame_size > 0 ? size_t(codec->frame_size) : 4096;
    for (size_t at = 0; at < audio.frames(); at += block) {
        const int count = int(std::min(block, audio.frames() - at));
        Frame frame(av_frame_alloc());
        if (!frame) fail("out of memory");
        frame->nb_samples = count;
        frame->format = codec->sample_fmt;
        frame->sample_rate = audio.rate;
        frame->pts = int64_t(at);
        check(av_channel_layout_copy(&frame->ch_layout, &codec->ch_layout), "out of memory");
        check(av_frame_get_buffer(frame.get(), 0), "out of memory");
        const auto* from = reinterpret_cast<const uint8_t*>(audio.samples.data() + at * audio.channels);
        check(swr_convert(swr.get(), frame->extended_data, count, &from, count), "cannot convert sound");
        check(avcodec_send_frame(codec.get(), frame.get()), "cannot write " + name);
        drain();
    }
    check(avcodec_send_frame(codec.get(), nullptr), "cannot write " + name);
    drain();
    check(av_write_trailer(output.get()), "cannot write " + name);
}

std::string ffmpegLicense() {
    for (const char* text : {avformat_license(), avcodec_license(), swresample_license()})
        if (std::string(text).rfind("LGPL", 0) != 0) return text;
    return avutil_license();
}

} // namespace musica::media
