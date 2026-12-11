pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import QtQuick.Window
import "../../tablet" as UI

UI.Main {
    id: preview
    width: 760
    height: 1014
    tablet: true
    visibility: Window.Windowed
    backend: fixture

    readonly property var course: ({id: "shad-foundations", title: "SHAD Math Foundations", progress_percent: 8})
    readonly property string worksheetPrompt: "Докажи, что для любого целого n ≥ 0 число 7ⁿ − 1 делится на 6."
    readonly property var topic: ({
        id: "induction", title: "Индукция и контрпримеры", total: 2, solved: 0,
        theory_worksheet: "sample-theory", extra_practice: true, practice_worksheet: "sample-practice",
        definition: "Для доказательства по индукции установи P(0) и для каждого k ≥ 0 докажи переход P(k) ⇒ P(k + 1).",
        theory: "Проверка нескольких случаев подсказывает гипотезу. Доказательство связывает соседние случаи или находит общий аргумент.",
        example: "Сумма первых n нечётных чисел равна n². База n = 1 верна. Если сумма равна k², то добавление 2k + 1 даёт (k + 1)².",
        tasks: [
            {id: "divisibility", origin: "practice", prompt: preview.worksheetPrompt},
            {id: "counterexample", origin: "practice",
                prompt: "Опровергни или докажи: если a² делится на 8, то a делится на 8. Сформулируй и докажи точное условие на целое a, при котором 8 делит a²."}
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
                response = {source: "local", courses: [preview.course]}
                break
            case "/api/courses/shad-foundations":
                response = preview.course
                break
            case "/api/study/courses/shad-foundations/topics":
                response = {
                    course_id: preview.course.id,
                    progress_percent: 8,
                    study_next: {topic_id: "induction", title: preview.topic.title},
                    review_count: 1,
                    next: {topic_id: "sets"},
                    topics: [
                        {id: "sets", title: "Множества и кванторы", lesson_title: "Proof and Sets", progress_percent: 100},
                        {id: "induction", title: preview.topic.title, lesson_title: "Proof and Sets", progress_percent: 0},
                        {id: "domain", title: "Функция, область определения и значения", lesson_title: "Functions", progress_percent: 0},
                        {id: "preimage", title: "Образ, прообраз и композиция", lesson_title: "Functions", progress_percent: 0},
                        {id: "inverse", title: "Инъекция, сюръекция и обратная функция", lesson_title: "Functions", progress_percent: 0},
                        {id: "limits", title: "Последовательности и предел", lesson_title: "Real Analysis", progress_percent: 0},
                        {id: "series", title: "Ряды и частичные суммы", lesson_title: "Real Analysis", progress_percent: 0},
                        {id: "continuity", title: "Непрерывность и компактный отрезок", lesson_title: "Real Analysis", progress_percent: 0},
                        {id: "derivative", title: "Производная, Лагранж и Тейлор", lesson_title: "Real Analysis", progress_percent: 0}
                    ]
                }
                break
            case "/api/study/courses/shad-foundations/topics/induction":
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
                if (preview.page !== 0 || preview.courses.length !== 1) {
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
                    sheet.active = true
                    capturing = false
                })
                break
            case 5:
                preview.capture("worksheet", Qt.quit)
                break
            }
        }
    }
}
