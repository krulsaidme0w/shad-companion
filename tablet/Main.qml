pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

ApplicationWindow {
    id: window
    required property var backend
    required property bool tablet
    property var courses: []
    property var activeCourse: null
    property var activeMaterial: null
    property var lesson: null
    property var pdfMaterial: null
    property string source: "local"
    property string pendingCatalog: ""
    property bool catalogUnavailable: false
    property string pendingLesson: ""
    property string errorText: ""
    property string lessonError: ""
    property string pdfPath: ""
    property string pdfTitle: ""
    property string pdfError: ""
    property bool pdfImportPending: false
    property string importStatus: ""
    property bool assistantOpen: false
    property string initialQuestion: ""
    property bool lessonOpen: false
    property bool sessionOpen: false
    property var reviewEntry: null
    property bool reviewingAgenda: false
    property bool loadingNextReview: false
    property bool planOpen: false
    property bool practiceOnLoad: false
    property bool studyOnLoad: false
    property bool practiceOnOpen: false
    readonly property AssistantPanel assistantPanel: assistant.item as AssistantPanel
    readonly property CoursePlanPanel planPanel: preparation.item as CoursePlanPanel
    readonly property LessonSession sessionPanel: lessonSession.item as LessonSession
    readonly property TopicCoursePanel topicPanel: topics.item as TopicCoursePanel
    readonly property int page: pdfPath !== "" ? 4 : assistantOpen ? 3 : sessionOpen ? 6 : lessonOpen ? 2
        : planOpen ? 5 : activeCourse ? (source === "local" ? 7 : 1) : 0
    readonly property real paperScale: tablet && width > 0 ? width / 760 : 1

    title: "SHAD Companion"
    width: tablet ? Screen.width : 680
    height: tablet ? Screen.height : 860
    minimumWidth: tablet ? 0 : 340
    minimumHeight: tablet ? 0 : 480
    visibility: tablet ? Window.FullScreen : Window.Windowed
    color: "#fdfdfb"
    font.family: regularFont.name || "monospace"

    FontLoader { id: regularFont; source: "fonts/SourceCodePro-Regular.ttf" }
    FontLoader { source: "fonts/SourceCodePro-Semibold.ttf" }

    function loadCatalog(mode) {
        if (mode !== source) {
            courses = []
            catalogUnavailable = false
        }
        source = mode
        pendingCatalog = "/api/catalog?source=" + mode
        backend.get(pendingCatalog)
    }

    function selectCourse(course) {
        reviewingAgenda = false
        activeCourse = course
        errorText = ""
        importStatus = ""
    }

    function updateCourseProgress(id, percent) {
        const course = courses.find(item => item.id === id)
        if (course && course.progress_percent !== percent)
            courses = courses.map(item => item === course ? Object.assign({}, item, {progress_percent: percent}) : item)
    }

    function openReview(step) {
        source = "local"
        selectCourse(courses.find(course => course.id === step.course_id)
            || {id: step.course_id, title: step.course_title})
        reviewingAgenda = true
        reviewEntry = step
    }

    function nextReview() {
        if (loadingNextReview)
            return
        loadingNextReview = true
        backend.get("/api/study/agenda")
    }

    function openLesson(material, practice, study) {
        lesson = null
        lessonError = ""
        lessonOpen = true
        practiceOnLoad = !!practice
        studyOnLoad = !!study
        pendingLesson = "/api/courses/" + encodeURIComponent(activeCourse.id)
            + "/lessons/" + encodeURIComponent(material.id)
        backend.get(pendingLesson)
    }

    function ask(material, practice, question) {
        activeMaterial = material
        practiceOnOpen = !!practice
        initialQuestion = question || "Give me a small hint."
        assistantOpen = true
    }

    function goBack() {
        pdfError = ""
        if (assistantOpen) {
            if (!assistantPanel || !assistantPanel.waiting)
                assistantOpen = false
        } else if (sessionOpen) {
            if (!sessionPanel || !sessionPanel.previous())
                sessionOpen = false
        } else if (lessonOpen) {
            lessonOpen = false
            pendingLesson = ""
        } else if (planOpen) {
            if (planPanel && planPanel.selected)
                planPanel.selected = ""
            else
                planOpen = false
        } else if (page === 7 && topicPanel && topicPanel.previous()) {
            return
        } else {
            reviewingAgenda = false
            activeCourse = null
            errorText = ""
        }
    }

    function openPDF(filePath, targetPage, material, title) {
        pdfError = ""
        pdfMaterial = material || null
        pdfPath = filePath
        const subject = material || lesson || activeMaterial || activeCourse
        pdfTitle = title || (subject && subject.title) || "SHAD"
        const options = {
            documentURL: backend.fileURL(filePath), initialPage: targetPage || 1,
            canSend: tablet && backend.nativeImportAvailable()
        }
        if (backend.pdfRendererAvailable()) {
            options.backend = backend
            pdfLoader.setSource("PortablePdfReader.qml", options)
        } else {
            pdfLoader.setSource("PdfReader.qml", options)
        }
    }

    function sendNativePDF() {
        if (pdfImportPending)
            return
        pdfError = backend.queueNativePDF(pdfPath, pdfTitle)
        if (pdfError)
            return
        if (backend.nativeSwitchAvailable()) {
            pdfImportPending = true
            pdfError = "Sending to My Files…"
            backend.post("/api/native/import", {})
        } else {
            Qt.quit()
        }
    }

    function closePDF() {
        if (pdfImportPending)
            return
        backend.cancelPDFRender()
        pdfLoader.source = ""
        pdfPath = ""
        pdfMaterial = null
    }

    Component.onCompleted: {
        importStatus = backend.takeNativeImportStatus()
        loadCatalog("local")
    }

    Shortcut {
        sequence: "Escape"
        onActivated: {
            if (window.page === 4)
                window.closePDF()
            else if (window.page === 0)
                Qt.quit()
            else
                window.goBack()
        }
    }

    StudyClock {
        backend: window.backend
        subject: {
            const material = (window.page === 4 && window.pdfMaterial) || (window.lessonOpen ? window.lesson
                : window.assistantOpen ? window.activeMaterial : null)
            return material ? {
                course_id: material.course_id || "",
                material_id: material.id,
                course_title: window.activeCourse ? window.activeCourse.title : "",
                lesson_title: material.title
            } : null
        }
        mode: window.page === 4 ? "pdf"
            : (window.page === 3 && window.assistantPanel && window.assistantPanel.practice)
              || (window.page === 6 && window.sessionPanel && window.sessionPanel.stage !== "theory")
              ? "practice" : "lesson"
        foreground: Application.state === Qt.ApplicationActive
    }

    Connections {
        target: window.backend
        function onReceived(path, data) {
            if (data?.course_id && path === "/api/study/courses/" + encodeURIComponent(data.course_id) + "/topics")
                window.updateCourseProgress(data.course_id, data.progress_percent)
            if (window.loadingNextReview && path === "/api/study/agenda") {
                window.loadingNextReview = false
                if (data.next)
                    window.openReview(data.next)
                else {
                    window.reviewingAgenda = false
                    window.activeCourse = null
                }
            } else if (window.pdfImportPending && path === "/api/native/import") {
                window.pdfImportPending = false
                window.backend.takeNativeImportStatus()
                window.pdfError = "PDF available in reMarkable My Files."
            } else if (path === window.pendingCatalog) {
                window.pendingCatalog = ""
                window.source = data.source || window.source
                window.courses = data.courses || []
                window.catalogUnavailable = data.offline === true
            } else if (path === window.pendingLesson) {
                window.pendingLesson = ""
                window.lesson = data
                if (window.practiceOnLoad)
                    window.ask(window.lesson, true)
                else if (window.studyOnLoad)
                    window.sessionOpen = true
            }
        }

        function onFailed(path, message) {
            if (window.loadingNextReview && path === "/api/study/agenda") {
                window.loadingNextReview = false
                window.errorText = message
            } else if (window.pdfImportPending && path === "/api/native/import") {
                window.pdfImportPending = false
                window.pdfError = message
            } else if (path === window.pendingCatalog) {
                window.pendingCatalog = ""
                window.catalogUnavailable = true
            } else if (path === window.pendingLesson) {
                window.pendingLesson = ""
                window.lessonError = message
            }
        }
    }

    Item {
        objectName: "studySurface"
        anchors.fill: parent
        clip: true

        Item {
            id: paper
            width: parent.width / window.paperScale
            height: parent.height / window.paperScale
            scale: window.paperScale
            transformOrigin: Item.TopLeft

            ColumnLayout {
                anchors.fill: parent
                anchors.margins: paper.width < 480 ? 20 : 44
                spacing: 14

                RowLayout {
                    Layout.fillWidth: true
                    visible: window.page !== 4
                    Label {
                        Layout.fillWidth: true
                        visible: window.page === 0
                        text: window.source === "demo" && !window.catalogUnavailable ? "Sample Courses" : "Courses"
                        font.pixelSize: paper.width < 480 ? 27 : 35
                        font.weight: Font.DemiBold
                        color: "#1b1b1b"
                        wrapMode: Text.Wrap
                    }
                    PaperButton {
                        visible: window.page > 0
                        leftPadding: 0
                        glyph: "back"
                        text: window.page === 7 ? window.topicPanel ? window.topicPanel.backText : "Courses"
                            : window.page === 1 ? "Courses"
                            : window.page === 2 ? window.planOpen ? "Study Plan" : "Lessons"
                            : window.page === 5 ? window.planPanel && window.planPanel.selected ? "Study Plan" : "Course"
                            : window.page === 6 ? window.sessionPanel ? window.sessionPanel.backText : "Lesson"
                            : "Back"
                        enabled: window.page !== 3 || !window.assistantPanel || !window.assistantPanel.waiting
                        onClicked: window.goBack()
                    }
                    Item { Layout.fillWidth: true; visible: window.page > 0 }
                    PaperButton {
                        objectName: "closeApp"
                        visible: window.tablet
                        glyph: "close"
                        ToolTip.text: "Close SHAD Companion"
                        ToolTip.visible: hovered
                        onClicked: Qt.quit()
                    }
                }

                StackLayout {
                    Layout.fillWidth: true
                    Layout.fillHeight: true
                    Layout.minimumWidth: 0
                    Layout.minimumHeight: 0
                    currentIndex: window.page

                    ColumnLayout {
                        spacing: 0
                        Label {
                            Layout.fillWidth: true
                            Layout.bottomMargin: 10
                            visible: text !== ""
                            text: window.importStatus
                            textFormat: Text.PlainText
                            wrapMode: Text.Wrap
                            color: "#585853"
                            font.pixelSize: 16
                        }
                        Label {
                            visible: window.catalogUnavailable && window.courses.length > 0
                            Layout.fillWidth: true
                            Layout.bottomMargin: 8
                            text: "Offline · Saved courses"
                            font.pixelSize: 15
                            color: "#585853"
                        }

                        Item {
                            visible: window.courses.length === 0
                            Layout.fillWidth: true
                            Layout.fillHeight: true

                            ColumnLayout {
                                anchors.left: parent.left
                                anchors.right: parent.right
                                anchors.verticalCenter: parent.verticalCenter
                                spacing: 8

                                Label {
                                    Layout.fillWidth: true
                                    text: window.catalogUnavailable ? "Courses unavailable"
                                        : window.pendingCatalog ? "Loading courses…" : "No courses yet"
                                    horizontalAlignment: Text.AlignHCenter
                                    wrapMode: Text.Wrap
                                    font.pixelSize: 21
                                    font.weight: Font.DemiBold
                                    color: "#222220"
                                }
                                Label {
                                    visible: window.catalogUnavailable
                                    Layout.fillWidth: true
                                    text: "Connect to Wi-Fi and try again."
                                    horizontalAlignment: Text.AlignHCenter
                                    wrapMode: Text.Wrap
                                    font.pixelSize: 15
                                    color: "#585853"
                                }
                            }
                        }

                        CourseList {
                            Layout.fillWidth: true
                            Layout.fillHeight: true
                            Layout.topMargin: 6
                            visible: window.courses.length > 0
                            courses: window.courses
                            onCourseSelected: course => window.selectCourse(course)
                        }

                        PaperActions {
                            PaperButton {
                                visible: !window.tablet || (window.source === "demo" && !window.catalogUnavailable)
                                text: window.source === "local" ? "Samples" : "My Courses"
                                enabled: window.pendingCatalog === ""
                                onClicked: window.loadCatalog(window.source === "local" ? "demo" : "local")
                            }
                            PaperButton {
                                text: window.pendingCatalog ? "Retrying…" : "Retry"
                                visible: window.catalogUnavailable
                                enabled: window.pendingCatalog === ""
                                filled: window.courses.length === 0
                                onClicked: window.loadCatalog(window.source)
                            }
                        }
                    }

                    CoursePanel {
                        backend: window.backend
                        course: window.activeCourse
                        errorText: window.errorText
                        onAsk: material => window.ask(material)
                        onOpenPDF: (filePath, material) => window.openPDF(filePath, 1, material)
                    }

                    Loader {
                        active: window.lessonOpen
                        sourceComponent: LessonPanel {
                            backend: window.backend
                            lesson: window.lesson
                            errorText: window.lessonError
                            onAsk: material => window.ask(material)
                            onStart: window.sessionOpen = true
                            onOpenPDF: (filePath, title) => window.openPDF(filePath, 1, null, title)
                        }
                    }

                    Loader {
                        id: assistant
                        active: window.assistantOpen
                        sourceComponent: AssistantPanel {
                            backend: window.backend
                            material: window.activeMaterial
                            courseTitle: window.activeCourse ? window.activeCourse.title : ""
                            practice: window.practiceOnOpen
                            initialQuestion: window.initialQuestion
                            onOpenPDF: (filePath, page) => window.openPDF(filePath, page)
                        }
                    }

                    Loader {
                        id: pdfLoader
                        onStatusChanged: {
                            if (status === Loader.Error && window.pdfPath !== "") {
                                if (window.tablet || !window.backend.openPDF(window.pdfPath))
                                    window.pdfError = "PDF saved to " + window.pdfPath
                                window.closePDF()
                            }
                        }
                    }

                    Loader {
                        id: preparation
                        active: window.planOpen
                        sourceComponent: CoursePlanPanel {
                            backend: window.backend
                            course: window.activeCourse
                            onOpenLesson: (id, practice) => window.openLesson({id: id}, practice, !practice)
                            onOpenPDF: (filePath, page, material) => window.openPDF(filePath, page, material)
                        }
                    }

                    Loader {
                        id: lessonSession
                        active: window.sessionOpen
                        sourceComponent: LessonSession {
                            backend: window.backend
                            lesson: window.lesson
                            onOpenPDF: (filePath, page, title) => window.openPDF(filePath, page, null, title)
                            onAsk: question => window.ask(window.lesson, false, question)
                            onCheckKnowledge: window.ask(window.lesson, true)
                        }
                    }

                    Loader {
                        id: topics
                        active: window.source === "local" && !!window.activeCourse
                        sourceComponent: TopicCoursePanel {
                            backend: window.backend
                            courseID: window.activeCourse ? window.activeCourse.id : ""
                            courseTitle: window.activeCourse ? window.activeCourse.title : ""
                            entryStep: window.reviewEntry
                            globalReview: window.reviewingAgenda
                            onEntryOpened: window.reviewEntry = null
                            onNextReview: window.nextReview()
                            onShowPlan: window.planOpen = true
                            onOpenPDF: (filePath, page, title, material) => window.openPDF(filePath, page, material, title)
                        }
                    }
                }

                Label {
                    Layout.fillWidth: true
                    visible: text !== ""
                    text: window.pdfError
                    textFormat: Text.PlainText
                    wrapMode: Text.WrapAnywhere
                }
            }
        }
    }

    Connections {
        target: pdfLoader.item
        ignoreUnknownSignals: true
        function onBack() { window.closePDF() }
        function onSend() { window.sendNativePDF() }
    }
}
