#pragma once

#include <QNetworkAccessManager>
#include <QObject>
#include <QUrl>
#include <QVariantMap>
#include <functional>

class QProcess;

class Backend : public QObject {
    Q_OBJECT
    Q_PROPERTY(QVariantMap worksheetHandoff READ worksheetHandoff NOTIFY worksheetHandoffChanged)
public:
    explicit Backend(QUrl server, QString token, QObject *parent = nullptr);

    Q_INVOKABLE void get(const QString &path);
    Q_INVOKABLE void post(const QString &path, const QVariantMap &data);
    Q_INVOKABLE void formatMath(const QString &source, int fontSize, int width);
    Q_INVOKABLE void ask(const QString &materialId, const QString &question, const QString &courseId);
    Q_INVOKABLE void savePDF(const QString &path);
    Q_INVOKABLE QString savedPDF(const QString &path) const;
    Q_INVOKABLE QString saveStudyPacket(const QVariantMap &packet) const;
    Q_INVOKABLE QString saveReviewedPDF(const QString &course, const QString &topic,
                                       const QString &task, const QString &title, const QVariantMap &review) const;
    Q_INVOKABLE QString latestReviewedPDF(const QString &course, const QString &topic, const QString &task) const;
    Q_INVOKABLE bool nativeImportAvailable() const;
    Q_INVOKABLE bool nativeSwitchAvailable() const;
    Q_INVOKABLE int nativeWindowKey() const;
    QVariantMap worksheetHandoff() const;
    Q_INVOKABLE void setWorksheetHandoff(const QVariantMap &handoff);
    Q_INVOKABLE QString nativeWorksheetTitle(const QString &title) const;
    Q_INVOKABLE QString queueNativePDF(const QString &filePath, const QString &title, const QString &worksheetKey = {}) const;
    Q_INVOKABLE QString takeNativeImportStatus() const;
    Q_INVOKABLE QUrl fileURL(const QString &filePath) const;
    Q_INVOKABLE bool pdfRendererAvailable() const;
    Q_INVOKABLE void renderPDF(const QUrl &document, int page);
    Q_INVOKABLE void cancelPDFRender();
    Q_INVOKABLE bool openPDF(const QString &filePath) const;

signals:
    void worksheetHandoffChanged();
    void received(const QString &path, const QVariantMap &data);
    void mathFormatted(const QString &source, int fontSize, int width, const QString &html);
    void failed(const QString &path, const QString &message);
    void fileSaved(const QString &path, const QString &filePath);
    void pdfPageReady(const QUrl &document, int page, int pages, const QUrl &image);
    void pdfPageFailed(const QUrl &document, const QString &message);

private:
    using ReadBody = std::function<void(const QByteArray &)>;
    void request(const QString &path, const QByteArray &body, ReadBody readBody);
    void readJSON(const QString &path, const QByteArray &body);

    QNetworkAccessManager network;
    QUrl server;
    QByteArray authorization;
    QProcess *pdfProcess = nullptr;
};
