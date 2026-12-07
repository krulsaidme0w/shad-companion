pragma ComponentBehavior: Bound
import QtQuick

QtObject {
    id: documents
    required property var backend
    required property var topic
    required property string topicPath
    required property string courseID
    required property string courseTitle
    required property var task
    required property var result
    required property string phase
    required property bool taskActive
    required property bool studyRequestPending
    required property bool globalReview

    signal openPDF(string filePath, int page, string title)
    signal worksheetResult(var task, var result, string phase)
    signal keyboardRequired(bool required)
    signal message(string text)
    signal practiceNoteOpened(string key)

    property string nativeStatus: ""
    property string readinessPath: ""
    property bool nativeReady: false
    property bool watchingWorksheet: false
    property bool sendAfterReadiness: false
    property string pending: ""
    property string topicSheetKey: ""
    property string topicSheetKind: ""
    property string topicSheetReadiness: ""
    readonly property bool busy: pending !== "" || sendAfterReadiness || topicSheetReadiness !== ""
    readonly property bool checkingReadiness: readinessPath !== ""
    readonly property string worksheetKey: result ? result.worksheet_key || "" : task ? task.worksheet_key || "" : ""
    readonly property bool nativeWorksheet: worksheetKey !== ""
        && (task?.choices?.length || 0) <= 4 && backend.nativeSwitchAvailable()

    function resetForTask() {
        watchingWorksheet = false
        readinessPath = ""
        sendAfterReadiness = false
        nativeReady = false
        nativeStatus = ""
    }

    function resumeWorksheet() {
        const handoff = currentHandoff()
        if (handoff) {
            if (pickUpWorksheet(topic))
                return
            if (handoff.worksheet === task.worksheet_key)
                watchingWorksheet = true
            else
                clearHandoff()
        }
        if (nativeWorksheet)
            checkWorksheetReady(false)
    }

    function currentHandoff() {
        const handoff = backend.worksheetHandoff
        return handoff && task && handoff.course_id === courseID && handoff.topic_id === topic.id
            && handoff.task_id === task.id ? handoff : null
    }

    function clearHandoff() {
        if (currentHandoff())
            backend.setWorksheetHandoff({})
    }

    function pickUpWorksheet(data) {
        const handoff = currentHandoff()
        if (!taskActive || !handoff || busy || studyRequestPending)
            return false
        const latest = data.tasks.find(item => item.id === task.id)
        const attempts = latest ? latest.attempts || [] : []
        const baseline = attempts.findIndex(item => item.exercise_id === handoff.previous_id)
        const attempt = attempts.slice(baseline + 1).reverse().find(item => item.worksheet_key === handoff.worksheet)
        if (!attempt || attempt.exercise_id === result?.exercise_id)
            return false
        watchingWorksheet = false
        message("")
        worksheetResult(latest, Object.assign({}, attempt, {
            skill: latest.skill, review_at: latest.review_at, skills: data.skills, practice_id: data.practice_id,
            exam_evidence: data.exam_evidence, next: attempt.correct && !attempt.assisted ? "practice" : "theory"
        }), attempt.phase || handoff.phase)
        return true
    }

    function checkWorksheetReady(send) {
        message("")
        sendAfterReadiness = send
        readinessPath = "/api/native/ready?worksheet=" + encodeURIComponent(worksheetKey)
        backend.get(readinessPath)
    }

    function sendWorksheet(existingName) {
        if (result && !existingName) {
            message("Could not find the saved worksheet in My Files.")
            return
        }
        const number = topic.tasks.findIndex(item => item.id === task.id) + 1
        const choices = task.choices?.length ? task.choices : null
        const label = task.label || ((choices ? "Quiz " : "Problem ") + number)
        const title = topic.title + " · " + label
        worksheet(title, task.prompt, task.id, worksheetKey, choices, existingName)
    }

    function worksheet(title, content, taskID, nativeKey, choices, existingName) {
        if (nativeKey && existingName) {
            rememberWorksheet(nativeKey, taskID)
            openNativeWorksheet()
            return
        }
        const packet = {title: title, course: courseTitle, homework: content,
            worksheet: choices ? "quiz" : taskID ? "exercise" : "notes",
            artifact_course: courseID, artifact_topic: topic.id, artifact_task: taskID || ""}
        if (choices) {
            packet.choices = choices
            packet.heading = topic.title
            packet.origin = "Theory Quiz"
        }
        const file = backend.saveStudyPacket(packet)
        if (!file) {
            message("Could not build the PDF.")
        } else if (nativeKey) {
            const error = backend.queueNativePDF(file, title, nativeKey)
            message(error)
            if (!error) {
                rememberWorksheet(nativeKey, taskID)
                pending = "/api/native/import"
                message("Sending worksheet to My Files…")
                backend.post(pending, {})
            }
        } else {
            openPDF(file, 1, title)
        }
    }

    function openTheory() {
        const key = topic.theory_worksheet
        if (!key || !backend.nativeSwitchAvailable()) {
            makeTheorySheet("")
            return
        }
        openTopicSheet(key, "theory")
    }

    function openPracticeNote() {
        openTopicSheet(topic.practice_worksheet, "practice-note")
    }

    function openTopicSheet(key, kind) {
        topicSheetKey = key
        topicSheetKind = kind
        topicSheetReadiness = "/api/native/ready?worksheet=" + encodeURIComponent(key)
        message(kind === "practice-note" ? "Opening practice note…" : "Opening theory sheet…")
        backend.get(topicSheetReadiness)
    }

    function openNativeTopicSheet() {
        pending = "/api/native/open-worksheet"
        const request = {worksheet: topicSheetKey, window: backend.nativeWindowKey(), course: courseID, topic: topic.id}
        if (topicSheetKind === "practice-note")
            request.practice_note = true
        backend.post(pending, request)
    }

    function makePracticeNote() {
        const title = topic.title + " · Practice Note"
        const packet = {title: title, course: courseTitle, worksheet: "notes",
            homework: "Write what you want to practice.",
            artifact_course: courseID, artifact_topic: topic.id, artifact_task: "practice-note"}
        sendTopicSheet(title, packet, topicSheetKey)
    }

    function makeTheorySheet(key) {
        const title = topic.title + " · Theory"
        const parts = [
            topic.definition ? "Definition\n" + topic.definition : "",
            topic.theory,
            topic.derivation ? "Derivation\n" + topic.derivation : "",
            topic.example ? "Worked Example\n" + topic.example : ""
        ].filter(Boolean)
        const packet = {title: title, heading: topic.title, course: courseTitle, worksheet: "theory",
            homework: parts.join("\n\n"), figure: topic.illustration_image || "", reflection: topic.intuition || "",
            artifact_course: courseID, artifact_topic: topic.id}
        sendTopicSheet(title, packet, key)
    }

    function sendTopicSheet(title, packet, key) {
        const file = backend.saveStudyPacket(packet)
        if (!file) {
            message("Could not build the worksheet PDF.")
            topicSheetKey = ""
            return
        }
        if (!key) {
            openPDF(file, 1, title)
            return
        }
        const error = backend.queueNativePDF(file, title, key)
        if (error) {
            message(error)
            topicSheetKey = ""
            return
        }
        pending = "/api/native/import"
        backend.post(pending, {})
    }

    function rememberWorksheet(key, taskID) {
        const attempts = task.attempts || []
        backend.setWorksheetHandoff({
            worksheet: key, course_id: courseID, course_title: courseTitle,
            topic_id: topic.id, topic_title: topic.title, task_id: taskID, phase: phase,
            previous_id: attempts.length ? attempts[attempts.length - 1].exercise_id : "",
            global_review: globalReview
        })
    }

    function openNativeWorksheet() {
        watchingWorksheet = true
        pending = "/api/native/open-worksheet"
        message("Opening worksheet…")
        backend.post(pending, {worksheet: worksheetKey, window: backend.nativeWindowKey()})
    }

    readonly property Timer worksheetPoll: Timer {
        running: documents.taskActive && documents.watchingWorksheet
            && Application.state === Qt.ApplicationActive
        triggeredOnStart: true
        interval: 3000
        repeat: true
        onTriggered: if (!documents.busy && !documents.studyRequestPending)
            documents.backend.get(documents.topicPath)
    }

    readonly property Connections backendEvents: Connections {
        target: documents.backend
        function onReceived(path, data) {
            if (path === documents.topicSheetReadiness) {
                documents.topicSheetReadiness = ""
                if (!data.ready) {
                    documents.topicSheetKey = ""
                    documents.message(data.message || "Could not open reMarkable.")
                } else if (data.name) {
                    documents.openNativeTopicSheet()
                } else if (documents.topicSheetKind === "practice-note") {
                    documents.makePracticeNote()
                } else {
                    documents.makeTheorySheet(documents.topicSheetKey)
                }
                return
            }
            if (path === documents.readinessPath) {
                const send = documents.sendAfterReadiness
                documents.sendAfterReadiness = false
                documents.readinessPath = ""
                documents.nativeReady = !!data.ready
                documents.nativeStatus = data.message || ""
                documents.keyboardRequired(!documents.nativeReady || data.review_ready === false)
                if (documents.nativeReady && send) {
                    documents.sendWorksheet(data.name || "")
                } else if (documents.watchingWorksheet && !data.name) {
                    documents.watchingWorksheet = false
                }
                return
            }
            if (path === documents.topicPath) {
                documents.pickUpWorksheet(data)
                return
            }
            if (path !== documents.pending)
                return
            documents.pending = ""
            if (path === "/api/native/import") {
                documents.backend.takeNativeImportStatus()
                if (documents.topicSheetKey) {
                    documents.openNativeTopicSheet()
                } else {
                    documents.openNativeWorksheet()
                }
            } else if (path === "/api/native/open-worksheet") {
                documents.message("")
                if (documents.topicSheetKey && documents.topicSheetKind === "practice-note")
                    documents.practiceNoteOpened(documents.topicSheetKey)
                documents.topicSheetKey = ""
            }
        }
        function onFailed(path, message) {
            if (path === documents.topicSheetReadiness) {
                documents.topicSheetReadiness = ""
                documents.topicSheetKey = ""
                documents.message(message)
            } else if (path === documents.readinessPath) {
                documents.readinessPath = ""
                documents.sendAfterReadiness = false
                documents.nativeReady = false
                documents.nativeStatus = "Could not check reMarkable. Open a PDF here or try again."
                documents.keyboardRequired(true)
            } else if (path === documents.pending) {
                documents.pending = ""
                const openingTopicSheet = documents.topicSheetKey !== ""
                documents.topicSheetKey = ""
                if (path === "/api/native/open-worksheet" || path === "/api/native/import") {
                    documents.nativeReady = false
                    documents.watchingWorksheet = false
                    if (!openingTopicSheet)
                        documents.keyboardRequired(true)
                }
                documents.message(message)
            }
        }
    }
}
