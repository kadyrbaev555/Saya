import 'dart:convert';
import 'dart:math';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import '../auth/session.dart';
import '../support/support.dart';
import 'signals.dart';

final surveyProvider = FutureProvider(
  (ref) => ref.read(apiProvider).request('/surveys/interview?version=3'),
);
String operationKey() {
  final random = Random.secure();
  final b = List<int>.generate(16, (_) => random.nextInt(256));
  b[6] = (b[6] & 15) | 64;
  b[8] = (b[8] & 63) | 128;
  final s = b.map((v) => v.toRadixString(16).padLeft(2, '0')).join();
  return '${s.substring(0, 8)}-${s.substring(8, 12)}-${s.substring(12, 16)}-${s.substring(16, 20)}-${s.substring(20)}';
}

class SurveyPage extends ConsumerStatefulWidget {
  const SurveyPage({super.key});
  @override
  ConsumerState<SurveyPage> createState() => _SurveyPageState();
}

const topicLabels = {
  'housing': 'Жильё',
  'expenses': 'Базовые расходы',
  'work': 'Работа',
  'connection': 'Общение',
  'daily': 'Повседневные дела',
  'priority': 'Приоритет',
  'safety': 'Безопасность',
};
const needLabels = {
  'housing': 'Жильё',
  'jobs': 'Поиск работы',
  'psychologist': 'Психолог',
  'social': 'Социальная поддержка',
  'financial': 'Денежная поддержка',
  'emergency': 'Экстренная помощь',
  'safety': 'Безопасность',
};
const safetyLabels = {
  'calm': 'Да, мне безопасно',
  'unsafe': 'Дома мне небезопасно',
  'urgent': 'Мне нужна экстренная помощь сейчас',
};
const urgencyLabels = {
  'today': 'Сегодня',
  'week': 'На этой неделе',
  'later': 'Может подождать',
};

class _SurveyPageState extends ConsumerState<SurveyPage> {
  final responses = <String, String>{};
  final ratings = <String, int>{};
  final needs = <String>{};
  final urgency = <String, String>{};
  final support = <String, bool>{};
  // Topics that are fine now but may get worse soon.
  final worsening = <String>{};
  String? priority;
  final focusByTopic = <String, String>{};
  bool detailed(String topic) =>
      (ratings[topic] ?? 4) <= 2 || worsening.contains(topic);
  // Details of a topic that is no longer difficult are not submitted.
  Map<String, T> details<T>(Map<String, T> values) => {
    for (final e in values.entries)
      if (detailed(e.key)) e.key: e.value,
  };
  bool assisted = false, choosing = false;
  int focusRequest = 0;
  String? focusNotice;

  Future<void> selectQuestion(String id) async {
    final ticket = ++focusRequest;
    setState(() {
      choosing = true;
      focusNotice = null;
    });
    try {
      final result = await ref
          .read(apiProvider)
          .request(
            '/surveys/interview/focus',
            body: {'topic': id, 'ratings': Map.of(ratings), 'consent': true},
          );
      if (mounted && ticket == focusRequest)
        setState(() => focusByTopic[id] = result['focus'] as String);
    } catch (_) {
      if (mounted && ticket == focusRequest)
        setState(() {
          focusNotice =
              'ИИ сейчас недоступен. Можно продолжить с основным вопросом.';
          assisted = false;
        });
    } finally {
      if (mounted && ticket == focusRequest) setState(() => choosing = false);
    }
  }

  final summary = TextEditingController();
  String requestKey = operationKey();
  String? previousPayload, error, lastDraft;
  bool consent = false, external = false, loading = false;
  String? safety;
  bool get atRisk => safety == 'unsafe' || safety == 'urgent';
  int step = 0;
  @override
  void dispose() {
    summary.dispose();
    super.dispose();
  }

  void review() {
    final draft = responses.entries
        .where((e) => e.value.trim().isNotEmpty)
        .map((e) => '${topicLabels[e.key]} — ${e.value.trim()}')
        .join('\n');
    if (lastDraft == null || summary.text == lastDraft) {
      summary.text = String.fromCharCodes(draft.runes.take(1800));
    }
    lastDraft = String.fromCharCodes(draft.runes.take(1800));
    if ((ratings['expenses'] ?? 4) > 1) needs.remove('financial');
  }

  String answerSummary(Map question) {
    final id = question['id'] as String;
    final scale = question['scale'] as List?;
    final parts = [
      if (ratings[id] != null) scale?[ratings[id]!] as String?,
      if (id == 'priority') topicLabels[priority],
      if (detailed(id)) urgencyLabels[urgency[id]],
      responses[id]?.trim(),
    ].whereType<String>().where((v) => v.isNotEmpty);
    return parts.isEmpty ? 'Без ответа' : parts.join(' · ');
  }

  Widget choices<T>(
    Map<T, String> options,
    T? selected,
    void Function(T?) select,
  ) => Wrap(
    spacing: 6,
    runSpacing: 6,
    children: [
      for (final e in options.entries)
        ChoiceChip(
          label: Text(e.value),
          selected: selected == e.key,
          onSelected: (v) => setState(() => select(v ? e.key : null)),
        ),
    ],
  );

  void put<T>(Map<String, T> values, String topic, T? value) {
    if (value == null) {
      values.remove(topic);
    } else {
      values[topic] = value;
    }
  }

  Map<String, String> get answers => {
    for (final e in responses.entries)
      if (e.value.trim().isNotEmpty) e.key: e.value.trim(),
  };

  // A suggestion disappears once the answers already say the same or more.
  bool marked(Map signal) {
    final topic = signal['topic'] as String;
    if (signal['kind'] == 'danger') return atRisk;
    if (signal['kind'] == 'difficulty') return detailed(topic);
    final current = detailed(topic) ? urgency[topic] : null;
    return current == 'today' || (signal['kind'] == 'week' && current == 'week');
  }

  void accept(Map signal, List questions) {
    final topic = signal['topic'] as String;
    if (marked(signal)) return;
    setState(() {
      switch (signal['kind']) {
        case 'danger':
          safety = 'unsafe';
        case 'difficulty':
          // How hard it is remains the person's own answer.
          step = questions.indexWhere((q) => q['id'] == topic) + 1;
        default:
          if (!detailed(topic)) worsening.add(topic);
          urgency[topic] = signal['kind'] == 'week' ? 'week' : 'today';
      }
    });
  }

  Future<void> submit(Map<String, dynamic> survey) async {
    final body = <String, dynamic>{
      'questionnaire_id': survey['id'],
      'version': survey['version'],
      'responses': answers,
      'ratings': ratings,
      'urgency': details(urgency),
      'support': details(support),
      'priority': priority ?? '',
      'question_focus': focusByTopic,
      'summary': summary.text.trim(),
      'needs': needs.toList(),
      'answers': {
        'immediate_threat': safety == 'urgent',
        if (safety == 'calm' || safety == 'unsafe')
          'unsafe_at_home': safety == 'unsafe',
      },
      'consent': consent,
      'external_llm_consent': external,
    };
    final payload = jsonEncode(body);
    if (previousPayload != payload) {
      requestKey = operationKey();
      previousPayload = payload;
    }
    setState(() {
      loading = true;
      error = null;
    });
    try {
      final result = await ref
          .read(apiProvider)
          .request(
            '/surveys/submissions',
            body: {...body, 'idempotency_key': requestKey},
          );
      if (mounted) context.go('/assessment/${result['id']}');
    } catch (_) {
      if (mounted)
        setState(
          () => error = 'Не удалось сохранить ответы. Попробуйте ещё раз.',
        );
    } finally {
      if (mounted) setState(() => loading = false);
    }
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: const Text('Моя неделя')),
    body: Center(
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 640),
        child: ref
            .watch(surveyProvider)
            .when(
              loading: () => const CircularProgressIndicator(),
              error:
                  (_, __) => TextButton(
                    onPressed: () => ref.invalidate(surveyProvider),
                    child: const Text('Загрузить вопросы повторно'),
                  ),
              data: (data) {
                final assistant =
                    ref.watch(assistantProvider).asData?.value ?? const {};
                final qs = data['questions'] as List;
                // Safety comes first, then the questionnaire, then the review.
                final reviewing = step > qs.length;
                final question =
                    step == 0 || reviewing ? null : qs[step - 1] as Map;
                final id = question?['id'] as String? ?? '';
                void next() {
                  setState(() {
                    step++;
                    if (step > qs.length) review();
                  });
                  if (step <= qs.length &&
                      assisted &&
                      !focusByTopic.containsKey(qs[step - 1]["id"]))
                    selectQuestion(qs[step - 1]["id"] as String);
                }

                return ListView(
                  key: ValueKey(step),
                  padding: const EdgeInsets.all(24),
                  children: [
                    LinearProgressIndicator(
                      value: (step + 1) / (qs.length + 2),
                    ),
                    const SizedBox(height: 16),
                    if (step == 0) ...[
                      Text(data['disclaimer'] as String),
                      const SizedBox(height: 12),
                      Text(
                        'Вам сейчас безопасно?',
                        style: Theme.of(context).textTheme.titleLarge,
                      ),
                      const Text(
                        'Ответ сохранится только вместе с опросом и с вашего согласия. Если вашим аккаунтом может пользоваться кто-то ещё, вопрос лучше пропустить.',
                      ),
                      const SizedBox(height: 12),
                      Wrap(
                        spacing: 6,
                        runSpacing: 6,
                        children: [
                          for (final e in safetyLabels.entries)
                            ChoiceChip(
                              label: Text(e.value),
                              selected: safety == e.key,
                              onSelected:
                                  (v) => setState(
                                    () => safety = v ? e.key : null,
                                  ),
                            ),
                        ],
                      ),
                      if (atRisk) ...[
                        const Text(
                          'Позвоните, когда это безопасно. SAYA не вызывает помощь за вас.',
                        ),
                        const SafetyContacts(),
                      ],
                      const SizedBox(height: 16),
                      FilledButton(
                        onPressed: next,
                        child: const Text('Дальше'),
                      ),
                      TextButton(
                        onPressed: () {
                          safety = null;
                          next();
                        },
                        child: const Text('Пропустить вопрос'),
                      ),
                    ] else if (!reviewing) ...[
                      if (assistant['focus'] == true)
                        SwitchListTile(
                          title: const Text('Подбирать вопросы с Gemini'),
                          subtitle: const Text(
                            'Разрешаю передавать Gemini тему и мои оценки для подбора следующего вопроса.',
                          ),
                          value: assisted,
                          onChanged: (value) {
                            setState(() {
                              assisted = value;
                              focusNotice = null;
                              if (!value) {
                                focusRequest++;
                                choosing = false;
                              }
                            });
                            if (value && (responses[id] ?? '').isEmpty)
                              selectQuestion(id);
                          },
                        ),
                      if (choosing) const LinearProgressIndicator(),
                      if (focusNotice != null) Text(focusNotice!),

                      Text(
                        'Вопрос $step из ${qs.length} · ${topicLabels[id]}',
                      ),
                      Text(
                        (question!['variants'] as Map?)?[focusByTopic[id]]
                                as String? ??
                            question['label'] as String,
                        style: Theme.of(context).textTheme.titleLarge,
                      ),
                      const SizedBox(height: 12),
                      TextFormField(
                        enabled: !choosing,
                        initialValue: responses[id],
                        minLines: 2,
                        maxLines: 5,
                        maxLength: 800,
                        decoration: const InputDecoration(
                          labelText: 'Ваш ответ',
                        ),
                        onChanged: (s) => responses[id] = s,
                      ),
                      if (id == 'priority') ...[
                        const Text('Что важнее решить первым?'),
                        choices(
                          {
                            for (final v in qs)
                              if (v['id'] != 'priority')
                                v['id'] as String: topicLabels[v['id']]!,
                          },
                          priority,
                          (v) => priority = v,
                        ),
                      ] else ...[
                        const Text('Что ближе к вашей ситуации?'),
                        choices(
                          (question['scale'] as List? ?? [])
                              .cast<String>()
                              .asMap(),
                          ratings[id],
                          (v) => put(ratings, id, v),
                        ),
                        if ((ratings[id] ?? 4) > 2)
                          CheckboxListTile(
                            value: worsening.contains(id),
                            title: const Text(
                              'В ближайшие дни может стать хуже',
                            ),
                            onChanged:
                                (v) => setState(
                                  () =>
                                      v!
                                          ? worsening.add(id)
                                          : worsening.remove(id),
                                ),
                          ),
                        if (detailed(id)) ...[
                          const SizedBox(height: 12),
                          const Text('Когда это нужно решить?'),
                          choices(
                            urgencyLabels,
                            urgency[id],
                            (v) => put(urgency, id, v),
                          ),
                          const SizedBox(height: 12),
                          const Text('Есть ли на кого опереться?'),
                          choices(
                            const {true: 'Есть', false: 'Нет'},
                            support[id],
                            (v) => put(support, id, v),
                          ),
                        ],
                      ],
                      const ExpansionTile(
                        title: Text('Тяжело прямо сейчас?'),
                        children: [
                          Text(
                            'SAYA не читает ответы в реальном времени. Можно сразу позвонить.',
                          ),
                          SafetyContacts(),
                        ],
                      ),
                      const SizedBox(height: 16),
                      FilledButton(
                        onPressed: choosing ? null : next,
                        child: Text(
                          step == qs.length ? 'Проверить ответы' : 'Дальше',
                        ),
                      ),
                      TextButton(
                        onPressed:
                            choosing
                                ? null
                                : () {
                                  responses.remove(id);
                                  ratings.remove(id);
                                  worsening.remove(id);
                                  if (id == 'priority') priority = null;
                                  next();
                                },
                        child: const Text('Пропустить вопрос'),
                      ),
                    ] else ...[
                      Text(
                        'Проверьте результат',
                        style: Theme.of(context).textTheme.headlineSmall,
                      ),
                      TextField(
                        controller: summary,
                        maxLength: 1800,
                        maxLines: 4,
                        decoration: const InputDecoration(
                          labelText: 'Моё описание ситуации',
                        ),
                        onChanged: (_) => setState(() {}),
                      ),
                      ListTile(
                        title: const Text('Безопасность'),
                        subtitle: Text(safetyLabels[safety] ?? 'Без ответа'),
                        onTap:
                            loading ? null : () => setState(() => step = 0),
                      ),
                      for (final e in qs.indexed)
                        ListTile(
                          title: Text(topicLabels[e.$2['id']]!),
                          subtitle: Text(answerSummary(e.$2 as Map)),
                          onTap:
                              loading
                                  ? null
                                  : () => setState(() => step = e.$1 + 1),
                        ),
                      if (assistant['signals'] == true && answers.isNotEmpty)
                        TextCheck(
                          request: {
                            'responses': answers,
                            'ratings': Map.of(ratings),
                            'urgency': details(urgency),
                          },
                          marked: marked,
                          onAccept: (s) => accept(s, qs),
                        ),
                      const Text('Какая помощь сейчас нужна?'),
                      Wrap(
                        spacing: 6,
                        children: [
                          for (final e in needLabels.entries)
                            if (e.key != 'emergency' &&
                                e.key != 'safety' &&
                                (e.key != 'financial' ||
                                    (ratings['expenses'] ?? 4) <= 1))
                              FilterChip(
                                label: Text(e.value),
                                selected: needs.contains(e.key),
                                onSelected:
                                    loading
                                        ? null
                                        : (v) => setState(() {
                                          if (v) {
                                            needs.add(e.key);
                                          } else {
                                            needs.remove(e.key);
                                          }
                                        }),
                              ),
                        ],
                      ),
                      if (atRisk) const SafetyContacts(),
                      CheckboxListTile(
                        value: consent,
                        title: const Text(
                          'Подтверждаю описание и оценки. Сохранить их и ответы в SAYA.',
                        ),
                        onChanged:
                            loading
                                ? null
                                : (v) => setState(() => consent = v!),
                      ),
                      CheckboxListTile(
                        value: external,
                        title: const Text(
                          'Разрешаю передать внешней модели оценки, выбранные направления и отметку экстренной помощи для дополнительных рекомендаций. Текст ответов и отметка о небезопасности дома по этому разрешению не передаются.',
                        ),
                        onChanged:
                            loading
                                ? null
                                : (v) => setState(() => external = v!),
                      ),
                      if (error != null) Text(error!),
                      FilledButton(
                        onPressed:
                            consent &&
                                    !loading &&
                                    (responses.values.any(
                                          (v) => v.trim().isNotEmpty,
                                        ) ||
                                        ratings.isNotEmpty ||
                                        summary.text.trim().isNotEmpty ||
                                        needs.isNotEmpty ||
                                        priority != null ||
                                        details(urgency).isNotEmpty ||
                                        atRisk)
                                ? () => submit(data)
                                : null,
                        child: Text(
                          loading ? 'Сохранение…' : 'Сохранить результат',
                        ),
                      ),
                    ],
                    if (step > 0)
                      TextButton(
                        onPressed:
                            (loading || choosing)
                                ? null
                                : () => setState(() => step--),
                        child: const Text('Назад'),
                      ),
                  ],
                );
              },
            ),
      ),
    ),
  );
}
