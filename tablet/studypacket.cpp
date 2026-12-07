#include "studypacket.h"

#include <QDir>
#include <QFont>
#include <QHash>
#include <QImage>
#include <QJsonArray>
#include <QJsonDocument>
#include <QPainter>
#include <QPageSize>
#include <QPdfWriter>
#include <QProcess>
#include <QProcessEnvironment>
#include <QSaveFile>
#include <QTextDocument>
#include <QUrl>

static QHash<QString, QString> formatMathParagraphs(QStringList paragraphs)
{
    const QString executable = qEnvironmentVariable("RM_MATH_RENDERER");
    if (executable.isEmpty())
        return {};
    paragraphs.removeIf([](const QString &text) {
        return !text.contains('$') && !text.contains(QStringLiteral("\\(")) && !text.contains(QStringLiteral("\\["));
    });
    paragraphs.removeDuplicates();
    if (paragraphs.isEmpty())
        return {};

    QProcess renderer;
    auto environment = QProcessEnvironment::systemEnvironment();
    environment.remove("LD_PRELOAD");
    renderer.setProcessEnvironment(environment);
    renderer.start(executable, {QStringLiteral("format-pdf-math")});
    if (!renderer.waitForStarted(500))
        return {};
    renderer.write(QJsonDocument(QJsonArray::fromStringList(paragraphs)).toJson(QJsonDocument::Compact));
    renderer.closeWriteChannel();
    if (!renderer.waitForFinished(2500)) {
        renderer.kill();
        renderer.waitForFinished(100);
        return {};
    }
    if (renderer.exitStatus() != QProcess::NormalExit || renderer.exitCode() != 0)
        return {};
    const auto result = QJsonDocument::fromJson(renderer.readAllStandardOutput()).array();
    if (result.size() != paragraphs.size())
        return {};
    QHash<QString, QString> formatted;
    for (qsizetype i = 0; i < result.size(); ++i) {
        const QString html = result.at(i).toString();
        if (!html.isEmpty())
            formatted.insert(paragraphs.at(i), html);
    }
    return formatted;
}

static QString paragraph(QString text, const QHash<QString, QString> &formatted)
{
    if (const auto match = formatted.constFind(text); match != formatted.constEnd())
        return match.value();
    return text.toHtmlEscaped().replace('\n', QStringLiteral("<br>"));
}

static void enableMathImages(QTextDocument &document)
{
    document.setResourceProvider([](const QUrl &url) -> QVariant {
        constexpr char prefix[] = "data:image/png;base64,";
        const QByteArray uri = url.toEncoded();
        if (!uri.startsWith(prefix))
            return {};
        return QImage::fromData(QByteArray::fromBase64(uri.mid(sizeof(prefix) - 1)), "PNG");
    });
}

bool writeStudyPacket(const QString &path, const QVariantMap &packet)
{
    const auto title = packet.value("title").toString();
    if (title.isEmpty())
        return false;

    const QString heading = packet.value("heading", title).toString();
    const QString origin = packet.value("origin").toString();
    const QString homework = packet.value("homework").toString();
    const QString reflection = packet.value("reflection").toString();
    const auto references = packet.value("references").toList();
    const auto choices = packet.value("choices").toList();
    QStringList paragraphs{heading, homework, reflection};
    for (const auto &source : references)
        paragraphs.append(source.toMap().value("snippet").toString());
    for (const auto &choice : choices)
        paragraphs.append(choice.toString());
    for (const auto &section : {QStringLiteral("goals"), QStringLiteral("tasks")}) {
        for (const auto &item : packet.value(section).toList())
            paragraphs.append(item.toString());
    }
    const auto formatted = formatMathParagraphs(paragraphs);
    const auto line = [&formatted](const QString &text) { return paragraph(text, formatted); };
    QString body = QStringLiteral("<h1>%1</h1><p class='muted'>%2</p>")
        .arg(line(heading), line(packet.value("course").toString()));
    if (!origin.isEmpty())
        body += QStringLiteral("<p class='muted'>%1</p>").arg(line(origin));
    const QString worksheet = packet.value("worksheet").toString();
    if (worksheet == "theory")
        body += QStringLiteral("<p class='muted'>Underline a line or write a question. Tap Ask Tutor to discuss this page.</p>");
    const auto attachments = packet.value("attachments").toList();
    if (!homework.trimmed().isEmpty() || !attachments.isEmpty()) {
        if (worksheet == "homework" || worksheet == "exercise")
            body += worksheet == "exercise" ? QStringLiteral("<h2>Problem</h2>") : QStringLiteral("<h2>Homework</h2>");
        if (!homework.trimmed().isEmpty())
            body += QStringLiteral("<p>%1</p>").arg(line(homework));
        for (const auto &item : attachments) {
            const auto attachment = item.toMap();
            const QUrl url(attachment.value("url").toString());
            const auto label = line(attachment.value("title").toString());
            if ((url.scheme() == "https" || url.scheme() == "http") && !url.host().isEmpty() && url.userInfo().isEmpty()) {
                body += QStringLiteral("<p><a href='%1'>%2</a></p>")
                    .arg(url.toString(QUrl::FullyEncoded).toHtmlEscaped(), label);
            } else {
                body += QStringLiteral("<p>%1</p>").arg(label);
            }
        }
    }

    if (worksheet == "quiz") {
        body += QStringLiteral("<p class='muted'>Mark one box with an X. Then choose Review Page from the document menu.</p>");
        for (qsizetype i = 0; i < choices.size(); ++i) {
            body += QStringLiteral("<table cellspacing='0' cellpadding='0' style='margin-top: 10px; margin-bottom: 5px'><tr>"
                                   "<td><img src='shad-answer-box' width='34' height='34'></td>"
                                   "<td width='12'></td><td style='vertical-align: middle'><b>%1.</b> %2</td></tr></table>")
                .arg(QChar(ushort('A' + i)), line(choices.at(i).toString()));
        }
    }
    if (worksheet == "theory") {
        const QString figure = packet.value("figure").toString();
        if (figure.startsWith(QStringLiteral("data:image/png;base64,")))
            body += QStringLiteral("<p><img src='%1' width='450'></p>").arg(figure.toHtmlEscaped());
        body += QStringLiteral("<h2 style='page-break-before: always'>Work it out</h2><p>%1</p>").arg(line(
            reflection.isEmpty() ? QStringLiteral("Write the definition in your own words and try a small example.") : reflection));
    }

    if (!references.isEmpty()) {
        body += QStringLiteral("<h2>What to Revisit</h2>");
        for (const auto &item : references) {
            const auto reference = item.toMap();
            body += QStringLiteral("<p><b>%1 · p. %2</b><br>%3</p>").arg(
                line(reference.value("title").toString()),
                QString::number(reference.value("page").toInt()),
                line(reference.value("snippet").toString()));
        }
    }

    for (const auto &section : {qMakePair("goals", "Learning Goals"), qMakePair("tasks", "Extra Practice")}) {
        const auto items = packet.value(QLatin1StringView(section.first)).toList();
        if (items.isEmpty())
            continue;
        body += QStringLiteral("<h2>%1</h2><ol>").arg(QString::fromUtf8(section.second));
        for (const auto &item : items)
            body += QStringLiteral("<li>%1</li>").arg(line(item.toString()));
        body += QStringLiteral("</ol>");
    }
    if (homework.trimmed().isEmpty() && attachments.isEmpty() && references.isEmpty()
        && packet.value("goals").toList().isEmpty() && packet.value("tasks").toList().isEmpty())
        return false;
    if (worksheet == "homework")
        body += QStringLiteral("<h2 style='page-break-before: always'>Solution</h2>");
    else if (worksheet == "exercise")
        body += QStringLiteral("<h2>Solution</h2>");

    QSaveFile output(path);
    if (!output.open(QIODevice::WriteOnly))
        return false;
    {
        QPdfWriter writer(&output);
        writer.setTitle(title);
        writer.setCreator(QStringLiteral("SHAD Companion"));
        writer.setResolution(96);
        writer.setPageSize(QPageSize(QSizeF(162, 216), QPageSize::Millimeter));
        writer.setPageMargins(QMarginsF(13, 13, 13, 15), QPageLayout::Millimeter);

        QTextDocument document;
        enableMathImages(document);
        if (worksheet == "quiz") {
            QImage box(34, 34, QImage::Format_RGB32);
            box.fill(Qt::white);
            QPainter painter(&box);
            painter.setPen(QPen(Qt::black, 2));
            painter.drawRect(1, 1, 31, 31);
            painter.end();
            document.addResource(QTextDocument::ImageResource, QUrl(QStringLiteral("shad-answer-box")), box);
        }
        document.setDefaultFont(QFont(QStringLiteral("Source Code Pro"), 11));
        document.setPageSize(writer.pageLayout().paintRectPixels(writer.resolution()).size());
        document.setDefaultStyleSheet(QStringLiteral(
            "h1 { font-size: 21pt; margin-bottom: 8px; } "
            "h2 { font-size: 14pt; margin-top: 18px; margin-bottom: 6px; } "
            "p, li { margin-bottom: 8px; } p.muted { color: #555; } "
            "a { color: #242424; text-decoration: underline; }"));
        document.setHtml(body);
        document.print(&writer);
    }
    return output.size() > 0 && output.commit();
}

bool writeReviewPDF(const QString &path, const QString &images, const QString &title, const QVariantMap &review)
{
    const int pages = review.value("pages").toInt();
    if (pages < 1 || pages > 6)
        return false;
    const auto comments = review.value("comments").toList();
    QStringList paragraphs;
    for (const auto &comment : comments)
        paragraphs.append(comment.toMap().value("text").toString().left(400));
    const auto formatted = formatMathParagraphs(paragraphs);

    QSaveFile output(path);
    if (!output.open(QIODevice::WriteOnly))
        return false;
    {
        QPdfWriter writer(&output);
        writer.setTitle(title + QStringLiteral(" · Review"));
        writer.setCreator(QStringLiteral("SHAD Companion"));
        writer.setResolution(96);
        writer.setPageSize(QPageSize(QSizeF(162, 216), QPageSize::Millimeter));
        writer.setPageMargins(QMarginsF(10, 10, 10, 10), QPageLayout::Millimeter);

        QPainter painter(&writer);
        if (!painter.isActive())
            return false;
        painter.setRenderHint(QPainter::SmoothPixmapTransform);
        const QSize available = writer.pageLayout().paintRectPixels(writer.resolution()).size();
        for (int page = 1; page <= pages; ++page) {
            const QImage image(QDir(images).filePath(QStringLiteral("page-%1.png").arg(page)));
            if (image.isNull() || (page > 1 && !writer.newPage()))
                return false;

            QStringList notes;
            for (const auto &item : comments) {
                const auto comment = item.toMap();
                if (comment.value("page").toInt() == page)
                    notes.append(QStringLiteral("<p>%1</p>").arg(paragraph(comment.value("text").toString().left(400), formatted)));
                if (notes.size() == 2)
                    break;
            }
            QTextDocument feedback;
            enableMathImages(feedback);
            feedback.setDocumentMargin(0);
            feedback.setTextWidth(available.width());
            feedback.setDefaultFont(QFont(QStringLiteral("Source Code Pro"), 11));
            feedback.setHtml(notes.isEmpty() ? QString() : QStringLiteral("<h2>Review · Page %1</h2>").arg(page) + notes.join(""));
            const qreal feedbackHeight = notes.isEmpty() ? 0 : feedback.size().height() + 18;
            if (feedbackHeight >= available.height())
                return false;
            const QSize scaled = image.size().scaled(available.width(), available.height() - int(feedbackHeight),
                                                     Qt::KeepAspectRatio);
            painter.drawImage(QRect(QPoint((available.width() - scaled.width()) / 2, 0), scaled), image);
            if (!notes.isEmpty()) {
                painter.save();
                painter.translate(0, scaled.height() + 8);
                painter.setPen(QColor("#aaa"));
                painter.drawLine(0, 0, available.width(), 0);
                painter.translate(0, 10);
                feedback.drawContents(&painter);
                painter.restore();
            }
        }
    }
    return output.size() > 0 && output.commit();
}
