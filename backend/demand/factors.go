package demand

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// FactorGroup separates date/source-derived context from information supplied by a
// manager. Keep the codes stable: the future LLM and order model share this contract.
type FactorGroup string

const (
	AutomaticFactorGroup FactorGroup = "automatic"
	ManagerFactorGroup   FactorGroup = "manager"
)

const (
	FactorWeekend     = "weekend"
	FactorWeather     = "weather"
	FactorHoliday     = "holiday"
	FactorPayroll     = "payroll"
	FactorMarketing   = "marketing"
	FactorPromotion   = "promotion"
	FactorStoreChange = "store_operation_change"
	FactorMenuChange  = "menu_change"
	FactorManagerNote = "manager_note"
)

type ContextStatus string

const (
	ContextAvailable       ContextStatus = "available"
	ContextUnavailable     ContextStatus = "unavailable"
	ContextNotConfigured   ContextStatus = "not_configured"
	ContextOutsideForecast ContextStatus = "outside_forecast"
)

// AutomaticContext holds facts that can be looked up without manager input.
// Weather is requested for TargetDate; salary and holidays remain explicit until
// their source calendars are configured.
type AutomaticContext struct {
	TargetDate string         `json:"target_date"`
	Weekday    string         `json:"weekday"`
	IsWeekend  bool           `json:"is_weekend"`
	Weather    WeatherContext `json:"weather"`
	Salary     CalendarFact   `json:"salary"`
	Holiday    CalendarFact   `json:"holiday"`
}

type CalendarFact struct {
	Status ContextStatus `json:"status"`
	Value  *bool         `json:"value,omitempty"`
	Name   string        `json:"name,omitempty"`
}

type WeatherContext struct {
	Status            ContextStatus `json:"status"`
	Provider          string        `json:"provider"`
	Location          string        `json:"location"`
	TemperatureMinC   *float64      `json:"temperature_min_c,omitempty"`
	TemperatureMaxC   *float64      `json:"temperature_max_c,omitempty"`
	PrecipitationMM   *float64      `json:"precipitation_mm,omitempty"`
	SnowfallCM        *float64      `json:"snowfall_cm,omitempty"`
	WeatherCode       *int          `json:"weather_code,omitempty"`
	UnavailableReason string        `json:"unavailable_reason,omitempty"`
}

// AutomaticContextProvider can later be expanded with holiday and company payroll
// calendars. Its date argument always comes from the requested order date.
type AutomaticContextProvider interface {
	ForDate(context.Context, time.Time) (AutomaticContext, error)
}

// OpenMeteoContextProvider fetches a daily forecast for one configured city. The
// location is city-level until the UI provides a specific store/address selection.
type OpenMeteoContextProvider struct {
	Location string
	Client   *http.Client
	geoMu    sync.Mutex
	point    coordinates
	hasPoint bool
}

func NewOpenMeteoContextProvider(location string) *OpenMeteoContextProvider {
	if strings.TrimSpace(location) == "" {
		location = "Владивосток"
	}
	return &OpenMeteoContextProvider{
		Location: location,
		Client:   &http.Client{Timeout: 4 * time.Second},
	}
}

func NewDateContext(targetDate time.Time) AutomaticContext {
	weekday := targetDate.Weekday()
	return AutomaticContext{
		TargetDate: targetDate.Format("2006-01-02"),
		Weekday:    weekday.String(),
		IsWeekend:  weekday == time.Saturday || weekday == time.Sunday,
		Weather: WeatherContext{
			Status:   ContextNotConfigured,
			Provider: "open-meteo",
			Location: "",
		},
		Salary:  CalendarFact{Status: ContextNotConfigured},
		Holiday: CalendarFact{Status: ContextNotConfigured},
	}
}

func (p *OpenMeteoContextProvider) ForDate(ctx context.Context, targetDate time.Time) (AutomaticContext, error) {
	automatic := NewDateContext(targetDate)
	automatic.Weather.Location = p.Location
	if isBeyondWeatherForecast(targetDate) {
		automatic.Weather.Status = ContextOutsideForecast
		automatic.Weather.UnavailableReason = "target date is more than 16 days ahead"
		return automatic, nil
	}

	coordinates, err := p.geocode(ctx)
	if err != nil {
		automatic.Weather.Status = ContextUnavailable
		automatic.Weather.UnavailableReason = err.Error()
		return automatic, nil
	}

	weather, status, err := p.forecast(ctx, coordinates, targetDate)
	if err != nil {
		automatic.Weather.Status = ContextUnavailable
		automatic.Weather.UnavailableReason = err.Error()
		return automatic, nil
	}
	automatic.Weather = weather
	automatic.Weather.Status = status
	return automatic, nil
}

type coordinates struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

func (p *OpenMeteoContextProvider) geocode(ctx context.Context) (coordinates, error) {
	p.geoMu.Lock()
	defer p.geoMu.Unlock()
	if p.hasPoint {
		return p.point, nil
	}
	point, err := p.lookupCoordinates(ctx)
	if err != nil {
		return coordinates{}, err
	}
	p.point = point
	p.hasPoint = true
	return point, nil
}

func (p *OpenMeteoContextProvider) lookupCoordinates(ctx context.Context) (coordinates, error) {
	query := url.Values{}
	query.Set("name", p.Location)
	query.Set("language", "ru")
	query.Set("countryCode", "RU")
	query.Set("count", "1")
	var response struct {
		Results []coordinates `json:"results"`
	}
	if err := p.getJSON(ctx, "https://geocoding-api.open-meteo.com/v1/search?"+query.Encode(), &response); err != nil {
		return coordinates{}, fmt.Errorf("location lookup failed: %w", err)
	}
	if len(response.Results) == 0 {
		return coordinates{}, fmt.Errorf("no coordinates found for %q", p.Location)
	}
	return response.Results[0], nil
}

func (p *OpenMeteoContextProvider) forecast(ctx context.Context, point coordinates, targetDate time.Time) (WeatherContext, ContextStatus, error) {
	weather := WeatherContext{Provider: "open-meteo", Location: p.Location}
	if isBeyondWeatherForecast(targetDate) {
		return weather, ContextOutsideForecast, nil
	}

	query := url.Values{}
	query.Set("latitude", fmt.Sprintf("%f", point.Latitude))
	query.Set("longitude", fmt.Sprintf("%f", point.Longitude))
	query.Set("daily", "temperature_2m_min,temperature_2m_max,precipitation_sum,snowfall_sum,weather_code")
	query.Set("start_date", targetDate.Format("2006-01-02"))
	query.Set("end_date", targetDate.Format("2006-01-02"))
	query.Set("forecast_days", "16")
	query.Set("timezone", "Asia/Vladivostok")

	var response struct {
		Daily struct {
			Time           []string   `json:"time"`
			TemperatureMin []*float64 `json:"temperature_2m_min"`
			TemperatureMax []*float64 `json:"temperature_2m_max"`
			Precipitation  []*float64 `json:"precipitation_sum"`
			Snowfall       []*float64 `json:"snowfall_sum"`
			WeatherCodes   []*int     `json:"weather_code"`
		} `json:"daily"`
	}
	if err := p.getJSON(ctx, "https://api.open-meteo.com/v1/forecast?"+query.Encode(), &response); err != nil {
		return weather, ContextUnavailable, fmt.Errorf("weather lookup failed: %w", err)
	}
	if len(response.Daily.Time) == 0 || response.Daily.Time[0] != targetDate.Format("2006-01-02") {
		return weather, ContextOutsideForecast, nil
	}
	weather.TemperatureMinC = firstFloat(response.Daily.TemperatureMin)
	weather.TemperatureMaxC = firstFloat(response.Daily.TemperatureMax)
	weather.PrecipitationMM = firstFloat(response.Daily.Precipitation)
	weather.SnowfallCM = firstFloat(response.Daily.Snowfall)
	weather.WeatherCode = firstInt(response.Daily.WeatherCodes)
	return weather, ContextAvailable, nil
}

func isBeyondWeatherForecast(targetDate time.Time) bool {
	location, err := time.LoadLocation("Asia/Vladivostok")
	if err != nil {
		location = time.UTC
	}
	today, _ := time.Parse("2006-01-02", time.Now().In(location).Format("2006-01-02"))
	return targetDate.Sub(today) > 16*24*time.Hour
}

func (p *OpenMeteoContextProvider) getJSON(ctx context.Context, endpoint string, target any) error {
	client := p.Client
	if client == nil {
		client = &http.Client{Timeout: 4 * time.Second}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "VzhuhSushi-OrderPrototype/1.0")
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("provider returned HTTP %d", response.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(target)
}

func firstFloat(values []*float64) *float64 {
	if len(values) == 0 {
		return nil
	}
	return values[0]
}

func firstInt(values []*int) *int {
	if len(values) == 0 {
		return nil
	}
	return values[0]
}

type FactorProposal struct {
	Code       string      `json:"code"`
	Group      FactorGroup `json:"group"`
	Multiplier float64     `json:"multiplier"`
	Confidence float64     `json:"confidence"`
	Scope      string      `json:"scope"`
	Reason     string      `json:"reason"`
	Status     string      `json:"status"`
}

// FactorAssessment is the stable JSON contract shared by the LLM evaluator and the
// later order model. Proposed values are explicitly not active until reviewed/modelled.
type FactorAssessment struct {
	SchemaVersion int              `json:"schema_version"`
	TargetDate    string           `json:"target_date"`
	Status        string           `json:"status"`
	Automatic     AutomaticContext `json:"automatic_factors"`
	Proposals     []FactorProposal `json:"proposals"`
}

type FactorEvaluationInput struct {
	AutomaticContext   AutomaticContext
	ManagerInstruction string
}

type FactorEvaluator interface {
	Evaluate(context.Context, FactorEvaluationInput) (FactorAssessment, error)
}

// EvaluateFactorsWithLLM is the mock implementation. Replace its body with the LLM
// request later while preserving FactorAssessment as the response contract.
func EvaluateFactorsWithLLM(input FactorEvaluationInput) FactorAssessment {
	proposals := []FactorProposal{
		{
			Code:       FactorWeekend,
			Group:      AutomaticFactorGroup,
			Multiplier: 1,
			Confidence: 0,
			Scope:      "all",
			Reason:     "Calendar feature is available; impact coefficient is not trained yet.",
			Status:     "stub",
		},
	}
	if input.AutomaticContext.Weather.Status == ContextAvailable {
		proposals = append(proposals, FactorProposal{
			Code: FactorWeather, Group: AutomaticFactorGroup, Multiplier: 1,
			Confidence: 0, Scope: "all",
			Reason: "Weather data is available; impact coefficient is not trained yet.",
			Status: "stub",
		})
	}
	if strings.TrimSpace(input.ManagerInstruction) != "" {
		proposals = append(proposals, FactorProposal{
			Code: FactorManagerNote, Group: ManagerFactorGroup, Multiplier: 1,
			Confidence: 0, Scope: "all",
			Reason: "Manager context received; LLM is not connected yet.",
			Status: "stub",
		})
	}
	return FactorAssessment{
		SchemaVersion: 1,
		TargetDate:    input.AutomaticContext.TargetDate,
		Status:        "stub",
		Automatic:     input.AutomaticContext,
		Proposals:     proposals,
	}
}

type StubFactorEvaluator struct{}

func (StubFactorEvaluator) Evaluate(_ context.Context, input FactorEvaluationInput) (FactorAssessment, error) {
	assessment := EvaluateFactorsWithLLM(input)
	assessment.Status = "fallback"
	for i := range assessment.Proposals {
		assessment.Proposals[i].Status = "fallback"
	}
	return assessment, nil
}

// GeneralLinearModelInput makes the baseline and assessed factor contract available
// to the order model. The current placeholder preserves the baseline until a trained
// model and reviewed coefficients are supplied.
type GeneralLinearModelInput struct {
	Baseline float64
	Factors  FactorAssessment
	Position string
}

func GeneralLinearModelFunction(input GeneralLinearModelInput) (float64, error) {
	if input.Baseline < 0 {
		return 0, fmt.Errorf("baseline cannot be negative")
	}
	return input.Baseline, nil
}
