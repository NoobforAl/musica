cmake_minimum_required(VERSION 3.28)
project(musica_engine VERSION 0.0.0 LANGUAGES C CXX)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)
set(CMAKE_CXX_SCAN_FOR_MODULES OFF) # not used, and needs an extra tool on Linux
set(CMAKE_EXPORT_COMPILE_COMMANDS ON) # lets clang-tidy check the code

# Everything the engine needs from the C++ library goes into the program, because many
# computers do not have it.
set(CMAKE_MSVC_RUNTIME_LIBRARY "MultiThreaded$<$<CONFIG:Debug>:Debug>")

option(MUSICA_TESTS "Build the engine tests" ON)

set(MUSICA_SANITIZE "" CACHE STRING "Look for memory mistakes or races: address or thread")
if(MUSICA_SANITIZE)
    add_compile_options(-fsanitize=${MUSICA_SANITIZE} -fno-omit-frame-pointer)
    add_link_options(-fsanitize=${MUSICA_SANITIZE})
endif()

include(cmake/dependencies.cmake)

# Windows reads file names in an old alphabet unless the program asks for UTF-8.
function(musica_utf8 target)
    if(WIN32)
        target_sources(${target} PRIVATE src/utf8.manifest)
    endif()
endfunction()

# The icon and name that Windows shows for a program.
if(WIN32)
    enable_language(RC)
endif()
function(musica_icon target)
    if(WIN32)
        target_sources(${target} PRIVATE ../tools/windows/musica.rc)
    endif()
endfunction()

add_library(musica_media STATIC src/media/audio_file.cpp)
target_include_directories(musica_media PUBLIC src)
target_link_libraries(musica_media PRIVATE musica_ffmpeg)

if(WIN32)
    set(musica_link src/plugins/link_windows.cpp)
else()
    set(musica_link src/plugins/link_posix.cpp)
endif()
add_library(musica_engine STATIC
    src/plan/plan.cpp src/voices/synth.cpp src/voices/designed.cpp src/voices/sampler.cpp src/schedule/renderer.cpp src/schedule/master.cpp
    src/effects/room.cpp src/effects/tone.cpp src/effects/chain.cpp src/effects/loudness.cpp src/effects/limiter.cpp
    src/effects/strings.cpp
    src/output/file.cpp src/output/player.cpp src/protocol/session.cpp
    src/plugins/plugin.cpp ${musica_link})
target_link_libraries(musica_engine
    PUBLIC musica_media nlohmann_json::nlohmann_json
    PRIVATE musica_miniaudio sfizz::static)

add_executable(musica-engine src/main.cpp)
target_compile_definitions(musica-engine PRIVATE MUSICA_ENGINE_VERSION="${PROJECT_VERSION}-dev")
target_link_libraries(musica-engine PRIVATE musica_engine)
musica_utf8(musica-engine)
musica_icon(musica-engine)
musica_copy_ffmpeg(musica-engine)
if(LINUX)
    target_link_options(musica-engine PRIVATE -static-libstdc++ -static-libgcc)
endif()

# Only this program loads plugins, and it has none of the libraries of the engine.
add_executable(musica-plugin-host src/plugins/host.cpp ${musica_link})
target_include_directories(musica-plugin-host PRIVATE src)
target_link_libraries(musica-plugin-host PRIVATE musica_clap nlohmann_json::nlohmann_json)
musica_utf8(musica-plugin-host)
musica_icon(musica-plugin-host)
if(UNIX)
    target_link_libraries(musica-plugin-host PRIVATE Threads::Threads ${CMAKE_DL_LIBS})
endif()
if(LINUX)
    target_link_options(musica-plugin-host PRIVATE -static-libstdc++ -static-libgcc)
endif()
add_dependencies(musica-engine musica-plugin-host)

# Only these programs run models that learned from recordings.
if(MUSICA_LISTEN)
    add_executable(musica-listen src/listen/main.cpp src/listen/model.cpp src/listen/runtime.cpp src/listen/notes.cpp)
    target_link_libraries(musica-listen PRIVATE musica_media musica_onnx nlohmann_json::nlohmann_json ${CMAKE_DL_LIBS})
    musica_utf8(musica-listen)
    musica_icon(musica-listen)
    musica_copy_ffmpeg(musica-listen)
    add_custom_command(TARGET musica-listen POST_BUILD
        COMMAND ${CMAKE_COMMAND} -E copy_if_different ${MUSICA_ONNX_LIBRARY} $<TARGET_FILE_DIR:musica-listen>/${MUSICA_ONNX_NAME}
        COMMAND ${CMAKE_COMMAND} -E copy_if_different ${MUSICA_LISTEN_MODEL} $<TARGET_FILE_DIR:musica-listen>/basic-pitch.onnx)
    if(LINUX)
        target_link_options(musica-listen PRIVATE -static-libstdc++ -static-libgcc)
    endif()

    # Its model is large, so people download it only if they want it: musica models get judge.
    add_executable(musica-judge src/judge/main.cpp src/judge/measure.cpp src/judge/scores.cpp src/listen/runtime.cpp
        src/effects/loudness.cpp src/effects/tone.cpp)
    target_link_libraries(musica-judge PRIVATE musica_media musica_onnx nlohmann_json::nlohmann_json ${CMAKE_DL_LIBS})
    musica_utf8(musica-judge)
    musica_icon(musica-judge)
    add_dependencies(musica-judge musica-listen) # which brings the libraries of both
    if(LINUX)
        target_link_options(musica-judge PRIVATE -static-libstdc++ -static-libgcc)
    endif()
endif()

if(MUSICA_TESTS)
    add_library(musica-test-plugins MODULE tests/plugins/strange.cpp)
    target_link_libraries(musica-test-plugins PRIVATE musica_clap)
    set_target_properties(musica-test-plugins PROPERTIES PREFIX "" SUFFIX ".clap")
    enable_testing()
    include(Catch)
    add_executable(musica-tests tests/libraries_test.cpp tests/audio_file_test.cpp
        tests/engine_test.cpp tests/mix_test.cpp tests/designed_test.cpp tests/effects_test.cpp tests/protocol_test.cpp tests/plugins_test.cpp
        tests/listen_test.cpp src/listen/notes.cpp tests/judge_test.cpp src/judge/measure.cpp)
    target_link_libraries(musica-tests PRIVATE
        musica_engine musica_miniaudio sfizz::static nlohmann_json::nlohmann_json Catch2::Catch2WithMain)
    musica_utf8(musica-tests)
    add_dependencies(musica-tests musica-plugin-host musica-test-plugins)
    target_compile_definitions(musica-tests PRIVATE MUSICA_TEST_PLUGINS="$<TARGET_FILE:musica-test-plugins>")
    musica_copy_ffmpeg(musica-tests)
    catch_discover_tests(musica-tests)
endif()
