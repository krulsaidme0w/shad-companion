#pragma once

#include <QString>
#include <QVariantMap>

bool writeStudyPacket(const QString &path, const QVariantMap &packet);
bool writeReviewPDF(const QString &path, const QString &images, const QString &title, const QVariantMap &review);
