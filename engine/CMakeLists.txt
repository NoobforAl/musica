cmake_minimum_required(VERSION 3.28)
project(muse_engine VERSION 0.0.0 LANGUAGES C CXX)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)
set(CMAKE_CXX_SCAN_FOR_MODULES OFF) # not used, and needs an extra tool on Linux
set(CMAKE_EXPORT_COMPILE_COMMANDS ON) # lets clang-tidy check the code

# Everything the engine needs from the C++ library goes into the program, because many
# computers do not have it.
set(CMAKE_MSVC_RUNTIME_LIBRARY "MultiThreaded$<$<CONFIG:Debug>:Debug>")

option(MUSE_TESTS "Build the engine tests" ON)

set(MUSE_SANITIZE "" CACHE STRING "Look for memory mistakes or races: address or thread")
if(MUSE_SANITIZE)
    add_compile_options(-fsanitize=${MUSE_SANITIZE} -fno-omit-frame-pointer)
    add_link_options(-fsanitize=${MUSE_SANITIZE})
endif()

include(cmake/dependencies.cmake)

# Windows reads file names in an old alphabet unless the program asks for UTF-8.
function(muse_utf8 target)
    if(WIN32)
        target_sources(${target} PRIVATE src/utf8.manifest)
    endif()
endfunction()

add_library(muse_media STATIC src/media/audio_file.cpp)
target_include_directories(muse_media PUBLIC src)
target_link_libraries(muse_media PRIVATE muse_ffmpeg)

if(WIN32)
    set(muse_link src/plugins/link_windows.cpp)
else()
    set(muse_link src/plugins/link_posix.cpp)
endif()
add_library(muse_engine STATIC
    src/plan/plan.cpp src/voices/synth.cpp src/voices/designed.cpp src/voices/sampler.cpp src/schedule/renderer.cpp
    src/effects/room.cpp src/effects/tone.cpp src/effects/chain.cpp src/effects/loudness.cpp src/effects/limiter.cpp
    src/output/file.cpp src/output/player.cpp src/protocol/session.cpp
    src/plugins/plugin.cpp ${muse_link})
target_link_libraries(muse_engine
    PUBLIC muse_media nlohmann_json::nlohmann_json
    PRIVATE muse_miniaudio sfizz::static)

add_executable(muse-engine src/main.cpp)
target_compile_definitions(muse-engine PRIVATE MUSE_ENGINE_VERSION="${PROJECT_VERSION}-dev")
target_link_libraries(muse-engine PRIVATE muse_engine)
muse_utf8(muse-engine)
muse_copy_ffmpeg(muse-engine)
if(LINUX)
    target_link_options(muse-engine PRIVATE -static-libstdc++ -static-libgcc)
endif()

# Only this program loads plugins, and it has none of the libraries of the engine.
add_executable(muse-plugin-host src/plugins/host.cpp ${muse_link})
target_include_directories(muse-plugin-host PRIVATE src)
target_link_libraries(muse-plugin-host PRIVATE muse_clap nlohmann_json::nlohmann_json)
muse_utf8(muse-plugin-host)
if(UNIX)
    target_link_libraries(muse-plugin-host PRIVATE Threads::Threads ${CMAKE_DL_LIBS})
endif()
if(LINUX)
    target_link_options(muse-plugin-host PRIVATE -static-libstdc++ -static-libgcc)
endif()
add_dependencies(muse-engine muse-plugin-host)

# Only this program runs a model that learned from recordings.
if(MUSE_LISTEN)
    add_executable(muse-listen src/listen/main.cpp src/listen/model.cpp src/listen/notes.cpp)
    target_link_libraries(muse-listen PRIVATE muse_media muse_onnx nlohmann_json::nlohmann_json ${CMAKE_DL_LIBS})
    muse_utf8(muse-listen)
    muse_copy_ffmpeg(muse-listen)
    add_custom_command(TARGET muse-listen POST_BUILD
        COMMAND ${CMAKE_COMMAND} -E copy_if_different ${MUSE_ONNX_LIBRARY} $<TARGET_FILE_DIR:muse-listen>/${MUSE_ONNX_NAME}
        COMMAND ${CMAKE_COMMAND} -E copy_if_different ${MUSE_LISTEN_MODEL} $<TARGET_FILE_DIR:muse-listen>/basic-pitch.onnx)
    if(LINUX)
        target_link_options(muse-listen PRIVATE -static-libstdc++ -static-libgcc)
    endif()
endif()

if(MUSE_TESTS)
    add_library(muse-test-plugins MODULE tests/plugins/strange.cpp)
    target_link_libraries(muse-test-plugins PRIVATE muse_clap)
    set_target_properties(muse-test-plugins PROPERTIES PREFIX "" SUFFIX ".clap")
    enable_testing()
    include(Catch)
    add_executable(muse-tests tests/libraries_test.cpp tests/audio_file_test.cpp
        tests/engine_test.cpp tests/mix_test.cpp tests/designed_test.cpp tests/effects_test.cpp tests/protocol_test.cpp tests/plugins_test.cpp
        tests/listen_test.cpp src/listen/notes.cpp)
    target_link_libraries(muse-tests PRIVATE
        muse_engine muse_miniaudio sfizz::static nlohmann_json::nlohmann_json Catch2::Catch2WithMain)
    muse_utf8(muse-tests)
    add_dependencies(muse-tests muse-plugin-host muse-test-plugins)
    target_compile_definitions(muse-tests PRIVATE MUSE_TEST_PLUGINS="$<TARGET_FILE:muse-test-plugins>")
    muse_copy_ffmpeg(muse-tests)
    catch_discover_tests(muse-tests)
endif()
