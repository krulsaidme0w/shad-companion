#include "backend.h"

#include <QGuiApplication>
#include <QQmlApplicationEngine>
#include <QQuickStyle>
#include <QQuickWindow>
#include <QScreen>
#include <QTimer>

int main(int argc, char *argv[])
{
    QGuiApplication app(argc, argv);
    app.setApplicationName(QStringLiteral("SHAD Companion"));
    app.setOrganizationName(QStringLiteral("SHAD Companion"));
    QQuickStyle::setStyle(QStringLiteral("Basic"));

    const QUrl server(qEnvironmentVariable("RM_SERVER_URL", "http://127.0.0.1:8787"));
    if ((server.scheme() != "http" && server.scheme() != "https")
        || !server.isValid() || server.host().isEmpty() || !server.userInfo().isEmpty()) {
        qCritical("RM_SERVER_URL must be an HTTP or HTTPS URL without credentials");
        return 1;
    }

    Backend backend(server, qEnvironmentVariable("RM_ACCESS_TOKEN"));
    QQmlApplicationEngine engine;
    const bool tablet = qEnvironmentVariableIntValue("RM_FULLSCREEN") == 1;
    engine.setInitialProperties({
        {"backend", QVariant::fromValue(&backend)},
        {"tablet", tablet},
    });
    QObject::connect(&engine, &QQmlApplicationEngine::objectCreationFailed,
                     &app, [] { QCoreApplication::exit(1); }, Qt::QueuedConnection);
    engine.loadFromModule("ShadCompanion", "Main");
    if (tablet && !engine.rootObjects().isEmpty()) {
        auto window = qobject_cast<QQuickWindow *>(engine.rootObjects().first());
        if (window) {
            QTimer::singleShot(0, window, [window] {
                qInfo() << "Paper Pro window" << window->geometry()
                        << "screen" << window->screen()->geometry()
                        << "pixel ratio" << window->devicePixelRatio();
            });
        }
    }
    return app.exec();
}
