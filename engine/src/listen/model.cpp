#include "listen/model.h"

#define ORT_API_MANUAL_INIT // the library is opened below, not when the program starts
#include <onnxruntime_cxx_api.h>

#include <algorithm>
#include <array>
#include <cmath>
#include <stdexcept>
#include <string>
#include <thread>

#ifdef _WIN32
#define NOMINMAX
#include <windows.h>
#else
#include <dlfcn.h>
#endif

namespace musica::listen {
namespace {

// Opens ONNX Runtime from the folder of Musica and from nowhere else: Windows has an old copy of
// its own. If it is missing or does not start, people can read why.
const OrtApi* openRuntime(const std::filesystem::path& folder) {
    using Base = decltype(&OrtGetApiBase);
#ifdef _WIN32
    const auto file = std::filesystem::absolute(folder / "onnxruntime.dll").make_preferred();
    const HMODULE library =
        LoadLibraryExW(file.c_str(), nullptr, LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR | LOAD_LIBRARY_SEARCH_SYSTEM32);
    if (!library && std::filesystem::exists(file))
        throw std::runtime_error(
            "onnxruntime.dll does not start. It needs the \"Microsoft Visual C++ "
            "Redistributable\". Get it from microsoft.com, install it, and try again");
    const auto base = library ? reinterpret_cast<Base>(GetProcAddress(library, "OrtGetApiBase")) : nullptr;
#else
#ifdef __APPLE__
    const auto file = std::filesystem::absolute(folder / "libonnxruntime.dylib");
#else
    const auto file = std::filesystem::absolute(folder / "libonnxruntime.so");
#endif
    void* library = dlopen(file.c_str(), RTLD_NOW | RTLD_LOCAL);
    const auto base = library ? reinterpret_cast<Base>(dlsym(library, "OrtGetApiBase")) : nullptr;
#endif
    const OrtApi* api = base ? base()->GetApi(ORT_API_VERSION) : nullptr;
    if (!api) throw std::runtime_error(file.filename().string() + " is missing or does not fit. Install Musica again");
    return api;
}

const OrtApi* api(const std::filesystem::path& folder) {
    const OrtApi* found = openRuntime(folder);
    Ort::InitApi(found);
    return found;
}

Ort::SessionOptions settings() {
    Ort::SessionOptions o;
    // More threads do not make such a small model faster.
    o.SetIntraOpNumThreads(int(std::clamp(std::thread::hardware_concurrency(), 1U, 4U)));
    return o;
}

} // namespace

struct Model::Runtime {
    const OrtApi* api;
    Ort::Env env;
    Ort::Session session;

    explicit Runtime(const std::filesystem::path& folder)
        : api(listen::api(folder)), env(ORT_LOGGING_LEVEL_FATAL, "musica-listen"), session(nullptr) {
        env.DisableTelemetryEvents(); // on Windows it would report to Microsoft
        session = Ort::Session(env, (folder / "basic-pitch.onnx").c_str(), settings());
    }
};

Model::Model(const std::filesystem::path& folder) {
    if (!std::filesystem::exists(folder / "basic-pitch.onnx"))
        throw std::runtime_error("basic-pitch.onnx is missing. Install Musica again");
    runtime_ = std::make_unique<Runtime>(folder);
}

Model::~Model() = default;

// Like inference.py of Basic Pitch 0.4.0 (Copyright 2022 Spotify AB, Apache-2.0): windows that
// overlap, of which only the middle is used, because the model is less sure at the edges.
Heard Model::hear(const std::vector<float>& sound) {
    constexpr int kEdge = 15; // frames
    constexpr size_t kStep = kWindow - size_t{2} * kEdge * kHop;
    constexpr size_t kBefore = size_t{kEdge} * kHop; // silence, so that the start is no edge
    constexpr std::array<int64_t, 3> kShape = {1, kWindow, 1};
    const std::array<const char*, 1> in = {"serving_default_input_2:0"};
    const std::array<const char*, 2> out = {"StatefulPartitionedCall:1", "StatefulPartitionedCall:2"};
    const auto memory = Ort::MemoryInfo::CreateCpu(OrtArenaAllocator, OrtMemTypeDefault);

    const size_t frames = sound.size() * (kRate / kHop) / kRate;
    Heard heard;
    heard.sounding.reserve((frames + kWindowFrames) * kKeys);
    heard.starting.reserve((frames + kWindowFrames) * kKeys);
    std::vector<float> window(kWindow);
    for (size_t from = 0; from < sound.size() + kBefore; from += kStep) {
        for (size_t i = 0; i < window.size(); ++i) {
            const size_t place = from + i;
            window[i] = place >= kBefore && place - kBefore < sound.size() ? sound[place - kBefore] : 0.0F;
        }
        const auto input = Ort::Value::CreateTensor<float>(memory, window.data(), window.size(), kShape.data(), 3);
        const auto answer = runtime_->session.Run(Ort::RunOptions{nullptr}, in.data(), &input, 1, out.data(), 2);
        const auto keep = [&](const Ort::Value& value, std::vector<float>& to) {
            if (value.GetTensorTypeAndShapeInfo().GetElementCount() != size_t{kWindowFrames} * kKeys)
                throw std::runtime_error("basic-pitch.onnx is another model. Install Musica again");
            const float* numbers = value.GetTensorData<float>();
            for (int i = kEdge * kKeys; i < (kWindowFrames - kEdge) * kKeys; ++i)
                to.push_back(std::isfinite(numbers[i]) ? numbers[i] : 0.0F);
        };
        keep(answer[0], heard.sounding);
        keep(answer[1], heard.starting);
    }
    const size_t size = std::min(heard.sounding.size(), frames * kKeys);
    heard.sounding.resize(size);
    heard.starting.resize(size);
    return heard;
}

} // namespace musica::listen
