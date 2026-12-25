# Third-party libraries for the audio engine, pinned to exact versions.
# Licences and reasons: docs/dependencies.md
include(FetchContent)

# Gets one file. A server can be busy for a moment, so it tries a few times.
function(musica_download url to sum)
    foreach(wait 2 5 15 30 0)
        file(DOWNLOAD ${url} ${to} STATUS status)
        list(GET status 0 failed)
        if(NOT failed)
            file(SHA256 ${to} got)
            if(got STREQUAL sum)
                return()
            endif()
            set(status "it has the wrong checksum, ${got}")
        endif()
        file(REMOVE ${to})
        message(STATUS "${url}: ${status}")
        execute_process(COMMAND ${CMAKE_COMMAND} -E sleep ${wait})
    endforeach()
    message(FATAL_ERROR "Cannot download ${url}")
endfunction()

# Speakers, reading and writing audio files. MIT-0 or public domain.
FetchContent_Declare(miniaudio
    URL https://github.com/mackron/miniaudio/archive/877ea4a7c2601c7b0f2a44e83dfac42e6470fea6.tar.gz # 0.11.26
    URL_HASH SHA256=b142cefa199ec27cfe77c5da7514d4a82fdc208444dd0abef947efeada14b60d
    SOURCE_SUBDIR do-not-use-its-cmake)

# Plays SFZ instruments. BSD-2-Clause. No release since 1.2.3 (January 2024),
# so this is a commit from 2026-12-23. Its own libraries are pinned below.
FetchContent_Declare(sfizz
    URL https://github.com/sfztools/sfizz/archive/d55c5384341e2b92f0f56e00f3d346438b7647c3.tar.gz
    URL_HASH SHA256=36ebcec012572182ae9e25c32a804ee35794b3cd3e807ca2f70c7bab358d7a06
    EXCLUDE_FROM_ALL)

# Reads the music sent by the Go program. MIT.
FetchContent_Declare(json
    URL https://github.com/nlohmann/json/archive/55f93686c01528224f448c19128836e7df245f72.tar.gz # 3.12.0
    URL_HASH SHA256=67f4cdd9ca930c9c1e130af4a437c7fc98fab77a2846fc2d2a14b4943831f8ef
    EXCLUDE_FROM_ALL)

# The interface between programs for music and their plugins. Only headers. MIT.
FetchContent_Declare(clap
    URL https://github.com/free-audio/clap/archive/e0657772aac32bb40ab383d9bc2e342ee77aab6a.tar.gz # 1.2.11
    URL_HASH SHA256=7e054f79b865752e217165485aa00adfed2b075bb8ec99bac82596d19cf46a3b
    SOURCE_SUBDIR do-not-use-its-cmake)

# sfizz would download these itself by version tag, which its owner could move.
# Fetch the same code by exact commit and checksum, and give it to sfizz.
# When updating sfizz, compare with its cmake/SfizzDeps.cmake and
# external/st_audiofile/CMakeLists.txt.
function(musica_pin_for_sfizz name repo commit sha256)
    FetchContent_Declare(pinned_${name}
        URL https://github.com/${repo}/archive/${commit}.tar.gz
        URL_HASH SHA256=${sha256}
        SOURCE_SUBDIR do-not-use-its-cmake)
    FetchContent_MakeAvailable(pinned_${name})
    string(TOLOWER pinned_${name} lower)
    set(CPM_${name}_SOURCE ${${lower}_SOURCE_DIR} PARENT_SCOPE)
endfunction()
musica_pin_for_sfizz(absl abseil/abseil-cpp # 20260817.0
    2065f4ded0558c6f89fee67c8e5228feb4eb960e
    7f4240fe135c0b0dcdd2efa664f1393b1da7e25031e17560515f452182aa0c5e)
musica_pin_for_sfizz(SIMDE simd-everywhere/simde # 0.8.2
    71fd833d9666141edcd1d3c109a80e228303d8d7
    72b2c14a487560b7eb203795f2c2fead5c7499662e639944cca2a9bb19f09029)
musica_pin_for_sfizz(pugixml zeux/pugixml # 1.15
    ee86beb30e4973f5feffe3ce63bfa4fbadf72f38
    51c102d4187fac99daa38af281b0772c5e6c586f65004cdc63f8f2e011a21492)
musica_pin_for_sfizz(WavPack dbry/WavPack # 5.9.0
    5803634a030e2a11dba602ba057b89cc34486c67
    4edfbb4e79815f4f45ecbde7125fde2bd8f5dbdb9b050c17d4f35cfd0549c62d)
musica_pin_for_sfizz(dr_libs mackron/dr_libs # commit used by sfizz
    e4a7765e598e9e54dc0f520b7e4416359bee80cc
    605b811a714e1e98717f6986dc9afe3b8fb65399b3b471e5e3ac41bd16fa05d3)
musica_pin_for_sfizz(libaiff sfztools/libaiff # commit used by sfizz
    78864a4a2e769e426be8cfd78ae7f5f72e236c33
    a0db06448a9cf8de4df08f40d7ad7169c73e97b78a4477feb31dfbd2662277df)

set(SFIZZ_JACK OFF CACHE BOOL "" FORCE)
set(SFIZZ_RENDER OFF CACHE BOOL "" FORCE)
set(SFIZZ_UNRANDOMIZE OFF CACHE BOOL "" FORCE)
set(SFIZZ_SHARED OFF CACHE BOOL "" FORCE)
set(ENABLE_LTO OFF CACHE BOOL "" FORCE)
set(ABSL_MSVC_STATIC_RUNTIME ON CACHE BOOL "" FORCE) # like the rest of the engine
set(JSON_BuildTests OFF CACHE INTERNAL "")

FetchContent_MakeAvailable(miniaudio sfizz json clap)
add_library(musica_clap INTERFACE)
target_include_directories(musica_clap SYSTEM INTERFACE ${clap_SOURCE_DIR}/include)

enable_language(C)
add_library(musica_miniaudio STATIC ${miniaudio_SOURCE_DIR}/miniaudio.c)
target_include_directories(musica_miniaudio SYSTEM PUBLIC ${miniaudio_SOURCE_DIR})
if(UNIX)
    find_package(Threads REQUIRED)
    target_link_libraries(musica_miniaudio PUBLIC Threads::Threads ${CMAKE_DL_LIBS} m)
endif()

# Reads and writes MP3, AAC, Opus, FLAC and other formats.
# LGPL: use it only as separate shared libraries, never linked statically, and
# never use a build made with --enable-gpl. A test checks this.
set(MUSICA_FFMPEG_ROOT "" CACHE PATH "Folder of an LGPL shared FFmpeg build (include, lib, bin)")
if(NOT MUSICA_FFMPEG_ROOT)
    set(build https://github.com/FFmpeg-Builds/FFmpeg-Builds/releases/download/autobuild-2026-11-30-12-45/ffmpeg-n9.1-7-gb19b76de55)
    if(WIN32 AND CMAKE_SYSTEM_PROCESSOR MATCHES "ARM64")
        set(file winarm64-lgpl-shared-9.1.zip)
        set(sum 91171f33f07b04caa67289f8b84f95f67f33ced6a508def30188d635eb081a8e)
    elseif(WIN32)
        set(file win64-lgpl-shared-9.1.zip)
        set(sum 6a8af335105d39a89a4314b03d913e5e2d37a54301ba3c88e9d4a02b04fdced7)
    elseif(LINUX AND CMAKE_SYSTEM_PROCESSOR MATCHES "aarch64|arm64")
        set(file linuxarm64-lgpl-shared-9.1.tar.xz)
        set(sum db3966c106193787308e1fcbdd3d5357f837c1fc51c3d48c2275fcc912ea9f59)
    elseif(LINUX)
        set(file linux64-lgpl-shared-9.1.tar.xz)
        set(sum aa4a7da5ba80ffa819dd4eed785a40a5b3e28b513d72e48670208ec8f2afbbfc)
    else()
        message(FATAL_ERROR "Set MUSICA_FFMPEG_ROOT to an LGPL shared build of FFmpeg 9.1")
    endif()
    FetchContent_Declare(ffmpeg URL ${build}-${file} URL_HASH SHA256=${sum})
    FetchContent_MakeAvailable(ffmpeg)
    set(MUSICA_FFMPEG_ROOT ${ffmpeg_SOURCE_DIR})
endif()

add_library(musica_ffmpeg INTERFACE)
target_include_directories(musica_ffmpeg SYSTEM INTERFACE ${MUSICA_FFMPEG_ROOT}/include)
foreach(part avformat avcodec swresample avutil)
    find_library(MUSICA_${part} ${part} PATHS ${MUSICA_FFMPEG_ROOT}/lib NO_DEFAULT_PATH REQUIRED)
    target_link_libraries(musica_ffmpeg INTERFACE ${MUSICA_${part}})
endforeach()

# Puts the FFmpeg libraries beside the program, so that both can be moved together.
function(musica_copy_ffmpeg target)
    set(files "")
    foreach(part avformat avcodec swresample avutil)
        if(WIN32)
            file(GLOB found ${MUSICA_FFMPEG_ROOT}/bin/${part}-*.dll)
        else()
            file(GLOB found ${MUSICA_FFMPEG_ROOT}/lib/lib${part}.so.* ${MUSICA_FFMPEG_ROOT}/lib/lib${part}.*.dylib)
            list(FILTER found INCLUDE REGEX "(\\.so\\.[0-9]+|${part}\\.[0-9]+\\.dylib)$") # the name that programs ask for
        endif()
        list(APPEND files ${found})
    endforeach()
    if(APPLE)
        set_target_properties(${target} PROPERTIES BUILD_RPATH "@loader_path" BUILD_WITH_INSTALL_RPATH OFF)
    elseif(UNIX)
        set_target_properties(${target} PROPERTIES BUILD_RPATH_USE_ORIGIN ON BUILD_RPATH "$ORIGIN")
        target_link_options(${target} PRIVATE -Wl,--disable-new-dtags) # also for what the libraries need
    endif()
    add_custom_command(TARGET ${target} POST_BUILD
        COMMAND ${CMAKE_COMMAND} -E copy_if_different ${files} $<TARGET_FILE_DIR:${target}>)
endfunction()

# Draws sheet music. LGPL-3.0: it is a program of its own, which musica starts, never a part of
# ours. Only what Musica needs is built: MusicXML in, SVG out.
option(MUSICA_VEROVIO "Build Verovio, which draws sheet music" ON)
if(MUSICA_VEROVIO)
    include(ExternalProject)
    set(verovio_flags -DCMAKE_BUILD_TYPE=Release
        -DCMAKE_C_COMPILER=${CMAKE_C_COMPILER} -DCMAKE_CXX_COMPILER=${CMAKE_CXX_COMPILER}
        -DCMAKE_POLICY_DEFAULT_CMP0091=NEW -DCMAKE_MSVC_RUNTIME_LIBRARY=MultiThreaded)
    foreach(part HUMDRUM ABC PAE GABC MXL EDIT)
        list(APPEND verovio_flags -DNO_${part}_SUPPORT=ON)
    endforeach()
    if(LINUX)
        list(APPEND verovio_flags "-DCMAKE_EXE_LINKER_FLAGS=-static-libstdc++ -static-libgcc")
    endif()
    ExternalProject_Add(verovio
        URL https://github.com/rism-digital/verovio/archive/7b6b58d8201a1f42245a09f20c024806bd9ae6ec.tar.gz # 6.5.0
        URL_HASH SHA256=597a487a31a8bff21a162eb0ebcec481636789769421226558d89d20381f5385
        SOURCE_DIR ${CMAKE_BINARY_DIR}/_deps/verovio-src
        BINARY_DIR ${CMAKE_BINARY_DIR}/_deps/verovio-build
        SOURCE_SUBDIR cmake
        CMAKE_ARGS ${verovio_flags}
        # Its own build writes this file from git, which an archive does not have.
        PATCH_COMMAND ${CMAKE_COMMAND} -E echo "#define GIT_COMMIT \"\"" > <SOURCE_DIR>/include/vrv/git_commit.h
        INSTALL_COMMAND ${CMAKE_COMMAND} -E copy_if_different
            <BINARY_DIR>/verovio${CMAKE_EXECUTABLE_SUFFIX} ${CMAKE_BINARY_DIR}
        COMMAND ${CMAKE_COMMAND} -E copy_directory <SOURCE_DIR>/data ${CMAKE_BINARY_DIR}/verovio-data
        USES_TERMINAL_BUILD ON)

    # Fonts that look handwritten, for notes and for words. SIL Open Font License.
    set(hand ${CMAKE_BINARY_DIR}/verovio-data/hand)
    ExternalProject_Add(petaluma
        URL https://github.com/steinbergmedia/petaluma/archive/95d295f722128cfc8521c2899366615732896373.tar.gz # 1.065
        URL_HASH SHA256=05f34063ac045f6ed18361d9180bb4cad8a3a443596d0c9a42ae74121b7aa6f7
        SOURCE_DIR ${CMAKE_BINARY_DIR}/_deps/petaluma-src
        CONFIGURE_COMMAND ""
        BUILD_COMMAND ""
        INSTALL_COMMAND ${CMAKE_COMMAND} -E make_directory ${hand}
        COMMAND ${CMAKE_COMMAND} -E copy_if_different
            <SOURCE_DIR>/redist/otf/Petaluma.otf <SOURCE_DIR>/redist/otf/PetalumaScript.otf ${hand}
        COMMAND ${CMAKE_COMMAND} -E copy_if_different
            <SOURCE_DIR>/redist/petaluma_metadata.json ${hand}/Petaluma_metadata.json
        DEPENDS verovio)
endif()

# Finds the notes in a recording, for musica import. musica-listen is a program of its own.
option(MUSICA_LISTEN "Build musica-listen, which writes down the notes of a recording" ON)
if(MUSICA_LISTEN)
    # Runs the model. MIT. Versions from 1.29 on send reports about their use to Microsoft over the
    # internet, so stay below them, or build one without reports. docs/dependencies.md has more.
    set(version 1.28.3)
    set(library lib/libonnxruntime.so.${version})
    if(WIN32 AND CMAKE_SYSTEM_PROCESSOR MATCHES "ARM64")
        set(system win-arm64)
        set(sum 76d5e5a23fb7fdbc2ca0c3214bad1b58b2a41016c7052e74e60ed8004bea71b1)
    elseif(WIN32)
        set(system win-x64)
        set(sum 1d6fab48e85f948436af7c8c971d2c145cf224e2c444755dec894f8b0de11a83)
    elseif(LINUX AND CMAKE_SYSTEM_PROCESSOR MATCHES "aarch64|arm64")
        set(system linux-aarch64)
        set(sum 6c6b1ae96d7b0be9f555092857c6a4f2b0b5587a5298d732d9e52e8253038ce7)
    elseif(LINUX)
        set(system linux-x64)
        set(sum db14e4863bd37893fc59729d986ab2a0d043d10b7d44da1913c4982b7e3d009c)
    elseif(APPLE AND CMAKE_SYSTEM_PROCESSOR MATCHES "arm64")
        set(system osx-arm64)
        set(sum c436bd9f47dbce6f6311ccc21de97f829b3c862c09d24aa321958cb72f0a1d32)
        set(library lib/libonnxruntime.${version}.dylib)
    else()
        message(STATUS "There is no ONNX Runtime for this computer, so musica import cannot read recordings")
        set(MUSICA_LISTEN OFF)
    endif()
endif()
if(MUSICA_LISTEN)
    set(ending tgz)
    set(MUSICA_ONNX_NAME libonnxruntime${CMAKE_SHARED_LIBRARY_SUFFIX})
    if(WIN32)
        set(ending zip)
        set(library lib/onnxruntime.dll)
        set(MUSICA_ONNX_NAME onnxruntime.dll)
    endif()
    set(name onnxruntime-${system}-${version})
    set(places ${CMAKE_BINARY_DIR}/_deps)
    set(MUSICA_ONNX_LIBRARY ${places}/onnxruntime-src/${name}/${library})
    if(NOT EXISTS ${MUSICA_ONNX_LIBRARY})
        musica_download(https://github.com/microsoft/onnxruntime/releases/download/v${version}/${name}.${ending}
            ${places}/${name}.${ending} ${sum})
        # Only what is needed: the files for debuggers are 400 MB.
        file(ARCHIVE_EXTRACT INPUT ${places}/${name}.${ending} DESTINATION ${places}/onnxruntime-src
            PATTERNS "${name}/include/*.h" "${name}/${library}" "${name}/LICENSE" "${name}/ThirdPartyNotices.txt")
        file(COPY ${places}/onnxruntime-src/${name}/LICENSE ${places}/onnxruntime-src/${name}/ThirdPartyNotices.txt
            DESTINATION ${places}/onnxruntime-src)
        file(REMOVE ${places}/${name}.${ending})
    endif()
    add_library(musica_onnx INTERFACE) # only the headers: musica-listen opens the library by itself
    target_include_directories(musica_onnx SYSTEM INTERFACE ${places}/onnxruntime-src/${name}/include)

    # The model of Basic Pitch 0.4.0, by Spotify, which knows how notes sound. Apache-2.0.
    foreach(file
            basic_pitch/saved_models/icassp_2022/nmp.onnx=2c3c1d144bfa61ad236e92e169c13535c880469a12a047d4e73451f2c059a0ec
            LICENSE=929c910bae2152fa87199a5d0660e09263419b7eee6d4b301d05ee2aaf211c37
            NOTICE=b810e55c0e3b520fabb45fc2ccc74880187bf84e309971968541cc812dcde905)
        string(REPLACE "=" ";" file ${file})
        list(GET file 0 from)
        list(GET file 1 sum)
        cmake_path(GET from FILENAME to)
        set(place ${places}/basic-pitch-src/${to})
        set(got "")
        if(EXISTS ${place})
            file(SHA256 ${place} got)
        endif()
        if(NOT got STREQUAL sum)
            musica_download(https://raw.githubusercontent.com/spotify/basic-pitch/9991303bba609a3b93089d13ec80d1d495083596/${from}
                ${place} ${sum})
        endif()
    endforeach()
    set(MUSICA_LISTEN_MODEL ${places}/basic-pitch-src/nmp.onnx)
endif()

if(MUSICA_TESTS)
    # Test runner, with sound-friendly comparisons and speed measurements. Boost 1.0.
    FetchContent_Declare(Catch2
        URL https://github.com/catchorg/Catch2/archive/08092139210881f01a34e60c5f2fd6afa0ea4024.tar.gz # 3.16.1
        URL_HASH SHA256=c66daf9f31712f673ebdffb074c90b5d7e61ea50adc6a1d2db95e798af027940
        EXCLUDE_FROM_ALL)
    FetchContent_MakeAvailable(Catch2)
    list(APPEND CMAKE_MODULE_PATH ${catch2_SOURCE_DIR}/extras)
endif()
