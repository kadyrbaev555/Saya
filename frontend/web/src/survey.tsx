import { useEffect, useRef, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { authorized } from "./api";
import { SafetyContacts, safetyLabels, type Safety } from "./safety";
import { TextCheck, type TextSignal } from "./signals";
import "./week.css";

export const topics: Record<string, string> = {
  housing: "Жильё",
  expenses: "Базовые расходы",
  work: "Работа",
  connection: "Общение",
  daily: "Повседневные дела",
  priority: "Приоритет",
  safety: "Безопасность",
};
export const directions: Record<string, string> = {
  housing: "Жильё",
  jobs: "Поиск работы",
  psychologist: "Психолог",
  social: "Социальная поддержка",
  financial: "Денежная поддержка",
  emergency: "Экстренная помощь",
  safety: "Безопасность",
};
const urgencies: Record<string, string> = {
  today: "Сегодня",
  week: "На этой неделе",
  later: "Может подождать",
};
interface Questionnaire {
  id: string;
  version: number;
  disclaimer: string;
  questions: {
    id: string;
    label: string;
    variants: Record<string, string> | null;
    scale: string[] | null;
  }[];
}

export function Survey() {
  const [data, setData] = useState<Questionnaire>();
  const [error, setError] = useState(false);
  const [attempt, retry] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    setError(false);
    authorized<Questionnaire>(
      "/surveys/interview?version=3",
      undefined,
      controller.signal,
    )
      .then(setData)
      .catch(() => {
        if (!controller.signal.aborted) setError(true);
      });
    return () => controller.abort();
  }, [attempt]);
  if (!data)
    return (
      <section>
        <h1>Моя неделя</h1>
        {error ? (
          <>
            <p role="alert">Не удалось загрузить вопросы.</p>
            <button onClick={() => retry(attempt + 1)}>Повторить</button>
          </>
        ) : (
          <p role="status">Загружаем вопросы…</p>
        )}
      </section>
    );
  return <Interview data={data} />;
}

function Interview({ data }: { data: Questionnaire }) {
  const navigate = useNavigate();
  const [step, setStep] = useState(0);
  useEffect(() => {
    scrollTo(0, 0);
  }, [step]);
  const [responses, setResponses] = useState<Record<string, string>>({});
  const [ratings, setRatings] = useState<Record<string, number>>({});
  const [urgency, setUrgency] = useState<Record<string, string>>({});
  const [support, setSupport] = useState<Record<string, boolean>>({});
  // Topics that are fine now but may get worse soon.
  const [worsening, setWorsening] = useState<string[]>([]);
  const [priority, setPriority] = useState("");
  const [focus, setFocus] = useState<Record<string, string>>({});
  const [assistant, setAssistant] = useState({ focus: false, signals: false });
  useEffect(() => {
    const controller = new AbortController();
    // Both features are optional, so a failure only hides them.
    authorized<typeof assistant>(
      "/surveys/interview/assistant",
      undefined,
      controller.signal,
    )
      .then(setAssistant)
      .catch(() => {});
    return () => controller.abort();
  }, []);
  const [assisted, setAssisted] = useState(false);
  const [selecting, setSelecting] = useState(false);
  const [notice, setNotice] = useState("");
  const focusRequest = useRef<AbortController | null>(null);
  useEffect(() => () => focusRequest.current?.abort(), []);
  const [summary, setSummary] = useState("");
  const lastDraft = useRef("");
  const [needs, setNeeds] = useState<string[]>([]);
  const [safety, setSafety] = useState<Safety>();
  const [consent, setConsent] = useState(false);
  const [external, setExternal] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const submission = useRef({ payload: "", key: "" });
  // Safety comes first, then the questionnaire, then the review.
  const q = data.questions[step - 1];
  const atRisk = safety === "unsafe" || safety === "urgent";
  const detailed = (topic: string) =>
    (ratings[topic] ?? 4) <= 2 || worsening.includes(topic);
  // Details of a topic that is no longer difficult are not submitted.
  function details<T>(values: Record<string, T>) {
    return Object.fromEntries(
      Object.entries(values).filter(([topic]) => detailed(topic)),
    );
  }
  function toggle<T>(values: Record<string, T>, topic: string, value: T) {
    const { [topic]: previous, ...rest } = values;
    return previous === value ? rest : { ...rest, [topic]: value };
  }
  async function choose(topic: string, scores: Record<string, number>) {
    focusRequest.current?.abort();
    const controller = new AbortController();
    focusRequest.current = controller;
    setSelecting(true);
    setNotice("");
    try {
      const { focus: variant } = await authorized<{ focus: string }>(
        "/surveys/interview/focus",
        { topic, ratings: scores, consent: true },
        controller.signal,
      );
      if (!controller.signal.aborted)
        setFocus((previous) => ({ ...previous, [topic]: variant }));
    } catch {
      if (!controller.signal.aborted) {
        setAssisted(false);
        setNotice("Подбор недоступен. Продолжите с основным вопросом.");
      }
    } finally {
      if (!controller.signal.aborted) setSelecting(false);
    }
  }
  function next(skip = false) {
    const answers = { ...responses },
      scores = { ...ratings };
    if (skip && !q) setSafety(undefined);
    else if (skip) {
      delete answers[q.id];
      delete scores[q.id];
      setResponses(answers);
      setRatings(scores);
      setWorsening(worsening.filter((topic) => topic !== q.id));
      if (q.id === "priority") setPriority("");
    }
    const nextQuestion = data.questions[step];
    if (!nextQuestion) {
      const draft = Object.entries(answers)
        .filter(([, v]) => v.trim())
        .map(([id, v]) => topics[id] + " — " + v.trim())
        .join("\n")
        .slice(0, 1800);
      if (summary === lastDraft.current) setSummary(draft);
      lastDraft.current = draft;
      if ((scores.expenses ?? 4) > 1)
        setNeeds(needs.filter((n) => n !== "financial"));
    } else if (assisted && !focus[nextQuestion.id])
      void choose(nextQuestion.id, scores);
    setStep(step + 1);
  }
  const answers = Object.fromEntries(
    Object.entries(responses)
      .map(([k, v]) => [k, v.trim()])
      .filter(([, v]) => v),
  );
  const hasContent =
    Object.keys(answers).length +
      Object.keys(ratings).length +
      Object.keys(details(urgency)).length +
      needs.length >
      0 ||
    !!priority ||
    !!summary.trim() ||
    atRisk;
  // A suggestion disappears once the answers already say the same or more.
  function marked({ topic, kind }: TextSignal) {
    if (kind === "danger") return atRisk;
    if (kind === "difficulty") return detailed(topic);
    const current = detailed(topic) ? urgency[topic] : undefined;
    return current === "today" || (kind === "week" && current === "week");
  }
  function accept(signal: TextSignal) {
    const { topic, kind } = signal;
    if (marked(signal)) return;
    if (kind === "danger") setSafety("unsafe");
    // How hard it is remains the person's own answer.
    else if (kind === "difficulty")
      setStep(data.questions.findIndex(({ id }) => id === topic) + 1);
    else {
      if (!detailed(topic)) setWorsening([...worsening, topic]);
      setUrgency({ ...urgency, [topic]: kind === "week" ? "week" : "today" });
    }
  }
  async function submit() {
    const body = {
      questionnaire_id: data.id,
      version: data.version,
      responses: answers,
      ratings,
      urgency: details(urgency),
      support: details(support),
      priority,
      question_focus: focus,
      summary: summary.trim(),
      needs,
      answers: {
        immediate_threat: safety === "urgent",
        ...((safety === "calm" || safety === "unsafe") && {
          unsafe_at_home: safety === "unsafe",
        }),
      },
      consent,
      external_llm_consent: external,
    };
    const payload = JSON.stringify(body);
    if (submission.current.payload !== payload)
      submission.current = { payload, key: crypto.randomUUID() };
    setBusy(true);
    setError("");
    try {
      const result = await authorized<{ id: string }>("/surveys/submissions", {
        ...body,
        idempotency_key: submission.current.key,
      });
      navigate("/assessment/" + encodeURIComponent(result.id), {
        replace: true,
      });
    } catch {
      setError("Не удалось сохранить ответы. Попробуйте ещё раз.");
      setBusy(false);
    }
  }
  return (
    <section className="week">
      <Link to="/profile">← В профиль</Link>
      <h1>Моя неделя</h1>
      <progress
        aria-label="Ход опроса"
        value={step + 1}
        max={data.questions.length + 2}
      />
      {step === 0 ? (
        <>
          <p>{data.disclaimer}</p>
          <h2>Вам сейчас безопасно?</h2>
          <p>
            Ответ сохранится только вместе с опросом и с вашего согласия. Если
            вашим аккаунтом может пользоваться кто-то ещё, вопрос лучше
            пропустить.
          </p>
          <div className="choices options">
            {(Object.keys(safetyLabels) as Safety[]).map((key) => (
              <button
                key={key}
                aria-pressed={safety === key}
                onClick={() => setSafety(safety === key ? undefined : key)}
              >
                {safetyLabels[key]}
              </button>
            ))}
          </div>
          <div aria-live="polite">
            {atRisk && (
              <>
                <p>
                  Позвоните, когда это безопасно. SAYA не вызывает помощь за
                  вас.
                </p>
                <SafetyContacts />
              </>
            )}
          </div>
          <button className="primary" onClick={() => next()}>
            Дальше
          </button>
          <button className="text" onClick={() => next(true)}>
            Пропустить вопрос
          </button>
        </>
      ) : q ? (
        <>
          <p className="eyebrow">
            {step} из {data.questions.length} · {topics[q.id]}
          </p>
          {assistant.focus && (
            <label className="check">
              <input
                type="checkbox"
                checked={assisted}
                onChange={(e) => {
                  setAssisted(e.target.checked);
                  setNotice("");
                  if (e.target.checked) void choose(q.id, ratings);
                  else {
                    focusRequest.current?.abort();
                    setSelecting(false);
                  }
                }}
              />
              Разрешаю Gemini использовать тему и мои оценки для подбора вопроса
            </label>
          )}
          {notice && <p role="status">{notice}</p>}
          <h2>{q.variants?.[focus[q.id]] ?? q.label}</h2>
          <label>
            Ваш ответ
            <textarea
              disabled={selecting}
              maxLength={800}
              value={responses[q.id] ?? ""}
              onChange={(e) =>
                setResponses({ ...responses, [q.id]: e.target.value })
              }
            />
          </label>
          {q.id === "priority" ? (
            <fieldset disabled={selecting}>
              <legend>Что важнее решить первым?</legend>
              <div className="choices options">
                {data.questions
                  .filter(({ id }) => id !== "priority")
                  .map(({ id }) => (
                    <button
                      key={id}
                      aria-pressed={priority === id}
                      onClick={() => setPriority(priority === id ? "" : id)}
                    >
                      {topics[id]}
                    </button>
                  ))}
              </div>
            </fieldset>
          ) : (
            <>
              <fieldset disabled={selecting}>
                <legend>Что ближе к вашей ситуации?</legend>
                <div className="choices options">
                  {q.scale?.map((label, n) => (
                    <button
                      key={n}
                      aria-pressed={ratings[q.id] === n}
                      onClick={() => setRatings(toggle(ratings, q.id, n))}
                    >
                      {label}
                    </button>
                  ))}
                </div>
              </fieldset>
              {(ratings[q.id] ?? 4) > 2 && (
                <label className="check">
                  <input
                    type="checkbox"
                    disabled={selecting}
                    checked={worsening.includes(q.id)}
                    onChange={(e) =>
                      setWorsening(
                        e.target.checked
                          ? [...worsening, q.id]
                          : worsening.filter((topic) => topic !== q.id),
                      )
                    }
                  />
                  В ближайшие дни может стать хуже
                </label>
              )}
              {detailed(q.id) && (
                <>
                  <fieldset disabled={selecting}>
                    <legend>Когда это нужно решить?</legend>
                    <div className="choices wrap">
                      {Object.entries(urgencies).map(([key, label]) => (
                        <button
                          key={key}
                          aria-pressed={urgency[q.id] === key}
                          onClick={() => setUrgency(toggle(urgency, q.id, key))}
                        >
                          {label}
                        </button>
                      ))}
                    </div>
                  </fieldset>
                  <fieldset disabled={selecting}>
                    <legend>Есть ли на кого опереться?</legend>
                    <div className="choices wrap">
                      {[true, false].map((value) => (
                        <button
                          key={String(value)}
                          aria-pressed={support[q.id] === value}
                          onClick={() =>
                            setSupport(toggle(support, q.id, value))
                          }
                        >
                          {value ? "Есть" : "Нет"}
                        </button>
                      ))}
                    </div>
                  </fieldset>
                </>
              )}
            </>
          )}
          <details>
            <summary>Тяжело прямо сейчас?</summary>
            <p>
              SAYA не читает ответы в реальном времени. Можно сразу позвонить.
            </p>
            <SafetyContacts />
          </details>
          <button
            className="primary"
            disabled={selecting}
            onClick={() => next()}
          >
            {step === data.questions.length ? "Проверить ответы" : "Дальше"}
          </button>
          <button
            className="text"
            disabled={selecting}
            onClick={() => next(true)}
          >
            Пропустить вопрос
          </button>
        </>
      ) : (
        <fieldset disabled={busy}>
          <h2>Проверьте ответы</h2>
          <label>
            Моё описание ситуации
            <textarea
              maxLength={1800}
              value={summary}
              onChange={(e) => setSummary(e.target.value)}
            />
          </label>
          <button className="review" onClick={() => setStep(0)}>
            Безопасность
            <small>{safety ? safetyLabels[safety] : "Без ответа"}</small>
          </button>
          {data.questions.map((v, i) => (
            <button
              className="review"
              key={v.id}
              onClick={() => setStep(i + 1)}
            >
              {topics[v.id]}
              <small>
                {[
                  v.scale?.[ratings[v.id]],
                  v.id === "priority" && topics[priority],
                  detailed(v.id) && urgencies[urgency[v.id]],
                  answers[v.id],
                ]
                  .filter(Boolean)
                  .join(" · ") || "Без ответа"}
              </small>
            </button>
          ))}
          {assistant.signals && Object.keys(answers).length > 0 && (
            <TextCheck
              request={{
                responses: answers,
                ratings,
                urgency: details(urgency),
              }}
              marked={marked}
              onAccept={accept}
            />
          )}
          <h3>Какая помощь нужна?</h3>
          {Object.entries(directions)
            .filter(
              ([k]) =>
                k !== "emergency" &&
                k !== "safety" &&
                (k !== "financial" || (ratings.expenses ?? 4) <= 1),
            )
            .map(([k, label]) => (
              <label className="check" key={k}>
                <input
                  type="checkbox"
                  checked={needs.includes(k)}
                  onChange={(e) =>
                    setNeeds(
                      e.target.checked
                        ? [...needs, k]
                        : needs.filter((n) => n !== k),
                    )
                  }
                />
                {label}
              </label>
            ))}
          {atRisk && (
            <>
              <h3>Если дома небезопасно</h3>
              <p>
                Позвоните, когда это безопасно. SAYA не вызывает помощь за вас.
              </p>
              <SafetyContacts />
            </>
          )}
          <hr />
          <label className="check">
            <input
              type="checkbox"
              checked={consent}
              onChange={(e) => setConsent(e.target.checked)}
            />
            Подтверждаю описание и оценки. Разрешаю сохранить ответы в SAYA на
            год. Удалить их можно раньше в профиле.
          </label>
          <label className="check">
            <input
              type="checkbox"
              checked={external}
              onChange={(e) => setExternal(e.target.checked)}
            />
            Разрешаю передать внешней модели оценки, выбранные направления и
            отметку экстренной помощи для дополнительных рекомендаций. Текст
            ответов и отметка о небезопасности дома по этому разрешению не
            передаются.
          </label>
          {error && <p role="alert">{error}</p>}
          <button
            className="primary"
            disabled={!consent || !hasContent || busy}
            onClick={submit}
          >
            {busy ? "Сохраняем…" : "Сохранить результат"}
          </button>
        </fieldset>
      )}
      {step > 0 && (
        <button
          className="text"
          disabled={busy || selecting}
          onClick={() => setStep(step - 1)}
        >
          Назад
        </button>
      )}
    </section>
  );
}
