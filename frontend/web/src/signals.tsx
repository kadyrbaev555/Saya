import { useEffect, useRef, useState } from "react";
import { authorized } from "./api";
import { SafetyContacts } from "./safety";
import { topics } from "./survey";

export interface TextSignal {
  topic: string;
  kind: "today" | "week" | "difficulty" | "danger" | "self_harm";
  quote: string;
}

function suggestion({ topic, kind }: TextSignal) {
  if (kind === "danger") return "Отметить, что дома небезопасно?";
  if (kind === "self_harm")
    return "Похоже, вам очень тяжело. Отметить, что помощь нужна сегодня?";
  if (kind === "difficulty")
    return topics[topic] + ": похоже, есть трудность. Уточнить ответ?";
  return (
    topics[topic] +
    (kind === "today"
      ? ": отметить, что решить нужно сегодня?"
      : ": отметить, что решить нужно на этой неделе?")
  );
}

/**
 * Optional check of the text for urgency the person has not marked. It only
 * suggests: nothing changes until the person agrees.
 */
export function TextCheck({
  request,
  marked,
  onAccept,
}: {
  request: object;
  marked: (signal: TextSignal) => boolean;
  onAccept: (signal: TextSignal) => void;
}) {
  const [consent, setConsent] = useState(false);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const [found, setFound] = useState<TextSignal[]>();
  const [declined, setDeclined] = useState<TextSignal[]>([]);
  const call = useRef<AbortController | null>(null);
  useEffect(() => () => call.current?.abort(), []);
  async function check() {
    const controller = new AbortController();
    call.current = controller;
    setBusy(true);
    setFailed(false);
    setFound(undefined);
    setDeclined([]);
    try {
      const { items } = await authorized<{ items: TextSignal[] }>(
        "/surveys/interview/signals",
        { ...request, consent: true },
        controller.signal,
      );
      if (!controller.signal.aborted) setFound(items);
    } catch {
      if (!controller.signal.aborted) setFailed(true);
    } finally {
      if (!controller.signal.aborted) setBusy(false);
    }
  }
  function agree(value: boolean) {
    setConsent(value);
    if (value) return;
    call.current?.abort();
    setBusy(false);
  }
  const open = found?.filter((s) => !marked(s) && !declined.includes(s)) ?? [];
  return (
    <>
      <h3>Проверить, не упущено ли важное</h3>
      <p>
        По желанию Gemini прочитает ответы и подскажет, если в тексте есть срок
        или трудность без отметки. Решаете вы.
      </p>
      <label className="check">
        <input
          type="checkbox"
          checked={consent}
          onChange={(e) => agree(e.target.checked)}
        />
        Разрешаю один раз передать текст моих ответов в Google Gemini. Имя,
        почта и оценки не передаются, но личные сведения из самого текста уйдут
        вместе с ним.
      </label>
      <div className="choices">
        <button disabled={!consent || busy} onClick={check}>
          {busy ? "Проверяем…" : "Проверить текст"}
        </button>
      </div>
      <div aria-live="polite">
        {failed && (
          <p>Проверка недоступна. Результат можно сохранить и без неё.</p>
        )}
        {found?.some((s) => s.kind === "self_harm") && (
          <>
            <p>
              Вы написали о том, что очень тяжело. Можно поговорить с человеком
              прямо сейчас.
            </p>
            <SafetyContacts />
          </>
        )}
        {open.map((s) => (
          <div className="history-entry" key={s.topic + s.kind}>
            <p>Вы написали: «{s.quote}»</p>
            <p>{suggestion(s)}</p>
            <div className="choices wrap">
              <button onClick={() => onAccept(s)}>
                {s.kind === "difficulty" ? "Уточнить" : "Да, отметить"}
              </button>
              <button onClick={() => setDeclined([...declined, s])}>Нет</button>
            </div>
          </div>
        ))}
        {found && !open.length && (
          <p>
            {found.length
              ? "Подсказок больше нет."
              : "Подсказок нет. Проверка может что-то пропустить, поэтому просмотрите ответы сами."}
          </p>
        )}
      </div>
    </>
  );
}
