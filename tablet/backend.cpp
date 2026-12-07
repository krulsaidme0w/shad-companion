#include "backend.h"
#include "studypacket.h"

#include <QCryptographicHash>
#include <QDesktopServices>
#include <QDir>
#include <QFile>
#include <QFileInfo>
#include <QJsonDocument>
#include <QJsonObject>
#include <QNetworkReply>
#include <QProcess>
#include <QProcessEnvironment>
#include <QRegularExpression>
#include <QSaveFile>
#include <QSettings>
#include <QStandardPaths>
#include <QTimer>
#include <utility>

Backend::Backend(QUrl server, QString token, QObject *parent)
    : QObject(parent), server(std::move(server))
{
    if (!token.isEmpty())
        authorization = "Bearer " + token.toUtf8();
}

void Backend::get(const QString &path)
{
    request(path, {}, [this, path](const QByteArray &data) { readJSON(path, data); });
}

void Backend::post(const QString &path, const QVariantMap &data)
{
    request(path, QJsonDocument::fromVariant(data).toJson(QJsonDocument::Compact),
            [this, path](const QByteArray &body) { readJSON(path, body); });
}

void Backend::formatMath(const QString &source, int fontSize, int width)
{
    const QJsonObject input{{"text", source}, {"font_size", fontSize}, {"width", width}};
    request(QStringLiteral("/api/math/format"), QJsonDocument(input).toJson(QJsonDocument::Compact),
            [this, source, fontSize, width](const QByteArray &body) {
        const QString html = QJsonDocument::fromJson(body).object().value("html").toString();
        emit mathFormatted(source, fontSize, width, html);
    });
}

void Backend::ask(const QString &materialId, const QString &question, const QString &courseId)
{
    post(QStringLiteral("/api/ask"), {{"material_id", materialId}, {"question", question}, {"course_id", courseId}});
}

static QString downloadPath(const QString &path)
{
    const QString name = QFileInfo(QUrl(path).path()).fileName();
    if (!name.endsWith(".pdf"))
        return {};
    const QString base = QStandardPaths::writableLocation(QStandardPaths::DocumentsLocation);
    const QString directory = qEnvironmentVariable("RM_DOWNLOAD_DIR",
                                 base.isEmpty() ? QString() : QDir(base).filePath("SHAD Companion"));
    return directory.isEmpty() ? QString() : QDir(directory).filePath(name);
}

QString Backend::savedPDF(const QString &path) const
{
    const QString filePath = downloadPath(path);
    if (filePath.isEmpty())
        return {};
    QFile file(filePath);
    return file.open(QIODevice::ReadOnly) && file.read(5) == "%PDF-" ? filePath : QString();
}

static QString artifactFolder(const QString &course, const QString &topic, const QString &task)
{
    const QString root = qEnvironmentVariable("RM_STUDY_ARTIFACTS");
    static const QRegularExpression id(QStringLiteral("^[a-zA-Z0-9_-]{1,160}$"));
    if (root.isEmpty() || !id.match(course).hasMatch() || !id.match(topic).hasMatch()
        || (!task.isEmpty() && !id.match(task).hasMatch()))
        return {};
    const QString folder = QDir(root).filePath(course + "/" + topic);
    return task.isEmpty() ? folder : QDir(folder).filePath(task);
}

QString Backend::saveStudyPacket(const QVariantMap &packet) const
{
    const QByteArray json = QJsonDocument::fromVariant(packet).toJson(QJsonDocument::Compact);
    QByteArray cacheInput = json;
    if (!qEnvironmentVariableIsEmpty("RM_MATH_RENDERER") &&
        (json.contains('$') || json.contains("\\\\(") || json.contains("\\\\[")))
        cacheInput.append(":math");
    const QString key = QString::fromLatin1(QCryptographicHash::hash(cacheInput, QCryptographicHash::Sha256).toHex().left(20));
    const QString root = qEnvironmentVariable("RM_STUDY_ARTIFACTS");
    const QString course = packet.value("artifact_course").toString();
    const QString topic = packet.value("artifact_topic").toString();
    const QString task = packet.value("artifact_task").toString();
    QString path;
    if (!root.isEmpty() && !course.isEmpty()) {
        const QString folder = artifactFolder(course, topic, task);
        if (folder.isEmpty())
            return {};
        const QString name = task.isEmpty() ? "notes-" : "worksheet-";
        path = QDir(folder).filePath(name + key + ".pdf");
        QFile cached(path);
        if (cached.open(QIODevice::ReadOnly) && cached.read(5) == "%PDF-")
            return path;
    } else {
        path = downloadPath(QStringLiteral("/study-%1.pdf").arg(key));
    }
    if (path.isEmpty() || !QDir().mkpath(QFileInfo(path).absolutePath()))
        return {};
    return writeStudyPacket(path, packet) ? path : QString();
}

QString Backend::saveReviewedPDF(const QString &course, const QString &topic, const QString &task,
                                 const QString &title, const QVariantMap &review) const
{
    const QString folder = artifactFolder(course, topic, task);
    const QString bundle = review.value("bundle").toString();
    static const QRegularExpression validBundle(QStringLiteral("^\\.ink-review-[0-9]+$"));
    if (folder.isEmpty() || task.isEmpty() || !validBundle.match(bundle).hasMatch())
        return {};
    QDir source(QDir(folder).filePath(bundle));
    if (source.canonicalPath() != QDir(folder).canonicalPath() + "/" + bundle || !source.exists())
        return {};
    const auto key = QString::fromLatin1(QCryptographicHash::hash(bundle.toUtf8(), QCryptographicHash::Sha256).toHex().left(20));
    const QString path = QDir(folder).filePath("review-" + key + ".pdf");
    const bool written = writeReviewPDF(path, source.path(), title, review);
    source.removeRecursively();
    return written ? path : QString();
}

QString Backend::latestReviewedPDF(const QString &course, const QString &topic, const QString &task) const
{
    const QString folder = artifactFolder(course, topic, task);
    if (folder.isEmpty() || task.isEmpty())
        return {};
    QDir directory(folder);
    const auto reviews = directory.entryList({"review-*.pdf"}, QDir::Files | QDir::NoSymLinks, QDir::Time);
    return reviews.isEmpty() ? QString() : directory.filePath(reviews.first());
}

bool Backend::nativeImportAvailable() const
{
    return !qEnvironmentVariableIsEmpty("RM_NATIVE_IMPORT_DIR");
}

bool Backend::nativeSwitchAvailable() const
{
    return nativeImportAvailable() && !qEnvironmentVariableIsEmpty("QTFB_KEY");
}

int Backend::nativeWindowKey() const
{
    bool ok = false;
    const int key = qEnvironmentVariableIntValue("QTFB_KEY", &ok);
    return ok ? key : -1;
}

QVariantMap Backend::worksheetHandoff() const
{
    QSettings settings;
    return settings.value(QStringLiteral("worksheetHandoff/") + server.toString()).toMap();
}

void Backend::setWorksheetHandoff(const QVariantMap &handoff)
{
    QSettings settings;
    const auto key = QStringLiteral("worksheetHandoff/") + server.toString();
    if (handoff.isEmpty())
        settings.remove(key);
    else
        settings.setValue(key, handoff);
    settings.sync();
    emit worksheetHandoffChanged();
}

QString Backend::nativeWorksheetTitle(const QString &title) const
{
    static const QRegularExpression invalid(QStringLiteral(R"([^\p{L}\p{N} _().-])"));
    const QString name = title.simplified().replace(invalid, QStringLiteral(" ")).simplified().left(65);
    return name.isEmpty() || name == "." || name == ".." ? QStringLiteral("SHAD") : name;
}

QString Backend::queueNativePDF(const QString &filePath, const QString &title, const QString &worksheetKey) const
{
    const QString directory = qEnvironmentVariable("RM_NATIVE_IMPORT_DIR");
    const auto source = QFileInfo(filePath);
    const auto expected = QFileInfo(downloadPath(QStringLiteral("/placeholder.pdf"))).absoluteDir().canonicalPath();
    QFile input(source.canonicalFilePath());
    const QString artifactDirectory = qEnvironmentVariable("RM_STUDY_ARTIFACTS");
    const QString artifactRoot = artifactDirectory.isEmpty() ? QString() : QDir(artifactDirectory).canonicalPath();
    const bool managedArtifact = !artifactRoot.isEmpty() && input.fileName().startsWith(artifactRoot + "/");
    const auto readError = tr("This PDF is unavailable for import.");
    const bool downloaded = !expected.isEmpty() && QFileInfo(input).absolutePath() == expected;
    if (directory.isEmpty() || (!downloaded && !managedArtifact)
        || !input.open(QIODevice::ReadOnly) || input.size() > 32 * 1024 * 1024)
        return readError;
    const QByteArray data = input.readAll();
    if (!data.startsWith("%PDF-") || input.error() != QFile::NoError)
        return readError;
    if (!QDir().mkpath(directory))
        return tr("Could not queue the PDF.");

    static const QRegularExpression validKey(QStringLiteral("^[a-f0-9]{24}$"));
    if (!worksheetKey.isEmpty() && !validKey.match(worksheetKey).hasMatch())
        return tr("Invalid worksheet ID.");
    const auto key = worksheetKey.isEmpty()
        ? QString::fromLatin1(QCryptographicHash::hash(data, QCryptographicHash::Sha256).toHex().left(10))
        : worksheetKey;
    QSaveFile queued(QDir(directory).filePath(QStringLiteral("%1 [%2].pdf").arg(nativeWorksheetTitle(title), key)));
    if (!queued.open(QIODevice::WriteOnly) || queued.write(data) != data.size() || !queued.commit())
        return tr("Could not queue the PDF.");
    return {};
}

QString Backend::takeNativeImportStatus() const
{
    const QString directory = qEnvironmentVariable("RM_NATIVE_IMPORT_DIR");
    if (directory.isEmpty())
        return {};
    QFile status(QDir(directory).filePath(QStringLiteral("status")));
    if (!status.open(QIODevice::ReadOnly))
        return {};
    const auto message = QString::fromUtf8(status.read(1024));
    status.close();
    status.remove();
    return message;
}

void Backend::savePDF(const QString &path)
{
    const QString filePath = downloadPath(path);
    if (filePath.isEmpty()) {
        emit failed(path, tr("The documents folder is unavailable."));
        return;
    }
    if (!savedPDF(path).isEmpty()) {
        emit fileSaved(path, filePath);
        return;
    }
    request(path, {}, [this, path, filePath](const QByteArray &data) {
        if (!data.startsWith("%PDF-")) {
            emit failed(path, tr("The server did not return a PDF."));
            return;
        }
        QSaveFile file(filePath);
        if (!QDir().mkpath(QFileInfo(filePath).absolutePath()) || !file.open(QIODevice::WriteOnly)
            || file.write(data) != data.size() || !file.commit()) {
            emit failed(path, tr("Could not save the PDF."));
            return;
        }
        emit fileSaved(path, filePath);
    });
}

QUrl Backend::fileURL(const QString &filePath) const
{
    return QUrl::fromLocalFile(filePath);
}

bool Backend::pdfRendererAvailable() const
{
    return QFileInfo(qEnvironmentVariable("RM_PDF_RENDERER")).isExecutable();
}

void Backend::cancelPDFRender()
{
    if (!pdfProcess)
        return;
    disconnect(pdfProcess, nullptr, this, nullptr);
    pdfProcess->kill();
    pdfProcess->deleteLater();
    pdfProcess = nullptr;
}

void Backend::renderPDF(const QUrl &document, int page)
{
    cancelPDFRender();
    const QString filePath = document.toLocalFile();
    if (!pdfRendererAvailable() || page < 1 || !QFileInfo(filePath).isFile()) {
        emit pdfPageFailed(document, tr("This PDF is unavailable."));
        return;
    }

    auto process = new QProcess(this);
    pdfProcess = process;
    auto environment = QProcessEnvironment::systemEnvironment();
    environment.remove("LD_PRELOAD");
    process->setProcessEnvironment(environment);
    connect(process, &QProcess::errorOccurred, this, [this, process, document](QProcess::ProcessError error) {
        if (error == QProcess::FailedToStart) {
            pdfProcess = nullptr;
            emit pdfPageFailed(document, tr("Could not start the PDF viewer."));
            process->deleteLater();
        }
    });
    connect(process, &QProcess::finished, this,
            [this, process, document, page](int code, QProcess::ExitStatus status) {
        pdfProcess = nullptr;
        const QByteArray png = process->readAllStandardOutput();
        const QByteArray metadata = process->readAllStandardError();
        process->deleteLater();
        const int pages = metadata.left(metadata.indexOf('\n')).toInt();
        if (status != QProcess::NormalExit || code != 0 || pages < page || png.isEmpty()) {
            emit pdfPageFailed(document, tr("Could not render this PDF page."));
            return;
        }
        const QUrl image = QUrl::fromEncoded("data:image/png;base64," + png.toBase64());
        emit pdfPageReady(document, page, pages, image);
    });
    process->start(qEnvironmentVariable("RM_PDF_RENDERER"), {filePath, QString::number(page)});
    QTimer::singleShot(15000, process, [process] { process->kill(); });
}

bool Backend::openPDF(const QString &filePath) const
{
    return QDesktopServices::openUrl(QUrl::fromLocalFile(filePath));
}

void Backend::request(const QString &path, const QByteArray &body, ReadBody readBody)
{
    const QUrl relative(path);
    if (!path.startsWith('/') || path.startsWith("//") || !relative.isRelative()) {
        emit failed(path, tr("Invalid material path."));
        return;
    }
    QNetworkRequest req(server.resolved(relative));
    const bool topicTask = path.startsWith("/api/study/courses/") && path.contains("/topics/")
        && path.contains("/tasks/") && !body.isEmpty();
    const bool assistantRequest = path == "/api/ask" || path == "/api/study/exercise"
        || path == "/api/study/check" || path.endsWith("/session/more") || topicTask;
    const bool inkRequest = path.endsWith("/handwriting-review")
        || (path.endsWith("/theory-question") && !body.isEmpty());
    const bool extraPractice = path.startsWith("/api/study/courses/") && path.contains("/topics/")
        && path.endsWith("/more") && !body.isEmpty();
    req.setTransferTimeout(extraPractice ? 170000 : inkRequest ? 130000 : assistantRequest ? 105000 : 65000);
    req.setAttribute(QNetworkRequest::RedirectPolicyAttribute, QNetworkRequest::ManualRedirectPolicy);
    if (!authorization.isEmpty())
        req.setRawHeader("Authorization", authorization);

    QNetworkReply *reply;
    if (body.isEmpty()) {
        reply = network.get(req);
    } else {
        req.setHeader(QNetworkRequest::ContentTypeHeader, QStringLiteral("application/json"));
        reply = network.post(req, body);
    }
    connect(reply, &QNetworkReply::finished, this, [this, reply, path, readBody = std::move(readBody)] {
        const int status = reply->attribute(QNetworkRequest::HttpStatusCodeAttribute).toInt();
        const QByteArray data = reply->readAll();
        const auto networkError = reply->error();
        reply->deleteLater();
        if (networkError != QNetworkReply::NoError || status < 200 || status >= 300) {
            const QString message = QJsonDocument::fromJson(data).object().value("error").toString();
            emit failed(path, message.isEmpty() ? tr("The server did not respond.") : message);
            return;
        }
        readBody(data);
    });
}

void Backend::readJSON(const QString &path, const QByteArray &data)
{
    const QJsonDocument document = QJsonDocument::fromJson(data);
    if (!document.isObject()) {
        emit failed(path, tr("Invalid server response."));
        return;
    }
    emit received(path, document.object().toVariantMap());
}
