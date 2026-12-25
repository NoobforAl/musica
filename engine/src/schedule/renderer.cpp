#include "schedule/renderer.h"

#include "plugins/plugin.h"

#include <algorithm>
#include <cmath>
#include <map>
#include <numbers>
#include <stdexcept>

#include "media/audio_file.h"

namespace musica::schedule {

namespace {

static_assert(effects::Limiter::kLate == kBlock);

constexpr float kSilent = 0.0001F; // -80 dB
constexpr std::ptrdiff_t kSamples = std::ptrdiff_t(kBlock) * 2;
constexpr double kLongestTail = 10;     // seconds that the last notes may ring
constexpr size_t kMostPrograms = 32;    // plugins at the same time
constexpr double kMostMemory = 600;     // seconds that all delays remember, at 48 kHz
constexpr double kLongestRing = 60;     // the same with echoes
constexpr double kClipSeconds = 1200;   // of all different sound files in one piece
constexpr double kSoftEnd = 0.005;      // seconds; a clip that is cut off would click
constexpr double kMiddle = 0.707106781; // half the power on each side

// Sound files of the plan, each read once.
class Files {
public:
    explicit Files(int rate) : rate_(rate) {}

    // Tracks with the same file share its sound, so the limit counts all the memory in use.
    std::shared_ptr<const std::vector<float>> stereo(const std::string& name) {
        auto& known = files_[name];
        if (known) return known;
        const std::filesystem::path file(std::u8string(name.begin(), name.end()));
        auto audio = media::readAudio(file, rate_, left_);
        if (audio.samples.empty()) throw std::runtime_error("there is no sound in " + name);
        left_ -= double(audio.frames()) / rate_;
        if (audio.channels == 2) return known = std::make_shared<const std::vector<float>>(std::move(audio.samples));
        std::vector<float> samples;
        samples.reserve(audio.samples.size() * 2);
        for (const float s : audio.samples) samples.insert(samples.end(), 2, s);
        return known = std::make_shared<const std::vector<float>>(std::move(samples));
    }

private:
    int rate_;
    double left_ = kClipSeconds;
    std::map<std::string, std::shared_ptr<const std::vector<float>>> files_;
};

// The last bus on the way of a track, or the track itself.
const plan::Track& whole(const plan::Plan& plan, const plan::Track& track) {
    const auto* out = &track;
    while (out->bus) out = &plan.buses[*out->bus];
    return *out;
}

} // namespace

Renderer::Renderer(const plan::Plan& plan, int rate, bool apart)
    : rate_(rate), apart_(apart), gain_(plan.gain), end_(plan::frame(plan.length, rate)), limiter_(rate) {
    Files files(rate);
    const auto curve = [&](const std::vector<plan::Point>& points) {
        Curve out;
        for (const auto& point : points) out.push_back({plan::frame(point.at, rate), point.value});
        return out;
    };
    if (!apart) groupOf("");
    std::vector<const plan::Track*> all;
    for (const auto& track : plan.tracks) all.push_back(&track);
    for (const auto& bus : plan.buses) all.push_back(&bus);
    for (const auto* each : all) {
        const auto& track = *each;
        const bool recorded = !track.sfz.empty();
        const size_t group = apart ? groupOf(whole(plan, track).name) : 0;
        Track made{nullptr,
                   {},
                   {},
                   track.gain * (recorded ? track.sfzGain : 1),
                   track.pan,
                   track.echo,
                   effects::Tone(track.bass, track.middle, track.treble, rate),
                   effects::Even(track.even, recorded ? track.sfzGain : 1, rate),
                   {},
                   curve(track.pans),
                   group,
                   spaceOf(groups_[group], track.room.value_or(plan.room)),
                   {}};
        if (all.size() - tracks_.size() <= plan.buses.size()) made.sum = std::make_unique<Sum>();
        else if (!track.clip.empty()) made.sound = files.stereo(track.clip);
        else if (track.plugin)
            made.instrument = plugins::makeInstrument(std::make_unique<plugins::Plugin>(*track.plugin, rate, true));
        else if (recorded) made.instrument = voices::makeSampler(track.sfz, track.sfzText, rate);
        else if (track.design) made.instrument = voices::makeDesigned(*track.design, rate);
        else made.instrument = voices::makeSynth(track.synth, rate);
        for (const auto& fade : track.fades)
            if (!fade.empty()) made.fades.push_back(curve(fade));
        tracks_.push_back(std::move(made));
    }
    addEffects(plan);
    addLead(plan);
    for (const auto& note : plan.notes) {
        const auto start = plan::frame(note.start, rate);
        const auto end = std::max(start + 1, plan::frame(note.start + note.length, rate));
        auto& events = tracks_[size_t(note.track)].events;
        events.push_back({start, note.key, note.velocity});
        events.push_back({end, note.key, 0});
    }
    for (const auto& clip : plan.clips)
        tracks_[size_t(clip.track)].clips.push_back(
            {plan::frame(clip.start, rate), plan::frame(clip.start + clip.length, rate)});
    // At the same sample, notes end before others begin.
    for (auto& track : tracks_)
        std::stable_sort(track.events.begin(), track.events.end(), [](const Event& a, const Event& b) {
            return a.at != b.at ? a.at<b.at : (a.velocity == 0)>(b.velocity == 0);
        });
    ahead_ = -lead_;
}

size_t Renderer::groupOf(const std::string& name) {
    const auto found = std::find_if(groups_.begin(), groups_.end(), [&](const Group& g) { return g.name == name; });
    if (found != groups_.end()) return size_t(found - groups_.begin());
    groups_.push_back({name, {}, std::vector<float>(size_t(kSamples)), std::vector<float>(size_t(kSamples))});
    return groups_.size() - 1;
}

std::optional<size_t> Renderer::spaceOf(Group& group, const plan::Room& size) const {
    if (size.seconds <= 0 || size.amount <= 0) return {};
    for (size_t i = 0; i < group.spaces.size(); ++i)
        if (group.spaces[i].size == size) return i;
    group.spaces.push_back({size, effects::Room(size.seconds, size.amount, rate_)});
    return group.spaces.size() - 1;
}

void Renderer::seek(plan::Flicks time) {
    position_ = plan::frame(std::max<plan::Flicks>(0, time), rate_);
    ahead_ = position_ - lead_;
    quiet_ = 0;
    started_ = false;
    more_ = true;
    limiter_.silence();
    effects_.silence();
    for (auto& group : groups_) {
        std::fill(group.now.begin(), group.now.end(), 0.0F);
        for (auto& space : group.spaces) space.room.silence();
    }
    for (auto& track : tracks_) {
        track.tone.silence();
        track.even.silence();
        track.effects.silence();
        if (track.sum)
            for (auto& part : track.sum->parts) {
                part.left.fill(0);
                part.right.fill(0);
            }
        if (track.instrument) track.instrument->silence();
        track.next = size_t(std::partition_point(track.events.begin(), track.events.end(),
                                                 [&](const Event& event) { return event.at < position_; }) -
                            track.events.begin());
    }
}

float Renderer::value(const Curve& curve, std::int64_t at) {
    const auto after = std::partition_point(curve.begin(), curve.end(), [&](const Point& p) { return p.at <= at; });
    if (after == curve.begin()) return curve.front().value;
    if (after == curve.end()) return curve.back().value;
    const auto& a = *std::prev(after);
    return a.value + ((after->value - a.value) * float(at - a.at) / float(after->at - a.at));
}

// Moving a sound to one side keeps its power the same. In the middle nothing changes.
std::array<float, 2> Renderer::sides(const Track& track, std::int64_t at) {
    const double pan = std::clamp(double(track.pan) + (track.pans.empty() ? 0 : value(track.pans, at)), -1.0, 1.0);
    const double angle = (pan + 1) * std::numbers::pi / 4;
    return {float(track.gain * std::cos(angle) / kMiddle), float(track.gain * std::sin(angle) / kMiddle)};
}

void Renderer::addClips(Track& track) {
    left_.fill(0);
    right_.fill(0);
    const auto length = std::int64_t(track.sound->size() / 2);
    const auto soft = std::max<std::int64_t>(1, std::int64_t(kSoftEnd * rate_));
    for (const auto& clip : track.clips) {
        const auto until = std::min(clip.until, clip.from + length);
        const bool cut = clip.until < clip.from + length;
        const auto now = ahead_ + track.in;
        for (auto at = std::max(now, clip.from); at < std::min(now + kBlock, until); ++at) {
            const float gain = cut ? std::min(1.0F, float(until - at) / float(soft)) : 1.0F;
            left_[size_t(at - now)] += (*track.sound)[size_t(at - clip.from) * 2] * gain;
            right_[size_t(at - now)] += (*track.sound)[(size_t(at - clip.from) * 2) + 1] * gain;
        }
    }
}

// Fills left_ and right_ with one track, up to where it joins the others.
void Renderer::play(Track& track) {
    if (track.instrument) {
        for (; track.next < track.events.size() && track.events[track.next].at < ahead_ + track.start + kBlock;
             ++track.next) {
            const auto& event = track.events[track.next];
            const int offset = int(event.at - ahead_ - track.start);
            if (event.velocity > 0) track.instrument->noteOn(offset, event.key, event.velocity);
            else track.instrument->noteOff(offset, event.key);
        }
        track.instrument->render(left_.data(), right_.data(), kBlock);
    } else if (track.sum) {
        left_ = track.sum->parts[0].left;
        right_ = track.sum->parts[0].right;
    } else {
        addClips(track);
    }
    if (track.changing) {
        shape(track);
    } else {
        track.tone.run(left_.data(), right_.data(), kBlock);
        track.even.run(left_.data(), right_.data(), kBlock);
    }
    std::vector<effects::Lane> lanes = {{left_.data(), right_.data()}};
    if (track.sum)
        for (size_t i = 1; i < track.sum->parts.size(); ++i)
            lanes.push_back({track.sum->parts[i].left.data(), track.sum->parts[i].right.data()});
    if (!track.effects.empty()) track.effects.run(lanes, kBlock, ahead_ + track.in);
    const auto now = ahead_ + track.out;
    for (const auto& fade : track.fades) {
        // Most of the time nothing changes in a block.
        const auto inside = std::partition_point(fade.begin(), fade.end(), [&](auto& p) { return p.at <= now; });
        const float first = value(fade, now);
        const bool same = (inside == fade.end() || inside->at >= now + kBlock) && value(fade, now + kBlock) == first;
        for (int i = 0; i < kBlock; ++i) {
            const float gain = same ? first : value(fade, now + i);
            for (const auto& lane : lanes) {
                lane.left[i] *= gain;
                lane.right[i] *= gain;
            }
        }
    }
}

Renderer::Sum::Part& Renderer::Sum::of(std::optional<size_t> space) {
    const auto found = std::find_if(parts.begin(), parts.end(), [&](const Part& p) { return p.space == space; });
    if (found != parts.end()) return *found;
    return parts.emplace_back(Part{space});
}

// Connects the buses, and gives every track its effects. A bus comes after what goes into it.
void Renderer::addEffects(const plan::Plan& plan) {
    double pause = 0, ring = 0, memory = 0;
    // The rooms of the players stay apart on the way, so a plugin on a bus runs once for each.
    size_t programs = 0;
    for (const auto& track : plan.tracks) programs += track.plugin ? 1 : 0;
    // A sound that goes into several rooms is remembered once for each.
    const auto remember = [&](const std::vector<plan::Effect>& effects, size_t lanes) {
        memory += effects::Chain::memory(effects) * double(lanes) * rate_ / 48000;
        if (memory > kMostMemory)
            throw std::runtime_error("the delays of this piece need too much memory. Use fewer, or shorter ones");
        for (const auto& effect : effects)
            if (effect.plugin) programs += lanes;
        if (programs > kMostPrograms)
            throw std::runtime_error("this piece runs too many plugins at the same time. Use fewer");
        return lanes;
    };
    for (size_t i = 0; i < tracks_.size(); ++i) {
        auto& track = tracks_[i];
        const auto& from = i < plan.tracks.size() ? plan.tracks[i] : plan.buses[i - plan.tracks.size()];
        for (size_t k = 0; k < track.changes.size(); ++k) {
            for (const auto& point : from.changes[k])
                track.changes[k].push_back({plan::frame(point.at, rate_), point.value});
            if (k < 4 && !from.changes[k].empty()) track.changing = true;
        }
        track.still = {from.bass, from.middle, from.treble, from.even};
        if (track.sum) track.sum->of({}); // always the first
        // Every part must exist now, because the effects are made for this many.
        if (from.bus) {
            track.bus = plan.tracks.size() + *from.bus;
            auto& sum = *tracks_[*track.bus].sum;
            sum.of({});
            if (track.echoes()) sum.of(track.space);
            if (track.sum)
                for (const auto& part : track.sum->parts) sum.of(part.space);
        }
        const float loud = from.loud * (from.sfz.empty() ? 1 : from.sfzGain);
        track.effects =
            effects::Chain(from.effects, loud, rate_, remember(from.effects, track.sum ? track.sum->parts.size() : 1));
        pause += track.effects.pause();
        ring = std::max(ring, track.effects.ring());
    }
    // If players are wanted apart, each is a part of the whole, which comes first.
    effects_ = effects::Chain(plan.effects, 1, rate_, remember(plan.effects, apart_ ? groups_.size() + 1 : 1));
    pause_ = std::min(0.1 + pause + effects_.pause(), kLongestRing);
    tail_ = std::min(kLongestTail + (2 * ring) + effects_.ring(), kLongestRing);
}

// Finds out how late each plugin is, and lets everything start earlier by as much.
void Renderer::addLead(const plan::Plan& plan) {
    // A plugin that does not start is replaced by the sound that the instrument has without it.
    for (size_t i = 0; i < plan.tracks.size(); ++i) {
        auto& track = tracks_[i];
        const auto& from = plan.tracks[i];
        if (!from.plugin || !track.instrument) continue;
        track.instrument->silence(); // waits until it is loaded
        const auto trouble = track.instrument->trouble();
        if (trouble.empty()) continue;
        if (std::find(early_.begin(), early_.end(), trouble) == early_.end()) early_.push_back(trouble);
        track.instrument =
            from.design ? voices::makeDesigned(*from.design, rate_) : voices::makeSynth(from.synth, rate_);
    }
    mainLate_ = effects_.latency();
    for (size_t i = tracks_.size(); i-- > 0;) { // a bus comes after what goes into it
        auto& track = tracks_[i];
        track.out = track.bus ? tracks_[*track.bus].in : mainLate_;
        track.in = track.out + track.effects.latency();
        track.start = track.in + (track.instrument ? track.instrument->latency() : 0);
        lead_ = std::max(lead_, track.start);
    }
    lead_ = (lead_ + kBlock - 1) / kBlock * kBlock;
}

std::vector<std::string> Renderer::troubles() {
    std::vector<std::string> now, out;
    for (const auto& track : tracks_) {
        if (track.instrument && !track.instrument->trouble().empty()) now.push_back(track.instrument->trouble());
        track.effects.troubles(now);
    }
    effects_.troubles(now);
    std::swap(out, early_);
    for (const auto& one : now)
        if (std::find(told_.begin(), told_.end(), one) == told_.end()) {
            told_.push_back(one);
            out.push_back(one);
        }
    return out;
}

// Gives the sound of a track, or of a bus, to the next bus or to the group.
void Renderer::pass(Track& track) {
    const auto now = ahead_ + track.out;
    const auto from = sides(track, now), to = track.pans.empty() ? from : sides(track, now + kBlock);
    auto& group = groups_[track.group];
    const float gain = track.bus ? 1 : gain_ * lift_;
    const auto give = [&](const float* left, const float* right, std::optional<size_t> space, bool echo = false) {
        auto* sum = track.bus ? &tracks_[*track.bus].sum->of(space) : nullptr;
        float* out = space ? group.spaces[*space].in.data() : group.now.data();
        for (size_t i = 0; i < size_t(kBlock); ++i) {
            const float part = float(i) / kBlock, amount = echo ? track.echoAt(now + std::int64_t(i)) : 1;
            const float l = left[i] * (from[0] + ((to[0] - from[0]) * part)) * gain * amount;
            const float r = right[i] * (from[1] + ((to[1] - from[1]) * part)) * gain * amount;
            (sum ? sum->left[i] : out[2 * i]) += l;
            (sum ? sum->right[i] : out[(2 * i) + 1]) += r;
        }
    };
    give(left_.data(), right_.data(), {});
    if (track.echoes()) give(left_.data(), right_.data(), track.space, true);
    if (!track.sum) return;
    for (auto& part : track.sum->parts) {
        if (part.space) give(part.left.data(), part.right.data(), part.space);
        part.left.fill(0);
        part.right.fill(0);
    }
}

// Bass, middle, treble and even, while they change.
void Renderer::shape(Track& track) {
    constexpr int kStep = 16; // samples
    for (int i = 0; i < kBlock; i += kStep) {
        std::array<float, 4> now = track.still;
        for (size_t k = 0; k < now.size(); ++k)
            if (!track.changes[k].empty()) now[k] = value(track.changes[k], ahead_ + track.in + i);
        track.tone.set(now[0], now[1], now[2], rate_);
        track.even.set(now[3]);
        track.tone.run(left_.data() + i, right_.data() + i, kStep);
        track.even.run(left_.data() + i, right_.data() + i, kStep);
    }
}

// The effects on everything, before the limiter.
void Renderer::finish(Block& out) {
    std::vector<std::array<float, size_t(kBlock) * 2>> apart(apart_ ? groups_.size() + 1 : 1);
    std::vector<effects::Lane> lanes;
    for (size_t k = 0; k < apart.size(); ++k) {
        const float* in = k == 0 ? out.data() : groups_[k - 1].now.data();
        for (size_t i = 0; i < size_t(kBlock); ++i) {
            apart[k][i] = in[2 * i];
            apart[k][size_t(kBlock) + i] = in[(2 * i) + 1];
        }
        lanes.push_back({apart[k].data(), apart[k].data() + kBlock});
    }
    effects_.loud(1 / lift_);
    effects_.run(lanes, kBlock, ahead_ + mainLate_);
    if (apart_) out.fill(0);
    for (size_t k = apart_ ? 1 : 0; k < apart.size(); ++k)
        for (size_t i = 0; i < size_t(kBlock); ++i) {
            if (apart_) {
                groups_[k - 1].now[2 * i] = apart[k][i];
                groups_[k - 1].now[(2 * i) + 1] = apart[k][size_t(kBlock) + i];
                out[2 * i] += apart[k][i];
                out[(2 * i) + 1] += apart[k][size_t(kBlock) + i];
            } else {
                out[2 * i] = apart[k][i];
                out[(2 * i) + 1] = apart[k][size_t(kBlock) + i];
            }
        }
}

// Makes the next block, before the limiter. Returns false once everything has died away.
bool Renderer::mix(Block& out) {
    if (ahead_ >= end_ && (quiet_ >= int(pause_ * rate_) || ahead_ >= end_ + std::int64_t(tail_ * rate_))) return false;
    out.fill(0);
    for (auto& group : groups_) {
        std::fill(group.now.begin(), group.now.end(), 0.0F);
        for (auto& space : group.spaces) space.in.fill(0);
    }
    const float gain = gain_ * lift_;
    for (auto& track : tracks_) {
        play(track);
        if (track.bus || track.sum) {
            pass(track);
            continue;
        }
        const auto now = ahead_ + track.out;
        const auto from = sides(track, now), to = track.pans.empty() ? from : sides(track, now + kBlock);
        auto& group = groups_[track.group];
        float* send = track.space ? group.spaces[*track.space].in.data() : nullptr;
        for (size_t i = 0; i < size_t(kBlock); ++i) {
            const float part = float(i) / kBlock;
            const float left = left_[i] * (from[0] + ((to[0] - from[0]) * part)) * gain;
            const float right = right_[i] * (from[1] + ((to[1] - from[1]) * part)) * gain;
            group.now[2 * i] += left;
            group.now[(2 * i) + 1] += right;
            if (!send) continue;
            const float echo = track.changes[4].empty() ? track.echo : track.echoAt(now + std::int64_t(i));
            send[2 * i] += left * echo;
            send[(2 * i) + 1] += right * echo;
        }
    }
    for (auto& group : groups_) {
        for (auto& space : group.spaces) space.room.add(space.in.data(), group.now.data(), kBlock);
        for (size_t i = 0; i < out.size(); ++i) out[i] += group.now[i];
    }
    if (!effects_.empty()) finish(out);
    ahead_ += kBlock;
    const bool silent = std::all_of(out.begin(), out.end(), [](float s) { return std::abs(s) < kSilent; });
    quiet_ = silent ? quiet_ + kBlock : 0;
    return true;
}

bool Renderer::block(float* out) {
    Block next;
    if (!started_) { // the limiter hears one block before it lets the first one out
        started_ = true;
        more_ = true;
        while (more_ && ahead_ < position_) more_ = mix(next); // only for the plugins
        if (more_) more_ = mix(next);
        if (more_) limiter_.run(next.data());
    }
    if (!more_) return false;
    if (apart_)
        for (auto& group : groups_) std::copy(group.now.begin(), group.now.end(), group.out.begin());
    more_ = mix(next);
    if (!more_) next.fill(0);
    limiter_.run(next.data());
    std::copy(next.begin(), next.end(), out);
    if (apart_) {
        for (auto& group : groups_) {
            for (size_t i = 0; i < size_t(kBlock); ++i) {
                group.out[2 * i] *= limiter_.gains()[i];
                group.out[(2 * i) + 1] *= limiter_.gains()[i];
            }
        }
    }
    position_ += kBlock;
    return true;
}

} // namespace musica::schedule
