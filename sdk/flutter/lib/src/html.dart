/// A tiny parser for the HTML subset NotifyCenter produces for bodies:
/// p, br, strong, em, del, code, a, ul, ol and li. Anything else is kept as
/// its text content.
library;

/// A node of a parsed body.
sealed class NotifyNode {
  const NotifyNode();
}

/// Plain text, with entities decoded.
class NotifyTextNode extends NotifyNode {
  const NotifyTextNode(this.text);

  final String text;

  @override
  String toString() => 'Text("$text")';
}

/// An element with its children.
class NotifyElement extends NotifyNode {
  NotifyElement(this.tag, [Map<String, String>? attributes])
      : attributes = attributes ?? const {},
        children = [];

  final String tag;
  final Map<String, String> attributes;
  final List<NotifyNode> children;

  @override
  String toString() => '<$tag>$children';
}

/// Parsing helpers.
abstract final class NotifyHtml {
  static final _tag = RegExp(r'<(/?)([a-zA-Z][a-zA-Z0-9]*)([^>]*)>');
  static final _attr = RegExp(r'''([a-zA-Z_:][-a-zA-Z0-9_:.]*)\s*=\s*(?:"([^"]*)"|'([^']*)')''');
  static final _entity = RegExp(r'&(#x[0-9a-fA-F]+|#[0-9]+|[a-zA-Z]+);');
  static const _void = {'br', 'hr', 'img'};
  static const _named = {'amp': '&', 'lt': '<', 'gt': '>', 'quot': '"', 'apos': "'", 'nbsp': ' '};

  /// Parses [html] into a list of top-level nodes.
  static List<NotifyNode> parse(String html) {
    final root = NotifyElement('#root');
    final stack = <NotifyElement>[root];
    var pos = 0;
    for (final m in _tag.allMatches(html)) {
      if (m.start > pos) _addText(stack.last, decode(html.substring(pos, m.start)));
      pos = m.end;
      final closing = m[1] == '/';
      final name = m[2]!.toLowerCase();
      if (closing) {
        final at = stack.lastIndexWhere((e) => e.tag == name);
        if (at > 0) stack.removeRange(at, stack.length);
        continue;
      }
      final attrs = <String, String>{};
      for (final a in _attr.allMatches(m[3] ?? '')) {
        attrs[a[1]!.toLowerCase()] = decode(a[2] ?? a[3] ?? '');
      }
      final el = NotifyElement(name, attrs);
      stack.last.children.add(el);
      final selfClosing = (m[3] ?? '').trimRight().endsWith('/');
      if (!_void.contains(name) && !selfClosing) stack.add(el);
    }
    if (pos < html.length) _addText(stack.last, decode(html.substring(pos)));
    return root.children;
  }

  static void _addText(NotifyElement parent, String text) {
    if (text.isEmpty) return;
    final last = parent.children.isEmpty ? null : parent.children.last;
    if (last is NotifyTextNode) {
      parent.children[parent.children.length - 1] = NotifyTextNode(last.text + text);
    } else {
      parent.children.add(NotifyTextNode(text));
    }
  }

  /// Decodes HTML entities.
  static String decode(String s) {
    if (!s.contains('&')) return s;
    return s.replaceAllMapped(_entity, (m) {
      final e = m[1]!;
      if (e.startsWith('#x') || e.startsWith('#X')) {
        final code = int.tryParse(e.substring(2), radix: 16);
        return code == null ? m[0]! : String.fromCharCode(code);
      }
      if (e.startsWith('#')) {
        final code = int.tryParse(e.substring(1));
        return code == null ? m[0]! : String.fromCharCode(code);
      }
      return _named[e.toLowerCase()] ?? m[0]!;
    });
  }

  /// The text content of nodes, with line breaks for br and paragraphs.
  static String textOf(List<NotifyNode> nodes) {
    final b = StringBuffer();
    void walk(NotifyNode n) {
      switch (n) {
        case NotifyTextNode(:final text):
          b.write(text);
        case NotifyElement(:final tag, :final children):
          if (tag == 'br') b.write('\n');
          children.forEach(walk);
          if (tag == 'p' || tag == 'li') b.write('\n');
      }
    }

    nodes.forEach(walk);
    return b.toString().trim();
  }
}
