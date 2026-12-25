import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';
import '../support/appeals.dart';
import '../surveys/survey.dart';
import 'weekly.dart';

const levelLabels = {
  'now': 'Нужно сейчас',
  'week': 'На этой неделе',
  'plan': 'Можно планировать',
  'supported': 'Опора есть',
  'unknown': 'Мало данных',
};

List<Map> topicNeeds(Map data) => [
  for (final n in (data['needs'] as List? ?? []))
    if (n['topic'] != 'safety') n as Map,
];

/// Up to three needs to act on first. Safety has its own block above them.
List<Map> mainNeeds(Map data) =>
    topicNeeds(
      data,
    ).where((n) => (n['first_step'] ?? '') != '').take(3).toList();

class NeedsView extends StatelessWidget {
  const NeedsView({super.key, required this.data});
  final Map<String, dynamic> data;

  @override
  Widget build(BuildContext context) {
    final main = mainNeeds(data);
    final theme = Theme.of(context).textTheme;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          main.isEmpty ? 'Срочных потребностей не видно' : 'С чего начать',
          style: theme.titleLarge,
        ),
        for (final n in main)
          Card(
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    '${topicLabels[n['topic']]} · ${levelLabels[n['level']]}',
                    style: theme.titleMedium,
                  ),
                  Text(n['first_step'] as String),
                  DirectionLink(
                    direction: n['direction'] as String,
                    assessment: data['id'] as String,
                    summary: data['summary'] as String? ?? '',
                  ),
                  for (final reason in (n['reasons'] as List? ?? []))
                    Text('• $reason'),
                ],
              ),
            ),
          ),
        for (final n in topicNeeds(data))
          if (!main.contains(n))
            Text('${topicLabels[n['topic']]} · ${levelLabels[n['level']]}'),
      ],
    );
  }
}

class DirectionLink extends ConsumerWidget {
  const DirectionLink({
    super.key,
    required this.direction,
    required this.assessment,
    required this.summary,
  });
  final String direction, assessment, summary;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (direction == 'financial') {
      final entries =
          ref.watch(weeklyProvider('')).asData?.value['entries'] as List? ?? [];
      // Only the latest result can be published.
      if (entries.isEmpty || entries.first['id'] != assessment)
        return const SizedBox.shrink();
      return OutlinedButton(
        onPressed: () => editAppeal(context, ref, assessment, summary),
        child: const Text('Денежная поддержка · подготовить анкету'),
      );
    }
    if (!needLabels.containsKey(direction)) return const SizedBox.shrink();
    return OutlinedButton(
      onPressed: () => context.push('/support/$direction'),
      child: Text(needLabels[direction]!),
    );
  }
}
