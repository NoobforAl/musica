#include "protocol/session.h"

#include <filesystem>
#include <istream>
#include <memory>
#include <mutex>
#include <nlohmann/json.hpp>
#include <optional>
#include <ostream>
#include <stdexcept>

#include "output/file.h"
#include "output/player.h"
#include "plan/plan.h"
#include "schedule/renderer.h"

namespace muse::protocol {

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

    void render(const json& message) {
        const int rate = message.value("rate", 48000);
        if (rate < 8000 || rate > 192000) throw std::runtime_error("the sample rate must be from 8000 to 192000");
        const std::string name = message.at("file");
        const std::filesystem::path file(std::u8string(name.begin(), name.end()));
        schedule::Renderer renderer(plan(), rate);
        renderer.seek(time(message, "from"));
        const auto saved = output::save(renderer, file, message.value("tags", std::map<std::string, std::string>{}));
        say({{"type", "rendered"}, {"seconds", saved.seconds}, {"peak", saved.peak}});
    }

    void play(const json& message) {
        player_.reset();
        auto renderer = std::make_unique<schedule::Renderer>(plan(), output::Player::rate());
        renderer->seek(time(message, "from"));
        player_ = std::make_unique<output::Player>(std::move(renderer), message.value("speakers", true),
                                                   [this](const output::Player::Status& status) {
                                                       say({{"type", status.ended ? "ended" : "position"},
                                                            {"at", status.position},
                                                            {"dropouts", status.dropouts},
                                                            {"peak", status.peak}});
                                                   });
        say({{"type", "playing"}});
    }

    std::ostream& out_;
    std::string version_;
    std::mutex mutex_;
    bool greeted_ = false;
    std::optional<plan::Plan> plan_;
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
    return 0; // muse has gone
}

} // namespace muse::protocol
