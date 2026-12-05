package routers

import (
	"bytes"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"hackathon/backend/demand"
)

const (
	maxWorkbookSize = 25 << 20
	maxRequestSize  = 2*maxWorkbookSize + 1<<20
	maxInstruction  = 1000
)

// RegisterDemandRoutes wires the multipart API to the demand pipeline.
// Keep HTTP validation here; workbook parsing, forecasting and export live in demand.
func RegisterDemandRoutes(router *gin.Engine) {
	pipeline := demand.NewBaselinePipeline(os.Getenv("WEATHER_LOCATION"))
	router.POST("/api/demand/baseline", func(c *gin.Context) {
		handleBaselineRequest(c, pipeline)
	})
}

func handleBaselineRequest(c *gin.Context, pipeline demand.Pipeline) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestSize)

	targetDate, err := parseTargetDate(c.PostForm("target_date"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	managerInstruction := strings.TrimSpace(c.PostForm("manager_instruction"))
	if len([]rune(managerInstruction)) > maxInstruction {
		c.JSON(http.StatusBadRequest, gin.H{"error": "manager_instruction must be 1000 characters or fewer"})
		return
	}
	salaryDay, err := parseOptionalBool(c.PostForm("salary_day"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "salary_day must be true or false"})
		return
	}
	holiday, err := parseOptionalBool(c.PostForm("holiday"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "holiday must be true or false"})
		return
	}

	sales, err := readUploadedWorkbook(c, "sales_file", "xl/worksheets/sheet2.xml")
	if err != nil {
		writeUploadError(c, "sales_file", err)
		return
	}
	writeoffs, err := readUploadedWorkbook(c, "writeoffs_file", "xl/worksheets/sheet1.xml")
	if err != nil {
		writeUploadError(c, "writeoffs_file", err)
		return
	}

	request := demand.Request{
		TargetDate:         targetDate,
		Sales:              sales,
		Writeoffs:          writeoffs,
		ManagerInstruction: managerInstruction, // Accepted for the later subjective-factor stage.
		SalaryDay:          salaryDay,
		Holiday:            holiday,
	}
	items, err := pipeline.Run(request)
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

func parseOptionalBool(value string) (*bool, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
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

func readUploadedWorkbook(c *gin.Context, field, worksheet string) ([]demand.Sale, error) {
	header, err := c.FormFile(field)
	if err != nil {
		return nil, fmt.Errorf("%s is required", field)
	}
	if !strings.EqualFold(filepath.Ext(header.Filename), ".xlsx") {
		return nil, fmt.Errorf("%s must be an .xlsx workbook", field)
	}
	if header.Size > maxWorkbookSize {
		return nil, fmt.Errorf("%s exceeds 25 MiB", field)
	}

	file, err := header.Open()
	if err != nil {
		return nil, fmt.Errorf("could not read %s", field)
	}
	defer file.Close()

	readerAt, ok := file.(interface {
		ReadAt([]byte, int64) (int, error)
	})
	if !ok {
		return nil, fmt.Errorf("%s cannot be read as an xlsx workbook", field)
	}

	var records []demand.Sale
	if worksheet == "xl/worksheets/sheet1.xml" {
		records, err = demand.ReadFirstSheetFromReader(readerAt, header.Size)
	} else {
		records, err = demand.ReadSecondSheetFromReader(readerAt, header.Size)
	}
	if err != nil {
		return nil, fmt.Errorf("invalid %s: %s", field, safeWorkbookError(err))
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("%s has no dated product rows", field)
	}
	return records, nil
}

func writeUploadError(c *gin.Context, field string, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "uploaded workbooks exceed the request size limit"})
		return
	}
	status := http.StatusBadRequest
	if strings.Contains(err.Error(), "exceeds 25 MiB") {
		status = http.StatusRequestEntityTooLarge
	}
	c.JSON(status, gin.H{"error": err.Error(), "field": field})
}

func safeWorkbookError(err error) string {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return "request exceeds upload limit"
	}
	return err.Error()
}
