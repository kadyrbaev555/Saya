package domain

import "errors"

var ErrNotFound = errors.New("assessment unavailable")
var ErrInvalid = errors.New("invalid result")

type SourceKind string

const SourceSurvey SourceKind = "survey"

type Signal struct {
	Ratings              map[string]int32   `json:"ratings,omitempty"`
	Summary              string             `json:"summary,omitempty"`
	Needs                []string           `json:"needs,omitempty"`
	Urgency              map[string]Urgency `json:"urgency,omitempty"`
	Support              map[string]bool    `json:"support,omitempty"`
	Priority             string             `json:"priority,omitempty"`
	Type                 SourceKind         `json:"type"`
	SourceVersion        int32              `json:"source_version"`
	ImmediateThreat      bool               `json:"immediate_threat"`
	UnsafeAtHome         *bool              `json:"unsafe_at_home,omitempty"`
	InformationRequested bool               `json:"information_requested"`
	ExternalConsent      bool               `json:"external_consent"`
	Previous             *Previous          `json:"previous,omitempty"`
}

// SelfAssessed reports whether the result is defined by the user's confirmed
// ratings alone. External recommendations may only extend such a result.
func (s Signal) SelfAssessed() bool { return s.SourceVersion == 2 || s.SourceVersion == 3 }

func (s Signal) answers() Answers {
	return Answers{Ratings: s.Ratings, Needs: s.Needs, ImmediateThreat: s.ImmediateThreat, UnsafeAtHome: s.UnsafeAtHome, Urgency: s.Urgency, Support: s.Support, Priority: s.Priority, Previous: s.Previous}
}

type Result struct {
	Version         int32            `json:"version,omitempty"`
	Ratings         map[string]int32 `json:"ratings,omitempty"`
	Summary         string           `json:"summary,omitempty"`
	Directions      []string         `json:"directions,omitempty"`
	Needs           []Need           `json:"needs,omitempty"`
	RulesVersion    int              `json:"rules_version,omitempty"`
	Percentage      *int32           `json:"percentage,omitempty"`
	ID              string           `json:"id"`
	Status          string           `json:"status"`
	ImmediateThreat bool             `json:"immediate_threat_reported"`
	Recommendations []string         `json:"recommendations"`
	Disclaimer      string           `json:"disclaimer"`
	Provider        string           `json:"provider"`
	// Outcomes are recorded later and stored apart from the result.
	Outcomes map[string]Outcome `json:"-"`
}

const Disclaimer = "Демонстрационный результат, не диагноз и не валидированная оценка риска. Сервис не вызывает экстренную помощь и не является кризисным центром."

// SelfReport marks a result built without a language model.
const SelfReport = "self-report"

const weeklyDisclaimer = "Самооценка жизненной ситуации за неделю. Оценки по темам подтверждены вами. SAYA не вызывает экстренную помощь."

const threatAdvice = "Вы отметили, что нужна экстренная помощь. Если это безопасно, перейдите в безопасное место и сами позвоните в экстренную службу. SAYA не вызывает её за вас."

var Recommendations = map[string]string{"review_support_information": "Изучите доступную информацию о поддержке в удобное время.", "consider_trusted_contact": "Если это безопасно, рассмотрите обращение к человеку, которому доверяете.", "choose_safe_device": "При необходимости используйте устройство, к которому у посторонних нет доступа."}

func Validate(codes []string) error {
	if len(codes) < 1 || len(codes) > 3 {
		return ErrInvalid
	}
	seen := map[string]bool{}
	for _, v := range codes {
		if _, ok := Recommendations[v]; !ok || seen[v] {
			return ErrInvalid
		}
		seen[v] = true
	}
	return nil
}
func Build(id, status string, input Signal, codes []string, provider string) Result {
	r := Result{ID: id, Status: status, ImmediateThreat: input.ImmediateThreat, Disclaimer: Disclaimer, Provider: provider, Recommendations: []string{}}
	if input.SelfAssessed() {
		r.Version = input.SourceVersion
		r.Disclaimer = weeklyDisclaimer
		r.Summary = input.Summary
		r.Ratings = input.Ratings
		// Version 3 reports a level per need instead of one average.
		if input.SourceVersion == 2 && len(input.Ratings) == 5 {
			var sum int32
			for _, v := range input.Ratings {
				sum += v
			}
			pct := 5 * sum
			r.Percentage = &pct
		}
		answers := input.answers()
		r.RulesVersion = RulesVersion
		r.Needs = Evaluate(answers)
		r.Directions = Directions(answers, r.Needs)
		if input.ImmediateThreat {
			r.Recommendations = append(r.Recommendations, threatAdvice)
		}
		for _, code := range codes {
			r.Recommendations = append(r.Recommendations, Recommendations[code])
		}
		return r
	}
	if input.ImmediateThreat {
		r.Recommendations = append(r.Recommendations, "В демонстрационном ответе явно сообщена непосредственная угроза. Если это соответствует реальной ситуации, по возможности перейдите в безопасное место и самостоятельно обратитесь в местную экстренную службу, когда это безопасно.")
	}
	for _, c := range codes {
		r.Recommendations = append(r.Recommendations, Recommendations[c])
	}
	return r
}
