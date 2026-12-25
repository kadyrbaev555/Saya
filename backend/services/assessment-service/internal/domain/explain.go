package domain

import "slices"

// Explanation is the part of a need shown to its owner.
type Explanation struct {
	Reasons   []string
	FirstStep string
	Direction string
}

var reasonTexts = map[string]string{
	"immediate_threat": "Вы отметили, что нужна экстренная помощь",
	"unsafe_at_home":   "Вы отметили, что дома небезопасно",
	"rating_unmet":     "Вы выбрали самую низкую оценку",
	"rating_low":       "Вы поставили низкую оценку",
	"rating_partial":   "Потребность закрыта частично",
	"urgent_today":     "Решить это нужно уже сегодня",
	"urgent_week":      "Решить это нужно на этой неделе",
	"can_wait":         "По вашему ответу, это может подождать",
	"requested":        "Вы попросили помощь",
	"no_support":       "Опереться сейчас не на кого",
	"worsened":         "Стало труднее, чем в прошлый раз",
	"persists":         "В прошлый раз это тоже было срочно",
	"not_helped":       "Прошлая помощь не помогла",
}

// The first step for an urgent need and for one that can be planned.
var firstSteps = map[string][2]string{
	topicSafety:  {"Если опасность рядом, позвоните 112 или 102, когда это безопасно.", ""},
	"housing":    {"Выберите район и посмотрите жильё на ближайшую ночь. Если платить нечем, напишите в социальную организацию.", "Сравните варианты жилья заранее, без спешки."},
	"expenses":   {"Напишите в социальную организацию, чего не хватает в первую очередь: еды, лекарств или оплаты жилья.", "Запишите обязательные платежи на месяц и отметьте, что можно перенести."},
	"work":       {"Откройте вакансии и отправьте один отклик.", "Запишите навыки, по которым хотите искать работу."},
	"connection": {"Напишите одному человеку, которому доверяете, или в волонтёрскую организацию.", "Запланируйте один разговор на этой неделе."},
	"daily":      {"Позвоните 1303 или 150 и расскажите, что даётся труднее всего.", "Выберите одно небольшое дело на завтра."},
}

// Steps for a topic where the previous suggestion did not help.
var otherSteps = map[string]string{
	"housing":    "Попробуйте другой путь: напишите в социальную организацию, что найти жильё не получилось.",
	"expenses":   "Обратитесь в другую социальную организацию и расскажите, куда уже обращались.",
	"work":       "Измените поиск: попробуйте близкую профессию или другой график.",
	"connection": "Попробуйте другой способ: напишите в волонтёрскую организацию или позвоните человеку, с которым давно не говорили.",
	"daily":      "Расскажите другому специалисту, что уже пробовали. Позвонить на 150 можно круглосуточно.",
}

// Explain describes why a need has its level and what to do first. Topics that
// are supported or unknown need no action.
func (r Result) Explain(n Need) Explanation {
	var x Explanation
	for _, code := range n.Reasons {
		if text, ok := reasonTexts[code]; ok {
			x.Reasons = append(x.Reasons, text)
		}
	}
	switch n.Level {
	case LevelNow, LevelWeek:
		x.FirstStep = firstSteps[n.Topic][0]
	case LevelPlan:
		x.FirstStep = firstSteps[n.Topic][1]
	default:
		return x
	}
	if step, ok := otherSteps[n.Topic]; ok && slices.Contains(n.Reasons, "not_helped") {
		x.FirstStep = step
	}
	if n.Topic == topicSafety {
		x.Direction = topicSafety
		return x
	}
	for _, t := range topics {
		if t.id == n.Topic {
			x.Direction = t.direction
		}
	}
	if n.Topic == "expenses" && slices.Contains(r.Directions, "financial") {
		x.Direction = "financial"
	}
	return x
}
