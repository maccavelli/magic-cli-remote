import 'package:flutter/material.dart';
import 'package:flutter_markdown_plus/flutter_markdown_plus.dart';

import '../../data/chat/chat_models.dart';

/// Heading for an identified plan's panel (MADR 0192 D4).
String identifiedPlanTitle(IdentifiedPlan plan) => 'Plan: ${plan.id}';

/// Panel for a Markdown identified plan, collapsed until opened (MADR 0192 D4).
/// The file plan's view left with ACP schema 1.35.0 (MADR 0249 Amendment A,
/// AD7).
///
/// Nothing here fetches anything: a Markdown plan's images are drawn as their
/// alt text rather than loaded.
class PlanDocumentPanel extends StatelessWidget {
  const PlanDocumentPanel({super.key, required this.plan});

  final IdentifiedPlan plan;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Material(
      color: scheme.surfaceContainerLow,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Divider(height: 1, color: scheme.outlineVariant),
          _markdown(context),
        ],
      ),
    );
  }

  Widget _title(BuildContext context) => Text(
    identifiedPlanTitle(plan),
    maxLines: 1,
    overflow: TextOverflow.ellipsis,
    style: Theme.of(context).textTheme.titleSmall,
  );

  Widget _markdown(BuildContext context) {
    final theme = Theme.of(context);
    return Theme(
      // ExpansionTile draws divider lines above and below when placed in a
      // Column; suppress them so the panel reads as one block.
      data: theme.copyWith(dividerColor: Colors.transparent),
      child: ExpansionTile(
        dense: true,
        tilePadding: const EdgeInsets.symmetric(horizontal: 12),
        leading: const Icon(Icons.description_outlined, size: 20),
        title: _title(context),
        // A plain label: a line of the plan itself would show raw Markdown.
        subtitle: const Text('Markdown plan'),
        children: [
          ConstrainedBox(
            constraints: const BoxConstraints(maxHeight: 220),
            child: SingleChildScrollView(
              padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  MarkdownBody(
                    data: plan.content,
                    selectable: true,
                    styleSheet: MarkdownStyleSheet.fromTheme(theme),
                    // An agent-written image must not make the phone fetch a
                    // URL or read a local file: show what it is instead.
                    imageBuilder: (uri, title, alt) =>
                        Text((alt ?? '').isNotEmpty ? alt! : (title ?? '')),
                    // As in the chat, links are never followed from here.
                    onTapLink: (text, href, title) {},
                  ),
                  if (plan.truncated)
                    Padding(
                      padding: const EdgeInsets.only(top: 8),
                      child: Text(
                        'The plan was cut short at 32 KiB.',
                        style: theme.textTheme.bodySmall,
                      ),
                    ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}
