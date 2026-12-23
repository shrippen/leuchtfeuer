# Sendspin-Empfänger auf der offiziellen Bibliothek sendspin-cpp. Gebaut mit tools/build-sendspin.sh, das die
# Bibliothek als SENDSPIN_CPP_DIR übergibt.
cmake_minimum_required(VERSION 3.16)
project(sendspin_player LANGUAGES C CXX)
set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)

# nur die Rollen, die der Lautsprecher braucht
foreach(role CONTROLLER COLOR ARTWORK VISUALIZER SOURCE)
  set(SENDSPIN_ENABLE_${role} OFF CACHE BOOL "" FORCE)
endforeach()
add_subdirectory(${SENDSPIN_CPP_DIR} sendspin-cpp EXCLUDE_FROM_ALL)

add_executable(sendspin-player main.cpp alsa_out.cpp bus.cpp ${SENDSPIN_CPP_DIR}/examples/common/file_persistence_provider.cpp)
target_include_directories(sendspin-player PRIVATE ${SENDSPIN_CPP_DIR}/examples/common)
target_compile_options(sendspin-player PRIVATE -Wall -Wextra)
target_link_libraries(sendspin-player PRIVATE sendspin ${CMAKE_DL_LIBS})
