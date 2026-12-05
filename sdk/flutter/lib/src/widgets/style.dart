// Kept for Flutter versions before 3.47, where material_ui does not exist.
// ignore: deprecated_member_use
import 'package:flutter/material.dart';

import '../models.dart';

/// Colours for one level in one brightness.
@immutable
class NotifyLevelColors {
  const NotifyLevelColors({required this.foreground, required this.background});

  final Color foreground;
  final Color background;

  static NotifyLevelColors of(NotifyLevel level, Brightness brightness) {
    final dark = brightness == Brightness.dark;
    return switch (level) {
      NotifyLevel.info => dark
          ? const NotifyLevelColors(foreground: Color(0xFF70B8FF), background: Color(0xFF0D2847))
          : const NotifyLevelColors(foreground: Color(0xFF0B68CB), background: Color(0xFFE6F1FD)),
      NotifyLevel.success => dark
          ? const NotifyLevelColors(foreground: Color(0xFF4CC38A), background: Color(0xFF132D21))
          : const NotifyLevelColors(foreground: Color(0xFF18794E), background: Color(0xFFE6F6EB)),
      NotifyLevel.warning => dark
          ? const NotifyLevelColors(foreground: Color(0xFFFFCA16), background: Color(0xFF302008))
          : const NotifyLevelColors(foreground: Color(0xFFA35200), background: Color(0xFFFFF3D6)),
      NotifyLevel.error => dark
          ? const NotifyLevelColors(foreground: Color(0xFFFF9592), background: Color(0xFF3B1219))
          : const NotifyLevelColors(foreground: Color(0xFFCD2B31), background: Color(0xFFFFEFEF)),
    };
  }
}

/// The icon for a level.
IconData notifyLevelIcon(NotifyLevel level) => switch (level) {
      NotifyLevel.info => Icons.info_outline_rounded,
      NotifyLevel.success => Icons.check_circle_outline_rounded,
      NotifyLevel.warning => Icons.warning_amber_rounded,
      NotifyLevel.error => Icons.error_outline_rounded,
    };

/// A rounded square with the level icon.
class NotifyLevelBadge extends StatelessWidget {
  const NotifyLevelBadge({super.key, required this.level, this.size = 36});

  final NotifyLevel level;
  final double size;

  @override
  Widget build(BuildContext context) {
    final c = NotifyLevelColors.of(level, Theme.of(context).brightness);
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(color: c.background, borderRadius: BorderRadius.circular(size * 0.3)),
      alignment: Alignment.center,
      child: Icon(notifyLevelIcon(level), size: size * 0.55, color: c.foreground),
    );
  }
}
