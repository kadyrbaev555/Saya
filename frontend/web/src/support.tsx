import { lazy, Suspense, useState, useEffect, useRef } from "react";
import { Link, Navigate, useParams } from "react-router-dom";
import { Weekly } from "./history";
import { directions } from "./survey";
import { authorized } from "./api";
import { SafetyContacts } from "./safety";
import { Directory } from "./directory";
import "./support.css";

const Housing = lazy(() => import("./housing"));
const descriptions: Record<string, string> = {
  housing: "Аренда на ночь и центры временного проживания",
  jobs: "Вакансии и карьерные центры",
  psychologist: "Телефоны доверия и консультации",
  social: "Пособия, фонды, юрист, волонтёры",
  safety: "Если дома небезопасно",
  emergency: "Номера служб Казахстана",
};
export function Home() {
  return (
    <section className="week">
      <nav className="support-nav">
        <Link to="/profile">Профиль</Link>
        <Link to="/history">История по неделям</Link>
        <Link to="/appeals">Помочь человеку</Link>
      </nav>
      <h1>Какая помощь вам нужна?</h1>
      <Weekly />
      <div className="support-grid">
        {Object.entries(descriptions).map(([k, desc]) => (
          <Link key={k} to={"/support/" + k}>
            <strong>{directions[k]}</strong>
            <small>{desc}</small>
          </Link>
        ))}
      </div>
      <p>
        <Link to="/survey">Пройти опрос «Моя неделя» →</Link>
      </p>
    </section>
  );
}

function Jobs() {
  const [text, setText] = useState(""),
    [confirmed, setConfirmed] = useState(""),
    [busy, setBusy] = useState(false),
    [failed, setFailed] = useState(false);
  const [items, setItems] = useState<
    { title: string; employer: string; url: string }[] | null
  >(null);
  async function search() {
    const query = text.trim();
    if (!query || busy) return;
    setConfirmed(query);
    setBusy(true);
    setFailed(false);
    setItems(null);
    try {
      const result = await authorized<{ items: NonNullable<typeof items> }>(
        "/support/vacancies",
        { text: query, area: "160" },
      );
      setItems(result.items ?? []);
    } catch {
      setFailed(true);
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void search();
        }}
      >
        <label>
          Навыки или профессия
          <input
            placeholder="Например, ремонт техники"
            value={text}
            maxLength={160}
            disabled={busy}
            onChange={(e) => setText(e.target.value)}
          />
        </label>
        <button className="primary" disabled={!text.trim() || busy}>
          {busy ? "Ищем вакансии…" : "Искать на HeadHunter"}
        </button>
      </form>
      {failed && (
        <p role="alert">
          HeadHunter сейчас недоступен. Повторите поиск или откройте hh.kz.
        </p>
      )}
      {items?.length === 0 && (
        <p role="status">По этим словам в Алматы вакансий не найдено.</p>
      )}
      {items?.map((v) => (
        <article className="history-entry" key={v.url}>
          <a href={v.url} target="_blank" rel="noreferrer">
            {v.title}
          </a>
          <p>{v.employer}</p>
        </article>
      ))}
      {confirmed && (
        <p>
          <a
            href={
              "https://hh.kz/search/vacancy?" +
              new URLSearchParams({ area: "160", text: confirmed })
            }
            target="_blank"
            rel="noreferrer"
          >
            Открыть этот поиск на hh.kz ↗
          </a>
        </p>
      )}
    </>
  );
}
function Draft() {
  const [draft, setDraft] = useState(""),
    [notice, setNotice] = useState(""),
    edited = useRef(false);
  useEffect(() => {
    const controller = new AbortController(),
      signal = controller.signal;
    async function fill() {
      const { id } = await authorized<{ id: string }>(
        "/surveys/latest",
        undefined,
        signal,
      );
      if (!id) return;
      const result = await authorized<{ status: string; summary: string }>(
        "/assessments/" + encodeURIComponent(id),
        undefined,
        signal,
      );
      if (!signal.aborted && !edited.current && result.status === "completed")
        setDraft(result.summary ?? "");
    }
    void fill().catch(() => {});
    return () => controller.abort();
  }, []);
  return (
    <>
      <label>
        Что вы хотите рассказать?
        <textarea
          value={draft}
          onChange={(e) => {
            edited.current = true;
            setDraft(e.target.value);
            setNotice("");
          }}
        />
      </label>
      <button
        className="text"
        disabled={!draft.trim()}
        onClick={async () => {
          try {
            await navigator.clipboard.writeText(draft.trim());
            setNotice("Обращение скопировано.");
          } catch {
            setNotice("Выделите текст и скопируйте его вручную.");
          }
        }}
      >
        Скопировать обращение
      </button>
      {notice && <p role="status">{notice}</p>}
    </>
  );
}
export function Support({ signedIn }: { signedIn: boolean }) {
  const { kind = "" } = useParams();
  if (!Object.hasOwn(descriptions, kind))
    return <Navigate to="/home" replace />;
  if (!signedIn && kind !== "emergency" && kind !== "safety")
    return <Navigate to="/login" replace />;
  return (
    <section className="week">
      <Link to={signedIn ? "/home" : "/login"}>
        {signedIn ? "← На главную" : "← Войти"}
      </Link>
      <h1>{directions[kind]}</h1>
      {kind === "housing" ? (
        <Suspense fallback={<p>Загружаем районы…</p>}>
          <Housing />
          <Directory kind="housing" title="Где временно остановиться" />
        </Suspense>
      ) : kind === "jobs" ? (
        <>
          <Jobs />
          <Directory kind="jobs" title="Карьерные центры" />
        </>
      ) : kind === "safety" ? (
        <>
          <SafetyContacts />
          <p>
            Быстрый выход завершает сессию и открывает нейтральную страницу.
            Историю браузера он не удаляет.
          </p>
        </>
      ) : kind === "emergency" ? (
        <ul className="contacts">
          {Object.entries({
            112: "Единая экстренная служба",
            101: "Пожарные и спасатели",
            102: "Полиция",
            103: "Скорая медицинская помощь",
            104: "Аварийная газовая служба",
          }).map(([n, label]) => (
            <li key={n}>
              <a href={"tel:" + n}>
                {n} · {label}
              </a>
            </li>
          ))}
        </ul>
      ) : (
        <div key={kind}>
          <Directory kind={kind} title="Куда обратиться" />
          <h2>Подготовить обращение</h2>
          <Draft />
        </div>
      )}
    </section>
  );
}
