#include "protocol/session.h"

#include <filesystem>
#include <istream>
#include <map>
#include <memory>
#include <mutex>
#include <nlohmann/json.hpp>
#include <optional>
#include <ostream>
#include <stdexcept>

#include "output/file.h"
#include "output/player.h"
#include "plan/plan.h"
#include "plugins/plugin.h"
#include "schedule/renderer.h"

namespace musica::protocol {

namespace {

using nlohmann::json;

constexpr plan::Flicks kMaxTime = plan::kPerSecond * 60 * 60 * 24;

// A mistake in the conversation itself. What follows cannot be trusted, so the engine stops.
struct Broken : std::runtime_error {
    using std::runtime_error::runtime_error;
};

plan::Flicks time(const json& message, const char* name) {
    const plan::Flicks value = message.value(name, plan::Flicks(0));
    if (value < 0 || value > kMaxTime) throw std::runtime_error(std::string("wrong time: ") + name);
    return value;
}

class Session {
public:
    Session(std::ostream& out, std::string version) : out_(out), version_(std::move(version)) {}

    // Returns false when it is time to stop.
    bool handle(const json& message) {
        const std::string type = message.at("type");
        if (type == "hello") {
            if (const int wanted = message.at("protocol"); wanted != kVersion)
                throw Broken("this engine speaks protocol " + std::to_string(kVersion) + ", not " +
                             std::to_string(wanted));
            greeted_ = true;
            say({{"type", "hello"}, {"protocol", kVersion}, {"plan", plan::kVersion}, {"engine", version_}});
            return true;
        }
        if (!greeted_) throw Broken("the first message must be hello");
        if (type == "quit") return false;
        if (type == "load") {
            player_.reset();
            plan_ = plan::read(message.at("plan"));
            say({{"type", "loaded"}});
        } else if (type == "render") {
            render(message);
        } else if (type == "play") {
            play(message);
        } else if (type == "stop") {
            player_.reset();
            say({{"type", "stopped"}});
        } else if (type == "volume") {
            volume(message);
        } else if (type == "pause" || type == "resume" || type == "seek") {
            // The piece may have just ended, so these are never a mistake.
            if (!player_) return true;
            if (type == "pause") player_->pause();
            if (type == "resume") player_->resume();
            if (type == "seek") player_->seek(time(message, "to"));
        } else {
            throw Broken("unknown message: " + type);
        }
        return true;
    }

    void say(const json& message) {
        // Names may hold damaged text. It is replaced, since a message must always arrive.
        const std::string line = message.dump(-1, ' ', false, json::error_handler_t::replace);
        const std::scoped_lock lock(mutex_);
        out_ << line << '\n' << std::flush;
    }

private:
    const plan::Plan& plan() const {
        if (!plan_) throw std::runtime_error("nothing is loaded");
        return *plan_;
    }

    static std::filesystem::path path(const std::string& name) { return {std::u8string(name.begin(), name.end())}; }

    // A loudness as a number that JSON can hold; silence has none.
    static json units(double loudness) { return loudness < -70 ? json(nullptr) : json(loudness); }

    void render(const json& message) {
        const int rate = message.value("rate", 48000);
        if (rate < 8000 || rate > 192000) throw std::runtime_error("the sample rate must be from 8000 to 192000");
        output::Wish wish;
        wish.from = time(message, "from");
        wish.tags = message.value("tags", wish.tags);
        if (message.contains("loudness")) {
            wish.loudness = message["loudness"].get<double>();
            if (!(*wish.loudness >= -50 && *wish.loudness <= -5))
                throw std::runtime_error("the loudness must be from -50 to -5");
        }
        for (const auto& [name, file] : message.value("players", std::map<std::string, std::string>{}))
            wish.players[name] = path(file);
        plugins::Plugin::patience(std::chrono::seconds(10)); // nobody waits for each block
        schedule::Renderer renderer(plan(), rate, message.value("apart", false) || !wish.players.empty());
        const auto saved = output::save(renderer, path(message.value("file", "")), wish);
        auto players = json::array();
        for (const auto& player : saved.players)
            players.push_back({{"name", player.name}, {"loudness", units(player.loudness)}});
        say({{"type", "rendered"},
             {"seconds", saved.seconds},
             {"peak", saved.peak},
             {"held", saved.held},
             {"loudness", units(saved.loudness)},
             {"loudest", plan::Flicks(double(saved.loudest) / rate * double(plan::kPerSecond))},
             {"players", players},
             {"troubles", renderer.troubles()}});
    }

    // It stays for the pieces that are played later.
    void volume(const json& message) {
        const float value = message.at("volume");
        if (!(value >= 0 && value <= 1)) throw std::runtime_error("the volume must be from 0 to 1");
        volume_ = value;
        if (player_) player_->volume(value);
    }

    void play(const json& message) {
        player_.reset();
        auto renderer = std::make_unique<schedule::Renderer>(plan(), output::Player::rate());
        renderer->seek(time(message, "from"));
        player_ = std::make_unique<output::Player>(std::move(renderer), message.value("speakers", true), volume_,
                                                   [this](const output::Player::Status& status) {
                                                       for (const auto& one : status.troubles)
                                                           say({{"type", "trouble"}, {"message", one}});
                                                       say({{"type", status.ended ? "ended" : "position"},
                                                            {"at", status.position},
                                                            {"dropouts", status.dropouts},
                                                            {"held", status.held}});
                                                   });
        say({{"type", "playing"}});
    }

    std::ostream& out_;
    std::string version_;
    std::mutex mutex_;
    bool greeted_ = false;
    std::optional<plan::Plan> plan_;
    float volume_ = 1;
    std::unique_ptr<output::Player> player_; // last, so that it stops before the rest goes
};

} // namespace

int serve(std::istream& in, std::ostream& out, const std::string& engineVersion) {
    Session session(out, engineVersion);
    std::string line;
    while (std::getline(in, line)) {
        try {
            json message;
            try {
                message = json::parse(line);
            } catch (const json::exception&) {
                throw Broken("a damaged message arrived");
            }
            if (!session.handle(message)) return 0;
        } catch (const Broken& error) {
            session.say({{"type", "error"}, {"message", error.what()}, {"fatal", true}});
            return 1;
        } catch (const std::exception& error) {
            session.say({{"type", "error"}, {"message", error.what()}, {"fatal", false}});
        }
    }
    return 0; // musica has gone
}

} // namespace musica::protocol
