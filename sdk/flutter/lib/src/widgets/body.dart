import 'dart:async';

import 'package:flutter/gestures.dart';
// Kept for Flutter versions before 3.47, where material_ui does not exist.
// ignore: deprecated_member_use
import 'package:flutter/material.dart';

import '../html.dart';
import '../models.dart';
import 'scope.dart';

/// Renders a notification body: paragraphs, line breaks, lists, bold,
/// italic, strike-through, code and tappable links.
class NotificationBody extends StatefulWidget {
  const NotificationBody({
    super.key,
    required this.item,
    this.style,
    this.maxLines,
    this.onLink,
  });

  final NotifyItem item;

  /// Base text style. Defaults to bodyMedium in the theme's muted colour.
  final TextStyle? style;

  /// Limits the body to plain text in this many lines, for compact layouts.
  final int? maxLines;

  /// Called for tapped links. Defaults to the scope's link handling.
  final void Function(Uri uri)? onLink;

  @override
  State<NotificationBody> createState() => _NotificationBodyState();
}

class _NotificationBodyState extends State<NotificationBody> {
  final List<TapGestureRecognizer> _recognizers = [];

  void _clearRecognizers() {
    for (final r in _recognizers) {
      r.dispose();
    }
    _recognizers.clear();
  }

  @override
  void dispose() {
    _clearRecognizers();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    _clearRecognizers();
    final theme = Theme.of(context);
    final base = widget.style ??
        theme.textTheme.bodyMedium?.copyWith(color: theme.colorScheme.onSurfaceVariant) ??
        const TextStyle();
    final item = widget.item;

    if (widget.maxLines != null || item.html.isEmpty) {
      if (item.text.isEmpty) return const SizedBox.shrink();
      return Text(item.text, style: base, maxLines: widget.maxLines, overflow: widget.maxLines == null ? null : TextOverflow.ellipsis);
    }

    final nodes = NotifyHtml.parse(item.html);
    final blocks = <Widget>[];
    for (final node in nodes) {
      if (node is NotifyElement && (node.tag == 'ul' || node.tag == 'ol')) {
        var n = 0;
        for (final li in node.children.whereType<NotifyElement>().where((e) => e.tag == 'li')) {
          n++;
          final marker = node.tag == 'ol' ? '$n.' : '•';
          blocks.add(Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              SizedBox(width: 20, child: Text(marker, style: base)),
              Expanded(child: Text.rich(TextSpan(children: _inline(li.children, base, theme)), style: base)),
            ],
          ));
        }
      } else if (node is NotifyElement && node.tag == 'p') {
        blocks.add(Text.rich(TextSpan(children: _inline(node.children, base, theme)), style: base));
      } else {
        blocks.add(Text.rich(TextSpan(children: _inline([node], base, theme)), style: base));
      }
    }
    if (blocks.length == 1) return blocks.first;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        for (var i = 0; i < blocks.length; i++) ...[
          if (i > 0) const SizedBox(height: 6),
          blocks[i],
        ],
      ],
    );
  }

  List<InlineSpan> _inline(List<NotifyNode> nodes, TextStyle style, ThemeData theme) {
    final spans = <InlineSpan>[];
    for (final node in nodes) {
      switch (node) {
        case NotifyTextNode(:final text):
          spans.add(TextSpan(text: text, style: style));
        case NotifyElement(tag: 'br'):
          spans.add(TextSpan(text: '\n', style: style));
        case NotifyElement(tag: 'strong' || 'b', :final children):
          spans.addAll(_inline(children, style.copyWith(fontWeight: FontWeight.w700, color: theme.colorScheme.onSurface), theme));
        case NotifyElement(tag: 'em' || 'i', :final children):
          spans.addAll(_inline(children, style.copyWith(fontStyle: FontStyle.italic), theme));
        case NotifyElement(tag: 'del' || 's', :final children):
          spans.addAll(_inline(children, style.copyWith(decoration: TextDecoration.lineThrough), theme));
        case NotifyElement(tag: 'code', :final children):
          spans.add(TextSpan(
            text: NotifyHtml.textOf(children),
            style: style.copyWith(
              fontFamily: 'monospace',
              fontFamilyFallback: const ['Menlo', 'Consolas', 'Roboto Mono'],
              backgroundColor: theme.colorScheme.surfaceContainerHighest,
            ),
          ));
        case NotifyElement(tag: 'a', :final children, :final attributes):
          final href = attributes['href'];
          final uri = href == null ? null : Uri.tryParse(href);
          final linkStyle = style.copyWith(
            color: theme.colorScheme.primary,
            decoration: TextDecoration.underline,
            decorationColor: theme.colorScheme.primary,
          );
          TapGestureRecognizer? recognizer;
          if (uri != null) {
            recognizer = TapGestureRecognizer()
              ..onTap = () {
                final onLink = widget.onLink;
                if (onLink != null) {
                  onLink(uri);
                } else {
                  unawaited(runNotifyLink(context, uri));
                }
              };
            _recognizers.add(recognizer);
          }
          spans.add(TextSpan(
            text: NotifyHtml.textOf(children),
            style: linkStyle,
            recognizer: recognizer,
            mouseCursor: recognizer == null ? null : SystemMouseCursors.click,
          ));
        case NotifyElement(:final children):
          spans.addAll(_inline(children, style, theme));
      }
    }
    return spans;
  }
}
