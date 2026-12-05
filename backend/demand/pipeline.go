package demand

import (
	"context"
	"fmt"
	"math"
	"time"
)

// Request contains the uploaded facts and optional manager context. ManagerInstruction
// is accepted for the next pipeline stage, but the current model does not use it.
type Request struct {
	TargetDate         time.Time
	Sales              []Sale
	Writeoffs          []Sale
	ManagerInstruction string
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
	return Pipeline{
		model:             WeekdayAverageModel{},
		stages:            []EnrichmentStage{WriteoffHistoryStage{}},
		automaticProvider: NewOpenMeteoContextProvider(weatherLocation),
		factorEvaluator:   StubFactorEvaluator{},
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
	evaluator := p.factorEvaluator
	if evaluator == nil {
		evaluator = StubFactorEvaluator{}
	}
	factors := evaluator.Evaluate(FactorEvaluationInput{
		AutomaticContext:   automaticContext,
		ManagerInstruction: request.ManagerInstruction,
	})
	for i := range items {
		prediction, err := GeneralLinearModelFunction(GeneralLinearModelInput{
			Baseline: items[i].SalesBaseline,
			Factors:  factors,
			Position: items[i].Position,
		})
		if err != nil {
			return nil, fmt.Errorf("calculate order quantity for %q: %w", items[i].Position, err)
		}
		items[i].Quantity = int(math.Ceil(math.Max(0, prediction)))
	}
	return items, nil
}

// WriteoffHistoryStage attaches historical writeoffs for the same weekday as a
// separate signal. It deliberately does not change Quantity: that remains the sales
// demand baseline until an explicit, reviewed stock/waste policy is added.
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
