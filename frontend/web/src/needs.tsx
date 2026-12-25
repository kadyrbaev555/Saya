import { useState } from "react";
import { Link } from "react-router-dom";
import { authorized } from "./api";
import { AppealEditor } from "./appeals";
import { directions, topics } from "./survey";

export interface Need {
  topic: string;
  level: "now" | "week" | "plan" | "supported" | "unknown";
  reasons: string[] | null;
  first_step: string;
  direction: string;
  trend: "" | "worse" | "better";
  outcome: string;
}
export const levels: Record<Need["level"], string> = {
  now: "Нужно сейчас",
  week: "На этой неделе",
  plan: "Можно планировать",
  supported: "Опора есть",
  unknown: "Мало данных",
};

const trends = { worse: "стало труднее", better: "стало легче" };
const outcomes: Record<string, string> = {
  helped: "Помогло",
  partly: "Частично",
  no_help: "Не помогло",
  not_tried: "Ещё не пробовали",
};

function Level({ need }: { need: Need }) {
  return (
    <>
      {levels[need.level]}
      {need.trend && " · " + trends[need.trend]}
    </>
  );
}

/** The next result takes this report into account. */
function Outcome({ need, assessment }: { need: Need; assessment: string }) {
  const [saved, setSaved] = useState(need.outcome);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  async function report(value: string) {
    const outcome = saved === value ? "" : value;
    setBusy(true);
    setFailed(false);
    try {
      await authorized(
        "/assessments/" + encodeURIComponent(assessment) + "/outcomes",
        { topic: need.topic, outcome },
      );
      setSaved(outcome);
    } catch {
      setFailed(true);
    } finally {
      setBusy(false);
    }
  }
  return (
    <fieldset disabled={busy}>
      <legend>Когда попробуете, отметьте, помогло ли это</legend>
      <div className="choices wrap">
        {Object.entries(outcomes).map(([key, label]) => (
          <button
            key={key}
            aria-pressed={saved === key}
            onClick={() => report(key)}
          >
            {label}
          </button>
        ))}
      </div>
      {failed && <p role="alert">Не удалось сохранить отметку.</p>}
    </fieldset>
  );
}

export function Direction({
  id,
  assessment,
  summary,
}: {
  id: string;
  assessment: string;
  summary: string;
}) {
  if (id === "financial")
    return <AppealEditor assessment={assessment} summary={summary} />;
  return Object.hasOwn(directions, id) ? (
    <Link to={"/support/" + id}>{directions[id]}</Link>
  ) : (
    <>{id}</>
  );
}

/** Up to three needs to act on first. Safety has its own block above them. */
export function mainNeeds(needs: Need[]) {
  return needs.filter((n) => n.topic !== "safety" && n.first_step).slice(0, 3);
}

export function Needs({
  needs,
  assessment,
  summary,
}: {
  needs: Need[];
  assessment: string;
  summary: string;
}) {
  const main = mainNeeds(needs);
  const rest = needs.filter((n) => n.topic !== "safety" && !main.includes(n));
  const unsafe = needs.some((n) => n.topic === "safety" && n.level === "now");
  const answered = needs.some(
    (n) => n.topic !== "safety" && n.level !== "unknown",
  );
  return (
    <>
      <h2>
        {main.length
          ? "С чего начать"
          : !answered
            ? "Подсказать пока нечего"
            : unsafe
              ? "Остальные темы"
              : "Срочных потребностей не видно"}
      </h2>
      {!answered && (
        <p>
          Вы не выбрали варианты по темам, а текст ответов SAYA сама не
          оценивает. <Link to="/survey">Пройти опрос ещё раз</Link> или{" "}
          <Link to="/home">выбрать помощь самостоятельно</Link>.
        </p>
      )}
      {main.map((n) => (
        <article className={"history-entry need " + n.level} key={n.topic}>
          <h3>{topics[n.topic]}</h3>
          <strong>
            <Level need={n} />
          </strong>
          <p>{n.first_step}</p>
          <Direction
            id={n.direction}
            assessment={assessment}
            summary={summary}
          />
          {n.direction === "financial" && (
            <p>
              <Link to="/support/social">{directions.social}</Link>
            </p>
          )}
          <details>
            <summary>Почему так</summary>
            <ul>
              {n.reasons?.map((text) => (
                <li key={text}>{text}</li>
              ))}
            </ul>
          </details>
          <Outcome need={n} assessment={assessment} />
        </article>
      ))}
      {answered && rest.length > 0 && (
        <ul>
          {rest.map((n) => (
            <li key={n.topic}>
              {topics[n.topic]} · <Level need={n} />
            </li>
          ))}
        </ul>
      )}
    </>
  );
}
