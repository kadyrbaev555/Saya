import { useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { api, ApiError, authorized } from "./api";

async function download() {
  const data = await authorized<object>("/users/me/export");
  const url = URL.createObjectURL(
    new Blob([JSON.stringify(data, null, 2)], { type: "application/json" }),
  );
  const link = document.createElement("a");
  link.href = url;
  link.download = "saya-data.json";
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export function DataPage({ onDeleted }: { onDeleted: () => void }) {
  const [busy, setBusy] = useState(false);
  const [step, setStep] = useState<"surveys" | "account">();
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  async function run(action: () => Promise<void>, done: string) {
    setBusy(true);
    setNotice("");
    setError("");
    try {
      await action();
      setStep(undefined);
      setNotice(done);
    } catch {
      setError("Не удалось выполнить действие. Попробуйте ещё раз.");
    } finally {
      setBusy(false);
    }
  }
  async function deleteAccount(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const password = String(new FormData(event.currentTarget).get("password"));
    setBusy(true);
    setNotice("");
    setError("");
    try {
      await api.deleteAccount(password);
      onDeleted();
    } catch (err) {
      const status = err instanceof ApiError ? err.status : 0;
      setError(
        status === 403
          ? "Пароль не подошёл."
          : status === 409
            ? "Это единственный администратор. Удалить его нельзя."
            : "Не удалось удалить аккаунт. Попробуйте ещё раз.",
      );
      setBusy(false);
    }
  }
  const open = (next: typeof step) => {
    setStep(next);
    setNotice("");
    setError("");
  };
  return (
    <section className="week">
      <Link to="/profile">← В профиль</Link>
      <h1>Мои данные</h1>
      <p>
        SAYA хранит контакты из регистрации, ответы и результаты опросов, ваши
        отметки о помощи и анкету для сбора средств. Опросы и результаты
        удаляются сами через год.
      </p>
      {notice && <p role="status">{notice}</p>}
      {error && <p role="alert">{error}</p>}

      <h2>Скачать</h2>
      <p>
        В файле будут все ваши ответы. Не сохраняйте его на устройстве, которым
        пользуется кто-то ещё.
      </p>
      <button
        className="primary"
        disabled={busy}
        onClick={() => run(download, "Файл готов.")}
      >
        Скачать мои данные
      </button>

      <h2>Удалить опросы</h2>
      <p>
        Один опрос можно удалить в <Link to="/history">истории</Link>. Здесь
        удаляются все опросы, результаты и анкета. Аккаунт останется.
      </p>
      {step === "surveys" ? (
        <div className="choices wrap">
          <button
            disabled={busy}
            onClick={() =>
              run(
                () => authorized<void>("/surveys/delete", {}),
                "Опросы и результаты удалены.",
              )
            }
          >
            Да, удалить все опросы
          </button>
          <button disabled={busy} onClick={() => open(undefined)}>
            Отмена
          </button>
        </div>
      ) : (
        <button
          className="text"
          disabled={busy}
          onClick={() => open("surveys")}
        >
          Удалить все опросы
        </button>
      )}

      <h2>Удалить аккаунт</h2>
      <p>
        Войти снова будет нельзя. На других устройствах, где вход уже выполнен,
        он закроется в течение 15 минут. Удалятся контакты, опросы, результаты и
        анкета. Вернуть их не получится.
      </p>
      {step === "account" ? (
        <form onSubmit={deleteAccount}>
          <label>
            Пароль
            <input
              type="password"
              name="password"
              autoComplete="current-password"
              maxLength={128}
              required
              autoFocus
            />
          </label>
          <div className="choices wrap">
            <button disabled={busy}>Удалить аккаунт навсегда</button>
            <button
              type="button"
              disabled={busy}
              onClick={() => open(undefined)}
            >
              Отмена
            </button>
          </div>
        </form>
      ) : (
        <button
          className="text"
          disabled={busy}
          onClick={() => open("account")}
        >
          Удалить аккаунт
        </button>
      )}
    </section>
  );
}
