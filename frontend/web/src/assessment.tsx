import { useEffect, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { assessmentChannel } from "./realtime";
import { Weekly } from "./history";
import { ApiError, authorized } from "./api";
import { topics } from "./survey";
import { Direction, mainNeeds, Needs, type Need } from "./needs";
import { SafetyContacts } from "./safety";

interface Result {
  status: "pending" | "completed" | "failed";
  version: number;
  summary: string;
  ratings: Record<string, number> | null;
  percentage: number | null;
  directions: string[] | null;
  needs: Need[] | null;
  recommendations: string[] | null;
  disclaimer: string;
  provider: string;
}
export function LatestAssessment() {
  const [id, setId] = useState("");
  const [failed, setFailed] = useState(false);
  const [attempt, retry] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    setFailed(false);
    authorized<{ id: string }>("/surveys/latest", undefined, controller.signal)
      .then((result) => setId(result.id))
      .catch(() => {
        if (!controller.signal.aborted) setFailed(true);
      });
    return () => controller.abort();
  }, [attempt]);
  if (failed)
    return (
      <button className="text" onClick={() => retry(attempt + 1)}>
        Загрузить последний результат
      </button>
    );
  return id ? (
    <p>
      <Link to={"/assessment/" + encodeURIComponent(id)}>
        Последний результат
      </Link>
    </p>
  ) : null;
}
export function ProfileUpdates({ owner }: { owner: string }) {
  const [status, setStatus] = useState("Подключение…");
  const [revision, refresh] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    const { client, subscription } = assessmentChannel(
      owner,
      controller.signal,
    );
    subscription.on("subscribed", () => {
      setStatus("Подключено");
      refresh((n) => n + 1);
    });
    subscription.on("subscribing", () => setStatus("Подключение…"));
    subscription.on("publication", ({ data }) => {
      if (
        data?.version === 1 &&
        [
          "assessment.completed",
          "assessment.failed",
          "demo.completed",
        ].includes(data.event)
      ) {
        refresh((n) => n + 1);
        setStatus("Данные обновлены");
      }
    });
    subscription.subscribe();
    client.connect();
    return () => {
      controller.abort();
      client.disconnect();
    };
  }, [owner]);
  return (
    <div>
      <div key={revision}>
        <Weekly />
        <LatestAssessment />
      </div>
      <small>Обновления · {status}</small>
    </div>
  );
}
export function Assessment({ owner }: { owner: string }) {
  const { id = "" } = useParams();
  return <ResultPage key={owner + id} id={id} owner={owner} />;
}
function ResultPage({ id, owner }: { id: string; owner: string }) {
  const [result, setResult] = useState<Result>();
  const [error, setError] = useState(false);
  const [missing, setMissing] = useState(false);
  const [attempt, retry] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    const signal = controller.signal;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let running = false,
      queued = false,
      // The result is final for polling, but recommendations may still arrive.
      settled = false,
      done = false;
    const { client, subscription } = assessmentChannel(owner, signal);
    async function load() {
      if (done || signal.aborted) return;
      if (running) {
        queued = true;
        return;
      }
      running = true;
      clearTimeout(timer);
      try {
        const current = await authorized<Result>(
          "/assessments/" + encodeURIComponent(id),
          undefined,
          signal,
        );
        if (signal.aborted) return;
        setResult(current);
        setError(false);
        settled = current.status !== "pending";
      } catch (err) {
        if (
          err instanceof ApiError &&
          [400, 401, 403, 404].includes(err.status)
        ) {
          done = true;
          client.disconnect();
        }
        if (signal.aborted) return;
        if (err instanceof ApiError && [400, 404].includes(err.status)) {
          setResult(undefined);
          setMissing(true);
        } else if (done || !settled) setError(true);
      } finally {
        running = false;
        if (!signal.aborted && !done && (queued || !settled))
          timer = setTimeout(load, queued ? 0 : 3000);
        queued = false;
      }
    }
    subscription.on("subscribed", () => void load());
    subscription.on("publication", ({ data }) => {
      if (
        data?.version === 1 &&
        data.assessment_id === id &&
        ["assessment.completed", "assessment.failed"].includes(data.event)
      )
        void load();
    });
    subscription.subscribe();
    client.connect();
    void load();
    return () => {
      controller.abort();
      clearTimeout(timer);
      client.disconnect();
    };
  }, [owner, id, attempt]);
  if (missing)
    return (
      <section className="week">
        <Link to="/history">← К истории</Link>
        <h1>Результата нет</h1>
        <p>Он удалён или открыт в другом аккаунте.</p>
      </section>
    );
  const summary = result?.summary ?? "";
  // Version 3 links each main need to its help, and safety has its own block.
  const shown =
    result?.version === 3
      ? [
          "emergency",
          "safety",
          ...mainNeeds(result.needs ?? []).flatMap((n) =>
            // The money card also links to social organisations.
            n.direction === "financial" ? ["financial", "social"] : n.direction,
          ),
        ]
      : [];
  const others = (result?.directions ?? []).filter((k) => !shown.includes(k));
  return (
    <section className="week">
      <Link to="/profile">← В профиль</Link>
      <h1>
        {result?.status === "completed"
          ? "Результат готов"
          : result?.status === "failed"
            ? "Анализ недоступен"
            : "Результат недели"}
      </h1>
      {error && (
        <div role="alert">
          Не удалось получить результат.{" "}
          <button className="text" onClick={() => retry(attempt + 1)}>
            Повторить
          </button>
        </div>
      )}
      {(!result || result.status === "pending") && !error && (
        <p role="status">Подготовка результата…</p>
      )}
      {result && (
        <>
          <p>{result.disclaimer}</p>
          {result.directions?.some((key) =>
            ["emergency", "safety"].includes(key),
          ) && (
            <>
              <h2>Сначала безопасность</h2>
              <SafetyContacts />
            </>
          )}
          {result.status === "completed" && [2, 3].includes(result.version) && (
            <>
              {result.version === 3 ? (
                <Needs
                  needs={result.needs ?? []}
                  assessment={id}
                  summary={summary}
                />
              ) : (
                <>
                  <h2>
                    {result.percentage != null
                      ? "Моя оценка недели — " + result.percentage + "%"
                      : "Мои оценки"}
                  </h2>
                  <p>
                    {result.percentage == null
                      ? "Общий процент появится при заполнении всех пяти оценок."
                      : "Сумма пяти оценок из 20 возможных в процентах."}
                  </p>
                  {Object.entries(result.ratings ?? {}).map(([key, value]) => (
                    <p key={key}>
                      {topics[key]} · {value}/4
                    </p>
                  ))}
                </>
              )}
              {result.summary && <blockquote>{result.summary}</blockquote>}
              {others.length > 0 && (
                <>
                  <h2>
                    {result.version === 3
                      ? "Куда ещё обратиться"
                      : "Направления поддержки"}
                  </h2>
                  <ul>
                    {others.map((key) => (
                      <li key={key}>
                        <Direction id={key} assessment={id} summary={summary} />
                      </li>
                    ))}
                  </ul>
                </>
              )}
            </>
          )}
          {!!result.recommendations?.length && (
            <>
              <h2>Рекомендации</h2>
              <ul>
                {result.recommendations.map((text, i) => (
                  <li key={i}>{text}</li>
                ))}
              </ul>
            </>
          )}
          {result.provider === "demonstration-mock" && (
            <small>Использована демонстрационная модель.</small>
          )}
        </>
      )}
    </section>
  );
}
