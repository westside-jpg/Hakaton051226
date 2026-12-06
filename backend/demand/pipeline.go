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

// Request contains historical data and optional manager-provided factors.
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
	quantityPolicy    OrderQuantityPolicy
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
	return NewBaselinePipelineWithPolicy(weatherLocation, evaluator, WeekdayWriteoffPolicy{})
}

// NewBaselinePipelineWithPolicy allows the final quantity rule to be replaced
// independently of forecasting, context loading, and factor evaluation.
func NewBaselinePipelineWithPolicy(weatherLocation string, evaluator FactorEvaluator, policy OrderQuantityPolicy) Pipeline {
	if evaluator == nil {
		evaluator = StubFactorEvaluator{}
	}
	if policy == nil {
		policy = WeekdayWriteoffPolicy{}
	}
	return Pipeline{
		model:             WeekdayAverageModel{},
		stages:            []EnrichmentStage{WriteoffHistoryStage{}},
		automaticProvider: NewOpenMeteoContextProvider(weatherLocation),
		factorEvaluator:   evaluator,
		quantityPolicy:    policy,
	}
}

func NewPipeline(model DemandModel, stages ...EnrichmentStage) Pipeline {
	return NewPipelineWithPolicy(model, WeekdayWriteoffPolicy{}, stages...)
}

// NewPipelineWithPolicy is the compact constructor for custom forecast models and
// quantity policies. Automatic context can be added with NewBaselinePipelineWithPolicy.
func NewPipelineWithPolicy(model DemandModel, policy OrderQuantityPolicy, stages ...EnrichmentStage) Pipeline {
	if policy == nil {
		policy = WeekdayWriteoffPolicy{}
	}
	return Pipeline{
		model: model, stages: stages, factorEvaluator: StubFactorEvaluator{}, quantityPolicy: policy,
	}
}

func (p Pipeline) Run(request Request) ([]Item, error) {
	if p.model == nil {
		return nil, fmt.Errorf("demand model is required")
	}
	if request.TargetDate.IsZero() {
		return nil, fmt.Errorf("target date is required")
	}

	items, err := p.forecastItems(request)
	if err != nil {
		return nil, err
	}
	if err := p.enrichItems(request, items); err != nil {
		return nil, err
	}
	automaticContext := p.contextForDate(request)
	assessment := p.assessFactors(automaticContext, request.ManagerInstruction)
	if err := p.calculateQuantities(request.TargetDate, items, assessment); err != nil {
		return nil, err
	}
	return items, nil
}

func (p Pipeline) forecastItems(request Request) ([]Item, error) {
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

	return items, nil
}

func (p Pipeline) enrichItems(request Request, items []Item) error {
	for _, stage := range p.stages {
		if err := stage.Apply(request, items); err != nil {
			return fmt.Errorf("apply %T: %w", stage, err)
		}
	}
	return nil
}

func (p Pipeline) contextForDate(request Request) AutomaticContext {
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
	return automaticContext
}

func (p Pipeline) assessFactors(automaticContext AutomaticContext, managerInstruction string) FactorAssessment {
	evaluator := p.factorEvaluator
	if evaluator == nil {
		evaluator = StubFactorEvaluator{}
	}
	assessment, evaluationErr := evaluator.Evaluate(context.Background(), FactorEvaluationInput{
		AutomaticContext:   automaticContext,
		ManagerInstruction: managerInstruction,
	})
	if evaluationErr != nil {
		log.Printf("factor evaluator failed; using neutral multiplier 1: %v", evaluationErr)
		return fallbackFactorAssessment(automaticContext)
	}
	return assessment
}

func (p Pipeline) calculateQuantities(targetDate time.Time, items []Item, assessment FactorAssessment) error {
	policy := p.quantityPolicy
	if policy == nil {
		policy = WeekdayWriteoffPolicy{}
	}
	logFactors := make([]string, 0, len(assessment.Proposals))
	for _, proposal := range assessment.Proposals {
		if proposal.Status == "applied" && proposal.Multiplier > 0 {
			logFactors = append(logFactors, proposal.Code+"="+strconv.FormatFloat(proposal.Multiplier, 'f', 2, 64))
		}
	}
	log.Printf("demand factors for %s: %s (status=%s)", targetDate.Format("2006-01-02"), strings.Join(logFactors, ", "), assessment.Status)

	for i := range items {
		result, err := policy.Calculate(items[i], assessment)
		if err != nil {
			return fmt.Errorf("calculate quantity for %q: %w", items[i].Position, err)
		}
		items[i].Quantity = result.Quantity
		items[i].FactorMultiplier = result.Multiplier
		items[i].FactorReason = result.Reason
		log.Printf("quantity calculation for %s / %q: sales=%.2f, writeoffs=%.2f, base=%.2f, multiplier=%.2f, result=%.2f, quantity=%d",
			targetDate.Format("2006-01-02"), items[i].Position,
			items[i].SalesBaseline, items[i].WriteoffBaseline, result.BaseDemand,
			result.Multiplier, result.AdjustedDemand, result.Quantity)
	}
	return nil
}

// QuantityResult keeps the calculated quantity and its audit details together.
type QuantityResult struct {
	Quantity       int
	Multiplier     float64
	Reason         string
	BaseDemand     float64
	AdjustedDemand float64
}

// OrderQuantityPolicy replaces the final conversion from baselines and assessed
// factors to an order quantity. Inventory-aware policies can implement this later.
type OrderQuantityPolicy interface {
	Calculate(Item, FactorAssessment) (QuantityResult, error)
}

// WeekdayWriteoffPolicy is the current MVP policy: sales + half the writeoff
// baseline, multiplied by all applied factor proposals and clamped to 0.5–1.5.
type WeekdayWriteoffPolicy struct{}

func (WeekdayWriteoffPolicy) Calculate(item Item, assessment FactorAssessment) (QuantityResult, error) {
	multiplier := 1.0
	reasons := make([]string, 0, len(assessment.Proposals))
	for _, proposal := range assessment.Proposals {
		if proposal.Status != "applied" || proposal.Multiplier <= 0 {
			continue
		}
		multiplier *= proposal.Multiplier
		if strings.TrimSpace(proposal.Reason) != "" {
			reasons = append(reasons, factorLabel(proposal.Code)+": "+strings.TrimSpace(proposal.Reason))
		}
	}
	// Bound the composed multiplier too, since valid factors can compound.
	multiplier = math.Max(0.5, math.Min(1.5, multiplier))
	base := item.SalesBaseline + item.WriteoffBaseline/2
	adjusted := base * multiplier
	reason := strings.Join(reasons, "; ")
	if reason == "" {
		if assessment.Status == "fallback" {
			reason = "Доступна только история продаж и списаний; внешние факторы не учтены."
		} else {
			reason = "Количество рассчитано по истории продаж и списаний за такой же день недели."
		}
	}
	return QuantityResult{
		Quantity:       int(math.Ceil(math.Max(0, adjusted))),
		Multiplier:     multiplier,
		Reason:         reason,
		BaseDemand:     base,
		AdjustedDemand: adjusted,
	}, nil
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
