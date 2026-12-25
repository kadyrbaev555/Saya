import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';
import '../auth/session.dart';
import '../support/support.dart';
import 'survey.dart';

/// Optional assistant features that the server offers. A failure hides them.
final assistantProvider = FutureProvider.autoDispose<Map<String, dynamic>>((
  ref,
) async {
  try {
    return await ref.read(apiProvider).request('/surveys/interview/assistant');
  } catch (_) {
    return const {};
  }
});

String _suggestion(Map signal) {
  final topic = topicLabels[signal['topic']];
  return switch (signal['kind']) {
    'danger' => 'Отметить, что дома небезопасно?',
    'self_harm' =>
      'Похоже, вам очень тяжело. Отметить, что помощь нужна сегодня?',
    'difficulty' => '$topic: похоже, есть трудность. Уточнить ответ?',
    'today' => '$topic: отметить, что решить нужно сегодня?',
    _ => '$topic: отметить, что решить нужно на этой неделе?',
  };
}

/// Checks the text for urgency the person has not marked. It only suggests:
/// nothing changes until the person agrees.
class TextCheck extends ConsumerStatefulWidget {
  const TextCheck({
    super.key,
    required this.request,
    required this.marked,
    required this.onAccept,
  });
  final Map<String, dynamic> request;
  final bool Function(Map signal) marked;
  final void Function(Map signal) onAccept;

  @override
  ConsumerState<TextCheck> createState() => _TextCheckState();
}

class _TextCheckState extends ConsumerState<TextCheck>
    with AutomaticKeepAliveClientMixin {
  bool consent = false, busy = false, failed = false;
  int ticket = 0;
  List<Map>? found;
  final declined = <Map>{};

  // The list is lazy: scrolling away must not lose the suggestions.
  @override
  bool get wantKeepAlive => true;

  Future<void> check() async {
    final current = ++ticket;
    setState(() {
      busy = true;
      failed = false;
      found = null;
      declined.clear();
    });
    try {
      final result = await ref
          .read(apiProvider)
          .request(
            '/surveys/interview/signals',
            body: {...widget.request, 'consent': true},
          );
      if (mounted && current == ticket)
        setState(() => found = (result['items'] as List).cast<Map>());
    } catch (_) {
      if (mounted && current == ticket) setState(() => failed = true);
    } finally {
      if (mounted && current == ticket) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    final open = [
      for (final s in found ?? const <Map>[])
        if (!widget.marked(s) && !declined.contains(s)) s,
    ];
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          'Проверить, не упущено ли важное',
          style: Theme.of(context).textTheme.titleMedium,
        ),
        const Text(
          'По желанию Gemini прочитает ответы и подскажет, если в тексте есть срок или трудность без отметки. Решаете вы.',
        ),
        CheckboxListTile(
          value: consent,
          title: const Text(
            'Разрешаю один раз передать текст моих ответов в Google Gemini. Имя, почта и оценки не передаются, но личные сведения из самого текста уйдут вместе с ним.',
          ),
          onChanged:
              (v) => setState(() {
                consent = v!;
                if (!consent) {
                  ticket++;
                  busy = false;
                }
              }),
        ),
        OutlinedButton(
          onPressed: consent && !busy ? check : null,
          child: Text(busy ? 'Проверяем…' : 'Проверить текст'),
        ),
        if (failed)
          const Text(
            'Проверка недоступна. Результат можно сохранить и без неё.',
          ),
        if (found?.any((s) => s['kind'] == 'self_harm') ?? false) ...[
          const Text(
            'Вы написали о том, что очень тяжело. Можно поговорить с человеком прямо сейчас.',
          ),
          const SafetyContacts(),
        ],
        for (final s in open)
          Card(
            child: Padding(
              padding: const EdgeInsets.all(12),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text('Вы написали: «${s['quote']}»'),
                  Text(_suggestion(s)),
                  Wrap(
                    spacing: 6,
                    children: [
                      FilledButton(
                        onPressed: () => widget.onAccept(s),
                        child: Text(
                          s['kind'] == 'difficulty'
                              ? 'Уточнить'
                              : 'Да, отметить',
                        ),
                      ),
                      TextButton(
                        onPressed: () => setState(() => declined.add(s)),
                        child: const Text('Нет'),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),
        if (found != null && open.isEmpty)
          Text(
            found!.isEmpty
                ? 'Подсказок нет. Проверка может что-то пропустить, поэтому просмотрите ответы сами.'
                : 'Подсказок больше нет.',
          ),
      ],
    );
  }
}
