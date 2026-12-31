#include "listen/runtime.h"

#include <algorithm>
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

Ort::Env quietEnv() {
    Ort::Env env(ORT_LOGGING_LEVEL_FATAL, "musica");
    env.DisableTelemetryEvents(); // on Windows it would report to Microsoft
    return env;
}

Ort::SessionOptions options(unsigned mostThreads) {
    Ort::SessionOptions o;
    o.SetIntraOpNumThreads(int(std::clamp(std::thread::hardware_concurrency(), 1U, mostThreads)));
    return o;
}

} // namespace

Library::Library(const std::filesystem::path& folder) { Ort::InitApi(openRuntime(folder)); }

Runtime::Runtime(const std::filesystem::path& folder, const std::filesystem::path& model, unsigned mostThreads)
    : library(folder), env(quietEnv()), session(env, model.c_str(), options(mostThreads)) {}

} // namespace musica::listen
