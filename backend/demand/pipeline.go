package demand

import (
	"context"
	"fmt"
	"log"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

// Request contains the uploaded facts and optional manager context. ManagerInstruction
// is accepted for the next pipeline stage, but the current model does not use it.
type Request struct {
	TargetDate         time.Time
	Sales              []Sale
	Writeoffs          []Sale
	ManagerInstruction string
	SalaryDay          *bool
	Holiday            *bool
}

// ForecastInput is the input contract implemented by the current baseline model and
// future statistical models such as a generalized linear model (GLM).
type ForecastInput struct {
	TargetDate time.Time
	Sales      []Sale
}

// Forecast is a model's estimated sales demand for one product.
type Forecast struct {
	SKU          string
	Quantity     float64
	Observations int
}

// DemandModel makes the forecasting method replaceable without changing file parsing,
// request handling, or Excel export.
type DemandModel interface {
	Forecast(ForecastInput) ([]Forecast, error)
}

// WeekdayAverageModel is the first baseline model: average sales on the target weekday.
type WeekdayAverageModel struct{}

func (WeekdayAverageModel) Forecast(input ForecastInput) ([]Forecast, error) {
	baselines := CalculateBaseline(input.Sales, input.TargetDate, 0)
	forecasts := make([]Forecast, 0, len(baselines))
	for _, baseline := range baselines {
		forecasts = append(forecasts, Forecast{
			SKU:          baseline.SKU,
			Quantity:     baseline.Quantity,
			Observations: baseline.Observations,
		})
	}
	return forecasts, nil
}

// EnrichmentStage adds objective signals or later business factors to model forecasts.
// Subjective multipliers can be implemented as another stage without changing the model.
type EnrichmentStage interface {
	Apply(Request, []Item) error
}

// Item is one product row for the manager's order workbook.
type Item struct {
	Position             string
	Quantity             int
	SalesBaseline        float64
	WriteoffBaseline     float64
	FactorMultiplier     float64
	FactorReason         string
	SalesObservations    int
	WriteoffObservations int
}

// Pipeline joins the forecast model with optional post-processing stages.
type Pipeline struct {
	model             DemandModel
	stages            []EnrichmentStage
	automaticProvider AutomaticContextProvider
	factorEvaluator   FactorEvaluator
}

func NewBaselinePipeline(weatherLocation string) Pipeline {
	return NewBaselinePipelineWithEvaluator(
		weatherLocation,
		NewGeminiFactorEvaluator(os.Getenv("GEMINI_API_KEY"), os.Getenv("GEMINI_MODEL")),
	)
}

// NewBaselinePipelineWithEvaluator keeps the LLM provider replaceable without
// changing the baseline model, weather source, or HTTP layer.
func NewBaselinePipelineWithEvaluator(weatherLocation string, evaluator FactorEvaluator) Pipeline {
	if evaluator == nil {
		evaluator = StubFactorEvaluator{}
	}
	return Pipeline{
		model:             WeekdayAverageModel{},
		stages:            []EnrichmentStage{WriteoffHistoryStage{}},
		automaticProvider: NewOpenMeteoContextProvider(weatherLocation),
		factorEvaluator:   evaluator,
	}
}

func NewPipeline(model DemandModel, stages ...EnrichmentStage) Pipeline {
	return Pipeline{model: model, stages: stages, factorEvaluator: StubFactorEvaluator{}}
}

func (p Pipeline) Run(request Request) ([]Item, error) {
	if p.model == nil {
		return nil, fmt.Errorf("demand model is required")
	}
	if request.TargetDate.IsZero() {
		return nil, fmt.Errorf("target date is required")
	}

	forecasts, err := p.model.Forecast(ForecastInput{
		TargetDate: request.TargetDate,
		Sales:      request.Sales,
	})
	if err != nil {
		return nil, fmt.Errorf("forecast demand: %w", err)
	}

	items := make([]Item, 0, len(forecasts))
	for _, forecast := range forecasts {
		if forecast.SKU == "" {
			continue
		}
		items = append(items, Item{
			Position:          forecast.SKU,
			SalesBaseline:     forecast.Quantity,
			SalesObservations: forecast.Observations,
		})
	}

	for _, stage := range p.stages {
		if err := stage.Apply(request, items); err != nil {
			return nil, fmt.Errorf("apply %T: %w", stage, err)
		}
	}

	automaticContext := NewDateContext(request.TargetDate)
	if p.automaticProvider != nil {
		loadedContext, err := p.automaticProvider.ForDate(context.Background(), request.TargetDate)
		if err != nil {
			automaticContext.Weather.Status = ContextUnavailable
			automaticContext.Weather.UnavailableReason = err.Error()
		} else {
			automaticContext = loadedContext
		}
	}
	if request.SalaryDay != nil {
		automaticContext.Salary = CalendarFact{Status: ContextAvailable, Value: request.SalaryDay}
	}
	if request.Holiday != nil {
		automaticContext.Holiday = CalendarFact{Status: ContextAvailable, Value: request.Holiday}
	}
	evaluator := p.factorEvaluator
	if evaluator == nil {
		evaluator = StubFactorEvaluator{}
	}
	assessment, evaluationErr := evaluator.Evaluate(context.Background(), FactorEvaluationInput{
		AutomaticContext:   automaticContext,
		ManagerInstruction: request.ManagerInstruction,
	})
	if evaluationErr != nil {
		log.Printf("factor evaluator failed; using neutral multiplier 1: %v", evaluationErr)
		assessment = fallbackFactorAssessment(automaticContext)
	}
	multiplier := 1.0
	reasons := make([]string, 0, len(assessment.Proposals))
	logFactors := make([]string, 0, len(assessment.Proposals))
	for _, proposal := range assessment.Proposals {
		if proposal.Status != "applied" || proposal.Multiplier <= 0 {
			continue
		}
		multiplier *= proposal.Multiplier
		logFactors = append(logFactors, proposal.Code+"="+strconv.FormatFloat(proposal.Multiplier, 'f', 2, 64))
		if strings.TrimSpace(proposal.Reason) != "" {
			reasons = append(reasons, factorLabel(proposal.Code)+": "+strings.TrimSpace(proposal.Reason))
		}
	}
	// Bound the composed multiplier too, since several valid factor
	// coefficients can otherwise compound into an extreme recommendation.
	multiplier = math.Max(0.5, math.Min(1.5, multiplier))
	log.Printf("demand factors for %s: %s; combined=%.2f (status=%s)",
		request.TargetDate.Format("2006-01-02"), strings.Join(logFactors, ", "), multiplier, assessment.Status)
	factorReason := strings.Join(reasons, "; ")
	if factorReason == "" {
		if assessment.Status == "fallback" {
			factorReason = "Доступна только история продаж и списаний; внешние факторы не учтены."
		} else {
			factorReason = "Количество рассчитано по истории продаж и списаний за такой же день недели."
		}
	}
	for i := range items {
		// Writeoff adjustment remains deterministic; Gemini supplies bounded
		// contextual multipliers, which are composed and then applied to it.
		items[i].FactorMultiplier = multiplier
		items[i].FactorReason = factorReason
		base := items[i].SalesBaseline + items[i].WriteoffBaseline/2
		prediction := base * multiplier
		items[i].Quantity = int(math.Ceil(math.Max(0, prediction)))
		log.Printf("quantity calculation for %s / %q: sales=%.2f, writeoffs=%.2f, base=%.2f, multiplier=%.2f, result=%.2f, quantity=%d",
			request.TargetDate.Format("2006-01-02"), items[i].Position,
			items[i].SalesBaseline, items[i].WriteoffBaseline, base, multiplier, prediction, items[i].Quantity)
	}
	return items, nil
}

func factorLabel(code string) string {
	switch code {
	case FactorWeekend:
		return "Выходной"
	case FactorWeather:
		return "Погода"
	case FactorPayroll:
		return "День выплаты зарплаты"
	case FactorHoliday:
		return "Праздник"
	case FactorManagerNote:
		return "Инструкция менеджера"
	default:
		return "Фактор"
	}
}

func fallbackFactorAssessment(automatic AutomaticContext) FactorAssessment {
	return FactorAssessment{SchemaVersion: 1, TargetDate: automatic.TargetDate, Status: "fallback", Automatic: automatic}
}

// WriteoffHistoryStage attaches historical writeoffs for the same weekday. The
// pipeline adds half of this average to the sales baseline when calculating quantity.
type WriteoffHistoryStage struct{}

func (WriteoffHistoryStage) Apply(request Request, items []Item) error {
	writeoffs := CalculateBaseline(request.Writeoffs, request.TargetDate, 0)
	bySKU := make(map[string]Baseline, len(writeoffs))
	for _, baseline := range writeoffs {
		bySKU[baseline.SKU] = baseline
	}
	for i := range items {
		if baseline, ok := bySKU[items[i].Position]; ok {
			items[i].WriteoffBaseline = baseline.Quantity
			items[i].WriteoffObservations = baseline.Observations
		}
	}
	return nil
}
