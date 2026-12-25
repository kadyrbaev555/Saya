import { Link } from "react-router-dom";
import { AppealEditor } from "./appeals";
import { directions, topics } from "./survey";

export interface Need {
  topic: string;
  level: "now" | "week" | "plan" | "supported" | "unknown";
  reasons: string[] | null;
  first_step: string;
  direction: string;
}
export const levels: Record<Need["level"], string> = {
  now: "Нужно сейчас",
  week: "На этой неделе",
  plan: "Можно планировать",
  supported: "Опора есть",
  unknown: "Мало данных",
};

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
  return (
    <>
      <h2>{main.length ? "С чего начать" : "Срочных потребностей не видно"}</h2>
      {main.map((n) => (
        <article className={"history-entry need " + n.level} key={n.topic}>
          <h3>{topics[n.topic]}</h3>
          <strong>{levels[n.level]}</strong>
          <p>{n.first_step}</p>
          <Direction
            id={n.direction}
            assessment={assessment}
            summary={summary}
          />
          <details>
            <summary>Почему так</summary>
            <ul>
              {n.reasons?.map((text) => (
                <li key={text}>{text}</li>
              ))}
            </ul>
          </details>
        </article>
      ))}
      {rest.length > 0 && (
        <ul>
          {rest.map((n) => (
            <li key={n.topic}>
              {topics[n.topic]} · {levels[n.level]}
            </li>
          ))}
        </ul>
      )}
    </>
  );
}
