cmake_minimum_required(VERSION 3.21)
project(ShadCompanion LANGUAGES CXX)

find_package(Qt6 6.5 REQUIRED COMPONENTS Quick QuickControls2 Network)
qt_standard_project_setup(REQUIRES 6.5)

qt_add_executable(shad-companion main.cpp backend.cpp backend.h studypacket.cpp studypacket.h)
qt_add_qml_module(shad-companion
    URI ShadCompanion
    VERSION 1.0
    QML_FILES
        Main.qml PaperButton.qml PaperIcon.qml PaperActions.qml PaperRow.qml PageTurns.qml MathLabel.qml
        CourseList.qml CoursePanel.qml CoursePlanPanel.qml LessonPanel.qml LessonSession.qml
        TopicCoursePanel.qml TopicWorkPanel.qml TopicDocuments.qml TopicProblemRow.qml
        AssistantPanel.qml StudyClock.qml PortablePdfReader.qml PdfToolbar.qml
    RESOURCES fonts/SourceCodePro-Regular.ttf fonts/SourceCodePro-Semibold.ttf fonts/OFL.txt
)
target_link_libraries(shad-companion PRIVATE Qt6::Quick Qt6::QuickControls2 Qt6::Network)

# Load the viewer only if QtQuick.Pdf is available on the target.
qt_add_resources(shad-companion pdf_reader PREFIX "/qt/qml/ShadCompanion" FILES PdfReader.qml)
