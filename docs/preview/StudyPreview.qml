pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import "../../tablet" as UI

UI.Main {
    id: preview
    width: 620
    height: 828
    tablet: false
    backend: fixture

    readonly property var course: ({id: "functions", title: "Working with Functions", materials: [], progress_percent: 25})
    readonly property string worksheetPrompt: "Show that squaring is one-to-one on [0, ∞)."
    readonly property var topic: ({
        id: "one-to-one", title: "One-to-One Functions", total: 4, solved: 1,
        theory_worksheet: "sample-theory",
        book_practice: true, practice_worksheet: "sample-practice",
        theory: "A function is one-to-one if equal outputs imply equal inputs.",
        example: "If 3a + 2 = 3b + 2, subtract 2 and divide by 3. This gives a = b.",
        tasks: [
            {id: "definition", origin: "quiz", prompt: "What must be true if f is one-to-one and f(a) = f(b)?",
                choices: ["a = b", "a = 0", "b = 0"]},
            {id: "linear", origin: "practice", prompt: "Prove that x ↦ 5x − 1 is one-to-one.", solved: true,
                attempts: [{correct: true, phase: "review", feedback: "You showed that equal outputs force equal inputs."}]},
            {id: "square", origin: "practice", prompt: preview.worksheetPrompt},
            {id: "counterexample", origin: "practice", prompt: "Find two real inputs with the same square."}
        ]
    })

    QtObject {
        id: fixture
        signal received(string path, var data)
        signal failed(string path, string message)
        signal fileSaved(string path, string filePath)
        signal mathFormatted(string source, int fontSize, int width, string html)
        function takeNativeImportStatus() { return "" }
        function latestReviewedPDF(course, topic, task) { return "" }
        function nativeSwitchAvailable() { return true }
        function get(path) {
            let response
            switch (path) {
            case "/api/catalog?source=demo":
            case "/api/catalog?source=local":
                response = {courses: [{id: "proofs", title: "Proof Techniques", progress_percent: 0}, preview.course]}
                break
            case "/api/courses/functions":
                response = preview.course
                break
            case "/api/study/courses/functions/topics":
                response = {
                    course_id: "functions",
                    progress_percent: 25,
                    study_next: {topic_id: "one-to-one", title: "One-to-One Functions"},
                    review_count: 1,
                    next: {topic_id: "domains"},
                    topics: [
                        {id: "domains", title: "Domains and Images", lesson_title: "Functions", progress_percent: 100},
                        {id: "one-to-one", title: preview.topic.title, lesson_title: "Functions", progress_percent: 25},
                        {id: "images", title: "Images of Sets", lesson_title: "Functions", progress_percent: 0},
                        {id: "inverses", title: "Inverse Functions", lesson_title: "Composition and Inverses"},
                        {id: "composition", title: "Composing Maps", lesson_title: "Composition and Inverses"},
                        {id: "restrictions", title: "Restricting a Domain", lesson_title: "Composition and Inverses"}
                    ]
                }
                break
            case "/api/study/courses/functions/topics/one-to-one":
                response = preview.topic
                break
            default:
                console.error("Unexpected preview request:", path)
                Qt.exit(1)
                return
            }
            const data = response
            Qt.callLater(() => received(path, data))
        }
    }

    readonly property Item surface: contentItem.children.find(child => child.objectName === "studySurface") ?? null

    Rectangle {
        parent: preview.surface
        anchors.fill: parent
        color: preview.color
        z: -1
    }

    Loader {
        id: sheet
        parent: preview.surface
        anchors.fill: parent
        active: false
        sourceComponent: WorksheetPreview { prompt: preview.worksheetPrompt }
    }

    function capture(name, next) {
        const started = surface && surface.grabToImage(result => {
            if (!result.saveToFile("build/preview/" + name + ".png")) {
                Qt.exit(1)
                return
            }
            next()
        })
        if (!started)
            Qt.exit(1)
    }

    Timer {
        interval: 180
        running: true
        repeat: true
        property int state: 0
        property bool capturing: false
        onTriggered: {
            if (capturing)
                return
            capturing = true
            switch (state++) {
            case 0:
                preview.loadCatalog("local")
                capturing = false
                break
            case 1:
                if (preview.page !== 0 || preview.courses.length !== 2) {
                    Qt.exit(1)
                    return
                }
                preview.capture("library", () => {
                    preview.selectCourse(preview.course)
                    capturing = false
                })
                break
            case 2:
                if (!preview.topicPanel?.summary.study_next) {
                    Qt.exit(1)
                    return
                }
                preview.capture("course", () => {
                    preview.topicPanel.openTopic(preview.topic.id)
                    capturing = false
                })
                break
            case 3:
                if (preview.topicPanel?.workPanel?.topic.id !== preview.topic.id) {
                    Qt.exit(1)
                    return
                }
                preview.capture("topic", () => {
                    preview.topicPanel.workPanel.nextSection()
                    capturing = false
                })
                break
            case 4:
                preview.capture("practice", () => {
                    preview.topicPanel.workPanel.openQuizQuestion(0)
                    capturing = false
                })
                break
            case 5:
                preview.capture("quiz", () => {
                    sheet.active = true
                    capturing = false
                })
                break
            case 6:
                preview.capture("worksheet", Qt.quit)
                break
            }
        }
    }
}
