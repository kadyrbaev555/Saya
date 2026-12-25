import { api } from "./api";

export type Safety = "calm" | "unsafe" | "urgent";
export const safetyLabels: Record<Safety, string> = {
  calm: "Да, мне безопасно",
  unsafe: "Дома мне небезопасно",
  urgent: "Мне нужна экстренная помощь сейчас",
};

// Checked against gov.kz on 2026-12-25: /situations/677. These numbers stay in
// the code on purpose: they must be shown even when the server is unavailable.
export function SafetyContacts() {
  return (
    <ul className="contacts">
      <li>
        <a href="tel:112">112 · Единая экстренная служба</a>
      </li>
      <li>
        <a href="tel:102">102 · Полиция</a>
      </li>
      <li>
        <a href="tel:111">111 · Защита семьи, женщин и детей, круглосуточно</a>
      </li>
      <li>
        <a href="tel:150">150 · Телефон доверия</a>
      </li>
      <li>
        <a
          href="https://www.gov.kz/situations/677/1396?lang=ru"
          target="_blank"
          rel="noreferrer"
        >
          Кризисные центры по городам ↗
        </a>
      </li>
    </ul>
  );
}

const neutralPage = "https://www.google.com/";
function leave() {
  // Clear the screen first: the next page may take time to load.
  document.title = "Новая вкладка";
  document.body.replaceChildren();
  api.leave();
  location.replace(neutralPage);
}
export function QuickExit() {
  return (
    <button className="quick-exit" onClick={leave}>
      Быстрый выход
    </button>
  );
}
