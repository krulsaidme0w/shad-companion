cmake_minimum_required(VERSION 3.21)
project(ShadQtLinuxFb LANGUAGES CXX)

find_package(Qt6 6.10.3 EXACT REQUIRED COMPONENTS
    Core CorePrivate FbSupportPrivate Gui GuiPrivate InputSupportPrivate
)

add_library(qlinuxfb MODULE
    source/main.cpp
    source/qlinuxfbintegration.cpp
    source/qlinuxfbintegration.h
    source/qlinuxfbscreen.cpp
    source/qlinuxfbscreen.h
)
set_target_properties(qlinuxfb PROPERTIES
    AUTOMOC ON
    CXX_VISIBILITY_PRESET hidden
    VISIBILITY_INLINES_HIDDEN ON
)
target_compile_features(qlinuxfb PRIVATE cxx_std_17)
target_compile_definitions(qlinuxfb PRIVATE QT_NO_FOREACH)
target_link_options(qlinuxfb PRIVATE -Wl,--no-undefined)
target_link_libraries(qlinuxfb PRIVATE
    Qt6::Core Qt6::CorePrivate Qt6::FbSupportPrivate
    Qt6::Gui Qt6::GuiPrivate Qt6::InputSupportPrivate
)
