import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { authorized, publicGet } from "./api";

interface Organization {
  id: string;
  name: string;
  city: string;
  address: string;
  phones: { number: string; label: string }[];
  url: string;
  hours: string;
  conditions: string;
  source: string;
  source_date: string;
  checked_on: string;
  phone_confirmed_on: string;
  stale: boolean;
  hidden?: boolean;
}
const cities: Record<string, string> = {
  almaty: "Алматы",
  astana: "Астана",
  "": "Другой город",
};
const day = (iso: string) => iso.split("-").reverse().join(".");

function Card({ item }: { item: Organization }) {
  return (
    <>
      <h3>{item.name}</h3>
      <p>{item.conditions}</p>
      {item.address && (
        <p>
          {cities[item.city]}, {item.address}
        </p>
      )}
      {item.hours && <p>{item.hours}</p>}
      <ul className="contacts">
        {item.phones.map(({ number, label }) => (
          <li key={number}>
            <a href={"tel:" + number.replace(/[^+\d]/g, "")}>{number}</a>
            {label && " · " + label}
          </li>
        ))}
        {item.url && (
          <li>
            <a href={item.url} target="_blank" rel="noreferrer">
              Сайт организации ↗
            </a>
          </li>
        )}
      </ul>
      {item.stale && (
        <p>
          <strong>Данные могли устареть.</strong> Сначала позвоните.
        </p>
      )}
      <small>
        {item.phone_confirmed_on
          ? "Проверено звонком " + day(item.phone_confirmed_on)
          : "Звонком не проверено"}{" "}
        ·{" "}
        <a href={item.source} target="_blank" rel="noreferrer">
          источник
        </a>{" "}
        {item.source_date
          ? "от " + day(item.source_date)
          : "просмотрен " + day(item.checked_on)}
      </small>
    </>
  );
}

export function Directory({ kind, title }: { kind: string; title: string }) {
  const [city, setCity] = useState("almaty");
  const [items, setItems] = useState<Organization[]>();
  const [failed, setFailed] = useState(false);
  const [attempt, retry] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    setItems(undefined);
    setFailed(false);
    publicGet<{ items: Organization[] }>(
      "/support/organizations?" + new URLSearchParams({ kind, city }),
      controller.signal,
    )
      .then((v) => setItems(v.items))
      .catch(() => {
        if (!controller.signal.aborted) setFailed(true);
      });
    return () => controller.abort();
  }, [kind, city, attempt]);
  return (
    <section aria-label={title}>
      <h2>{title}</h2>
      <label htmlFor="city">Город</label>
      <select id="city" value={city} onChange={(e) => setCity(e.target.value)}>
        {Object.entries(cities).map(([id, name]) => (
          <option key={id} value={id}>
            {name}
          </option>
        ))}
      </select>
      {failed ? (
        <div role="alert">
          <p>
            Список не загрузился. Можно позвонить на <a href="tel:1414">1414</a>{" "}
            или открыть <Link to="/support/emergency">экстренные номера</Link>.
          </p>
          <button className="text" onClick={() => retry(attempt + 1)}>
            Повторить
          </button>
        </div>
      ) : !items ? (
        <p role="status">Загружаем список…</p>
      ) : items.length ? (
        items.map((item) => (
          <article className="history-entry" key={item.id}>
            <Card item={item} />
          </article>
        ))
      ) : (
        <p>
          Для этого города проверенных организаций пока нет. Позвоните на{" "}
          <a href="tel:1414">1414</a>: подскажут, куда обратиться рядом.
        </p>
      )}
    </section>
  );
}

/** The moderator calls each organization and records the result. */
export function DirectoryReview() {
  const [items, setItems] = useState<Organization[]>();
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const base = "/support/organizations/";
  async function load(action?: string) {
    setBusy(true);
    setFailed(false);
    try {
      if (action) await authorized<void>(base + action, {});
      const v = await authorized<{ items: Organization[] }>(base + "review");
      setItems(v.items);
    } catch {
      setFailed(true);
    } finally {
      setBusy(false);
    }
  }
  useEffect(() => {
    void load();
  }, []);
  return (
    <section className="week">
      <Link to="/profile">← В профиль</Link>
      <h1>Проверка каталога</h1>
      <p>
        Позвоните в организацию и сверьте условия, адрес и график. Скрытые
        записи пользователи не видят.
      </p>
      {failed && (
        <div role="alert">
          Не удалось выполнить действие.{" "}
          <button className="text" onClick={() => load()}>
            Обновить
          </button>
        </div>
      )}
      {!items && busy && <p role="status">Загружаем список…</p>}
      {items?.map((item) => (
        <article className="history-entry" key={item.id}>
          {item.hidden && <strong>Скрыто</strong>}
          <Card item={item} />
          <div className="choices wrap">
            <button disabled={busy} onClick={() => load(item.id + "/confirm")}>
              Дозвонился, всё верно
            </button>
            <button
              disabled={busy}
              onClick={() => load(item.id + (item.hidden ? "/show" : "/hide"))}
            >
              {item.hidden ? "Показывать" : "Скрыть"}
            </button>
          </div>
        </article>
      ))}
    </section>
  );
}
