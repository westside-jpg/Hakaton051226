package routers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"hackathon/backend/demand"
)

const maxInstruction = 1000

// HistoryStore provides all observations that were available before a requested date.
type HistoryStore interface {
	HistoryBefore(context.Context, time.Time) ([]demand.Sale, []demand.Sale, error)
}

type baselineRequest struct {
	TargetDate         string `json:"target_date"`
	ManagerInstruction string `json:"manager_instruction"`
	SalaryDay          *bool  `json:"salary_day"`
	Holiday            *bool  `json:"holiday"`
}

// RegisterDemandRoutes connects the date-only API to the database-backed pipeline.
func RegisterDemandRoutes(router *gin.Engine, history HistoryStore) {
	pipeline := demand.NewBaselinePipeline(os.Getenv("WEATHER_LOCATION"))
	router.POST("/api/demand/baseline", func(c *gin.Context) {
		handleBaselineRequest(c, pipeline, history)
	})
}

func handleBaselineRequest(c *gin.Context, pipeline demand.Pipeline, history HistoryStore) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)

	var body baselineRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "request must be valid JSON with target_date"})
		return
	}
	targetDate, err := parseTargetDate(body.TargetDate)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	managerInstruction := strings.TrimSpace(body.ManagerInstruction)
	if len([]rune(managerInstruction)) > maxInstruction {
		c.JSON(http.StatusBadRequest, gin.H{"error": "manager_instruction must be 1000 characters or fewer"})
		return
	}
	if history == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "history database is not configured"})
		return
	}

	sales, writeoffs, err := history.HistoryBefore(c.Request.Context(), targetDate)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load sales and writeoffs from database"})
		return
	}
	if len(sales) == 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "в базе нет истории продаж до выбранной даты"})
		return
	}

	items, err := pipeline.Run(demand.Request{
		TargetDate:         targetDate,
		Sales:              sales,
		Writeoffs:          writeoffs,
		ManagerInstruction: managerInstruction,
		SalaryDay:          body.SalaryDay,
		Holiday:            body.Holiday,
	})
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "could not calculate order baseline"})
		return
	}

	var workbook bytes.Buffer
	if err := demand.WriteOrderWorkbook(&workbook, items); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create order workbook"})
		return
	}

	filename := fmt.Sprintf("Заказ на %s.xlsx", targetDate.Format("02.01.2006"))
	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", workbook.Bytes())
}

func parseTargetDate(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, errors.New("target_date is required (YYYY-MM-DD)")
	}
	date, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}, errors.New("target_date must use YYYY-MM-DD format")
	}
	return date, nil
}
